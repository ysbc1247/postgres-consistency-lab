package control

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxReplayEvents = 500
	maxStoredEvents = 2_000
)

var ErrNotFound = errors.New("control-plane record not found")

type Event struct {
	ID           int64           `json:"id"`
	ExperimentID string          `json:"experimentId,omitempty"`
	SandboxID    string          `json:"sandboxId,omitempty"`
	Type         string          `json:"type"`
	Payload      json.RawMessage `json:"payload"`
	OccurredAt   time.Time       `json:"occurredAt"`
}

type AuditRecord struct {
	SandboxID  string
	Action     string
	Source     string
	Parameters any
	Outcome    string
	ErrorCode  string
	StartedAt  time.Time
}

type Experiment struct {
	ID                 string          `json:"id"`
	SandboxID          string          `json:"sandboxId"`
	Type               string          `json:"type"`
	Name               string          `json:"name"`
	DefinitionID       string          `json:"definitionId,omitempty"`
	Configuration      json.RawMessage `json:"configuration"`
	Status             string          `json:"status"`
	InvariantResult    json.RawMessage `json:"invariantResult,omitempty"`
	SQLStateSummary    json.RawMessage `json:"sqlstateSummary"`
	CancellationReason string          `json:"cancellationReason,omitempty"`
	SafeErrorCode      string          `json:"safeErrorCode,omitempty"`
	CreatedAt          time.Time       `json:"createdAt"`
	StartedAt          *time.Time      `json:"startedAt,omitempty"`
	FinishedAt         *time.Time      `json:"finishedAt,omitempty"`
}

type Artifact struct {
	ID           string          `json:"id"`
	ExperimentID string          `json:"experimentId,omitempty"`
	SandboxID    string          `json:"sandboxId"`
	Type         string          `json:"type"`
	Label        string          `json:"label"`
	MediaType    string          `json:"mediaType"`
	Content      json.RawMessage `json:"content"`
	ContentBytes int64           `json:"contentBytes"`
	CreatedAt    time.Time       `json:"createdAt"`
}

type Store struct {
	pool        *pgxpool.Pool
	mu          sync.Mutex
	subscribers map[uint64]chan Event
	nextSubID   uint64
	publishes   uint64
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, subscribers: make(map[uint64]chan Event)}
}

func NewID(prefix string) (string, error) {
	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate %s ID: %w", prefix, err)
	}
	return prefix + "_" + hex.EncodeToString(random), nil
}

func (store *Store) Audit(ctx context.Context, record AuditRecord) error {
	if record.StartedAt.IsZero() {
		record.StartedAt = time.Now()
	}
	finished := time.Now()
	parameters, err := json.Marshal(record.Parameters)
	if err != nil {
		return fmt.Errorf("encode audit parameters: %w", err)
	}
	if len(parameters) > 16<<10 {
		parameters = []byte(`{"truncated":true}`)
	}
	_, err = store.pool.Exec(ctx, `
		insert into lab_control.audit_log (
			sandbox_id, action, source, parameters, outcome, error_code,
			created_at, started_at, finished_at, duration_ms
		) values ($1, $2, $3, $4, $5, nullif($6, ''), $7, $7, $8, $9)
	`, emptyToNil(record.SandboxID), record.Action, record.Source, parameters, record.Outcome,
		record.ErrorCode, record.StartedAt, finished, finished.Sub(record.StartedAt).Milliseconds())
	if err != nil {
		return fmt.Errorf("write audit record: %w", err)
	}
	return nil
}

func (store *Store) Publish(ctx context.Context, experimentID, sandboxID, eventType string, payload any) (Event, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return Event{}, fmt.Errorf("encode event payload: %w", err)
	}
	if len(encoded) > 64<<10 {
		return Event{}, errors.New("event payload exceeds 64 KiB")
	}

	store.mu.Lock()
	defer store.mu.Unlock()

	var event Event
	err = store.pool.QueryRow(ctx, `
		insert into lab_control.experiment_events (experiment_id, sandbox_id, event_type, payload)
		values ($1, $2, $3, $4)
		returning event_id, coalesce(experiment_id, ''), coalesce(sandbox_id, ''), event_type, payload, occurred_at
	`, emptyToNil(experimentID), emptyToNil(sandboxID), eventType, encoded).Scan(
		&event.ID, &event.ExperimentID, &event.SandboxID, &event.Type, &event.Payload, &event.OccurredAt,
	)
	if err != nil {
		return Event{}, fmt.Errorf("persist experiment event: %w", err)
	}
	for id, subscriber := range store.subscribers {
		select {
		case subscriber <- event:
		default:
			close(subscriber)
			delete(store.subscribers, id)
		}
	}
	store.publishes++
	if store.publishes%100 == 0 {
		_, _ = store.pool.Exec(ctx, `
			delete from lab_control.experiment_events
			where event_id < (select coalesce(max(event_id), 0) - $1 from lab_control.experiment_events)
		`, maxStoredEvents)
	}
	return event, nil
}

