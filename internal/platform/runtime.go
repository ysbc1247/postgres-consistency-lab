package platform

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/actor"
	"github.com/ysbc1247/postgres-consistency-lab/internal/composer"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/monitoring"
	"github.com/ysbc1247/postgres-consistency-lab/internal/querylab"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
	scenarioexecution "github.com/ysbc1247/postgres-consistency-lab/internal/scenario/execution"
	"github.com/ysbc1247/postgres-consistency-lab/internal/visualization"
	"github.com/ysbc1247/postgres-consistency-lab/internal/workload"
)

var ErrSandboxBusy = errors.New("sandbox has active managed actors or workloads")
var ErrExperimentNotCancellable = errors.New("experiment does not have a cancellable managed operation")
var ErrEmergencyStopInProgress = errors.New("emergency stop cleanup is in progress")

type Runtime struct {
	Pool          *pgxpool.Pool
	Sandboxes     *sandbox.Manager
	Control       *control.Store
	Actors        *actor.Manager
	Monitoring    *monitoring.Service
	Workloads     *workload.Manager
	Queries       *querylab.Service
	Scenarios     *scenarioexecution.Manager
	Composer      *composer.Manager
	Visualization *visualization.Service
	mu            sync.RWMutex
	stopping      atomic.Bool
}

func New(pool *pgxpool.Pool) *Runtime {
	sandboxes := sandbox.NewManager(pool)
	store := control.NewStore(pool)
	actors := actor.NewManager(pool, sandboxes, store)
	observations := monitoring.NewService(pool, sandboxes, actors)
	workloads := workload.NewManager(pool, sandboxes, store, observations)
	queries := querylab.NewService(pool, sandboxes, store, observations)
	scenarios := scenarioexecution.NewManager(pool, sandboxes, store)
	compositions := composer.NewManager(pool, sandboxes, actors, store)
	visualizations := visualization.NewService(pool, store, workloads, observations)
	return &Runtime{
		Pool: pool, Sandboxes: sandboxes, Control: store, Actors: actors,
		Monitoring: observations, Workloads: workloads, Queries: queries, Scenarios: scenarios, Composer: compositions,
		Visualization: visualizations,
	}
}

func (runtime *Runtime) IsStopping() bool {
	return runtime.stopping.Load()
}

// BeginMutation takes a read lease that prevents emergency cleanup from
// starting midway through an adapter mutation. EmergencyStop takes the write
// side, waits for leased mutations to finish, marks the runtime as stopping,
// and rejects every later lease until cleanup completes.
func (runtime *Runtime) BeginMutation() (func(), error) {
	runtime.mu.RLock()
	if runtime.stopping.Load() {
		runtime.mu.RUnlock()
		return nil, ErrEmergencyStopInProgress
	}
	return runtime.mu.RUnlock, nil
}

func (runtime *Runtime) DeleteSandbox(ctx context.Context, id string) error {
	if runtime.Scenarios.HasActiveSandbox(id) {
		return ErrSandboxBusy
	}
	if runtime.Composer.HasActiveSandbox(id) {
		return ErrSandboxBusy
	}
	actors, err := runtime.Actors.List(ctx, id)
	if err != nil {
		return err
	}
	if len(actors) != 0 {
		return ErrSandboxBusy
	}
	runs, err := runtime.Workloads.List(ctx, id)
	if err != nil {
		return err
	}
	for _, run := range runs {
		switch run.Status {
		case "created", "warming_up", "measuring", "cooling_down", "cancelling":
			return ErrSandboxBusy
		}
	}
	return runtime.Sandboxes.Delete(ctx, id)
}

func (runtime *Runtime) CancelExperiment(ctx context.Context, id, reason string) (control.Experiment, error) {
	experiment, err := runtime.Control.GetExperiment(ctx, id)
	if err != nil {
		return control.Experiment{}, err
	}
	switch experiment.Status {
	case "completed", "failed", "cancelled":
		return experiment, nil
	}
	if reason == "" {
		reason = "experiment cancellation requested"
	}
	switch experiment.Type {
	case "workload":
		runs, err := runtime.Workloads.List(ctx, experiment.SandboxID)
		if err != nil {
			return control.Experiment{}, err
		}
		for _, run := range runs {
			if run.ExperimentID == id {
				if _, err := runtime.Workloads.Cancel(ctx, run.ID, reason); err != nil {
					return control.Experiment{}, err
				}
				return runtime.Control.GetExperiment(ctx, id)
			}
		}
	case "query":
		if _, err := runtime.Queries.Cancel(ctx, id); err != nil {
			return control.Experiment{}, err
		}
		return runtime.Control.GetExperiment(ctx, id)
	case "scenario":
		return runtime.Scenarios.Cancel(ctx, id, reason)
	case "composition":
		return runtime.Composer.Cancel(ctx, id)
	}
	return control.Experiment{}, ErrExperimentNotCancellable
}

type EmergencyStopResult struct {
	StartedAt           time.Time                    `json:"startedAt"`
	FinishedAt          time.Time                    `json:"finishedAt"`
	Workloads           workload.EmergencyStopResult `json:"workloads"`
	Actors              actor.EmergencyStopResult    `json:"actors"`
	ScenariosStopped    int                          `json:"scenariosStopped"`
	CompositionsStopped int                          `json:"compositionsStopped"`
	MutationsEnabled    bool                         `json:"mutationsEnabled"`
}

func (runtime *Runtime) EmergencyStop(ctx context.Context) EmergencyStopResult {
	runtime.mu.Lock()
	runtime.stopping.Store(true)
	runtime.mu.Unlock()
	result := EmergencyStopResult{StartedAt: time.Now()}
	result.CompositionsStopped = runtime.Composer.EmergencyStop(ctx)
	result.ScenariosStopped = runtime.Scenarios.EmergencyStop(ctx)
	result.Workloads = runtime.Workloads.EmergencyStop(ctx)
	result.Actors = runtime.Actors.EmergencyStop(ctx)
	runtime.mu.Lock()
	runtime.stopping.Store(false)
	result.MutationsEnabled = true
	runtime.mu.Unlock()
	result.FinishedAt = time.Now()
	_, _ = runtime.Control.Publish(ctx, "", "", "emergency_stop.completed", result)
	return result
}

func (runtime *Runtime) Close(ctx context.Context) error {
	var failures []error
	if err := runtime.Composer.Close(ctx); err != nil {
		failures = append(failures, err)
	}
	if err := runtime.Scenarios.Close(ctx); err != nil {
		failures = append(failures, err)
	}
	if err := runtime.Workloads.Close(ctx); err != nil {
		failures = append(failures, err)
	}
	if err := runtime.Actors.Close(ctx); err != nil {
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}
