package monitoring

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/actor"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

type Counters struct {
	CollectedAt      time.Time `json:"collectedAt"`
	Commits          int64     `json:"commits"`
	Rollbacks        int64     `json:"rollbacks"`
	Deadlocks        int64     `json:"deadlocks"`
	BlocksRead       int64     `json:"blocksRead"`
	BlocksHit        int64     `json:"blocksHit"`
	RowsReturned     int64     `json:"rowsReturned"`
	RowsFetched      int64     `json:"rowsFetched"`
	RowsInserted     int64     `json:"rowsInserted"`
	RowsUpdated      int64     `json:"rowsUpdated"`
	RowsDeleted      int64     `json:"rowsDeleted"`
	TempFiles        int64     `json:"tempFiles"`
	TempBytes        int64     `json:"tempBytes"`
	WALRecords       int64     `json:"walRecords"`
	WALBytes         int64     `json:"walBytes"`
	BuffersClean     int64     `json:"buffersClean"`
	BuffersAllocated int64     `json:"buffersAllocated"`
}

type Rates struct {
	WindowSeconds      float64 `json:"windowSeconds"`
	CommitsPerSecond   float64 `json:"commitsPerSecond"`
	RollbacksPerSecond float64 `json:"rollbacksPerSecond"`
	RowsPerSecond      float64 `json:"rowsPerSecond"`
	WALBytesPerSecond  float64 `json:"walBytesPerSecond"`
	TempBytesPerSecond float64 `json:"tempBytesPerSecond"`
}

type Instance struct {
	PostgreSQLVersion       string   `json:"postgresqlVersion"`
	UptimeSeconds           int64    `json:"uptimeSeconds"`
	DatabaseSizeBytes       int64    `json:"databaseSizeBytes"`
	ActiveSessions          int      `json:"activeSessions"`
	IdleSessions            int      `json:"idleSessions"`
	IdleInTransaction       int      `json:"idleInTransaction"`
	WaitingSessions         int      `json:"waitingSessions"`
	ActiveTransactions      int      `json:"activeTransactions"`
	OldestTransactionMillis int64    `json:"oldestTransactionMillis"`
	CacheHitRatio           *float64 `json:"cacheHitRatio,omitempty"`
	CurrentExperiments      int      `json:"currentExperiments"`
	CurrentWorkloads        int      `json:"currentWorkloads"`
	SafetyStatus            string   `json:"safetyStatus"`
}

type QueryStat struct {
	QueryID          string  `json:"queryId"`
	Calls            int64   `json:"calls"`
	TotalExecMS      float64 `json:"totalExecutionMs"`
	MeanExecMS       float64 `json:"meanExecutionMs"`
	Rows             int64   `json:"rows"`
	SharedBlockHits  int64   `json:"sharedBlockHits"`
	SharedBlockReads int64   `json:"sharedBlockReads"`
	TempBlockReads   int64   `json:"tempBlockReads"`
	TempBlockWrites  int64   `json:"tempBlockWrites"`
	WALRecords       int64   `json:"walRecords"`
	WALBytes         int64   `json:"walBytes"`
	QueryPreview     string  `json:"queryPreview"`
}

type TableStat struct {
	Schema          string     `json:"schema"`
	Name            string     `json:"name"`
	TableBytes      int64      `json:"tableBytes"`
	IndexBytes      int64      `json:"indexBytes"`
	ToastBytes      int64      `json:"toastBytes"`
	TotalBytes      int64      `json:"totalBytes"`
	EstimatedRows   int64      `json:"estimatedRows"`
	LiveRows        int64      `json:"liveRows"`
	DeadRows        int64      `json:"deadRows"`
	SequentialScans int64      `json:"sequentialScans"`
	IndexScans      int64      `json:"indexScans"`
	RowsInserted    int64      `json:"rowsInserted"`
	RowsUpdated     int64      `json:"rowsUpdated"`
	RowsDeleted     int64      `json:"rowsDeleted"`
	HOTUpdates      int64      `json:"hotUpdates"`
	LastVacuum      *time.Time `json:"lastVacuum,omitempty"`
	LastAutovacuum  *time.Time `json:"lastAutovacuum,omitempty"`
	LastAnalyze     *time.Time `json:"lastAnalyze,omitempty"`
	LastAutoanalyze *time.Time `json:"lastAutoanalyze,omitempty"`
}

