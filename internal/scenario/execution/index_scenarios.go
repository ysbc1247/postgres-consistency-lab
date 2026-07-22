package execution

import (
	"context"
	"fmt"
	"time"
)

func (runner *suite) runCompositeIndex(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"wrong_column_order", "tenant_time_order"} {
		if err := runner.reset(ctx, []string{"scenario_order_feed"},
			`create table scenario_order_feed (id bigint primary key, tenant_id int not null, created_at timestamptz not null, amount int not null)`,
			`insert into scenario_order_feed
			 select g, (g % 100) + 1, timestamptz '2025-01-01' + (g || ' seconds')::interval, g % 10000
			 from generate_series(1, 30000) g`); err != nil {
			return result, err
		}
		started := time.Now()
		conn, err := runner.connection(ctx)
		if err != nil {
			return result, err
		}
		indexName := "scenario_order_feed_wrong_idx"
		definition := `(created_at desc, tenant_id)`
		if strategy == "tenant_time_order" {
			indexName = "scenario_order_feed_tenant_time_idx"
			definition = `(tenant_id, created_at desc)`
		}
		if _, err = conn.Exec(ctx, "create index "+indexName+" on scenario_order_feed "+definition); err == nil {
			_, err = conn.Exec(ctx, `analyze scenario_order_feed`)
		}
		var plan map[string]any
		if err == nil {
			plan, err = explain(ctx, conn, `select id, created_at, amount from scenario_order_feed where tenant_id = $1 order by created_at desc limit 50`, 7)
		}
		var indexBytes int64
		if err == nil {
			err = conn.QueryRow(ctx, `select pg_relation_size($1::regclass)`, indexName).Scan(&indexBytes)
		}
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		indexes := stringSlice(plan["indexes"])
		holds := containsString(indexes, "scenario_order_feed_tenant_time_idx")
		expected := strategy == "tenant_time_order"
		result = append(result, comparison(strategy, expected, holds, started,
			fmt.Sprintf("planner indexes: %v", indexes), map[string]any{"indexBytes": indexBytes},
			map[string]any{"plan": plan, "query": "tenant filter ordered by newest"}, nil))
	}
	return result, nil
}

func (runner *suite) runPartialIndex(ctx context.Context) ([]Comparison, error) {
	if err := runner.reset(ctx, []string{"scenario_status_history"},
		`create table scenario_status_history (id bigint primary key, tenant_id int not null, status text not null, created_at timestamptz not null, payload text not null)`,
		`insert into scenario_status_history
		 select g, (g % 50) + 1, case when g % 20 = 0 then 'pending' else 'completed' end,
			timestamptz '2025-01-01' + (g || ' seconds')::interval, repeat('x', 80)
		 from generate_series(1, 40000) g`); err != nil {
		return nil, err
	}
	conn, err := runner.connection(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseConnection(conn)
	if _, err := conn.Exec(ctx, `analyze scenario_status_history`); err != nil {
		return nil, err
	}

	startedFull := time.Now()
	if _, err := conn.Exec(ctx, `create index scenario_status_full_idx on scenario_status_history (status, tenant_id, created_at desc)`); err != nil {
		return nil, err
	}
	fullPlan, err := explain(ctx, conn, `select id, created_at from scenario_status_history where status = 'pending' and tenant_id = $1 order by created_at desc limit 50`, 7)
	if err != nil {
		return nil, err
	}
	var fullBytes int64
	if err := conn.QueryRow(ctx, `select pg_relation_size('scenario_status_full_idx'::regclass)`).Scan(&fullBytes); err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, `drop index scenario_status_full_idx`); err != nil {
		return nil, err
	}
	full := comparison("full_status_index", false, false, startedFull,
		fmt.Sprintf("full index occupied %d bytes", fullBytes), map[string]any{"indexBytes": fullBytes},
		map[string]any{"plan": fullPlan, "predicateRowsPercent": 5}, nil)

	startedPartial := time.Now()
	if _, err := conn.Exec(ctx, `create index scenario_status_pending_idx on scenario_status_history (tenant_id, created_at desc) where status = 'pending'`); err != nil {
		return nil, err
	}
	partialPlan, err := explain(ctx, conn, `select id, created_at from scenario_status_history where status = 'pending' and tenant_id = $1 order by created_at desc limit 50`, 7)
	if err != nil {
		return nil, err
	}
	var partialBytes int64
	if err := conn.QueryRow(ctx, `select pg_relation_size('scenario_status_pending_idx'::regclass)`).Scan(&partialBytes); err != nil {
		return nil, err
	}
	indexes := stringSlice(partialPlan["indexes"])
	holds := partialBytes < fullBytes && containsString(indexes, "scenario_status_pending_idx")
	partial := comparison("partial_pending_index", true, holds, startedPartial,
		fmt.Sprintf("partial index occupied %d bytes versus %d", partialBytes, fullBytes),
		map[string]any{"indexBytes": partialBytes, "fullIndexBytes": fullBytes, "savedBytes": fullBytes - partialBytes},
		map[string]any{"plan": partialPlan, "predicate": "status = 'pending'"}, nil)
	full.InvariantHolds = fullBytes <= partialBytes
	full.ExpectationMet = full.ExpectedInvariantHolds == full.InvariantHolds
	full.Metrics["partialIndexBytes"] = partialBytes
	return []Comparison{full, partial}, nil
}

