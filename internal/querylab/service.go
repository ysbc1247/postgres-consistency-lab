package querylab

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/monitoring"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

var (
	ErrNotFound      = errors.New("query run not found")
	ErrUnsafeQuery   = errors.New("query violates the sandbox boundary")
	ErrInvalidMode   = errors.New("invalid query mode")
	ErrIndexNotFound = errors.New("index not found")
)

type Request struct {
	SandboxID          string `json:"sandboxId"`
	Mode               string `json:"mode"`
	SQL                string `json:"sql"`
	Explain            bool   `json:"explain"`
	Analyze            bool   `json:"analyze"`
	RowLimit           int    `json:"rowLimit"`
	ByteLimit          int    `json:"byteLimit"`
	StatementTimeoutMS int    `json:"statementTimeoutMs"`
	LockTimeoutMS      int    `json:"lockTimeoutMs"`
}

type Result struct {
	ID            string              `json:"id"`
	ExperimentID  string              `json:"experimentId"`
	SandboxID     string              `json:"sandboxId"`
	Mode          string              `json:"mode"`
	SQLDigest     string              `json:"sqlDigest"`
	SQLPreview    string              `json:"sqlPreview"`
	Status        string              `json:"status"`
	EstimatedPlan bool                `json:"estimatedPlan"`
	ExecutedPlan  bool                `json:"executedPlan"`
	Columns       []string            `json:"columns"`
	Rows          [][]any             `json:"rows"`
	RowsAffected  int64               `json:"rowsAffected"`
	ResultBytes   int                 `json:"resultBytes"`
	Plan          json.RawMessage     `json:"plan,omitempty"`
	SQLState      string              `json:"sqlstate,omitempty"`
	SafeError     string              `json:"safeError,omitempty"`
	DatabaseDelta monitoring.Counters `json:"databaseDelta"`
	CreatedAt     time.Time           `json:"createdAt"`
	StartedAt     *time.Time          `json:"startedAt,omitempty"`
	FinishedAt    *time.Time          `json:"finishedAt,omitempty"`
}

type managedQuery struct {
	mu     sync.Mutex
	result Result
	cancel context.CancelFunc
	done   chan struct{}
}

type CreateIndexRequest struct {
	SandboxID  string   `json:"sandboxId"`
	Table      string   `json:"table"`
	Name       string   `json:"name"`
	Method     string   `json:"method"`
	Columns    []string `json:"columns"`
	Include    []string `json:"include,omitempty"`
	Predicate  string   `json:"predicate,omitempty"`
	Concurrent bool     `json:"concurrent"`
	Confirm    bool     `json:"confirm"`
}

type DropIndexRequest struct {
	SandboxID string `json:"sandboxId"`
	Name      string `json:"name"`
	Confirm   bool   `json:"confirm"`
}

type IndexOperation struct {
	ExperimentID string    `json:"experimentId"`
	SandboxID    string    `json:"sandboxId"`
	Name         string    `json:"name"`
	Action       string    `json:"action"`
	Concurrent   bool      `json:"concurrent"`
	DurationMS   int64     `json:"durationMs"`
	Definition   string    `json:"definition,omitempty"`
	CompletedAt  time.Time `json:"completedAt"`
}

type Service struct {
	pool       *pgxpool.Pool
	sandboxes  *sandbox.Manager
	control    *control.Store
	monitoring *monitoring.Service
	mu         sync.RWMutex
	queries    map[string]*managedQuery
}

func NewService(pool *pgxpool.Pool, sandboxes *sandbox.Manager, store *control.Store, observations *monitoring.Service) *Service {
	return &Service{pool: pool, sandboxes: sandboxes, control: store, monitoring: observations, queries: make(map[string]*managedQuery)}
}

