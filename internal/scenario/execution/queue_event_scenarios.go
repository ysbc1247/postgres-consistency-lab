package execution

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (runner *suite) runDoubleClaim(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"broken_unlocked_select", "skip_locked_claim"} {
		if err := runner.reset(ctx, []string{"scenario_jobs", "scenario_claim_history"},
			`create table scenario_jobs (id int primary key, state text not null, owner text)`,
			`create table scenario_claim_history (id bigserial primary key, job_id int not null, worker text not null)`,
			`insert into scenario_jobs values (1, 'ready', null)`); err != nil {
			return result, err
		}
		started := time.Now()
		ready := make(chan struct{}, 2)
		release := make(chan struct{})
		results := make(chan concurrentResult, 2)
		for workerID := 1; workerID <= 2; workerID++ {
			go func(id int) {
				conn, tx, err := runner.begin(ctx, pgx.ReadCommitted)
				if err != nil {
					_ = sendSignal(ctx, ready)
					results <- concurrentResult{err: err}
					return
				}
				var jobID int
				query := `select id from scenario_jobs where state = 'ready' order by id limit 1`
				if strategy == "skip_locked_claim" {
					query += ` for update skip locked`
				}
				err = tx.QueryRow(ctx, query).Scan(&jobID)
				if err == pgx.ErrNoRows {
					err = nil
					jobID = 0
				}
				_ = sendSignal(ctx, ready)
				if err == nil {
					err = waitSignal(ctx, release)
				}
				if err == nil && jobID != 0 {
					_, err = tx.Exec(ctx, `update scenario_jobs set state = 'processing', owner = $2 where id = $1`, jobID, fmt.Sprintf("worker-%d", id))
				}
				if err == nil && jobID != 0 {
					_, err = tx.Exec(ctx, `insert into scenario_claim_history (job_id, worker) values ($1, $2)`, jobID, fmt.Sprintf("worker-%d", id))
				}
				if err == nil {
					err = tx.Commit(ctx)
				}
				_ = finishTx(context.Background(), conn, tx, false)
				results <- concurrentResult{committed: err == nil, err: err}
			}(workerID)
		}
		for range 2 {
			if err := waitSignal(ctx, ready); err != nil {
				return result, err
			}
		}
		close(release)
		for range 2 {
			if actor := <-results; actor.err != nil {
				return result, actor.err
			}
		}
		conn, err := runner.connection(ctx)
		if err != nil {
			return result, err
		}
		var claims int
		err = conn.QueryRow(ctx, `select count(*) from scenario_claim_history`).Scan(&claims)
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		expected := strategy == "skip_locked_claim"
		result = append(result, comparison(strategy, expected, claims == 1, started,
			fmt.Sprintf("one ready job produced %d claim records", claims), map[string]any{"jobs": 1, "claims": claims},
			map[string]any{"barrier": "both workers selected before claim persistence"}, nil))
	}
	return result, nil
}

func (runner *suite) runSkipLocked(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"blocking_for_update", "for_update_skip_locked"} {
		if err := runner.reset(ctx, []string{"scenario_skip_jobs"},
			`create table scenario_skip_jobs (id int primary key, state text not null, owner text)`,
			`insert into scenario_skip_jobs values (1, 'ready', null), (2, 'ready', null)`); err != nil {
			return result, err
		}
		started := time.Now()
		connA, txA, err := runner.begin(ctx, pgx.ReadCommitted)
		if err != nil {
			return result, err
		}
		var heldJob int
		if err := txA.QueryRow(ctx, `select id from scenario_skip_jobs where state = 'ready' order by id limit 1 for update`).Scan(&heldJob); err != nil {
			_ = finishTx(context.Background(), connA, txA, false)
			return result, err
		}
		connB, txB, err := runner.begin(ctx, pgx.ReadCommitted)
		if err != nil {
			_ = finishTx(context.Background(), connA, txA, false)
			return result, err
		}
		if _, err := txB.Exec(ctx, `set local lock_timeout = '200ms'`); err != nil {
			_ = finishTx(context.Background(), connA, txA, false)
			_ = finishTx(context.Background(), connB, txB, false)
			return result, err
		}
		query := `select id from scenario_skip_jobs where state = 'ready' order by id limit 1 for update`
		if strategy == "for_update_skip_locked" {
			query += ` skip locked`
		}
		var claimedJob int
		err = txB.QueryRow(ctx, query).Scan(&claimedJob)
		states := map[string]int{}
		if state := sqlState(err); state != "" {
			states[state]++
		}
		if err == nil {
			_, err = txB.Exec(ctx, `update scenario_skip_jobs set state = 'processing', owner = 'worker-b' where id = $1`, claimedJob)
		}
		if err == nil {
			err = finishTx(ctx, connB, txB, true)
		} else {
			_ = finishTx(context.Background(), connB, txB, false)
		}
		_ = finishTx(context.Background(), connA, txA, false)
		if err != nil && sqlState(err) != "55P03" && states["55P03"] == 0 {
			return result, err
		}
		expected := strategy == "for_update_skip_locked"
		holds := claimedJob == 2
		result = append(result, comparison(strategy, expected, holds, started,
			fmt.Sprintf("worker A held job %d; worker B claimed job %d", heldJob, claimedJob),
			map[string]any{"heldJob": heldJob, "secondWorkerJob": claimedJob},
			map[string]any{"secondWorkerProgressed": claimedJob != 0}, states))
	}
	return result, nil
}