func (runner *suite) runCoveringIndex(ctx context.Context) ([]Comparison, error) {
	if err := runner.reset(ctx, []string{"scenario_cover_feed"},
		`create table scenario_cover_feed (id bigint primary key, tenant_id int not null, created_at timestamptz not null, amount int not null, payload text not null)`,
		`insert into scenario_cover_feed
		 select g, (g % 100) + 1, timestamptz '2025-01-01' + (g || ' seconds')::interval, g % 10000, repeat('x', 80)
		 from generate_series(1, 30000) g`); err != nil {
		return nil, err
	}
	conn, err := runner.connection(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseConnection(conn)
	if _, err := conn.Exec(ctx, `vacuum (analyze) scenario_cover_feed`); err != nil {
		return nil, err
	}

	startedNonCovering := time.Now()
	if _, err := conn.Exec(ctx, `create index scenario_cover_noncovering_idx on scenario_cover_feed (tenant_id, created_at desc)`); err != nil {
		return nil, err
	}
	nonCoveringPlan, err := explain(ctx, conn, `select created_at, amount from scenario_cover_feed where tenant_id = $1 order by created_at desc limit 100`, 7)
	if err != nil {
		return nil, err
	}
	nonNodes := stringSlice(nonCoveringPlan["nodes"])
	nonCovering := comparison("non_covering_index", false, containsString(nonNodes, "Index Only Scan"), startedNonCovering,
		fmt.Sprintf("plan nodes: %v", nonNodes), map[string]any{}, map[string]any{"plan": nonCoveringPlan}, nil)
	if _, err := conn.Exec(ctx, `drop index scenario_cover_noncovering_idx`); err != nil {
		return nil, err
	}

	startedCovering := time.Now()
	if _, err := conn.Exec(ctx, `create index scenario_cover_include_idx on scenario_cover_feed (tenant_id, created_at desc) include (amount)`); err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, `vacuum (analyze) scenario_cover_feed`); err != nil {
		return nil, err
	}
	coveringPlan, err := explain(ctx, conn, `select created_at, amount from scenario_cover_feed where tenant_id = $1 order by created_at desc limit 100`, 7)
	if err != nil {
		return nil, err
	}
	coverNodes := stringSlice(coveringPlan["nodes"])
	holds := containsString(coverNodes, "Index Only Scan")
	covering := comparison("covering_include_index", true, holds, startedCovering,
		fmt.Sprintf("plan nodes: %v", coverNodes), map[string]any{}, map[string]any{"plan": coveringPlan}, nil)
	return []Comparison{nonCovering, covering}, nil
}

func (runner *suite) runWriteAmplification(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	var baselineWAL int64
	for _, strategy := range []string{"minimal_indexes", "five_secondary_indexes"} {
		if err := runner.reset(ctx, []string{"scenario_write_amp"},
			`create table scenario_write_amp (id bigint primary key, tenant_id int not null, status text not null, category int not null, updated_at timestamptz not null, payload text not null)`); err != nil {
			return result, err
		}
		conn, err := runner.connection(ctx)
		if err != nil {
			return result, err
		}
		if strategy == "five_secondary_indexes" {
			indexes := []string{
				`create index scenario_write_amp_tenant_idx on scenario_write_amp (tenant_id)`,
				`create index scenario_write_amp_status_idx on scenario_write_amp (status)`,
				`create index scenario_write_amp_category_idx on scenario_write_amp (category)`,
				`create index scenario_write_amp_updated_idx on scenario_write_amp (updated_at)`,
				`create index scenario_write_amp_tenant_status_idx on scenario_write_amp (tenant_id, status)`,
			}
			for _, statement := range indexes {
				if _, err := conn.Exec(ctx, statement); err != nil {
					releaseConnection(conn)
					return result, err
				}
			}
		}
		var startLSN string
		if err := runner.pool.QueryRow(ctx, `select pg_current_wal_insert_lsn()::text`).Scan(&startLSN); err != nil {
			releaseConnection(conn)
			return result, err
		}
		started := time.Now()
		_, err = conn.Exec(ctx, `insert into scenario_write_amp
			select g, (g % 100) + 1, case when g % 10 = 0 then 'pending' else 'complete' end,
				g % 50, clock_timestamp(), repeat('x', 100)
			from generate_series(1, 5000) g`)
		duration := time.Since(started)
		var walBytes, indexBytes int64
		if err == nil {
			err = runner.pool.QueryRow(ctx, `select pg_wal_lsn_diff(pg_current_wal_insert_lsn(), $1::pg_lsn)::bigint`, startLSN).Scan(&walBytes)
		}
		if err == nil {
			err = conn.QueryRow(ctx, `select coalesce(sum(pg_relation_size(indexrelid)), 0)::bigint from pg_index where indrelid = 'scenario_write_amp'::regclass`).Scan(&indexBytes)
		}
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		if strategy == "minimal_indexes" {
			baselineWAL = walBytes
		}
		expected := strategy == "minimal_indexes"
		holds := strategy == "minimal_indexes" || walBytes <= baselineWAL
		result = append(result, Comparison{
			Strategy: strategy, ExpectedInvariantHolds: expected, InvariantHolds: holds,
			ExpectationMet: expected == holds,
			Summary:        fmt.Sprintf("5,000 inserts generated %d WAL bytes and %d index bytes", walBytes, indexBytes),
			DurationMS:     float64(duration) / float64(time.Millisecond),
			Metrics:        map[string]any{"rowsInserted": 5000, "walBytes": walBytes, "indexBytes": indexBytes, "baselineWALBytes": baselineWAL},
			Evidence:       map[string]any{"secondaryIndexCount": map[bool]int{true: 5, false: 0}[strategy == "five_secondary_indexes"]},
			SQLStates:      map[string]int{},
		})
	}
	return result, nil
}