func (store *Store) Subscribe(ctx context.Context, afterID int64) ([]Event, <-chan Event, func(), error) {
	store.mu.Lock()
	defer store.mu.Unlock()

	backlog, err := store.eventsAfter(ctx, afterID)
	if err != nil {
		return nil, nil, nil, err
	}
	store.nextSubID++
	id := store.nextSubID
	stream := make(chan Event, 64)
	store.subscribers[id] = stream
	cancel := func() {
		store.mu.Lock()
		if existing, ok := store.subscribers[id]; ok {
			delete(store.subscribers, id)
			close(existing)
		}
		store.mu.Unlock()
	}
	return backlog, stream, cancel, nil
}

func (store *Store) eventsAfter(ctx context.Context, afterID int64) ([]Event, error) {
	rows, err := store.pool.Query(ctx, `
		select event_id, coalesce(experiment_id, ''), coalesce(sandbox_id, ''), event_type, payload, occurred_at
		from lab_control.experiment_events
		where event_id > $1
		order by event_id
		limit $2
	`, afterID, maxReplayEvents)
	if err != nil {
		return nil, fmt.Errorf("load event replay: %w", err)
	}
	defer rows.Close()
	events := make([]Event, 0)
	for rows.Next() {
		var event Event
		if err := rows.Scan(&event.ID, &event.ExperimentID, &event.SandboxID, &event.Type, &event.Payload, &event.OccurredAt); err != nil {
			return nil, fmt.Errorf("scan event replay: %w", err)
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

// ListExperimentEvents returns a bounded chronological replay for one
// experiment. It deliberately excludes unrelated global events so historical
// visualization cannot accidentally mix concurrent lab activity.
func (store *Store) ListExperimentEvents(ctx context.Context, experimentID string, limit int) ([]Event, error) {
	if limit <= 0 || limit > maxReplayEvents {
		limit = maxReplayEvents
	}
	rows, err := store.pool.Query(ctx, `
		select event_id, coalesce(experiment_id, ''), coalesce(sandbox_id, ''), event_type, payload, occurred_at
		from lab_control.experiment_events
		where experiment_id = $1
		order by event_id
		limit $2
	`, experimentID, limit)
	if err != nil {
		return nil, fmt.Errorf("load experiment event replay: %w", err)
	}
	defer rows.Close()
	events := make([]Event, 0)
	for rows.Next() {
		var event Event
		if err := rows.Scan(&event.ID, &event.ExperimentID, &event.SandboxID, &event.Type, &event.Payload, &event.OccurredAt); err != nil {
			return nil, fmt.Errorf("scan experiment event replay: %w", err)
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (store *Store) CreateExperiment(ctx context.Context, experiment Experiment) (Experiment, error) {
	if experiment.ID == "" {
		id, err := NewID("exp")
		if err != nil {
			return Experiment{}, err
		}
		experiment.ID = id
	}
	if len(experiment.Configuration) == 0 {
		experiment.Configuration = json.RawMessage(`{}`)
	}
	if experiment.Status == "" {
		experiment.Status = "created"
	}
	_, err := store.pool.Exec(ctx, `
		insert into lab_control.experiments (
			experiment_id, sandbox_id, experiment_type, name, definition_id, configuration, status
		) values ($1, $2, $3, $4, nullif($5, ''), $6, $7)
	`, experiment.ID, experiment.SandboxID, experiment.Type, experiment.Name, experiment.DefinitionID,
		experiment.Configuration, experiment.Status)
	if err != nil {
		return Experiment{}, fmt.Errorf("create experiment: %w", err)
	}
	return store.GetExperiment(ctx, experiment.ID)
}

func (store *Store) UpdateExperimentStatus(ctx context.Context, id, from, to, cancellationReason, safeErrorCode string, invariant, sqlstates any) error {
	if !validExperimentTransition(from, to) {
		return fmt.Errorf("invalid experiment transition %s -> %s", from, to)
	}
	invariantJSON, err := json.Marshal(invariant)
	if err != nil {
		return fmt.Errorf("encode invariant result: %w", err)
	}
	sqlstateJSON, err := json.Marshal(sqlstates)
	if err != nil {
		return fmt.Errorf("encode SQLSTATE summary: %w", err)
	}
	command, err := store.pool.Exec(ctx, `
		update lab_control.experiments
		set status = $3,
			started_at = case when $3 = 'running' then coalesce(started_at, clock_timestamp()) else started_at end,
			finished_at = case when $3 in ('completed', 'failed', 'cancelled') then clock_timestamp() else finished_at end,
			cancellation_reason = nullif($4, ''), safe_error_code = nullif($5, ''),
			invariant_result = case when $6::jsonb = 'null'::jsonb then invariant_result else $6::jsonb end,
			sqlstate_summary = case when $7::jsonb = 'null'::jsonb then sqlstate_summary else $7::jsonb end
		where experiment_id = $1 and status = $2
	`, id, from, to, cancellationReason, safeErrorCode, invariantJSON, sqlstateJSON)
	if err != nil {
		return fmt.Errorf("update experiment status: %w", err)
	}
	if command.RowsAffected() != 1 {
		return fmt.Errorf("experiment state changed concurrently: %w", ErrNotFound)
	}
	return nil
}

func validExperimentTransition(from, to string) bool {
	allowed := map[string]map[string]bool{
		"created":    {"running": true, "cancelled": true, "failed": true},
		"running":    {"cancelling": true, "completed": true, "failed": true, "cancelled": true},
		"cancelling": {"cancelled": true, "failed": true},
	}
	return allowed[from][to]
}

func (store *Store) GetExperiment(ctx context.Context, id string) (Experiment, error) {
	return scanExperiment(store.pool.QueryRow(ctx, experimentSelect+" where experiment_id = $1", id))
}

func (store *Store) ListExperiments(ctx context.Context, sandboxID string, limit int) ([]Experiment, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	query := experimentSelect
	args := []any{}
	if sandboxID != "" {
		query += " where sandbox_id = $1 order by created_at desc limit $2"
		args = append(args, sandboxID, limit)
	} else {
		query += " order by created_at desc limit $1"
		args = append(args, limit)
	}
	rows, err := store.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list experiments: %w", err)
	}
	defer rows.Close()
	items := make([]Experiment, 0)
	for rows.Next() {
		item, err := scanExperiment(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const experimentSelect = `select experiment_id, sandbox_id, experiment_type, name,
	coalesce(definition_id, ''), configuration, status, coalesce(invariant_result, 'null'::jsonb),
	sqlstate_summary, coalesce(cancellation_reason, ''), coalesce(safe_error_code, ''),
	created_at, started_at, finished_at from lab_control.experiments`

type rowScanner interface {
	Scan(...any) error
}

func scanExperiment(row rowScanner) (Experiment, error) {
	var item Experiment
	err := row.Scan(&item.ID, &item.SandboxID, &item.Type, &item.Name, &item.DefinitionID,
		&item.Configuration, &item.Status, &item.InvariantResult, &item.SQLStateSummary,
		&item.CancellationReason, &item.SafeErrorCode, &item.CreatedAt, &item.StartedAt, &item.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Experiment{}, ErrNotFound
	}
	return item, err
}

func (store *Store) CreateArtifact(ctx context.Context, artifact Artifact) (Artifact, error) {
	if artifact.ID == "" {
		id, err := NewID("art")
		if err != nil {
			return Artifact{}, err
		}
		artifact.ID = id
	}
	if artifact.MediaType == "" {
		artifact.MediaType = "application/json"
	}
	if len(artifact.Content) > 2<<20 {
		return Artifact{}, errors.New("artifact exceeds 2 MiB")
	}
	artifact.ContentBytes = int64(len(artifact.Content))
	err := store.pool.QueryRow(ctx, `
		insert into lab_control.artifacts (
			artifact_id, experiment_id, sandbox_id, artifact_type, label, media_type, content, content_bytes
		) values ($1, nullif($2, ''), $3, $4, $5, $6, $7, $8)
		returning created_at
	`, artifact.ID, artifact.ExperimentID, artifact.SandboxID, artifact.Type, artifact.Label,
		artifact.MediaType, artifact.Content, artifact.ContentBytes).Scan(&artifact.CreatedAt)
	if err != nil {
		return Artifact{}, fmt.Errorf("create artifact: %w", err)
	}
	return artifact, nil
}

func (store *Store) ListArtifacts(ctx context.Context, experimentID string) ([]Artifact, error) {
	rows, err := store.pool.Query(ctx, `
		select artifact_id, coalesce(experiment_id, ''), sandbox_id, artifact_type, label,
			media_type, content, content_bytes, created_at
		from lab_control.artifacts where experiment_id = $1 order by created_at
	`, experimentID)
	if err != nil {
		return nil, fmt.Errorf("list artifacts: %w", err)
	}
	defer rows.Close()
	items := make([]Artifact, 0)
	for rows.Next() {
		var item Artifact
		if err := rows.Scan(&item.ID, &item.ExperimentID, &item.SandboxID, &item.Type, &item.Label,
			&item.MediaType, &item.Content, &item.ContentBytes, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func emptyToNil(value string) any {
	if value == "" {
		return nil
	}
	return value
}
