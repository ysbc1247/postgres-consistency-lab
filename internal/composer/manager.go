package composer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/actor"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

var (
	ErrInvalidComposition = errors.New("invalid transaction composition")
	ErrAlreadyRunning     = errors.New("sandbox already has an active transaction composition")
)

type ActorSpec struct {
	Name      string `json:"name"`
	Role      string `json:"role"`
	Isolation string `json:"isolation"`
}

type Step struct {
	Actor            string                 `json:"actor,omitempty"`
	Action           string                 `json:"action"`
	Barrier          string                 `json:"barrier,omitempty"`
	Operation        actor.OperationRequest `json:"operation,omitempty"`
	ExpectedSQLState string                 `json:"expectedSqlstate,omitempty"`
	ExpectBlocked    bool                   `json:"expectBlocked,omitempty"`
	SQL              string                 `json:"sql,omitempty"`
	ExpectedValue    string                 `json:"expectedValue,omitempty"`
}

type Request struct {
	SandboxID  string      `json:"sandboxId"`
	Name       string      `json:"name"`
	TTLSeconds int         `json:"ttlSeconds"`
	Actors     []ActorSpec `json:"actors"`
	Steps      []Step      `json:"steps"`
}

type StepResult struct {
	Index       int             `json:"index"`
	Actor       string          `json:"actor,omitempty"`
	Action      string          `json:"action"`
	Barrier     string          `json:"barrier,omitempty"`
	OperationID string          `json:"operationId,omitempty"`
	State       string          `json:"state"`
	SQLState    string          `json:"sqlstate,omitempty"`
	ActualValue string          `json:"actualValue,omitempty"`
	DurationMS  float64         `json:"durationMs"`
	Evidence    json.RawMessage `json:"evidence,omitempty"`
}

type Report struct {
	ExperimentID string       `json:"experimentId"`
	SandboxID    string       `json:"sandboxId"`
	Name         string       `json:"name"`
	Passed       bool         `json:"passed"`
	Steps        []StepResult `json:"steps"`
	Cleanup      string       `json:"cleanup"`
	StartedAt    time.Time    `json:"startedAt"`
	FinishedAt   time.Time    `json:"finishedAt"`
}

type activeRun struct {
	sandboxID string
	cancel    context.CancelFunc
	done      chan struct{}
}

type Manager struct {
	pool      *pgxpool.Pool
	sandboxes *sandbox.Manager
	actors    *actor.Manager
	control   *control.Store
	mu        sync.RWMutex
	active    map[string]*activeRun
	bySandbox map[string]string
	closed    bool
}

func NewManager(pool *pgxpool.Pool, sandboxes *sandbox.Manager, actors *actor.Manager, store *control.Store) *Manager {
	return &Manager{pool: pool, sandboxes: sandboxes, actors: actors, control: store, active: make(map[string]*activeRun), bySandbox: make(map[string]string)}
}

func (manager *Manager) Start(ctx context.Context, request Request) (control.Experiment, error) {
	sbx, err := manager.sandboxes.Get(ctx, request.SandboxID)
	if err != nil {
		return control.Experiment{}, err
	}
	if err := validate(request, sbx); err != nil {
		return control.Experiment{}, err
	}
	configuration, _ := json.Marshal(request)
	experiment, err := manager.control.CreateExperiment(ctx, control.Experiment{
		SandboxID: request.SandboxID, Type: "composition", Name: request.Name,
		DefinitionID: "transaction-composer", Configuration: configuration,
	})
	if err != nil {
		return control.Experiment{}, err
	}
	manager.mu.Lock()
	if manager.closed {
		manager.mu.Unlock()
		_ = manager.control.UpdateExperimentStatus(ctx, experiment.ID, "created", "failed", "", "manager_closed", nil, nil)
		return control.Experiment{}, errors.New("transaction composer is closed")
	}
	if _, exists := manager.bySandbox[request.SandboxID]; exists {
		manager.mu.Unlock()
		_ = manager.control.UpdateExperimentStatus(ctx, experiment.ID, "created", "failed", "", "composition_already_running", nil, nil)
		return control.Experiment{}, ErrAlreadyRunning
	}
	runCtx, cancel := context.WithTimeout(context.Background(), time.Duration(request.TTLSeconds)*time.Second)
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
	go manager.run(runCtx, experiment, sbx, request, active)
	return experiment, nil
}