func (service *Service) Start(ctx context.Context, request Request) (Result, error) {
	if err := service.sandboxes.VerifyLab(ctx); err != nil {
		return Result{}, err
	}
	sbx, err := service.sandboxes.Get(ctx, request.SandboxID)
	if err != nil {
		return Result{}, err
	}
	request, err = validateRequest(request)
	if err != nil {
		return Result{}, err
	}
	digest := sha256.Sum256([]byte(request.SQL))
	configuration, _ := json.Marshal(map[string]any{
		"mode": request.Mode, "sqlDigest": hex.EncodeToString(digest[:]),
		"sqlPreview": redactSQL(request.SQL), "explain": request.Explain, "analyze": request.Analyze,
		"rowLimit": request.RowLimit, "byteLimit": request.ByteLimit,
		"statementTimeoutMs": request.StatementTimeoutMS, "lockTimeoutMs": request.LockTimeoutMS,
	})
	experiment, err := service.control.CreateExperiment(ctx, control.Experiment{
		SandboxID: request.SandboxID, Type: "query", Name: "Query Lab statement",
		DefinitionID: "bounded-sandbox-sql", Configuration: configuration, Status: "created",
	})
	if err != nil {
		return Result{}, err
	}
	queryCtx, cancel := context.WithTimeout(context.Background(), time.Duration(request.StatementTimeoutMS+2_000)*time.Millisecond)
	now := time.Now()
	result := Result{
		ID: experiment.ID, ExperimentID: experiment.ID, SandboxID: request.SandboxID, Mode: request.Mode,
		SQLDigest: hex.EncodeToString(digest[:]), SQLPreview: redactSQL(request.SQL), Status: "queued",
		EstimatedPlan: request.Explain && !request.Analyze, ExecutedPlan: request.Explain && request.Analyze,
		Columns: make([]string, 0), Rows: make([][]any, 0), CreatedAt: now,
	}
	managed := &managedQuery{result: result, cancel: cancel, done: make(chan struct{})}
	service.mu.Lock()
	service.queries[result.ID] = managed
	service.trimQueriesLocked()
	service.mu.Unlock()
	if err := service.control.UpdateExperimentStatus(ctx, experiment.ID, "created", "running", "", "", nil, nil); err != nil {
		cancel()
		return Result{}, err
	}
	_, _ = service.control.Publish(ctx, result.ExperimentID, result.SandboxID, "experiment.status.changed", result)
	go service.execute(queryCtx, managed, sbx, request)
	return result, nil
}

func validateRequest(request Request) (Request, error) {
	request.SQL = strings.TrimSpace(request.SQL)
	if request.SQL == "" || len(request.SQL) > 32<<10 {
		return Request{}, ErrUnsafeQuery
	}
	switch request.Mode {
	case "read", "write", "ddl", "maintenance":
	default:
		return Request{}, ErrInvalidMode
	}
	if request.RowLimit <= 0 {
		request.RowLimit = 200
	}
	if request.RowLimit > 1_000 {
		return Request{}, errors.New("query row limit exceeds 1000")
	}
	if request.ByteLimit <= 0 {
		request.ByteLimit = 256 << 10
	}
	if request.ByteLimit > 1<<20 {
		return Request{}, errors.New("query byte limit exceeds 1 MiB")
	}
	if request.StatementTimeoutMS <= 0 {
		request.StatementTimeoutMS = 10_000
	}
	if request.StatementTimeoutMS > 30_000 {
		return Request{}, errors.New("query statement timeout exceeds 30 seconds")
	}
	if request.LockTimeoutMS <= 0 {
		request.LockTimeoutMS = 2_000
	}
	if request.LockTimeoutMS > request.StatementTimeoutMS {
		return Request{}, errors.New("query lock timeout exceeds statement timeout")
	}
	keyword := strings.ToLower(strings.Fields(request.SQL)[0])
	forbidden := map[string]bool{
		"begin": true, "start": true, "commit": true, "rollback": true, "savepoint": true,
		"release": true, "prepare": true, "execute": true, "deallocate": true,
		"set": true, "reset": true, "discard": true, "copy": true,
		"create role": true, "alter role": true, "drop role": true,
	}
	if forbidden[keyword] {
		return Request{}, ErrUnsafeQuery
	}
	if request.Analyze && !request.Explain {
		return Request{}, errors.New("analyze requires explain")
	}
	return request, nil
}