type IndexStat struct {
	Schema          string   `json:"schema"`
	Table           string   `json:"table"`
	Name            string   `json:"name"`
	Definition      string   `json:"definition"`
	SizeBytes       int64    `json:"sizeBytes"`
	Scans           int64    `json:"scans"`
	TuplesRead      int64    `json:"tuplesRead"`
	TuplesFetched   int64    `json:"tuplesFetched"`
	ConstraintOwned bool     `json:"constraintOwned"`
	Unique          bool     `json:"unique"`
	Primary         bool     `json:"primary"`
	Valid           bool     `json:"valid"`
	Predicate       string   `json:"predicate,omitempty"`
	KeyColumns      []string `json:"keyColumns"`
	IncludedColumns []string `json:"includedColumns"`
}

type StateCount struct {
	State string `json:"state"`
	Count int    `json:"count"`
}

type WaitEventCount struct {
	Type  string `json:"type"`
	Event string `json:"event"`
	Count int    `json:"count"`
}

type FunctionStat struct {
	Schema          string  `json:"schema"`
	Name            string  `json:"name"`
	Arguments       string  `json:"arguments"`
	Result          string  `json:"result"`
	Language        string  `json:"language"`
	Volatility      string  `json:"volatility"`
	ParallelSafety  string  `json:"parallelSafety"`
	SecurityDefiner bool    `json:"securityDefiner"`
	Owner           string  `json:"owner"`
	Source          string  `json:"source"`
	Calls           int64   `json:"calls"`
	TotalTimeMS     float64 `json:"totalTimeMs"`
	SelfTimeMS      float64 `json:"selfTimeMs"`
}

type TriggerStat struct {
	Schema     string `json:"schema"`
	Table      string `json:"table"`
	Name       string `json:"name"`
	Enabled    string `json:"enabled"`
	Function   string `json:"function"`
	Definition string `json:"definition"`
}

type Progress struct {
	PID       int32  `json:"pid"`
	Kind      string `json:"kind"`
	Relation  string `json:"relation,omitempty"`
	Phase     string `json:"phase"`
	Completed int64  `json:"completed,omitempty"`
	Total     int64  `json:"total,omitempty"`
}

type Snapshot struct {
	CollectedAt        time.Time          `json:"collectedAt"`
	PostgreSQLVersion  string             `json:"postgresqlVersion"`
	SamplingIntervalMS int64              `json:"samplingIntervalMs"`
	MeasurementScope   string             `json:"measurementScope"`
	Semantics          map[string]string  `json:"semantics"`
	Instance           Instance           `json:"instance"`
	Counters           Counters           `json:"counters"`
	Rates              Rates              `json:"rates"`
	Locks              actor.LockSnapshot `json:"locks"`
	SessionStates      []StateCount       `json:"sessionStates"`
	WaitEvents         []WaitEventCount   `json:"waitEvents"`
	TopQueries         []QueryStat        `json:"topQueries"`
	Tables             []TableStat        `json:"tables"`
	Indexes            []IndexStat        `json:"indexes"`
	Functions          []FunctionStat     `json:"functions"`
	Triggers           []TriggerStat      `json:"triggers"`
	Progress           []Progress         `json:"progress"`
}

type Service struct {
	pool      *pgxpool.Pool
	sandboxes *sandbox.Manager
	actors    *actor.Manager
	mu        sync.Mutex
	previous  *Counters
}

func NewService(pool *pgxpool.Pool, sandboxes *sandbox.Manager, actors *actor.Manager) *Service {
	return &Service{pool: pool, sandboxes: sandboxes, actors: actors}
}

func (service *Service) CaptureCounters(ctx context.Context) (Counters, error) {
	var counters Counters
	counters.CollectedAt = time.Now()
	err := service.pool.QueryRow(ctx, `
		select d.xact_commit, d.xact_rollback, d.deadlocks, d.blks_read, d.blks_hit,
			d.tup_returned, d.tup_fetched, d.tup_inserted, d.tup_updated, d.tup_deleted,
			d.temp_files, d.temp_bytes,
			w.wal_records, w.wal_bytes::bigint,
			b.buffers_clean, b.buffers_alloc
		from pg_stat_database d
		cross join pg_stat_wal w
		cross join pg_stat_bgwriter b
		where d.datname = current_database()
	`).Scan(&counters.Commits, &counters.Rollbacks, &counters.Deadlocks, &counters.BlocksRead,
		&counters.BlocksHit, &counters.RowsReturned, &counters.RowsFetched, &counters.RowsInserted,
		&counters.RowsUpdated, &counters.RowsDeleted, &counters.TempFiles, &counters.TempBytes,
		&counters.WALRecords, &counters.WALBytes, &counters.BuffersClean, &counters.BuffersAllocated)
	if err != nil {
		return Counters{}, fmt.Errorf("capture database counters: %w", err)
	}
	return counters, nil
}

