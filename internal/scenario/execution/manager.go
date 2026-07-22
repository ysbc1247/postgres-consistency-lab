package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
	"github.com/ysbc1247/postgres-consistency-lab/internal/scenario"
)

var (
	ErrNotFound       = errors.New("scenario run not found")
	ErrAlreadyRunning = errors.New("sandbox already has an active scenario run")
)

type Request struct {
	SandboxID  string `json:"sandboxId"`
	ScenarioID string `json:"scenarioId"`
}

type Comparison struct {
	Strategy               string         `json:"strategy"`
	ExpectedInvariantHolds bool           `json:"expectedInvariantHolds"`
	InvariantHolds         bool           `json:"invariantHolds"`
	ExpectationMet         bool           `json:"expectationMet"`
	Summary                string         `json:"summary"`
	DurationMS             float64        `json:"durationMs"`
	Retries                int            `json:"retries,omitempty"`
	SQLStates              map[string]int `json:"sqlstates,omitempty"`
	Metrics                map[string]any `json:"metrics"`
	Evidence               map[string]any `json:"evidence"`
}

type Report struct {
	ExperimentID string            `json:"experimentId"`
	SandboxID    string            `json:"sandboxId"`
	Scenario     scenario.Metadata `json:"scenario"`
	Comparisons  []Comparison      `json:"comparisons"`
	Passed       bool              `json:"passed"`
	Cleanup      string            `json:"cleanup"`
	StartedAt    time.Time         `json:"startedAt"`
	FinishedAt   time.Time         `json:"finishedAt"`
}

type activeRun struct {
	sandboxID string
	cancel    context.CancelFunc
	done      chan struct{}
}

type Manager struct {
	pool      *pgxpool.Pool
	sandboxes *sandbox.Manager
	control   *control.Store
	mu        sync.RWMutex
	active    map[string]*activeRun
	bySandbox map[string]string
	closed    bool
}

func NewManager(pool *pgxpool.Pool, sandboxes *sandbox.Manager, store *control.Store) *Manager {
	return &Manager{
		pool: pool, sandboxes: sandboxes, control: store,
		active: make(map[string]*activeRun), bySandbox: make(map[string]string),
	}
}

func (manager *Manager) Start(ctx context.Context, request Request) (control.Experiment, error) {
	metadata, ok := scenario.Lookup(request.ScenarioID)
	if !ok {
		return control.Experiment{}, fmt.Errorf("%w: %s", scenario.ErrUnknownScenario, request.ScenarioID)
	}
	if metadata.Status != scenario.StatusImplemented {
		return control.Experiment{}, fmt.Errorf("%w: %s", scenario.ErrNotImplemented, request.ScenarioID)
	}
	sbx, err := manager.sandboxes.Get(ctx, request.SandboxID)
	if err != nil {
		return control.Experiment{}, err
	}
	profile, ok := sandbox.LookupProfile(sbx.Profile)
	if !ok {
		return control.Experiment{}, sandbox.ErrUnknownProfile
	}
	configuration, _ := json.Marshal(request)
	experiment, err := manager.control.CreateExperiment(ctx, control.Experiment{
		SandboxID: request.SandboxID, Type: "scenario", Name: metadata.Title,
		DefinitionID: request.ScenarioID, Configuration: configuration,
	})
	if err != nil {
		return control.Experiment{}, err
	}

	manager.mu.Lock()
	if manager.closed {
		manager.mu.Unlock()
		_ = manager.control.UpdateExperimentStatus(ctx, experiment.ID, "created", "failed", "", "manager_closed", nil, nil)
		return control.Experiment{}, errors.New("scenario manager is closed")
	}
	if _, exists := manager.bySandbox[request.SandboxID]; exists {
		manager.mu.Unlock()
		_ = manager.control.UpdateExperimentStatus(ctx, experiment.ID, "created", "failed", "", "scenario_already_running", nil, nil)
		return control.Experiment{}, ErrAlreadyRunning
	}
	limit := min(profile.MaxDurationSecond, 120)
	runCtx, cancel := context.WithTimeout(context.Background(), time.Duration(limit)*time.Second)
	active := &activeRun{sandboxID: request.SandboxID, cancel: cancel, done: make(chan struct{})}
	manager.active[experiment.ID] = active
	manager.bySandbox[request.SandboxID] = experiment.ID
	manager.mu.Unlock()

	if err := manager.control.UpdateExperimentStatus(ctx, experiment.ID, "created", "running", "", "", nil, nil); err != nil {
		manager.remove(experiment.ID)
		cancel()
		return control.Experiment{}, err
	}
	experiment, _ = manager.control.GetExperiment(ctx, experiment.ID)
	_, _ = manager.control.Publish(ctx, experiment.ID, request.SandboxID, "experiment.status.changed", experiment)
	go manager.run(runCtx, experiment, sbx, metadata, active)
	return experiment, nil
}