func validate(request Request, sbx sandbox.Sandbox) error {
	request.Name = strings.TrimSpace(request.Name)
	if request.Name == "" || len(request.Name) > 100 {
		return fmt.Errorf("%w: name must contain 1 to 100 characters", ErrInvalidComposition)
	}
	profile, ok := sandbox.LookupProfile(sbx.Profile)
	if !ok {
		return sandbox.ErrUnknownProfile
	}
	if request.TTLSeconds <= 0 || request.TTLSeconds > min(profile.MaxDurationSecond, 120) {
		return fmt.Errorf("%w: TTL must be between 1 and %d seconds", ErrInvalidComposition, min(profile.MaxDurationSecond, 120))
	}
	if len(request.Actors) < 1 || len(request.Actors) > min(profile.MaxActors, 8) {
		return fmt.Errorf("%w: actor count must be between 1 and %d", ErrInvalidComposition, min(profile.MaxActors, 8))
	}
	if len(request.Steps) < 1 || len(request.Steps) > 64 {
		return fmt.Errorf("%w: step count must be between 1 and 64", ErrInvalidComposition)
	}
	names := make(map[string]bool)
	for _, spec := range request.Actors {
		if strings.TrimSpace(spec.Name) == "" || len(spec.Name) > 40 || names[spec.Name] {
			return fmt.Errorf("%w: actor names must be unique and contain 1 to 40 characters", ErrInvalidComposition)
		}
		names[spec.Name] = true
	}
	allowed := map[string]bool{"begin": true, "execute_operation": true, "wait_at_barrier": true, "release_barrier": true, "commit": true, "rollback": true, "assert_sqlstate": true, "assert_invariant": true}
	for _, step := range request.Steps {
		if !allowed[step.Action] {
			return fmt.Errorf("%w: unsupported step action %q", ErrInvalidComposition, step.Action)
		}
		if step.Action != "release_barrier" && step.Action != "assert_invariant" && !names[step.Actor] {
			return fmt.Errorf("%w: unknown step actor %q", ErrInvalidComposition, step.Actor)
		}
		if (step.Action == "wait_at_barrier" || step.Action == "release_barrier") && strings.TrimSpace(step.Barrier) == "" {
			return fmt.Errorf("%w: barrier action requires a name", ErrInvalidComposition)
		}
	}
	return nil
}

