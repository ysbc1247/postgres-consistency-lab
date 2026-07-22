package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
	"github.com/ysbc1247/postgres-consistency-lab/internal/scenario"
)

type suite struct {
	pool         *pgxpool.Pool
	sandbox      sandbox.Sandbox
	experimentID string
	mu           sync.Mutex
	tables       []string
}

func newSuite(pool *pgxpool.Pool, sbx sandbox.Sandbox, experimentID string) *suite {
	return &suite{pool: pool, sandbox: sbx, experimentID: experimentID}
}

func (runner *suite) connection(ctx context.Context) (*pgxpool.Conn, error) {
	conn, err := runner.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	applicationName := "pcl/scenario/" + runner.experimentID
	_, err = conn.Exec(ctx, `select set_config('application_name', $1, false),
		set_config('statement_timeout', '15s', false),
		set_config('lock_timeout', '3s', false),
		set_config('idle_in_transaction_session_timeout', '30s', false)`, applicationName)
	if err == nil {
		_, err = conn.Exec(ctx, "set role "+pgx.Identifier{runner.sandbox.RuntimeRole}.Sanitize())
	}
	if err == nil {
		_, err = conn.Exec(ctx, "set search_path to "+pgx.Identifier{runner.sandbox.SchemaName}.Sanitize()+", pg_catalog")
	}
	if err != nil {
		conn.Release()
		return nil, err
	}
	return conn, nil
}

func releaseConnection(conn *pgxpool.Conn) {
	if conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := conn.Exec(ctx, "reset role; reset search_path; reset application_name; reset statement_timeout; reset lock_timeout; reset idle_in_transaction_session_timeout"); err != nil {
		_ = conn.Conn().PgConn().Close(ctx)
		conn.Hijack()
		return
	}
	conn.Release()
}

func (runner *suite) track(names ...string) {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	for _, name := range names {
		if strings.HasPrefix(name, "scenario_") {
			runner.tables = append(runner.tables, name)
		}
	}
}

func (runner *suite) reset(ctx context.Context, tables []string, statements ...string) error {
	conn, err := runner.connection(ctx)
	if err != nil {
		return err
	}
	defer releaseConnection(conn)
	runner.track(tables...)
	for _, table := range tables {
		if _, err := conn.Exec(ctx, "drop table if exists "+pgx.Identifier{table}.Sanitize()+" cascade"); err != nil {
			return err
		}
	}
	for _, statement := range statements {
		if _, err := conn.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func (runner *suite) cleanup(ctx context.Context) error {
	runner.mu.Lock()
	tables := append([]string(nil), runner.tables...)
	runner.mu.Unlock()
	if len(tables) == 0 {
		return nil
	}
	conn, err := runner.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	for index := len(tables) - 1; index >= 0; index-- {
		name := tables[index]
		if !strings.HasPrefix(name, "scenario_") {
			return errors.New("refusing to clean a non-scenario table")
		}
		qualified := pgx.Identifier{runner.sandbox.SchemaName, name}.Sanitize()
		if _, err := conn.Exec(ctx, "drop table if exists "+qualified+" cascade"); err != nil {
			return err
		}
	}
	return nil
}

func (runner *suite) begin(ctx context.Context, isolation pgx.TxIsoLevel) (*pgxpool.Conn, pgx.Tx, error) {
	conn, err := runner.connection(ctx)
	if err != nil {
		return nil, nil, err
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: isolation})
	if err != nil {
		releaseConnection(conn)
		return nil, nil, err
	}
	return conn, tx, nil
}

func finishTx(ctx context.Context, conn *pgxpool.Conn, tx pgx.Tx, commit bool) error {
	var err error
	if tx != nil {
		if commit {
			err = tx.Commit(ctx)
		} else {
			err = tx.Rollback(ctx)
		}
	}
	releaseConnection(conn)
	return err
}

func sqlState(err error) string {
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) {
		return postgresError.Code
	}
	return ""
}