func (manager *Manager) run(ctx context.Context, experiment control.Experiment, sbx sandbox.Sandbox, metadata scenario.Metadata, active *activeRun) {
	defer close(active.done)
	defer active.cancel()
	defer manager.remove(experiment.ID)

	runner := newSuite(manager.pool, sbx, experiment.ID)
	report := Report{
		ExperimentID: experiment.ID, SandboxID: sbx.ID, Scenario: metadata,
		StartedAt: time.Now(), Cleanup: "pending",
	}
	comparisons, runErr := runDefinition(ctx, runner, metadata.ID)
	report.Comparisons = comparisons
	report.Passed = runErr == nil && len(comparisons) > 0
	for _, comparison := range comparisons {
		report.Passed = report.Passed && comparison.ExpectationMet
	}
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	cleanupErr := runner.cleanup(cleanupCtx)
	cancel()
	if cleanupErr == nil {
		report.Cleanup = "scenario objects removed and connections released"
	} else {
		report.Cleanup = "cleanup failed: " + safeMessage(cleanupErr)
		report.Passed = false
	}
	report.FinishedAt = time.Now()

	content, marshalErr := json.Marshal(report)
	if marshalErr == nil {
		_, marshalErr = manager.control.CreateArtifact(context.Background(), control.Artifact{
			ExperimentID: experiment.ID, SandboxID: sbx.ID, Type: "scenario_report",
			Label: metadata.ID + " comparison report", Content: content,
		})
	}
	if runErr == nil {
		runErr = cleanupErr
	}
	if runErr == nil {
		runErr = marshalErr
	}

	current, getErr := manager.control.GetExperiment(context.Background(), experiment.ID)
	if getErr != nil {
		return
	}
	to, reason, code := "completed", "", ""
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		to, reason, code = "cancelled", "scenario run cancelled", "scenario_cancelled"
	} else if runErr != nil || !report.Passed {
		to, code = "failed", "scenario_expectation_failed"
		if runErr != nil {
			code = "scenario_run_failed"
		}
	}
	sqlstates := aggregateSQLStates(comparisons)
	_ = manager.control.UpdateExperimentStatus(context.Background(), experiment.ID, current.Status, to, reason, code,
		map[string]any{"passed": report.Passed, "comparisons": len(comparisons), "cleanup": report.Cleanup}, sqlstates)
	updated, _ := manager.control.GetExperiment(context.Background(), experiment.ID)
	_, _ = manager.control.Publish(context.Background(), experiment.ID, sbx.ID, "experiment.status.changed", updated)
}

func (manager *Manager) Cancel(ctx context.Context, experimentID, reason string) (control.Experiment, error) {
	manager.mu.RLock()
	active, ok := manager.active[experimentID]
	manager.mu.RUnlock()
	if !ok {
		experiment, err := manager.control.GetExperiment(ctx, experimentID)
		if err != nil {
			return control.Experiment{}, ErrNotFound
		}
		return experiment, nil
	}
	active.cancel()
	select {
	case <-active.done:
	case <-ctx.Done():
		return control.Experiment{}, ctx.Err()
	}
	return manager.control.GetExperiment(ctx, experimentID)
}

func (manager *Manager) HasActiveSandbox(sandboxID string) bool {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	_, ok := manager.bySandbox[sandboxID]
	return ok
}

func (manager *Manager) EmergencyStop(ctx context.Context) int {
	manager.mu.RLock()
	items := make([]*activeRun, 0, len(manager.active))
	for _, active := range manager.active {
		items = append(items, active)
	}
	manager.mu.RUnlock()
	for _, active := range items {
		active.cancel()
	}
	stopped := 0
	for _, active := range items {
		select {
		case <-active.done:
			stopped++
		case <-ctx.Done():
			return stopped
		}
	}
	return stopped
}

func (manager *Manager) Close(ctx context.Context) error {
	manager.mu.Lock()
	manager.closed = true
	items := make([]*activeRun, 0, len(manager.active))
	for _, active := range manager.active {
		active.cancel()
		items = append(items, active)
	}
	manager.mu.Unlock()
	for _, active := range items {
		select {
		case <-active.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (manager *Manager) remove(experimentID string) {
	manager.mu.Lock()
	if active, ok := manager.active[experimentID]; ok {
		delete(manager.bySandbox, active.sandboxID)
		delete(manager.active, experimentID)
	}
	manager.mu.Unlock()
}

func aggregateSQLStates(comparisons []Comparison) map[string]int {
	result := make(map[string]int)
	for _, comparison := range comparisons {
		for code, count := range comparison.SQLStates {
			result[code] += count
		}
	}
	return result
}

func safeMessage(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%T", err)
}