func (manager *Manager) run(ctx context.Context, experiment control.Experiment, sbx sandbox.Sandbox, request Request, active *activeRun) {
	defer close(active.done)
	defer active.cancel()
	defer manager.remove(experiment.ID)
	report := Report{ExperimentID: experiment.ID, SandboxID: sbx.ID, Name: request.Name, Passed: true, Cleanup: "pending", StartedAt: time.Now()}
	opened := make(map[string]actor.Actor)
	lastOperations := make(map[string]actor.Operation)
	paused := make(map[string]string)
	var runErr error

	for _, spec := range request.Actors {
		item, err := manager.actors.Open(ctx, actor.OpenRequest{SandboxID: sbx.ID, ExperimentID: experiment.ID, DisplayName: spec.Name, Role: spec.Role, Isolation: spec.Isolation, TTLSeconds: request.TTLSeconds})
		if err != nil {
			runErr = err
			break
		}
		opened[spec.Name] = item
	}
	compositionActors := make(map[string]bool, len(opened))
	for _, item := range opened {
		compositionActors[item.ID] = true
	}
	for index, step := range request.Steps {
		if runErr != nil {
			break
		}
		started := time.Now()
		result := StepResult{Index: index, Actor: step.Actor, Action: step.Action, Barrier: step.Barrier, State: "completed"}
		if barrier, blocked := paused[step.Actor]; blocked && step.Action != "wait_at_barrier" {
			runErr = fmt.Errorf("%w: actor %s is paused at barrier %s", ErrInvalidComposition, step.Actor, barrier)
			break
		}
		switch step.Action {
		case "begin":
			_, runErr = manager.actors.Begin(ctx, opened[step.Actor].ID)
		case "execute_operation":
			var operation actor.Operation
			operation, runErr = manager.actors.Execute(ctx, opened[step.Actor].ID, step.Operation)
			lastOperations[step.Actor] = operation
			result.OperationID = operation.ID
			result.State = operation.State
		case "wait_at_barrier":
			if operation, ok := lastOperations[step.Actor]; ok {
				operation, runErr = manager.waitOperationStarted(ctx, operation.ID)
				lastOperations[step.Actor] = operation
				result.OperationID, result.State, result.SQLState = operation.ID, operation.State, operation.SQLState
			}
			if runErr == nil {
				paused[step.Actor] = step.Barrier
				var snapshot actor.LockSnapshot
				if step.ExpectBlocked {
					snapshot, runErr = manager.waitBlocked(ctx, opened[step.Actor].ID, compositionActors)
				} else {
					snapshot, _ = manager.actors.ObserveLocks(ctx)
					snapshot = scopeLockSnapshot(snapshot, compositionActors)
				}
				if runErr == nil {
					result.Evidence, _ = json.Marshal(snapshot)
				}
				_, _ = manager.control.Publish(ctx, experiment.ID, sbx.ID, "composer.barrier.arrived", map[string]string{"actor": step.Actor, "barrier": step.Barrier})
			}
		case "release_barrier":
			released := 0
			for name, barrier := range paused {
				if barrier == step.Barrier {
					delete(paused, name)
					released++
				}
			}
			if released == 0 {
				runErr = fmt.Errorf("%w: barrier %s has no arrived actors", ErrInvalidComposition, step.Barrier)
			} else {
				evidence, _ := json.Marshal(map[string]any{"releasedActors": released})
				result.Evidence = evidence
				_, _ = manager.control.Publish(ctx, experiment.ID, sbx.ID, "composer.barrier.released", map[string]any{"barrier": step.Barrier, "actors": released})
			}
		case "commit", "rollback":
			if operation, ok := lastOperations[step.Actor]; ok && operation.ID != "" {
				operation, runErr = manager.waitOperation(ctx, operation.ID)
				lastOperations[step.Actor] = operation
				result.OperationID, result.SQLState = operation.ID, operation.SQLState
			}
			if runErr == nil && step.Action == "commit" {
				_, runErr = manager.actors.Commit(ctx, opened[step.Actor].ID)
			} else if runErr == nil {
				_, runErr = manager.actors.Rollback(ctx, opened[step.Actor].ID)
			}
		case "assert_sqlstate":
			operation, ok := lastOperations[step.Actor]
			if !ok {
				runErr = fmt.Errorf("%w: actor %s has no operation to assert", ErrInvalidComposition, step.Actor)
				break
			}
			operation, runErr = manager.waitOperation(ctx, operation.ID)
			lastOperations[step.Actor] = operation
			result.OperationID, result.SQLState = operation.ID, operation.SQLState
			if runErr == nil && operation.SQLState != step.ExpectedSQLState {
				runErr = fmt.Errorf("%w: SQLSTATE %q does not match %q", ErrInvalidComposition, operation.SQLState, step.ExpectedSQLState)
			}
		case "assert_invariant":
			result.ActualValue, runErr = manager.assertValue(ctx, sbx, step.SQL)
			if runErr == nil && result.ActualValue != step.ExpectedValue {
				runErr = fmt.Errorf("%w: invariant value %q does not match %q", ErrInvalidComposition, result.ActualValue, step.ExpectedValue)
			}
		}
		result.DurationMS = float64(time.Since(started)) / float64(time.Millisecond)
		if runErr != nil {
			result.State = "failed"
		}
		report.Steps = append(report.Steps, result)
		_, _ = manager.control.Publish(context.Background(), experiment.ID, sbx.ID, "composer.step.completed", result)
	}

	cleanupErr := manager.cleanupActors(opened)
	if cleanupErr == nil {
		report.Cleanup = "all composer actors rolled back and closed"
	} else {
		report.Cleanup = "actor cleanup failed"
	}
	report.Passed = runErr == nil && cleanupErr == nil && len(paused) == 0
	report.FinishedAt = time.Now()
	content, artifactErr := json.Marshal(report)
	if artifactErr == nil {
		_, artifactErr = manager.control.CreateArtifact(context.Background(), control.Artifact{ExperimentID: experiment.ID, SandboxID: sbx.ID, Type: "composition_report", Label: request.Name, Content: content})
	}
	current, err := manager.control.GetExperiment(context.Background(), experiment.ID)
	if err != nil {
		return
	}
	to, reason, code := "completed", "", ""
	if ctx.Err() != nil {
		to, reason, code = "cancelled", "composition cancelled", "composition_cancelled"
	} else if !report.Passed || artifactErr != nil {
		to, code = "failed", "composition_failed"
	}
	_ = manager.control.UpdateExperimentStatus(context.Background(), experiment.ID, current.Status, to, reason, code,
		map[string]any{"passed": report.Passed, "steps": len(report.Steps), "cleanup": report.Cleanup}, collectSQLStates(report.Steps))
	updated, _ := manager.control.GetExperiment(context.Background(), experiment.ID)
	_, _ = manager.control.Publish(context.Background(), experiment.ID, sbx.ID, "experiment.status.changed", updated)
}

