package actor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

var (
	ErrNotFound          = errors.New("actor not found")
	ErrInvalidState      = errors.New("invalid actor state")
	ErrOperationPending  = errors.New("actor operation is still running")
	ErrActorLimit        = errors.New("sandbox actor limit reached")
	ErrEmergencyStopping = errors.New("emergency stop is in progress")
	ErrUnsafeSQL         = errors.New("statement is not allowed in a managed actor")
)

type State string

const (
	StateOpen          State = "open"
	StateInTransaction State = "in_transaction"
	StateHolding       State = "holding"
	StateCommitted     State = "committed"
	StateRolledBack    State = "rolled_back"
	StateExpired       State = "expired"
	StateClosed        State = "closed"
	StateFailed        State = "failed"
)

type OpenRequest struct {
	SandboxID    string `json:"sandboxId"`
	ExperimentID string `json:"experimentId,omitempty"`
	DisplayName  string `json:"displayName"`
	Role         string `json:"role"`
	Isolation    string `json:"isolation"`
	TTLSeconds   int    `json:"ttlSeconds"`
}

type Actor struct {
	ID                 string     `json:"id"`
	SandboxID          string     `json:"sandboxId"`
	ExperimentID       string     `json:"experimentId,omitempty"`
	DisplayName        string     `json:"displayName"`
	Role               string     `json:"role"`
	BackendPID         int32      `json:"backendPid"`
	ApplicationName    string     `json:"applicationName"`
	Isolation          string     `json:"isolation"`
	State              State      `json:"state"`
	CurrentOperationID string     `json:"currentOperationId,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
	LastActivityAt     time.Time  `json:"lastActivityAt"`
	ExpiresAt          time.Time  `json:"expiresAt"`
	CleanupState       string     `json:"cleanupState"`
	ClosedAt           *time.Time `json:"closedAt,omitempty"`
}

type OperationRequest struct {
	Type        string `json:"type"`
	TenantID    int64  `json:"tenantId,omitempty"`
	ProductID   int64  `json:"productId,omitempty"`
	WarehouseID int64  `json:"warehouseId,omitempty"`
	Delta       int    `json:"delta,omitempty"`
	AdvisoryKey int64  `json:"advisoryKey,omitempty"`
	LockMode    string `json:"lockMode,omitempty"`
	SQL         string `json:"sql,omitempty"`
	TimeoutMS   int    `json:"timeoutMs,omitempty"`
}

type Operation struct {
	ID           string          `json:"id"`
	ActorID      string          `json:"actorId"`
	Type         string          `json:"type"`
	State        string          `json:"state"`
	SQLState     string          `json:"sqlstate,omitempty"`
	RowsAffected int64           `json:"rowsAffected,omitempty"`
	Columns      []string        `json:"columns,omitempty"`
	Rows         [][]any         `json:"rows,omitempty"`
	SafeError    string          `json:"safeError,omitempty"`
	CreatedAt    time.Time       `json:"createdAt"`
	StartedAt    *time.Time      `json:"startedAt,omitempty"`
	FinishedAt   *time.Time      `json:"finishedAt,omitempty"`
	Parameters   json.RawMessage `json:"parameters"`
}

type managedOperation struct {
	view   Operation
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
}

type managedActor struct {
	mu        sync.Mutex
	view      Actor
	sandbox   sandbox.Sandbox
	conn      *pgxpool.Conn
	tx        pgx.Tx
	operation *managedOperation
	closing   bool
}

type Manager struct {
	pool      *pgxpool.Pool
	sandboxes *sandbox.Manager
	control   *control.Store
	mu        sync.RWMutex
	actors    map[string]*managedActor
	stopping  bool
	stop      chan struct{}
	done      chan struct{}
	once      sync.Once
}

func NewManager(pool *pgxpool.Pool, sandboxes *sandbox.Manager, store *control.Store) *Manager {
	manager := &Manager{
		pool: pool, sandboxes: sandboxes, control: store,
		actors: make(map[string]*managedActor), stop: make(chan struct{}), done: make(chan struct{}),
	}
	go manager.reapLoop()
	return manager
}

func (manager *Manager) Open(ctx context.Context, request OpenRequest) (Actor, error) {
	if err := manager.sandboxes.VerifyLab(ctx); err != nil {
		return Actor{}, err
	}
	request.DisplayName = strings.TrimSpace(request.DisplayName)
	request.Role = strings.TrimSpace(request.Role)
	if request.DisplayName == "" || len(request.DisplayName) > 80 {
		return Actor{}, errors.New("actor display name must contain 1 to 80 characters")
	}
	if request.Role == "" || len(request.Role) > 40 {
		return Actor{}, errors.New("actor role must contain 1 to 40 characters")
	}
	isolation, txIsolation, err := normalizeIsolation(request.Isolation)
	if err != nil {
		return Actor{}, err
	}
	_ = txIsolation
	sbx, err := manager.sandboxes.Get(ctx, request.SandboxID)
	if err != nil {
		return Actor{}, err
	}
	profile, ok := sandbox.LookupProfile(sbx.Profile)
	if !ok {
		return Actor{}, sandbox.ErrUnknownProfile
	}
	ttl := request.TTLSeconds
	if ttl <= 0 {
		ttl = profile.MaxDurationSecond
	}
	if ttl > profile.MaxDurationSecond || ttl > 300 {
		return Actor{}, fmt.Errorf("actor TTL exceeds %d second profile limit", min(profile.MaxDurationSecond, 300))
	}

	manager.mu.Lock()
	if manager.stopping {
		manager.mu.Unlock()
		return Actor{}, ErrEmergencyStopping
	}
	activeForSandbox := 0
	for _, candidate := range manager.actors {
		if candidate.view.SandboxID == request.SandboxID {
			activeForSandbox++
		}
	}
	if activeForSandbox >= profile.MaxActors {
		manager.mu.Unlock()
		return Actor{}, ErrActorLimit
	}
	manager.mu.Unlock()

	id, err := control.NewID("act")
	if err != nil {
		return Actor{}, err
	}
	conn, err := manager.pool.Acquire(ctx)
	if err != nil {
		return Actor{}, fmt.Errorf("acquire actor connection: %w", err)
	}
	failed := true
	defer func() {
		if failed {
			_ = releaseActorConnection(conn)
		}
	}()
	applicationName := "pcl/actor/" + id
	if err := configureConnection(ctx, conn, sbx, applicationName, ttl); err != nil {
		return Actor{}, err
	}
	now := time.Now()
	actor := &managedActor{
		view: Actor{
			ID: id, SandboxID: request.SandboxID, ExperimentID: request.ExperimentID,
			DisplayName: request.DisplayName, Role: request.Role, BackendPID: int32(conn.Conn().PgConn().PID()),
			ApplicationName: applicationName, Isolation: isolation, State: StateOpen,
			CreatedAt: now, LastActivityAt: now, ExpiresAt: now.Add(time.Duration(ttl) * time.Second), CleanupState: "active",
		},
		sandbox: sbx,
		conn:    conn,
	}
	_, err = manager.pool.Exec(ctx, `
		insert into lab_control.actors (
			actor_id, sandbox_id, experiment_id, display_name, role_name, backend_pid,
			application_name, isolation_level, state, created_at, last_activity_at, expires_at
		) values ($1, $2, nullif($3, ''), $4, $5, $6, $7, $8, $9, $10, $10, $11)
	`, id, request.SandboxID, request.ExperimentID, request.DisplayName, request.Role, actor.view.BackendPID,
		applicationName, isolation, StateOpen, now, actor.view.ExpiresAt)
	if err != nil {
		return Actor{}, fmt.Errorf("register actor: %w", err)
	}
	manager.mu.Lock()
	if manager.stopping {
		manager.mu.Unlock()
		return Actor{}, ErrEmergencyStopping
	}
	manager.actors[id] = actor
	manager.mu.Unlock()
	failed = false
	_, _ = manager.control.Publish(ctx, request.ExperimentID, request.SandboxID, "actor.status.changed", actor.view)
	return actor.view, nil
}

func configureConnection(ctx context.Context, conn *pgxpool.Conn, sbx sandbox.Sandbox, applicationName string, ttl int) error {
	if sbx.RuntimeRole == "" || !strings.HasPrefix(sbx.RuntimeRole, "lab_role_") {
		return errors.New("sandbox runtime role is missing or invalid")
	}
	_, err := conn.Exec(ctx, `select set_config('application_name', $1, false),
		set_config('statement_timeout', '30s', false),
		set_config('lock_timeout', '15s', false),
		set_config('idle_in_transaction_session_timeout', $2, false)`, applicationName, strconv.Itoa(ttl)+"s")
	if err != nil {
		return fmt.Errorf("configure actor session: %w", err)
	}
	_, err = conn.Exec(ctx, "set role "+pgx.Identifier{sbx.RuntimeRole}.Sanitize())
	if err != nil {
		return fmt.Errorf("assume sandbox runtime role: %w", err)
	}
	_, err = conn.Exec(ctx, "set search_path to "+pgx.Identifier{sbx.SchemaName}.Sanitize()+", pg_catalog")
	if err != nil {
		return fmt.Errorf("configure actor search path: %w", err)
	}
	return nil
}

func (manager *Manager) Begin(ctx context.Context, id string) (Actor, error) {
	actor, err := manager.lookup(id)
	if err != nil {
		return Actor{}, err
	}
	actor.mu.Lock()
	defer actor.mu.Unlock()
	if actor.closing || actor.view.State != StateOpen {
		return Actor{}, fmt.Errorf("%w: begin requires open actor", ErrInvalidState)
	}
	_, isolation, err := normalizeIsolation(actor.view.Isolation)
	if err != nil {
		return Actor{}, err
	}
	tx, err := actor.conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: isolation})
	if err != nil {
		return Actor{}, fmt.Errorf("begin actor transaction: %w", err)
	}
	actor.tx = tx
	actor.view.State = StateInTransaction
	actor.view.LastActivityAt = time.Now()
	if err := manager.persistActor(ctx, actor.view); err != nil {
		_ = tx.Rollback(context.Background())
		actor.tx = nil
		actor.view.State = StateOpen
		return Actor{}, err
	}
	_, _ = manager.control.Publish(ctx, actor.view.ExperimentID, actor.view.SandboxID, "actor.status.changed", actor.view)
	return actor.view, nil
}

func (manager *Manager) Execute(ctx context.Context, id string, request OperationRequest) (Operation, error) {
	actor, err := manager.lookup(id)
	if err != nil {
		return Operation{}, err
	}
	actor.mu.Lock()
	if actor.closing || (actor.view.State != StateInTransaction && actor.view.State != StateHolding) {
		actor.mu.Unlock()
		return Operation{}, fmt.Errorf("%w: execute requires active transaction", ErrInvalidState)
	}
	if actor.operation != nil {
		actor.mu.Unlock()
		return Operation{}, ErrOperationPending
	}
	statement, args, normalized, err := buildOperation(actor.sandbox, request)
	if err != nil {
		actor.mu.Unlock()
		return Operation{}, err
	}
	idValue, err := control.NewID("op")
	if err != nil {
		actor.mu.Unlock()
		return Operation{}, err
	}
	createdAt := time.Now()
	operation := &managedOperation{
		view: Operation{ID: idValue, ActorID: id, Type: request.Type, State: "queued", CreatedAt: createdAt, Parameters: normalized},
		done: make(chan struct{}),
	}
	timeout := request.TimeoutMS
	if timeout <= 0 {
		timeout = 30_000
	}
	if timeout > 60_000 {
		actor.mu.Unlock()
		return Operation{}, errors.New("operation timeout exceeds 60 seconds")
	}
	opCtx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Millisecond)
	operation.ctx = opCtx
	operation.cancel = cancel
	actor.operation = operation
	actor.view.CurrentOperationID = idValue
	actor.view.LastActivityAt = createdAt
	tx := actor.tx
	actorView := actor.view
	view := operation.view
	actor.mu.Unlock()

	_, err = manager.pool.Exec(ctx, `
		insert into lab_control.actor_operations (
			operation_id, actor_id, operation_type, normalized_parameters, state, created_at
		) values ($1, $2, $3, $4, 'queued', $5)
	`, idValue, id, request.Type, normalized, createdAt)
	if err != nil {
		actor.mu.Lock()
		actor.operation = nil
		actor.view.CurrentOperationID = ""
		actor.mu.Unlock()
		cancel()
		close(operation.done)
		return Operation{}, fmt.Errorf("register actor operation: %w", err)
	}
	_ = manager.persistActor(ctx, actorView)
	_, _ = manager.control.Publish(ctx, actorView.ExperimentID, actorView.SandboxID, "actor.operation.started", view)
	_, _ = manager.control.Publish(ctx, actorView.ExperimentID, actorView.SandboxID, "lock.graph.changed", map[string]string{"reason": "actor operation started"})
	go manager.runOperation(actor, operation, tx, statement, args)
	return view, nil
}

func (manager *Manager) runOperation(actor *managedActor, operation *managedOperation, tx pgx.Tx, statement string, args []any) {
	defer close(operation.done)
	defer operation.cancel()
	now := time.Now()
	operation.view.StartedAt = &now
	operation.view.State = "running"
	_, _ = manager.pool.Exec(context.Background(), `
		update lab_control.actor_operations set state = 'running', started_at = $2 where operation_id = $1
	`, operation.view.ID, now)

	columns, values, rowsAffected, err := executeBounded(operation.ctx, tx, statement, args)
	finished := time.Now()
	operation.view.FinishedAt = &finished
	operation.view.Columns = columns
	operation.view.Rows = values
	operation.view.RowsAffected = rowsAffected
	if err == nil {
		operation.view.State = "completed"
	} else {
		operation.view.State, operation.view.SQLState, operation.view.SafeError = classifyOperationError(err)
	}
	_, _ = manager.pool.Exec(context.Background(), `
		update lab_control.actor_operations
		set state = $2, sqlstate = nullif($3, ''), rows_affected = $4,
			safe_error = nullif($5, ''), finished_at = $6
		where operation_id = $1
	`, operation.view.ID, operation.view.State, operation.view.SQLState, operation.view.RowsAffected,
		operation.view.SafeError, finished)

	actor.mu.Lock()
	if actor.operation == operation {
		actor.operation = nil
		actor.view.CurrentOperationID = ""
		actor.view.LastActivityAt = finished
		if err == nil && actor.tx != nil && operationHoldsLock(operation.view.Type) {
			actor.view.State = StateHolding
		} else if actor.tx != nil && actor.tx.Conn().PgConn().TxStatus() == 'E' {
			actor.view.State = StateFailed
		}
	}
	view := actor.view
	actor.mu.Unlock()
	_ = manager.persistActor(context.Background(), view)
	_, _ = manager.control.Publish(context.Background(), view.ExperimentID, view.SandboxID, "actor.operation.completed", operation.view)
	_, _ = manager.control.Publish(context.Background(), view.ExperimentID, view.SandboxID, "lock.graph.changed", map[string]string{"reason": "actor operation completed"})
}

func operationHoldsLock(operationType string) bool {
	switch operationType {
	case "inventory_update", "inventory_select_for_update", "advisory_lock", "table_lock_inventory", "ddl_lock_products":
		return true
	default:
		return false
	}
}

func executeBounded(ctx context.Context, tx pgx.Tx, statement string, args []any) ([]string, [][]any, int64, error) {
	rows, err := tx.Query(ctx, statement, args...)
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()
	fields := rows.FieldDescriptions()
	columns := make([]string, len(fields))
	for index, field := range fields {
		columns[index] = field.Name
	}
	result := make([][]any, 0)
	bytesRead := 0
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return columns, result, 0, err
		}
		encoded, _ := json.Marshal(values)
		bytesRead += len(encoded)
		if len(result) >= 100 || bytesRead > 64<<10 {
			return columns, result, 0, errors.New("actor result exceeded 100 rows or 64 KiB")
		}
		result = append(result, values)
	}
	if err := rows.Err(); err != nil {
		return columns, result, 0, err
	}
	return columns, result, rows.CommandTag().RowsAffected(), nil
}

func (manager *Manager) Commit(ctx context.Context, id string) (Actor, error) {
	return manager.finishTransaction(ctx, id, true)
}

func (manager *Manager) Rollback(ctx context.Context, id string) (Actor, error) {
	return manager.finishTransaction(ctx, id, false)
}

func (manager *Manager) finishTransaction(ctx context.Context, id string, commit bool) (Actor, error) {
	actor, err := manager.lookup(id)
	if err != nil {
		return Actor{}, err
	}
	actor.mu.Lock()
	defer actor.mu.Unlock()
	if actor.closing || (actor.view.State != StateInTransaction && actor.view.State != StateHolding && actor.view.State != StateFailed) {
		return Actor{}, fmt.Errorf("%w: actor has no active transaction", ErrInvalidState)
	}
	if actor.operation != nil {
		return Actor{}, ErrOperationPending
	}
	if commit && actor.view.State == StateFailed {
		return Actor{}, fmt.Errorf("%w: failed transaction must roll back", ErrInvalidState)
	}
	if commit {
		err = actor.tx.Commit(ctx)
		actor.view.State = StateCommitted
	} else {
		err = actor.tx.Rollback(ctx)
		actor.view.State = StateRolledBack
	}
	connectionClosedAfterCancellation := !commit && actor.conn.Conn().IsClosed()
	if err != nil && !errors.Is(err, pgx.ErrTxClosed) && !connectionClosedAfterCancellation {
		return Actor{}, fmt.Errorf("finish actor transaction: %w", err)
	}
	actor.tx = nil
	actor.view.LastActivityAt = time.Now()
	if err := manager.persistActor(ctx, actor.view); err != nil {
		return Actor{}, err
	}
	_, _ = manager.control.Publish(ctx, actor.view.ExperimentID, actor.view.SandboxID, "actor.status.changed", actor.view)
	_, _ = manager.control.Publish(ctx, actor.view.ExperimentID, actor.view.SandboxID, "lock.graph.changed", map[string]string{"reason": "transaction released"})
	return actor.view, nil
}

func (manager *Manager) Cancel(ctx context.Context, id string) (Operation, error) {
	actor, err := manager.lookup(id)
	if err != nil {
		return Operation{}, err
	}
	actor.mu.Lock()
	if actor.operation == nil {
		actor.mu.Unlock()
		return Operation{}, fmt.Errorf("%w: actor has no running operation", ErrInvalidState)
	}
	operation := actor.operation
	pid := actor.view.BackendPID
	operation.cancel()
	actor.mu.Unlock()
	if _, err := manager.pool.Exec(ctx, `select pg_cancel_backend($1) where exists (
		select 1 from lab_control.actors where actor_id = $2 and backend_pid = $1 and cleanup_state = 'active'
	)`, pid, id); err != nil {
		return Operation{}, fmt.Errorf("cancel managed actor backend: %w", err)
	}
	select {
	case <-operation.done:
	case <-ctx.Done():
		return Operation{}, ctx.Err()
	}
	return operation.view, nil
}

func (manager *Manager) Get(_ context.Context, id string) (Actor, error) {
	actor, err := manager.lookup(id)
	if err != nil {
		return Actor{}, err
	}
	return actor.snapshot(), nil
}

func (manager *Manager) List(_ context.Context, sandboxID string) ([]Actor, error) {
	manager.mu.RLock()
	items := make([]*managedActor, 0, len(manager.actors))
	for _, actor := range manager.actors {
		if sandboxID == "" || actor.view.SandboxID == sandboxID {
			items = append(items, actor)
		}
	}
	manager.mu.RUnlock()
	result := make([]Actor, 0, len(items))
	for _, actor := range items {
		result = append(result, actor.snapshot())
	}
	return result, nil
}

func (manager *Manager) GetOperation(ctx context.Context, id string) (Operation, error) {
	var operation Operation
	err := manager.pool.QueryRow(ctx, `
		select operation_id, actor_id, operation_type, state, coalesce(sqlstate, ''),
			coalesce(rows_affected, 0), coalesce(safe_error, ''), created_at, started_at, finished_at,
			normalized_parameters
		from lab_control.actor_operations where operation_id = $1
	`, id).Scan(&operation.ID, &operation.ActorID, &operation.Type, &operation.State, &operation.SQLState,
		&operation.RowsAffected, &operation.SafeError, &operation.CreatedAt, &operation.StartedAt,
		&operation.FinishedAt, &operation.Parameters)
	if errors.Is(err, pgx.ErrNoRows) {
		return Operation{}, ErrNotFound
	}
	return operation, err
}

func (manager *Manager) CloseActor(ctx context.Context, id string) (Actor, error) {
	actor, err := manager.lookup(id)
	if err != nil {
		return Actor{}, err
	}
	return manager.cleanupActor(ctx, actor, StateClosed)
}

func (manager *Manager) cleanupActor(_ context.Context, actor *managedActor, final State) (Actor, error) {
	cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelCleanup()
	var cleanupErr error
	actor.mu.Lock()
	if actor.closing {
		actor.mu.Unlock()
		return Actor{}, ErrInvalidState
	}
	actor.closing = true
	actor.view.CleanupState = "cleaning"
	operation := actor.operation
	if operation != nil {
		operation.cancel()
	}
	actor.mu.Unlock()
	if operation != nil {
		_, _ = manager.pool.Exec(cleanupCtx, `select pg_cancel_backend($1) where exists (
			select 1 from lab_control.actors where actor_id = $2 and backend_pid = $1 and cleanup_state in ('active', 'cleaning')
		)`, actor.view.BackendPID, actor.view.ID)
		select {
		case <-operation.done:
		case <-cleanupCtx.Done():
			cleanupErr = cleanupCtx.Err()
		}
	}
	actor.mu.Lock()
	if actor.tx != nil {
		if err := actor.tx.Rollback(cleanupCtx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			cleanupErr = errors.Join(cleanupErr, err)
		}
		actor.tx = nil
	}
	cleanupErr = errors.Join(cleanupErr, releaseActorConnection(actor.conn))
	actor.conn = nil
	now := time.Now()
	actor.view.State = final
	actor.view.CurrentOperationID = ""
	actor.view.LastActivityAt = now
	actor.view.CleanupState = "cleaned"
	actor.view.ClosedAt = &now
	view := actor.view
	actor.mu.Unlock()
	manager.mu.Lock()
	delete(manager.actors, view.ID)
	manager.mu.Unlock()
	persistCtx, cancelPersist := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelPersist()
	_, err := manager.pool.Exec(persistCtx, `
		update lab_control.actors set state = $2, current_operation_id = null,
			last_activity_at = $3, cleanup_state = 'cleaned', closed_at = $3
		where actor_id = $1
	`, view.ID, final, now)
	_, _ = manager.control.Publish(persistCtx, view.ExperimentID, view.SandboxID, "actor.status.changed", view)
	_, _ = manager.control.Publish(persistCtx, view.ExperimentID, view.SandboxID, "lock.graph.changed", map[string]string{"reason": "actor cleaned"})
	return view, errors.Join(cleanupErr, err)
}

func releaseActorConnection(conn *pgxpool.Conn) error {
	if conn == nil {
		return nil
	}
	resetCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := conn.Exec(resetCtx, "reset role; reset all"); err != nil {
		raw := conn.Hijack()
		return errors.Join(err, raw.Close(context.Background()))
	}
	conn.Release()
	return nil
}

type EmergencyStopResult struct {
	StartedAt       time.Time `json:"startedAt"`
	FinishedAt      time.Time `json:"finishedAt"`
	ActorsCancelled int       `json:"actorsCancelled"`
	BackendsRemain  int       `json:"managedBackendsRemaining"`
	Errors          []string  `json:"errors"`
}

func (manager *Manager) EmergencyStop(ctx context.Context) EmergencyStopResult {
	result := EmergencyStopResult{StartedAt: time.Now(), Errors: make([]string, 0)}
	manager.mu.Lock()
	manager.stopping = true
	actors := make([]*managedActor, 0, len(manager.actors))
	for _, actor := range manager.actors {
		actors = append(actors, actor)
	}
	manager.mu.Unlock()
	for _, actor := range actors {
		if _, err := manager.cleanupActor(ctx, actor, StateRolledBack); err != nil {
			result.Errors = append(result.Errors, err.Error())
		} else {
			result.ActorsCancelled++
		}
	}
	_ = manager.pool.QueryRow(ctx, `
		select count(*) from pg_stat_activity a
		join lab_control.actors r on r.backend_pid = a.pid
		where r.cleanup_state = 'active' and r.state in ('open', 'in_transaction', 'holding')
	`).Scan(&result.BackendsRemain)
	manager.mu.Lock()
	manager.stopping = false
	manager.mu.Unlock()
	result.FinishedAt = time.Now()
	return result
}

func (manager *Manager) Close(ctx context.Context) error {
	manager.once.Do(func() { close(manager.stop) })
	select {
	case <-manager.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	result := manager.EmergencyStop(ctx)
	if len(result.Errors) > 0 || result.BackendsRemain != 0 {
		return fmt.Errorf("actor shutdown incomplete: errors=%v remaining=%d", result.Errors, result.BackendsRemain)
	}
	return nil
}

func (manager *Manager) reapLoop() {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	defer close(manager.done)
	for {
		select {
		case <-manager.stop:
			return
		case now := <-ticker.C:
			manager.mu.RLock()
			actors := make([]*managedActor, 0)
			for _, actor := range manager.actors {
				if !now.Before(actor.view.ExpiresAt) {
					actors = append(actors, actor)
				}
			}
			manager.mu.RUnlock()
			for _, actor := range actors {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_, _ = manager.cleanupActor(ctx, actor, StateExpired)
				cancel()
			}
		}
	}
}

func (manager *Manager) lookup(id string) (*managedActor, error) {
	manager.mu.RLock()
	actor := manager.actors[id]
	manager.mu.RUnlock()
	if actor == nil {
		return nil, ErrNotFound
	}
	return actor, nil
}

func (actor *managedActor) snapshot() Actor {
	actor.mu.Lock()
	defer actor.mu.Unlock()
	return actor.view
}

func (manager *Manager) persistActor(ctx context.Context, actor Actor) error {
	_, err := manager.pool.Exec(ctx, `
		update lab_control.actors
		set state = $2, current_operation_id = nullif($3, ''), last_activity_at = $4,
			expires_at = $5, cleanup_state = $6, closed_at = $7
		where actor_id = $1
	`, actor.ID, actor.State, actor.CurrentOperationID, actor.LastActivityAt, actor.ExpiresAt, actor.CleanupState, actor.ClosedAt)
	return err
}

func normalizeIsolation(value string) (string, pgx.TxIsoLevel, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "read committed", "read_committed":
		return "read committed", pgx.ReadCommitted, nil
	case "repeatable read", "repeatable_read":
		return "repeatable read", pgx.RepeatableRead, nil
	case "serializable":
		return "serializable", pgx.Serializable, nil
	default:
		return "", "", errors.New("isolation must be read committed, repeatable read, or serializable")
	}
}

func buildOperation(sbx sandbox.Sandbox, request OperationRequest) (string, []any, json.RawMessage, error) {
	qualified := func(table string) string {
		return pgx.Identifier{sbx.SchemaName, table}.Sanitize()
	}
	parameters := map[string]any{"type": request.Type}
	var statement string
	var args []any
	switch request.Type {
	case "inventory_update":
		if request.TenantID <= 0 || request.ProductID <= 0 || request.WarehouseID <= 0 || request.Delta == 0 {
			return "", nil, nil, errors.New("inventory update requires positive keys and non-zero delta")
		}
		statement = "update " + qualified("inventory") + " set version = version + $4, updated_at = clock_timestamp() where tenant_id = $1 and product_id = $2 and warehouse_id = $3 returning tenant_id, product_id, warehouse_id, version"
		args = []any{request.TenantID, request.ProductID, request.WarehouseID, request.Delta}
		parameters["tenantId"], parameters["productId"], parameters["warehouseId"], parameters["delta"] = request.TenantID, request.ProductID, request.WarehouseID, request.Delta
	case "inventory_select_for_update":
		if request.TenantID <= 0 || request.ProductID <= 0 || request.WarehouseID <= 0 {
			return "", nil, nil, errors.New("inventory lock requires positive keys")
		}
		statement = "select tenant_id, product_id, warehouse_id, available, reserved, version from " + qualified("inventory") + " where tenant_id = $1 and product_id = $2 and warehouse_id = $3 for update"
		args = []any{request.TenantID, request.ProductID, request.WarehouseID}
		parameters["tenantId"], parameters["productId"], parameters["warehouseId"] = request.TenantID, request.ProductID, request.WarehouseID
	case "advisory_lock":
		statement = "select pg_advisory_xact_lock($1)"
		args = []any{request.AdvisoryKey}
		parameters["advisoryKey"] = request.AdvisoryKey
	case "table_lock_inventory", "ddl_lock_products":
		mode := strings.ToUpper(strings.TrimSpace(request.LockMode))
		allowed := map[string]bool{"ROW EXCLUSIVE": true, "SHARE": true, "SHARE ROW EXCLUSIVE": true, "ACCESS EXCLUSIVE": true}
		if !allowed[mode] {
			return "", nil, nil, errors.New("unsupported table lock mode")
		}
		table := "inventory"
		if request.Type == "ddl_lock_products" {
			table = "products"
		}
		statement = "lock table " + qualified(table) + " in " + mode + " mode"
		parameters["mode"] = mode
	case "sandbox_sql":
		if err := validateActorSQL(request.SQL); err != nil {
			return "", nil, nil, err
		}
		statement = request.SQL
		args = []any{pgx.QueryExecModeExec}
		digest := sha256.Sum256([]byte(request.SQL))
		parameters["sqlDigest"] = hex.EncodeToString(digest[:])
	default:
		return "", nil, nil, errors.New("unknown actor operation type")
	}
	normalized, _ := json.Marshal(parameters)
	return statement, args, normalized, nil
}

func validateActorSQL(statement string) error {
	trimmed := strings.TrimSpace(statement)
	if trimmed == "" || len(trimmed) > 32<<10 {
		return ErrUnsafeSQL
	}
	keyword := strings.ToLower(strings.Fields(trimmed)[0])
	forbidden := map[string]bool{
		"begin": true, "start": true, "commit": true, "rollback": true, "savepoint": true,
		"release": true, "prepare": true, "execute": true, "deallocate": true,
		"set": true, "reset": true, "discard": true, "copy": true,
	}
	if forbidden[keyword] {
		return ErrUnsafeSQL
	}
	return nil
}

func classifyOperationError(err error) (state, sqlstate, safe string) {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed_out", "57014", "operation exceeded its configured timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled", "57014", "operation was cancelled"
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		safe = pgErr.Message
		if len(safe) > 240 {
			safe = safe[:240]
		}
		return "failed", pgErr.Code, safe
	}
	return "failed", "", "operation failed"
}

func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}