func (service *Service) execute(ctx context.Context, managed *managedQuery, sbx sandbox.Sandbox, request Request) {
	defer close(managed.done)
	defer managed.cancel()
	started := time.Now()
	managed.mu.Lock()
	managed.result.Status = "running"
	managed.result.StartedAt = &started
	managed.mu.Unlock()
	baseline, _ := service.monitoring.CaptureCounters(ctx)
	columns, rows, rowsAffected, resultBytes, plan, err := service.executeStatement(ctx, sbx, request)
	finishedCounters, _ := service.monitoring.CaptureCounters(context.Background())
	finished := time.Now()
	managed.mu.Lock()
	managed.result.Columns = columns
	managed.result.Rows = rows
	managed.result.RowsAffected = rowsAffected
	managed.result.ResultBytes = resultBytes
	managed.result.Plan = plan
	managed.result.FinishedAt = &finished
	managed.result.DatabaseDelta = monitoring.Delta(baseline, finishedCounters)
	if err == nil {
		managed.result.Status = "completed"
	} else {
		managed.result.Status, managed.result.SQLState, managed.result.SafeError = classifyError(err)
	}
	result := cloneResult(managed.result)
	managed.mu.Unlock()

	experimentStatus := "completed"
	if result.Status == "cancelled" {
		experimentStatus = "cancelled"
	} else if result.Status != "completed" {
		experimentStatus = "failed"
	}
	_ = service.control.UpdateExperimentStatus(context.Background(), result.ExperimentID, "running", experimentStatus,
		result.SafeError, result.SQLState, map[string]any{"statementSucceeded": result.Status == "completed"}, map[string]int{result.SQLState: boolInt(result.SQLState != "")})
	artifact, _ := json.Marshal(result)
	_, _ = service.control.CreateArtifact(context.Background(), control.Artifact{
		ExperimentID: result.ExperimentID, SandboxID: result.SandboxID, Type: artifactType(request),
		Label: artifactLabel(request), Content: artifact,
	})
	_, _ = service.control.Publish(context.Background(), result.ExperimentID, result.SandboxID, "experiment.status.changed", result)
}