func (manager *Manager) waitOperation(ctx context.Context, id string) (actor.Operation, error) {
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		operation, err := manager.actors.GetOperation(ctx, id)
		if err != nil {
			return actor.Operation{}, err
		}
		switch operation.State {
		case "completed", "failed", "timed_out", "cancelled":
			return operation, nil
		}
		select {
		case <-ctx.Done():
			return actor.Operation{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (manager *Manager) waitOperationStarted(ctx context.Context, id string) (actor.Operation, error) {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		operation, err := manager.actors.GetOperation(ctx, id)
		if err != nil {
			return actor.Operation{}, err
		}
		if operation.State != "queued" {
			return operation, nil
		}
		select {
		case <-ctx.Done():
			return actor.Operation{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (manager *Manager) waitBlocked(ctx context.Context, actorID string, compositionActors map[string]bool) (actor.LockSnapshot, error) {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for {
		snapshot, err := manager.actors.ObserveLocks(ctx)
		if err != nil {
			return actor.LockSnapshot{}, err
		}
		snapshot = scopeLockSnapshot(snapshot, compositionActors)
		for _, edge := range snapshot.Edges {
			if edge.BlockedActorID == actorID {
				return snapshot, nil
			}
		}
		select {
		case <-ctx.Done():
			return actor.LockSnapshot{}, ctx.Err()
		case <-deadline.C:
			return actor.LockSnapshot{}, fmt.Errorf("%w: actor %s did not become blocked", ErrInvalidComposition, actorID)
		case <-ticker.C:
		}
	}
}

func scopeLockSnapshot(snapshot actor.LockSnapshot, compositionActors map[string]bool) actor.LockSnapshot {
	scoped := actor.LockSnapshot{CollectedAt: snapshot.CollectedAt, Sessions: make([]actor.Session, 0), Locks: make([]actor.Lock, 0), Edges: make([]actor.WaitEdge, 0)}
	actorPIDs := make(map[int32]bool, len(compositionActors))
	for _, session := range snapshot.Sessions {
		if compositionActors[session.ActorID] {
			scoped.Sessions = append(scoped.Sessions, session)
			actorPIDs[session.PID] = true
		}
	}
	for _, lock := range snapshot.Locks {
		if compositionActors[lock.ActorID] || actorPIDs[lock.PID] {
			scoped.Locks = append(scoped.Locks, lock)
		}
	}
	for _, edge := range snapshot.Edges {
		if compositionActors[edge.BlockerActorID] && compositionActors[edge.BlockedActorID] {
			scoped.Edges = append(scoped.Edges, edge)
		}
	}
	return scoped
}

func (manager *Manager) assertValue(ctx context.Context, sbx sandbox.Sandbox, statement string) (string, error) {
	trimmed := strings.TrimSpace(statement)
	if trimmed == "" || !strings.HasPrefix(strings.ToLower(trimmed), "select ") || strings.Count(strings.TrimSuffix(trimmed, ";"), ";") != 0 {
		return "", fmt.Errorf("%w: invariant assertion must be one SELECT statement", ErrInvalidComposition)
	}
	conn, err := manager.pool.Acquire(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Release()
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return "", err
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	if _, err := tx.Exec(ctx, "set local role "+pgx.Identifier{sbx.RuntimeRole}.Sanitize()); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, "set local search_path to "+pgx.Identifier{sbx.SchemaName}.Sanitize()+", pg_catalog"); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `set local statement_timeout = '2s'`); err != nil {
		return "", err
	}
	var value any
	if err := tx.QueryRow(ctx, trimmed, pgx.QueryExecModeExec).Scan(&value); err != nil {
		return "", err
	}
	return fmt.Sprint(value), nil
}

func (manager *Manager) cleanupActors(opened map[string]actor.Actor) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var failures []error
	for _, item := range opened {
		if _, err := manager.actors.CloseActor(ctx, item.ID); err != nil && !errors.Is(err, actor.ErrNotFound) {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func collectSQLStates(steps []StepResult) map[string]int {
	result := make(map[string]int)
	for _, step := range steps {
		if step.SQLState != "" {
			result[step.SQLState]++
		}
	}
	return result
}

func (manager *Manager) Cancel(ctx context.Context, experimentID string) (control.Experiment, error) {
	manager.mu.RLock()
	active, ok := manager.active[experimentID]
	manager.mu.RUnlock()
	if !ok {
		return manager.control.GetExperiment(ctx, experimentID)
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

func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}