func Delta(before, after Counters) Counters {
	return Counters{
		CollectedAt: after.CollectedAt,
		Commits:     after.Commits - before.Commits, Rollbacks: after.Rollbacks - before.Rollbacks,
		Deadlocks: after.Deadlocks - before.Deadlocks, BlocksRead: after.BlocksRead - before.BlocksRead,
		BlocksHit: after.BlocksHit - before.BlocksHit, RowsReturned: after.RowsReturned - before.RowsReturned,
		RowsFetched: after.RowsFetched - before.RowsFetched, RowsInserted: after.RowsInserted - before.RowsInserted,
		RowsUpdated: after.RowsUpdated - before.RowsUpdated, RowsDeleted: after.RowsDeleted - before.RowsDeleted,
		TempFiles: after.TempFiles - before.TempFiles, TempBytes: after.TempBytes - before.TempBytes,
		WALRecords: after.WALRecords - before.WALRecords, WALBytes: after.WALBytes - before.WALBytes,
		BuffersClean:     after.BuffersClean - before.BuffersClean,
		BuffersAllocated: after.BuffersAllocated - before.BuffersAllocated,
	}
}

func (service *Service) Snapshot(ctx context.Context, sandboxID string) (Snapshot, error) {
	counters, err := service.CaptureCounters(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	instance, err := service.instance(ctx, counters)
	if err != nil {
		return Snapshot{}, err
	}
	locks, err := service.actors.ObserveLocks(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	rates := service.rates(counters)
	snapshot := Snapshot{
		CollectedAt: counters.CollectedAt, PostgreSQLVersion: instance.PostgreSQLVersion,
		SamplingIntervalMS: int64(rates.WindowSeconds * 1000), MeasurementScope: "database",
		Semantics: map[string]string{
			"instance": "current gauges measured at collectedAt",
			"counters": "cumulative PostgreSQL counters since their statistics reset",
			"rates":    "derived from the interval between this and the preceding API snapshot",
			"tables":   "PostgreSQL estimates and cumulative relation statistics",
		},
		Instance: instance, Counters: counters, Rates: rates, Locks: locks,
		SessionStates: make([]StateCount, 0), WaitEvents: make([]WaitEventCount, 0),
		TopQueries: make([]QueryStat, 0), Tables: make([]TableStat, 0), Indexes: make([]IndexStat, 0),
		Functions: make([]FunctionStat, 0), Triggers: make([]TriggerStat, 0), Progress: make([]Progress, 0),
	}
	if sandboxID != "" {
		snapshot.MeasurementScope = "sandbox:" + sandboxID + "+database-counters"
	}
	snapshot.SessionStates, snapshot.WaitEvents = summarizeSessions(locks)
	if snapshot.TopQueries, err = service.topQueries(ctx); err != nil {
		return Snapshot{}, err
	}
	if sandboxID != "" {
		sbx, err := service.sandboxes.Get(ctx, sandboxID)
		if err != nil {
			return Snapshot{}, err
		}
		if snapshot.Tables, err = service.tables(ctx, sbx.SchemaName); err != nil {
			return Snapshot{}, err
		}
		if snapshot.Indexes, err = service.indexes(ctx, sbx.SchemaName); err != nil {
			return Snapshot{}, err
		}
		if snapshot.Functions, err = service.functions(ctx, sbx.SchemaName); err != nil {
			return Snapshot{}, err
		}
		if snapshot.Triggers, err = service.triggers(ctx, sbx.SchemaName); err != nil {
			return Snapshot{}, err
		}
	}
	snapshot.Progress, err = service.progress(ctx)
	return snapshot, err
}

func (service *Service) instance(ctx context.Context, counters Counters) (Instance, error) {
	var instance Instance
	var cacheHit *float64
	err := service.pool.QueryRow(ctx, `
		select current_setting('server_version'),
			extract(epoch from (clock_timestamp() - pg_postmaster_start_time()))::bigint,
			pg_database_size(current_database()),
			count(*) filter (where state = 'active'),
			count(*) filter (where state = 'idle'),
			count(*) filter (where state = 'idle in transaction'),
			count(*) filter (where wait_event is not null and wait_event_type is distinct from 'Client'),
			count(*) filter (where xact_start is not null),
			coalesce(max(extract(epoch from (clock_timestamp() - xact_start)) * 1000) filter (where xact_start is not null), 0)::bigint
		from pg_stat_activity where datname = current_database()
	`).Scan(&instance.PostgreSQLVersion, &instance.UptimeSeconds, &instance.DatabaseSizeBytes,
		&instance.ActiveSessions, &instance.IdleSessions, &instance.IdleInTransaction,
		&instance.WaitingSessions, &instance.ActiveTransactions, &instance.OldestTransactionMillis)
	if err != nil {
		return Instance{}, fmt.Errorf("capture instance gauges: %w", err)
	}
	if counters.BlocksHit+counters.BlocksRead > 0 {
		value := float64(counters.BlocksHit) / float64(counters.BlocksHit+counters.BlocksRead)
		cacheHit = &value
	}
	instance.CacheHitRatio = cacheHit
	if err := service.pool.QueryRow(ctx, `select count(*) from lab_control.experiments where status in ('created', 'running', 'cancelling')`).Scan(&instance.CurrentExperiments); err != nil {
		return Instance{}, fmt.Errorf("count current experiments: %w", err)
	}
	if err := service.pool.QueryRow(ctx, `select count(*) from lab_control.workload_runs where status in ('created', 'warming_up', 'measuring', 'cooling_down', 'cancelling')`).Scan(&instance.CurrentWorkloads); err != nil {
		return Instance{}, fmt.Errorf("count current workloads: %w", err)
	}
	instance.SafetyStatus = "within configured limits"
	return instance, nil
}

func (service *Service) rates(current Counters) Rates {
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.previous == nil {
		service.previous = &current
		return Rates{}
	}
	seconds := current.CollectedAt.Sub(service.previous.CollectedAt).Seconds()
	delta := Delta(*service.previous, current)
	service.previous = &current
	if seconds <= 0 {
		return Rates{}
	}
	return Rates{
		WindowSeconds:      seconds,
		CommitsPerSecond:   float64(delta.Commits) / seconds,
		RollbacksPerSecond: float64(delta.Rollbacks) / seconds,
		RowsPerSecond:      float64(delta.RowsInserted+delta.RowsUpdated+delta.RowsDeleted) / seconds,
		WALBytesPerSecond:  float64(delta.WALBytes) / seconds,
		TempBytesPerSecond: float64(delta.TempBytes) / seconds,
	}
}

func (service *Service) topQueries(ctx context.Context) ([]QueryStat, error) {
	rows, err := service.pool.Query(ctx, `
		select queryid::text, calls, total_exec_time, mean_exec_time, rows,
			shared_blks_hit, shared_blks_read, temp_blks_read, temp_blks_written,
			wal_records, wal_bytes::bigint, left(regexp_replace(query, '\s+', ' ', 'g'), 240)
		from pg_stat_statements where dbid = (select oid from pg_database where datname = current_database())
		order by total_exec_time desc limit 20
	`)
	if err != nil {
		if strings.Contains(err.Error(), "pg_stat_statements must be loaded") || errors.Is(err, pgx.ErrNoRows) {
			return []QueryStat{}, nil
		}
		return nil, fmt.Errorf("inspect top queries: %w", err)
	}
	defer rows.Close()
	items := make([]QueryStat, 0)
	for rows.Next() {
		var item QueryStat
		if err := rows.Scan(&item.QueryID, &item.Calls, &item.TotalExecMS, &item.MeanExecMS, &item.Rows,
			&item.SharedBlockHits, &item.SharedBlockReads, &item.TempBlockReads, &item.TempBlockWrites,
			&item.WALRecords, &item.WALBytes, &item.QueryPreview); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) tables(ctx context.Context, schemaName string) ([]TableStat, error) {
	rows, err := service.pool.Query(ctx, `
		select s.schemaname, s.relname, pg_relation_size(c.oid), pg_indexes_size(c.oid),
			case when c.reltoastrelid = 0 then 0 else pg_total_relation_size(c.reltoastrelid) end,
			pg_total_relation_size(c.oid),
			c.reltuples::bigint, s.n_live_tup, s.n_dead_tup, s.seq_scan, s.idx_scan,
			s.n_tup_ins, s.n_tup_upd, s.n_tup_del, s.n_tup_hot_upd,
			s.last_vacuum, s.last_autovacuum, s.last_analyze, s.last_autoanalyze
		from pg_stat_user_tables s
		join pg_namespace n on n.nspname = s.schemaname
		join pg_class c on c.relnamespace = n.oid and c.relname = s.relname
		where s.schemaname = $1 order by pg_total_relation_size(c.oid) desc
	`, schemaName)
	if err != nil {
		return nil, fmt.Errorf("inspect table statistics: %w", err)
	}
	defer rows.Close()
	items := make([]TableStat, 0)
	for rows.Next() {
		var item TableStat
		if err := rows.Scan(&item.Schema, &item.Name, &item.TableBytes, &item.IndexBytes, &item.ToastBytes, &item.TotalBytes,
			&item.EstimatedRows, &item.LiveRows, &item.DeadRows, &item.SequentialScans,
			&item.IndexScans, &item.RowsInserted, &item.RowsUpdated, &item.RowsDeleted,
			&item.HOTUpdates, &item.LastVacuum, &item.LastAutovacuum, &item.LastAnalyze,
			&item.LastAutoanalyze); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) indexes(ctx context.Context, schemaName string) ([]IndexStat, error) {
	rows, err := service.pool.Query(ctx, `
		select i.schemaname, i.relname, i.indexrelname, pg_get_indexdef(ci.oid),
			pg_relation_size(ci.oid), i.idx_scan, i.idx_tup_read, i.idx_tup_fetch,
			exists (select 1 from pg_constraint con where con.conindid = ci.oid),
			x.indisunique, x.indisprimary, x.indisvalid,
			coalesce(pg_get_expr(x.indpred, x.indrelid), ''),
			coalesce(array_agg(pg_get_indexdef(ci.oid, ord.position, true) order by ord.position)
				filter (where ord.position <= x.indnkeyatts), '{}'),
			coalesce(array_agg(pg_get_indexdef(ci.oid, ord.position, true) order by ord.position)
				filter (where ord.position > x.indnkeyatts), '{}')
		from pg_stat_user_indexes i
		join pg_namespace n on n.nspname = i.schemaname
		join pg_class ci on ci.relnamespace = n.oid and ci.relname = i.indexrelname
		join pg_index x on x.indexrelid = ci.oid
		cross join lateral generate_series(1, x.indnatts) ord(position)
		where i.schemaname = $1
		group by i.schemaname, i.relname, i.indexrelname, ci.oid, i.idx_scan,
			i.idx_tup_read, i.idx_tup_fetch, x.indisunique, x.indisprimary,
			x.indisvalid, x.indpred, x.indrelid, x.indnkeyatts
		order by pg_relation_size(ci.oid) desc
	`, schemaName)
	if err != nil {
		return nil, fmt.Errorf("inspect index statistics: %w", err)
	}
	defer rows.Close()
	items := make([]IndexStat, 0)
	for rows.Next() {
		var item IndexStat
		if err := rows.Scan(&item.Schema, &item.Table, &item.Name, &item.Definition, &item.SizeBytes,
			&item.Scans, &item.TuplesRead, &item.TuplesFetched, &item.ConstraintOwned,
			&item.Unique, &item.Primary, &item.Valid, &item.Predicate, &item.KeyColumns, &item.IncludedColumns); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func summarizeSessions(snapshot actor.LockSnapshot) ([]StateCount, []WaitEventCount) {
	stateCounts := make(map[string]int)
	waitCounts := make(map[string]int)
	for _, session := range snapshot.Sessions {
		state := session.State
		if session.WaitEvent != "" && session.WaitEventType != "Client" {
			state = "waiting"
		}
		if state == "" {
			state = "other"
		}
		stateCounts[state]++
		if session.WaitEvent != "" {
			waitCounts[session.WaitEventType+"\x00"+session.WaitEvent]++
		}
	}
	states := make([]StateCount, 0, len(stateCounts))
	for state, count := range stateCounts {
		states = append(states, StateCount{State: state, Count: count})
	}
	sort.Slice(states, func(i, j int) bool { return states[i].State < states[j].State })
	waits := make([]WaitEventCount, 0, len(waitCounts))
	for key, count := range waitCounts {
		parts := strings.SplitN(key, "\x00", 2)
		waits = append(waits, WaitEventCount{Type: parts[0], Event: parts[1], Count: count})
	}
	sort.Slice(waits, func(i, j int) bool {
		if waits[i].Type == waits[j].Type {
			return waits[i].Event < waits[j].Event
		}
		return waits[i].Type < waits[j].Type
	})
	return states, waits
}

func (service *Service) functions(ctx context.Context, schemaName string) ([]FunctionStat, error) {
	rows, err := service.pool.Query(ctx, `
		select n.nspname, p.proname, pg_get_function_arguments(p.oid), pg_get_function_result(p.oid),
			l.lanname,
			case p.provolatile when 'i' then 'immutable' when 's' then 'stable' else 'volatile' end,
			case p.proparallel when 's' then 'safe' when 'r' then 'restricted' else 'unsafe' end,
			p.prosecdef, pg_get_userbyid(p.proowner), p.prosrc,
			coalesce(s.calls, 0), coalesce(s.total_time, 0), coalesce(s.self_time, 0)
		from pg_proc p
		join pg_namespace n on n.oid = p.pronamespace
		join pg_language l on l.oid = p.prolang
		left join pg_stat_user_functions s on s.funcid = p.oid
		where n.nspname = $1 order by p.proname, pg_get_function_arguments(p.oid)
	`, schemaName)
	if err != nil {
		return nil, fmt.Errorf("inspect functions: %w", err)
	}
	defer rows.Close()
	items := make([]FunctionStat, 0)
	for rows.Next() {
		var item FunctionStat
		if err := rows.Scan(&item.Schema, &item.Name, &item.Arguments, &item.Result, &item.Language,
			&item.Volatility, &item.ParallelSafety, &item.SecurityDefiner, &item.Owner, &item.Source,
			&item.Calls, &item.TotalTimeMS, &item.SelfTimeMS); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) triggers(ctx context.Context, schemaName string) ([]TriggerStat, error) {
	rows, err := service.pool.Query(ctx, `
		select n.nspname, c.relname, t.tgname,
			case t.tgenabled when 'O' then 'enabled' when 'D' then 'disabled' when 'R' then 'replica' else 'always' end,
			pn.nspname || '.' || p.proname,
			pg_get_triggerdef(t.oid, true)
		from pg_trigger t
		join pg_class c on c.oid = t.tgrelid
		join pg_namespace n on n.oid = c.relnamespace
		join pg_proc p on p.oid = t.tgfoid
		join pg_namespace pn on pn.oid = p.pronamespace
		where n.nspname = $1 and not t.tgisinternal
		order by c.relname, t.tgname
	`, schemaName)
	if err != nil {
		return nil, fmt.Errorf("inspect triggers: %w", err)
	}
	defer rows.Close()
	items := make([]TriggerStat, 0)
	for rows.Next() {
		var item TriggerStat
		if err := rows.Scan(&item.Schema, &item.Table, &item.Name, &item.Enabled, &item.Function, &item.Definition); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (service *Service) progress(ctx context.Context) ([]Progress, error) {
	rows, err := service.pool.Query(ctx, `
		select pid, 'create_index', coalesce(index_relid::regclass::text, relid::regclass::text), phase,
			blocks_done, blocks_total from pg_stat_progress_create_index
		union all
		select pid, 'vacuum', relid::regclass::text, phase, heap_blks_scanned, heap_blks_total
		from pg_stat_progress_vacuum
		union all
		select pid, 'analyze', relid::regclass::text, phase, sample_blks_scanned, sample_blks_total
		from pg_stat_progress_analyze
	`)
	if err != nil {
		return nil, fmt.Errorf("inspect maintenance progress: %w", err)
	}
	defer rows.Close()
	items := make([]Progress, 0)
	for rows.Next() {
		var item Progress
		if err := rows.Scan(&item.PID, &item.Kind, &item.Relation, &item.Phase, &item.Completed, &item.Total); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