func (service *Service) executeStatement(ctx context.Context, sbx sandbox.Sandbox, request Request) ([]string, [][]any, int64, int, json.RawMessage, error) {
	conn, err := service.pool.Acquire(ctx)
	if err != nil {
		return nil, nil, 0, 0, nil, err
	}
	defer conn.Release()
	accessMode := pgx.ReadWrite
	if request.Mode == "read" {
		accessMode = pgx.ReadOnly
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: accessMode})
	if err != nil {
		return nil, nil, 0, 0, nil, err
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	if sbx.RuntimeRole == "" || !strings.HasPrefix(sbx.RuntimeRole, "lab_role_") {
		return nil, nil, 0, 0, nil, errors.New("sandbox runtime role is missing")
	}
	if _, err := tx.Exec(ctx, "set local role "+pgx.Identifier{sbx.RuntimeRole}.Sanitize()); err != nil {
		return nil, nil, 0, 0, nil, err
	}
	if _, err := tx.Exec(ctx, "set local search_path to "+pgx.Identifier{sbx.SchemaName}.Sanitize()+", pg_catalog"); err != nil {
		return nil, nil, 0, 0, nil, err
	}
	if _, err := tx.Exec(ctx, `select set_config('statement_timeout', $1, true), set_config('lock_timeout', $2, true)`,
		fmt.Sprintf("%dms", request.StatementTimeoutMS), fmt.Sprintf("%dms", request.LockTimeoutMS)); err != nil {
		return nil, nil, 0, 0, nil, err
	}
	statement := request.SQL
	if request.Explain {
		options := "format json, settings true, analyze false"
		if request.Analyze {
			options = "format json, analyze true, buffers true, wal true, settings true, timing true, summary true"
		}
		statement = "explain (" + options + ") " + request.SQL
	}
	queryRows, err := tx.Query(ctx, statement, pgx.QueryExecModeExec)
	if err != nil {
		return nil, nil, 0, 0, nil, err
	}
	defer queryRows.Close()
	fields := queryRows.FieldDescriptions()
	columns := make([]string, len(fields))
	for index, field := range fields {
		columns[index] = field.Name
	}
	rows := make([][]any, 0)
	resultBytes := 0
	for queryRows.Next() {
		values, err := queryRows.Values()
		if err != nil {
			return columns, rows, 0, resultBytes, nil, err
		}
		encoded, _ := json.Marshal(values)
		if len(rows) >= request.RowLimit || resultBytes+len(encoded) > request.ByteLimit {
			return columns, rows, 0, resultBytes, nil, errors.New("query result exceeded configured row or byte limit")
		}
		resultBytes += len(encoded)
		rows = append(rows, values)
	}
	if err := queryRows.Err(); err != nil {
		return columns, rows, 0, resultBytes, nil, err
	}
	rowsAffected := queryRows.CommandTag().RowsAffected()
	var plan json.RawMessage
	if request.Explain && len(rows) == 1 && len(rows[0]) == 1 {
		switch value := rows[0][0].(type) {
		case []byte:
			if json.Valid(value) {
				plan = append(json.RawMessage(nil), value...)
			}
		case string:
			if json.Valid([]byte(value)) {
				plan = json.RawMessage(value)
			}
		default:
			encoded, err := json.Marshal(value)
			if err == nil && json.Valid(encoded) {
				plan = encoded
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return columns, rows, rowsAffected, resultBytes, plan, err
	}
	return columns, rows, rowsAffected, resultBytes, plan, nil
}

func (service *Service) Get(ctx context.Context, id string) (Result, error) {
	service.mu.RLock()
	managed := service.queries[id]
	service.mu.RUnlock()
	if managed == nil {
		experiment, err := service.control.GetExperiment(ctx, id)
		if err != nil {
			return Result{}, ErrNotFound
		}
		artifacts, err := service.control.ListArtifacts(ctx, id)
		if err != nil || len(artifacts) == 0 {
			return Result{ID: id, ExperimentID: id, SandboxID: experiment.SandboxID, Status: experiment.Status}, err
		}
		var result Result
		if err := json.Unmarshal(artifacts[len(artifacts)-1].Content, &result); err != nil {
			return Result{}, err
		}
		return result, nil
	}
	managed.mu.Lock()
	defer managed.mu.Unlock()
	return cloneResult(managed.result), nil
}

func (service *Service) Cancel(ctx context.Context, id string) (Result, error) {
	service.mu.RLock()
	managed := service.queries[id]
	service.mu.RUnlock()
	if managed == nil {
		return Result{}, ErrNotFound
	}
	managed.cancel()
	select {
	case <-managed.done:
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	return service.Get(ctx, id)
}

func (service *Service) CreateIndex(ctx context.Context, request CreateIndexRequest) (IndexOperation, error) {
	started := time.Now()
	if err := service.sandboxes.VerifyLab(ctx); err != nil {
		return IndexOperation{}, err
	}
	sbx, err := service.sandboxes.Get(ctx, request.SandboxID)
	if err != nil {
		return IndexOperation{}, err
	}
	definition, err := service.buildIndexDefinition(ctx, sbx, request)
	if err != nil {
		return IndexOperation{}, err
	}
	configuration, _ := json.Marshal(map[string]any{"table": request.Table, "name": request.Name, "method": request.Method, "columns": request.Columns, "include": request.Include, "predicate": request.Predicate, "concurrent": request.Concurrent})
	experiment, err := service.control.CreateExperiment(ctx, control.Experiment{
		SandboxID: request.SandboxID, Type: "index", Name: "Create index " + request.Name,
		DefinitionID: "create-index", Configuration: configuration, Status: "created",
	})
	if err != nil {
		return IndexOperation{}, err
	}
	if err := service.control.UpdateExperimentStatus(ctx, experiment.ID, "created", "running", "", "", nil, nil); err != nil {
		return IndexOperation{}, err
	}
	if _, err := service.pool.Exec(ctx, definition); err != nil {
		state, sqlstate, safe := classifyError(err)
		_ = state
		_ = service.control.UpdateExperimentStatus(context.Background(), experiment.ID, "running", "failed", safe, sqlstate, nil, map[string]int{sqlstate: 1})
		return IndexOperation{}, err
	}
	result := IndexOperation{ExperimentID: experiment.ID, SandboxID: request.SandboxID, Name: request.Name, Action: "create", Concurrent: request.Concurrent, DurationMS: time.Since(started).Milliseconds(), Definition: definition, CompletedAt: time.Now()}
	_ = service.control.UpdateExperimentStatus(ctx, experiment.ID, "running", "completed", "", "", map[string]bool{"indexCreated": true}, nil)
	content, _ := json.Marshal(result)
	_, _ = service.control.CreateArtifact(ctx, control.Artifact{ExperimentID: experiment.ID, SandboxID: request.SandboxID, Type: "index_definition", Label: "Created index definition", Content: content})
	_, _ = service.control.Publish(ctx, experiment.ID, request.SandboxID, "schema.operation.completed", result)
	return result, nil
}

func (service *Service) buildIndexDefinition(ctx context.Context, sbx sandbox.Sandbox, request CreateIndexRequest) (string, error) {
	if !identifierPattern.MatchString(request.Name) || !identifierPattern.MatchString(request.Table) {
		return "", errors.New("index and table names must be lowercase PostgreSQL identifiers")
	}
	if request.Method == "" {
		request.Method = "btree"
	}
	if request.Method != "btree" && request.Method != "gin" && request.Method != "brin" && request.Method != "hash" {
		return "", errors.New("unsupported index method")
	}
	if len(request.Columns) == 0 || len(request.Columns) > 8 || len(request.Include) > 8 {
		return "", errors.New("index requires 1 to 8 columns and at most 8 included columns")
	}
	var tableBytes int64
	if err := service.pool.QueryRow(ctx, `select pg_total_relation_size(c.oid) from pg_class c join pg_namespace n on n.oid = c.relnamespace where n.nspname = $1 and c.relname = $2 and c.relkind in ('r', 'p')`, sbx.SchemaName, request.Table).Scan(&tableBytes); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errors.New("sandbox table not found")
		}
		return "", err
	}
	if (tableBytes > 100<<20 || request.Concurrent) && !request.Confirm {
		return "", errors.New("large or concurrent index build requires confirmation")
	}
	columns := append(append([]string(nil), request.Columns...), request.Include...)
	for _, column := range columns {
		if !identifierPattern.MatchString(column) {
			return "", errors.New("invalid index column")
		}
		var exists bool
		if err := service.pool.QueryRow(ctx, `select exists (
			select 1 from information_schema.columns where table_schema = $1 and table_name = $2 and column_name = $3
		)`, sbx.SchemaName, request.Table, column).Scan(&exists); err != nil || !exists {
			return "", errors.New("index column does not exist in sandbox table")
		}
	}
	predicateSQL := ""
	switch request.Predicate {
	case "":
	case "active":
		predicateSQL = " where status = 'active'"
	case "ready":
		predicateSQL = " where status = 'ready'"
	case "unpublished":
		predicateSQL = " where published_at is null"
	default:
		return "", errors.New("predicate must be empty, active, ready, or unpublished")
	}
	concurrent := ""
	if request.Concurrent {
		concurrent = " concurrently"
	}
	statement := "create index" + concurrent + " " + pgx.Identifier{request.Name}.Sanitize() + " on " +
		pgx.Identifier{sbx.SchemaName, request.Table}.Sanitize() + " using " + request.Method + " (" + sanitizeColumns(request.Columns) + ")"
	if len(request.Include) > 0 {
		if request.Method != "btree" {
			return "", errors.New("included columns are supported only for btree in this lab")
		}
		statement += " include (" + sanitizeColumns(request.Include) + ")"
	}
	return statement + predicateSQL, nil
}

func (service *Service) DropIndex(ctx context.Context, request DropIndexRequest) (IndexOperation, error) {
	started := time.Now()
	if !request.Confirm {
		return IndexOperation{}, errors.New("dropping a sandbox index requires confirmation")
	}
	if err := service.sandboxes.VerifyLab(ctx); err != nil {
		return IndexOperation{}, err
	}
	sbx, err := service.sandboxes.Get(ctx, request.SandboxID)
	if err != nil {
		return IndexOperation{}, err
	}
	var constraintOwned bool
	err = service.pool.QueryRow(ctx, `
		select exists (select 1 from pg_constraint con where con.conindid = c.oid)
		from pg_class c join pg_namespace n on n.oid = c.relnamespace
		where n.nspname = $1 and c.relname = $2 and c.relkind = 'i'
	`, sbx.SchemaName, request.Name).Scan(&constraintOwned)
	if errors.Is(err, pgx.ErrNoRows) {
		return IndexOperation{}, ErrIndexNotFound
	}
	if err != nil {
		return IndexOperation{}, err
	}
	if constraintOwned {
		return IndexOperation{}, errors.New("constraint-owned indexes cannot be dropped")
	}
	configuration, _ := json.Marshal(map[string]string{"name": request.Name})
	experiment, err := service.control.CreateExperiment(ctx, control.Experiment{SandboxID: request.SandboxID, Type: "index", Name: "Drop index " + request.Name, DefinitionID: "drop-index", Configuration: configuration, Status: "created"})
	if err != nil {
		return IndexOperation{}, err
	}
	_ = service.control.UpdateExperimentStatus(ctx, experiment.ID, "created", "running", "", "", nil, nil)
	if _, err := service.pool.Exec(ctx, "drop index "+pgx.Identifier{sbx.SchemaName, request.Name}.Sanitize()); err != nil {
		_, sqlstate, safe := classifyError(err)
		_ = service.control.UpdateExperimentStatus(context.Background(), experiment.ID, "running", "failed", safe, sqlstate, nil, map[string]int{sqlstate: 1})
		return IndexOperation{}, err
	}
	result := IndexOperation{ExperimentID: experiment.ID, SandboxID: request.SandboxID, Name: request.Name, Action: "drop", DurationMS: time.Since(started).Milliseconds(), CompletedAt: time.Now()}
	_ = service.control.UpdateExperimentStatus(ctx, experiment.ID, "running", "completed", "", "", map[string]bool{"indexDropped": true}, nil)
	_, _ = service.control.Publish(ctx, experiment.ID, request.SandboxID, "schema.operation.completed", result)
	return result, nil
}

func (service *Service) trimQueriesLocked() {
	if len(service.queries) <= 200 {
		return
	}
	for id, query := range service.queries {
		query.mu.Lock()
		finished := query.result.FinishedAt != nil
		query.mu.Unlock()
		if finished {
			delete(service.queries, id)
			if len(service.queries) <= 200 {
				return
			}
		}
	}
}

func cloneResult(result Result) Result {
	result.Columns = append([]string(nil), result.Columns...)
	result.Rows = append([][]any(nil), result.Rows...)
	result.Plan = append(json.RawMessage(nil), result.Plan...)
	return result
}

func classifyError(err error) (status, sqlstate, safe string) {
	if errors.Is(err, context.Canceled) {
		return "cancelled", "57014", "query was cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed_out", "57014", "query exceeded its configured timeout"
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		safe = pgErr.Message
		if len(safe) > 240 {
			safe = safe[:240]
		}
		return "failed", pgErr.Code, safe
	}
	return "failed", "", "query failed"
}

func artifactType(request Request) string {
	if request.Explain {
		return "query_plan"
	}
	return "query_result"
}

func artifactLabel(request Request) string {
	if request.Explain && request.Analyze {
		return "Executed EXPLAIN ANALYZE plan with buffers, WAL, settings, and timing"
	}
	if request.Explain {
		return "Estimated EXPLAIN plan"
	}
	return "Bounded Query Lab result"
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func sanitizeColumns(columns []string) string {
	identifiers := make([]string, len(columns))
	for index, column := range columns {
		identifiers[index] = pgx.Identifier{column}.Sanitize()
	}
	return strings.Join(identifiers, ", ")
}

var identifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func redactSQL(statement string) string {
	var result strings.Builder
	inString := false
	for index := 0; index < len(statement); index++ {
		char := statement[index]
		if inString {
			if char == '\'' {
				if index+1 < len(statement) && statement[index+1] == '\'' {
					index++
					continue
				}
				inString = false
				result.WriteString("?'")
			}
			continue
		}
		if char == '\'' {
			inString = true
			result.WriteByte('\'')
			continue
		}
		if unicode.IsDigit(rune(char)) {
			result.WriteByte('?')
			for index+1 < len(statement) && (unicode.IsDigit(rune(statement[index+1])) || statement[index+1] == '.') {
				index++
			}
			continue
		}
		result.WriteByte(char)
	}
	preview := strings.Join(strings.Fields(result.String()), " ")
	if len(preview) > 240 {
		preview = preview[:240] + "…"
	}
	return preview
}