func (runner *suite) runStuckLease(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"broken_ready_only", "expired_lease_recovery"} {
		if err := runner.reset(ctx, []string{"scenario_lease_jobs"},
			`create table scenario_lease_jobs (id int primary key, state text not null, owner text, lease_token text, leased_until timestamptz)`,
			`insert into scenario_lease_jobs values (1, 'leased', 'dead-worker', 'old-token', clock_timestamp() - interval '1 minute')`); err != nil {
			return result, err
		}
		started := time.Now()
		conn, err := runner.connection(ctx)
		if err != nil {
			return result, err
		}
		var jobID int
		if strategy == "broken_ready_only" {
			err = conn.QueryRow(ctx, `select id from scenario_lease_jobs where state = 'ready' order by id limit 1`).Scan(&jobID)
			if err == pgx.ErrNoRows {
				err = nil
				jobID = 0
			}
		} else {
			err = conn.QueryRow(ctx, `update scenario_lease_jobs set state = 'leased', owner = 'recovery-worker',
				lease_token = 'new-token', leased_until = clock_timestamp() + interval '30 seconds'
				where id = (select id from scenario_lease_jobs where state = 'ready' or leased_until < clock_timestamp()
					order by id for update skip locked limit 1) returning id`).Scan(&jobID)
		}
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		expected := strategy == "expired_lease_recovery"
		result = append(result, comparison(strategy, expected, jobID == 1, started,
			fmt.Sprintf("expired leased job recovery returned id %d", jobID), map[string]any{"claimedJob": jobID},
			map[string]any{"oldLeaseExpired": true, "newLeaseToken": strategy == "expired_lease_recovery"}, nil))
	}
	return result, nil
}

func (runner *suite) runMissingEvent(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"commit_then_publish", "transactional_outbox"} {
		if err := runner.reset(ctx, []string{"scenario_business", "scenario_outbox"},
			`create table scenario_business (id int primary key, state text not null)`,
			`create table scenario_outbox (id bigserial primary key, aggregate_id int not null, payload jsonb not null)`); err != nil {
			return result, err
		}
		started := time.Now()
		conn, tx, err := runner.begin(ctx, pgx.ReadCommitted)
		if err != nil {
			return result, err
		}
		_, err = tx.Exec(ctx, `insert into scenario_business values (1, 'confirmed')`)
		if err == nil && strategy == "transactional_outbox" {
			_, err = tx.Exec(ctx, `insert into scenario_outbox (aggregate_id, payload) values (1, '{"state":"confirmed"}')`)
		}
		if err == nil {
			err = finishTx(ctx, conn, tx, true)
		} else {
			_ = finishTx(context.Background(), conn, tx, false)
		}
		if err != nil {
			return result, err
		}
		conn, err = runner.connection(ctx)
		if err != nil {
			return result, err
		}
		var businessRows, outboxRows int
		err = conn.QueryRow(ctx, `select (select count(*) from scenario_business), (select count(*) from scenario_outbox)`).Scan(&businessRows, &outboxRows)
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		expected := strategy == "transactional_outbox"
		holds := businessRows == outboxRows
		result = append(result, comparison(strategy, expected, holds, started,
			fmt.Sprintf("%d business rows and %d publishable outbox rows", businessRows, outboxRows),
			map[string]any{"businessRows": businessRows, "outboxRows": outboxRows},
			map[string]any{"simulatedProcessPublishFailure": strategy == "commit_then_publish"}, nil))
	}
	return result, nil
}