func comparison(strategy string, expected, actual bool, started time.Time, summary string, metrics, evidence map[string]any, sqlstates map[string]int) Comparison {
	if metrics == nil {
		metrics = map[string]any{}
	}
	if evidence == nil {
		evidence = map[string]any{}
	}
	if sqlstates == nil {
		sqlstates = map[string]int{}
	}
	return Comparison{
		Strategy: strategy, ExpectedInvariantHolds: expected, InvariantHolds: actual,
		ExpectationMet: expected == actual, Summary: summary,
		DurationMS: float64(time.Since(started)) / float64(time.Millisecond),
		Metrics:    metrics, Evidence: evidence, SQLStates: sqlstates,
	}
}

func waitSignal(ctx context.Context, signal <-chan struct{}) error {
	select {
	case <-signal:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func sendSignal(ctx context.Context, signal chan<- struct{}) error {
	select {
	case signal <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func explain(ctx context.Context, conn interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, query string, args ...any) (map[string]any, error) {
	var raw []byte
	if err := conn.QueryRow(ctx, "explain (analyze, buffers, format json) "+query, args...).Scan(&raw); err != nil {
		return nil, err
	}
	var plan any
	if err := json.Unmarshal(raw, &plan); err != nil {
		return nil, err
	}
	nodes := make([]string, 0)
	indexes := make([]string, 0)
	metrics := map[string]any{"plan": plan}
	visitPlan(plan, &nodes, &indexes, metrics)
	metrics["nodes"] = nodes
	metrics["indexes"] = indexes
	return metrics, nil
}

func visitPlan(value any, nodes, indexes *[]string, metrics map[string]any) {
	switch item := value.(type) {
	case []any:
		for _, child := range item {
			visitPlan(child, nodes, indexes, metrics)
		}
	case map[string]any:
		if node, ok := item["Node Type"].(string); ok {
			*nodes = append(*nodes, node)
		}
		if index, ok := item["Index Name"].(string); ok {
			*indexes = append(*indexes, index)
		}
		for _, key := range []string{"Execution Time", "Planning Time", "Shared Hit Blocks", "Shared Read Blocks", "Heap Fetches", "Actual Total Time"} {
			if value, ok := item[key]; ok {
				metrics[key] = value
			}
		}
		for _, child := range item {
			visitPlan(child, nodes, indexes, metrics)
		}
	}
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func stringSlice(value any) []string {
	values, _ := value.([]string)
	return values
}

func runDefinition(ctx context.Context, runner *suite, id string) ([]Comparison, error) {
	switch id {
	case "tx-lost-update":
		return runner.runLostUpdate(ctx)
	case "tx-write-skew":
		return runner.runWriteSkew(ctx)
	case "tx-capacity-phantom":
		return runner.runCapacity(ctx)
	case "tx-idempotency-race":
		return runner.runIdempotency(ctx)
	case "lock-deadlock-order":
		return runner.runDeadlock(ctx)
	case "lock-hot-row-contention":
		return runner.runHotRow(ctx)
	case "queue-double-claim":
		return runner.runDoubleClaim(ctx)
	case "queue-skip-locked":
		return runner.runSkipLocked(ctx)
	case "queue-stuck-lease":
		return runner.runStuckLease(ctx)
	case "idx-bad-composite-order":
		return runner.runCompositeIndex(ctx)
	case "idx-partial-comparison":
		return runner.runPartialIndex(ctx)
	case "idx-covering-comparison":
		return runner.runCoveringIndex(ctx)
	case "idx-write-amplification":
		return runner.runWriteAmplification(ctx)
	case "event-missing-after-commit":
		return runner.runMissingEvent(ctx)
	case "event-transactional-outbox":
		return runner.runTransactionalOutbox(ctx)
	case "event-idempotent-consumer":
		return runner.runIdempotentConsumer(ctx)
	default:
		return nil, fmt.Errorf("%w: %s", scenario.ErrUnknownScenario, id)
	}
}