func (runner *suite) runTransactionalOutbox(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"split_transactions", "same_transaction"} {
		if err := runner.reset(ctx, []string{"scenario_orders", "scenario_order_outbox"},
			`create table scenario_orders (id int primary key, state text not null)`,
			`create table scenario_order_outbox (id bigserial primary key, order_id int not null, payload jsonb not null)`); err != nil {
			return result, err
		}
		started := time.Now()
		conn, tx, err := runner.begin(ctx, pgx.ReadCommitted)
		if err != nil {
			return result, err
		}
		_, err = tx.Exec(ctx, `insert into scenario_orders values (1, 'placed')`)
		if strategy == "same_transaction" && err == nil {
			_, err = tx.Exec(ctx, `insert into scenario_order_outbox (order_id, payload) values (1, '{"state":"placed"}')`)
		}
		if err == nil {
			err = finishTx(ctx, conn, tx, true)
		} else {
			_ = finishTx(context.Background(), conn, tx, false)
		}
		if err != nil {
			return result, err
		}
		if strategy == "split_transactions" {
			conn, tx, err = runner.begin(ctx, pgx.ReadCommitted)
			if err != nil {
				return result, err
			}
			_, err = tx.Exec(ctx, `insert into scenario_order_outbox (order_id, payload) values (1, '{"state":"placed"}')`)
			_ = finishTx(context.Background(), conn, tx, false) // simulated publisher crash
			if err != nil {
				return result, err
			}
		}
		conn, err = runner.connection(ctx)
		if err != nil {
			return result, err
		}
		var orders, events int
		err = conn.QueryRow(ctx, `select (select count(*) from scenario_orders), (select count(*) from scenario_order_outbox)`).Scan(&orders, &events)
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		expected := strategy == "same_transaction"
		result = append(result, comparison(strategy, expected, orders == events, started,
			fmt.Sprintf("%d committed orders and %d outbox events", orders, events),
			map[string]any{"orders": orders, "outboxEvents": events},
			map[string]any{"simulatedPublisherRollback": strategy == "split_transactions"}, nil))
	}
	return result, nil
}

func (runner *suite) runIdempotentConsumer(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"broken_at_least_once", "idempotent_consumer_ledger"} {
		if err := runner.reset(ctx, []string{"scenario_consumer_ledger", "scenario_consumer_effects"},
			`create table scenario_consumer_ledger (event_id text primary key)`,
			`create table scenario_consumer_effects (id bigserial primary key, event_id text not null)`); err != nil {
			return result, err
		}
		started := time.Now()
		conn, err := runner.connection(ctx)
		if err != nil {
			return result, err
		}
		for delivery := 0; delivery < 2; delivery++ {
			if strategy == "broken_at_least_once" {
				_, err = conn.Exec(ctx, `insert into scenario_consumer_effects (event_id) values ('evt-1')`)
			} else {
				var eventID string
				err = conn.QueryRow(ctx, `insert into scenario_consumer_ledger values ('evt-1') on conflict do nothing returning event_id`).Scan(&eventID)
				if err == pgx.ErrNoRows {
					err = nil
				} else if err == nil {
					_, err = conn.Exec(ctx, `insert into scenario_consumer_effects (event_id) values ('evt-1')`)
				}
			}
			if err != nil {
				releaseConnection(conn)
				return result, err
			}
		}
		var effects, ledger int
		err = conn.QueryRow(ctx, `select (select count(*) from scenario_consumer_effects), (select count(*) from scenario_consumer_ledger)`).Scan(&effects, &ledger)
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		expected := strategy == "idempotent_consumer_ledger"
		result = append(result, comparison(strategy, expected, effects == 1, started,
			fmt.Sprintf("two deliveries produced %d side effects", effects),
			map[string]any{"deliveries": 2, "sideEffects": effects, "ledgerRows": ledger},
			map[string]any{"eventID": "evt-1"}, nil))
	}
	return result, nil
}
