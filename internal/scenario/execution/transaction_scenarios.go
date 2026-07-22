package execution

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type concurrentResult struct {
	committed bool
	retries   int
	sqlstate  string
	err       error
}

func (runner *suite) runLostUpdate(ctx context.Context) ([]Comparison, error) {
	strategies := []string{"broken", "atomic", "optimistic_version", "select_for_update", "serializable_retry"}
	result := make([]Comparison, 0, len(strategies))
	for _, strategy := range strategies {
		if err := runner.reset(ctx, []string{"scenario_accounts"}, `create table scenario_accounts (
			id bigint primary key, balance bigint not null, version bigint not null default 0
		)`, `insert into scenario_accounts values (1, 100, 0)`); err != nil {
			return result, err
		}
		started := time.Now()
		committed, retries, states, err := runner.runBalanceActors(ctx, strategy, 2)
		if err != nil {
			return result, err
		}
		conn, err := runner.connection(ctx)
		if err != nil {
			return result, err
		}
		var balance int
		err = conn.QueryRow(ctx, `select balance from scenario_accounts where id = 1`).Scan(&balance)
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		expectedHolds := strategy != "broken"
		holds := committed == 2 && balance == 120
		item := comparison(strategy, expectedHolds, holds, started,
			fmt.Sprintf("%d committed increments produced balance %d", committed, balance),
			map[string]any{"committedActors": committed, "finalBalance": balance, "expectedBalance": 120},
			map[string]any{"barrier": "both actors observed the pre-update state before release"}, states)
		item.Retries = retries
		result = append(result, item)
	}
	return result, nil
}

func (runner *suite) runBalanceActors(ctx context.Context, strategy string, actorCount int) (int, int, map[string]int, error) {
	ready := make(chan struct{}, actorCount)
	release := make(chan struct{})
	results := make(chan concurrentResult, actorCount)
	for range actorCount {
		go func() {
			var result concurrentResult
			switch strategy {
			case "broken":
				result = runner.balanceBroken(ctx, ready, release)
			case "atomic":
				result = runner.balanceAtomic(ctx, ready, release)
			case "optimistic_version":
				result = runner.balanceOptimistic(ctx, ready, release)
			case "select_for_update":
				result = runner.balanceRowLock(ctx, ready, release)
			case "serializable_retry":
				result = runner.balanceSerializable(ctx, ready, release)
			default:
				result.err = fmt.Errorf("unknown balance strategy %s", strategy)
			}
			results <- result
		}()
	}
	for range actorCount {
		if err := waitSignal(ctx, ready); err != nil {
			return 0, 0, nil, err
		}
	}
	close(release)
	committed, retries := 0, 0
	states := make(map[string]int)
	for range actorCount {
		result := <-results
		if result.err != nil {
			return 0, 0, states, result.err
		}
		if result.committed {
			committed++
		}
		retries += result.retries
		if result.sqlstate != "" {
			states[result.sqlstate]++
		}
	}
	return committed, retries, states, nil
}

func (runner *suite) balanceBroken(ctx context.Context, ready chan<- struct{}, release <-chan struct{}) concurrentResult {
	conn, tx, err := runner.begin(ctx, pgx.ReadCommitted)
	if err != nil {
		_ = sendSignal(ctx, ready)
		return concurrentResult{err: err}
	}
	defer finishTx(context.Background(), conn, tx, false) //nolint:errcheck
	var balance int
	if err := tx.QueryRow(ctx, `select balance from scenario_accounts where id = 1`).Scan(&balance); err != nil {
		_ = sendSignal(ctx, ready)
		return concurrentResult{err: err}
	}
	_ = sendSignal(ctx, ready)
	if err := waitSignal(ctx, release); err != nil {
		return concurrentResult{err: err}
	}
	if _, err := tx.Exec(ctx, `update scenario_accounts set balance = $1 where id = 1`, balance+10); err != nil {
		return concurrentResult{err: err}
	}
	err = tx.Commit(ctx)
	if err == nil {
		tx = nil
	}
	return concurrentResult{committed: err == nil, err: err}
}

func (runner *suite) balanceAtomic(ctx context.Context, ready chan<- struct{}, release <-chan struct{}) concurrentResult {
	conn, tx, err := runner.begin(ctx, pgx.ReadCommitted)
	if err != nil {
		_ = sendSignal(ctx, ready)
		return concurrentResult{err: err}
	}
	defer finishTx(context.Background(), conn, tx, false) //nolint:errcheck
	_ = sendSignal(ctx, ready)
	if err := waitSignal(ctx, release); err != nil {
		return concurrentResult{err: err}
	}
	if _, err := tx.Exec(ctx, `update scenario_accounts set balance = balance + 10 where id = 1`); err != nil {
		return concurrentResult{err: err}
	}
	err = tx.Commit(ctx)
	if err == nil {
		tx = nil
	}
	return concurrentResult{committed: err == nil, err: err}
}

func (runner *suite) balanceOptimistic(ctx context.Context, ready chan<- struct{}, release <-chan struct{}) concurrentResult {
	conn, tx, err := runner.begin(ctx, pgx.ReadCommitted)
	if err != nil {
		_ = sendSignal(ctx, ready)
		return concurrentResult{err: err}
	}
	var balance, version int
	if err := tx.QueryRow(ctx, `select balance, version from scenario_accounts where id = 1`).Scan(&balance, &version); err != nil {
		_ = sendSignal(ctx, ready)
		_ = finishTx(context.Background(), conn, tx, false)
		return concurrentResult{err: err}
	}
	_ = sendSignal(ctx, ready)
	if err := waitSignal(ctx, release); err != nil {
		_ = finishTx(context.Background(), conn, tx, false)
		return concurrentResult{err: err}
	}
	tag, err := tx.Exec(ctx, `update scenario_accounts set balance = $1, version = version + 1 where id = 1 and version = $2`, balance+10, version)
	if err != nil {
		_ = finishTx(context.Background(), conn, tx, false)
		return concurrentResult{err: err}
	}
	if tag.RowsAffected() == 1 {
		err = finishTx(ctx, conn, tx, true)
		return concurrentResult{committed: err == nil, err: err}
	}
	_ = finishTx(context.Background(), conn, tx, false)
	conn, tx, err = runner.begin(ctx, pgx.ReadCommitted)
	if err != nil {
		return concurrentResult{err: err}
	}
	tag, err = tx.Exec(ctx, `update scenario_accounts set balance = balance + 10, version = version + 1 where id = 1`)
	if err == nil && tag.RowsAffected() == 1 {
		err = finishTx(ctx, conn, tx, true)
	} else {
		_ = finishTx(context.Background(), conn, tx, false)
	}
	return concurrentResult{committed: err == nil, retries: 1, err: err}
}

func (runner *suite) balanceRowLock(ctx context.Context, ready chan<- struct{}, release <-chan struct{}) concurrentResult {
	conn, tx, err := runner.begin(ctx, pgx.ReadCommitted)
	if err != nil {
		_ = sendSignal(ctx, ready)
		return concurrentResult{err: err}
	}
	defer finishTx(context.Background(), conn, tx, false) //nolint:errcheck
	_ = sendSignal(ctx, ready)
	if err := waitSignal(ctx, release); err != nil {
		return concurrentResult{err: err}
	}
	var balance int
	if err := tx.QueryRow(ctx, `select balance from scenario_accounts where id = 1 for update`).Scan(&balance); err != nil {
		return concurrentResult{err: err}
	}
	if _, err := tx.Exec(ctx, `update scenario_accounts set balance = $1 where id = 1`, balance+10); err != nil {
		return concurrentResult{err: err}
	}
	err = tx.Commit(ctx)
	if err == nil {
		tx = nil
	}
	return concurrentResult{committed: err == nil, err: err}
}

func (runner *suite) balanceSerializable(ctx context.Context, ready chan<- struct{}, release <-chan struct{}) concurrentResult {
	conn, tx, err := runner.begin(ctx, pgx.Serializable)
	if err != nil {
		_ = sendSignal(ctx, ready)
		return concurrentResult{err: err}
	}
	var balance int
	if err := tx.QueryRow(ctx, `select balance from scenario_accounts where id = 1`).Scan(&balance); err != nil {
		_ = sendSignal(ctx, ready)
		_ = finishTx(context.Background(), conn, tx, false)
		return concurrentResult{err: err}
	}
	_ = sendSignal(ctx, ready)
	if err := waitSignal(ctx, release); err != nil {
		_ = finishTx(context.Background(), conn, tx, false)
		return concurrentResult{err: err}
	}
	_, err = tx.Exec(ctx, `update scenario_accounts set balance = $1 where id = 1`, balance+10)
	if err == nil {
		err = tx.Commit(ctx)
	}
	state := sqlState(err)
	_ = finishTx(context.Background(), conn, tx, false)
	if state != "40001" {
		return concurrentResult{committed: err == nil, err: err}
	}
	conn, tx, err = runner.begin(ctx, pgx.Serializable)
	if err != nil {
		return concurrentResult{err: err}
	}
	_, err = tx.Exec(ctx, `update scenario_accounts set balance = balance + 10 where id = 1`)
	if err == nil {
		err = finishTx(ctx, conn, tx, true)
	} else {
		_ = finishTx(context.Background(), conn, tx, false)
	}
	return concurrentResult{committed: err == nil, retries: 1, sqlstate: state, err: err}
}

func (runner *suite) runWriteSkew(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"broken_repeatable_read", "serializable_retry"} {
		if err := runner.reset(ctx, []string{"scenario_doctors"},
			`create table scenario_doctors (id int primary key, on_call boolean not null)`,
			`insert into scenario_doctors values (1, true), (2, true)`); err != nil {
			return result, err
		}
		started := time.Now()
		isolation := pgx.RepeatableRead
		if strategy == "serializable_retry" {
			isolation = pgx.Serializable
		}
		ready := make(chan struct{}, 2)
		release := make(chan struct{})
		results := make(chan concurrentResult, 2)
		for doctorID := 1; doctorID <= 2; doctorID++ {
			go func(id int) {
				conn, tx, err := runner.begin(ctx, isolation)
				if err != nil {
					_ = sendSignal(ctx, ready)
					results <- concurrentResult{err: err}
					return
				}
				var available int
				err = tx.QueryRow(ctx, `select count(*) from scenario_doctors where on_call`).Scan(&available)
				_ = sendSignal(ctx, ready)
				if err == nil {
					err = waitSignal(ctx, release)
				}
				if err == nil && available > 1 {
					_, err = tx.Exec(ctx, `update scenario_doctors set on_call = false where id = $1`, id)
				}
				if err == nil {
					err = tx.Commit(ctx)
				}
				state := sqlState(err)
				_ = finishTx(context.Background(), conn, tx, false)
				if state == "40001" && strategy == "serializable_retry" {
					conn, tx, err = runner.begin(ctx, pgx.Serializable)
					if err == nil {
						err = tx.QueryRow(ctx, `select count(*) from scenario_doctors where on_call`).Scan(&available)
					}
					if err == nil && available > 1 {
						_, err = tx.Exec(ctx, `update scenario_doctors set on_call = false where id = $1`, id)
					}
					if err == nil {
						err = finishTx(ctx, conn, tx, true)
					} else if conn != nil {
						_ = finishTx(context.Background(), conn, tx, false)
					}
					results <- concurrentResult{committed: err == nil, retries: 1, sqlstate: state, err: err}
					return
				}
				results <- concurrentResult{committed: err == nil, sqlstate: state, err: err}
			}(doctorID)
		}
		for range 2 {
			if err := waitSignal(ctx, ready); err != nil {
				return result, err
			}
		}
		close(release)
		states, retries := map[string]int{}, 0
		for range 2 {
			actor := <-results
			if actor.err != nil {
				return result, actor.err
			}
			retries += actor.retries
			if actor.sqlstate != "" {
				states[actor.sqlstate]++
			}
		}
		conn, err := runner.connection(ctx)
		if err != nil {
			return result, err
		}
		var remaining int
		err = conn.QueryRow(ctx, `select count(*) from scenario_doctors where on_call`).Scan(&remaining)
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		expected := strategy != "broken_repeatable_read"
		item := comparison(strategy, expected, remaining >= 1, started,
			fmt.Sprintf("%d doctors remain on call", remaining), map[string]any{"onCall": remaining},
			map[string]any{"barrier": "both transactions observed two on-call doctors"}, states)
		item.Retries = retries
		result = append(result, item)
	}
	return result, nil
}

func (runner *suite) runCapacity(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"broken_check_then_insert", "locked_capacity_counter"} {
		if err := runner.reset(ctx, []string{"scenario_capacity", "scenario_reservations"},
			`create table scenario_capacity (id int primary key, remaining int not null)`,
			`create table scenario_reservations (id bigserial primary key, actor int not null)`,
			`insert into scenario_capacity values (1, 1)`); err != nil {
			return result, err
		}
		started := time.Now()
		ready := make(chan struct{}, 2)
		release := make(chan struct{})
		results := make(chan concurrentResult, 2)
		for actorID := 1; actorID <= 2; actorID++ {
			go func(id int) {
				conn, tx, err := runner.begin(ctx, pgx.ReadCommitted)
				if err != nil {
					_ = sendSignal(ctx, ready)
					results <- concurrentResult{err: err}
					return
				}
				if strategy == "broken_check_then_insert" {
					var count int
					err = tx.QueryRow(ctx, `select count(*) from scenario_reservations`).Scan(&count)
					_ = sendSignal(ctx, ready)
					if err == nil {
						err = waitSignal(ctx, release)
					}
					if err == nil && count < 1 {
						_, err = tx.Exec(ctx, `insert into scenario_reservations (actor) values ($1)`, id)
					}
				} else {
					_ = sendSignal(ctx, ready)
					if err = waitSignal(ctx, release); err == nil {
						var claimed int
						err = tx.QueryRow(ctx, `update scenario_capacity set remaining = remaining - 1 where id = 1 and remaining > 0 returning remaining`).Scan(&claimed)
						if err == pgx.ErrNoRows {
							err = nil
						} else if err == nil {
							_, err = tx.Exec(ctx, `insert into scenario_reservations (actor) values ($1)`, id)
						}
					}
				}
				if err == nil {
					err = tx.Commit(ctx)
				}
				_ = finishTx(context.Background(), conn, tx, false)
				results <- concurrentResult{committed: err == nil, err: err}
			}(actorID)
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
		var count int
		err = conn.QueryRow(ctx, `select count(*) from scenario_reservations`).Scan(&count)
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		expected := strategy != "broken_check_then_insert"
		result = append(result, comparison(strategy, expected, count <= 1, started,
			fmt.Sprintf("capacity 1 produced %d reservations", count), map[string]any{"capacity": 1, "reservations": count},
			map[string]any{"barrier": "both requests reached the capacity decision before release"}, nil))
	}
	return result, nil
}

func (runner *suite) runIdempotency(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"broken_check_then_insert", "unique_ledger"} {
		ledgerDDL := `create table scenario_idempotency_ledger (request_key text not null)`
		if strategy == "unique_ledger" {
			ledgerDDL = `create table scenario_idempotency_ledger (request_key text primary key)`
		}
		if err := runner.reset(ctx, []string{"scenario_idempotency_ledger", "scenario_effects"}, ledgerDDL,
			`create table scenario_effects (id bigserial primary key, request_key text not null)`); err != nil {
			return result, err
		}
		started := time.Now()
		ready := make(chan struct{}, 2)
		release := make(chan struct{})
		results := make(chan concurrentResult, 2)
		for range 2 {
			go func() {
				conn, tx, err := runner.begin(ctx, pgx.ReadCommitted)
				if err != nil {
					_ = sendSignal(ctx, ready)
					results <- concurrentResult{err: err}
					return
				}
				if strategy == "broken_check_then_insert" {
					var count int
					err = tx.QueryRow(ctx, `select count(*) from scenario_idempotency_ledger where request_key = 'same-key'`).Scan(&count)
					_ = sendSignal(ctx, ready)
					if err == nil {
						err = waitSignal(ctx, release)
					}
					if err == nil && count == 0 {
						_, err = tx.Exec(ctx, `insert into scenario_idempotency_ledger values ('same-key')`)
						if err == nil {
							_, err = tx.Exec(ctx, `insert into scenario_effects (request_key) values ('same-key')`)
						}
					}
				} else {
					_ = sendSignal(ctx, ready)
					if err = waitSignal(ctx, release); err == nil {
						var inserted string
						err = tx.QueryRow(ctx, `insert into scenario_idempotency_ledger values ('same-key') on conflict do nothing returning request_key`).Scan(&inserted)
						if err == pgx.ErrNoRows {
							err = nil
						} else if err == nil {
							_, err = tx.Exec(ctx, `insert into scenario_effects (request_key) values ('same-key')`)
						}
					}
				}
				if err == nil {
					err = tx.Commit(ctx)
				}
				_ = finishTx(context.Background(), conn, tx, false)
				results <- concurrentResult{committed: err == nil, err: err}
			}()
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
		var effects, ledger int
		err = conn.QueryRow(ctx, `select (select count(*) from scenario_effects), (select count(*) from scenario_idempotency_ledger)`).Scan(&effects, &ledger)
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		expected := strategy == "unique_ledger"
		result = append(result, comparison(strategy, expected, effects == 1, started,
			fmt.Sprintf("one key produced %d side effects and %d ledger rows", effects, ledger),
			map[string]any{"sideEffects": effects, "ledgerRows": ledger}, map[string]any{"requestKey": "same-key"}, nil))
	}
	return result, nil
}

func (runner *suite) runDeadlock(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"opposite_order", "stable_order"} {
		if err := runner.reset(ctx, []string{"scenario_lock_rows"},
			`create table scenario_lock_rows (id int primary key, value int not null)`,
			`insert into scenario_lock_rows values (1, 0), (2, 0)`); err != nil {
			return result, err
		}
		started := time.Now()
		ready := make(chan struct{}, 2)
		release := make(chan struct{})
		results := make(chan concurrentResult, 2)
		for actorID := 0; actorID < 2; actorID++ {
			go func(id int) {
				conn, tx, err := runner.begin(ctx, pgx.ReadCommitted)
				if err != nil {
					_ = sendSignal(ctx, ready)
					results <- concurrentResult{err: err}
					return
				}
				first, second := 1, 2
				if strategy == "opposite_order" && id == 1 {
					first, second = 2, 1
				}
				if strategy == "stable_order" {
					_ = sendSignal(ctx, ready)
					err = waitSignal(ctx, release)
					if err == nil {
						_, err = tx.Exec(ctx, `update scenario_lock_rows set value = value + 1 where id = 1`)
					}
				} else {
					_, err = tx.Exec(ctx, `update scenario_lock_rows set value = value + 1 where id = $1`, first)
					_ = sendSignal(ctx, ready)
					if err == nil {
						err = waitSignal(ctx, release)
					}
				}
				if err == nil {
					_, err = tx.Exec(ctx, `update scenario_lock_rows set value = value + 1 where id = $1`, second)
				}
				if err == nil {
					err = tx.Commit(ctx)
				}
				state := sqlState(err)
				_ = finishTx(context.Background(), conn, tx, false)
				results <- concurrentResult{committed: err == nil, sqlstate: state, err: func() error {
					if state == "40P01" {
						return nil
					}
					return err
				}()}
			}(actorID)
		}
		for range 2 {
			if err := waitSignal(ctx, ready); err != nil {
				return result, err
			}
		}
		close(release)
		commits, states := 0, map[string]int{}
		for range 2 {
			actor := <-results
			if actor.err != nil {
				return result, actor.err
			}
			if actor.committed {
				commits++
			}
			if actor.sqlstate != "" {
				states[actor.sqlstate]++
			}
		}
		expected := strategy == "stable_order"
		holds := commits == 2 && states["40P01"] == 0
		result = append(result, comparison(strategy, expected, holds, started,
			fmt.Sprintf("%d commits and %d deadlock victims", commits, states["40P01"]),
			map[string]any{"commits": commits, "deadlockVictims": states["40P01"]},
			map[string]any{"lockOrder": strategy}, states))
	}
	return result, nil
}

func (runner *suite) runHotRow(ctx context.Context) ([]Comparison, error) {
	result := make([]Comparison, 0, 2)
	for _, strategy := range []string{"broken_read_modify_write", "atomic_update"} {
		if err := runner.reset(ctx, []string{"scenario_hot_counter"},
			`create table scenario_hot_counter (id int primary key, value int not null)`,
			`insert into scenario_hot_counter values (1, 0)`); err != nil {
			return result, err
		}
		started := time.Now()
		const actors = 8
		ready := make(chan struct{}, actors)
		release := make(chan struct{})
		results := make(chan error, actors)
		for range actors {
			go func() {
				conn, tx, err := runner.begin(ctx, pgx.ReadCommitted)
				if err != nil {
					_ = sendSignal(ctx, ready)
					results <- err
					return
				}
				value := 0
				if strategy == "broken_read_modify_write" {
					err = tx.QueryRow(ctx, `select value from scenario_hot_counter where id = 1`).Scan(&value)
				}
				_ = sendSignal(ctx, ready)
				if err == nil {
					err = waitSignal(ctx, release)
				}
				if err == nil && strategy == "broken_read_modify_write" {
					_, err = tx.Exec(ctx, `update scenario_hot_counter set value = $1 where id = 1`, value+1)
				} else if err == nil {
					_, err = tx.Exec(ctx, `update scenario_hot_counter set value = value + 1 where id = 1`)
				}
				if err == nil {
					err = tx.Commit(ctx)
				}
				_ = finishTx(context.Background(), conn, tx, false)
				results <- err
			}()
		}
		for range actors {
			if err := waitSignal(ctx, ready); err != nil {
				return result, err
			}
		}
		close(release)
		for range actors {
			if err := <-results; err != nil {
				return result, err
			}
		}
		conn, err := runner.connection(ctx)
		if err != nil {
			return result, err
		}
		var value int
		err = conn.QueryRow(ctx, `select value from scenario_hot_counter`).Scan(&value)
		releaseConnection(conn)
		if err != nil {
			return result, err
		}
		expected := strategy == "atomic_update"
		result = append(result, comparison(strategy, expected, value == actors, started,
			fmt.Sprintf("%d concurrent writers produced counter %d", actors, value),
			map[string]any{"writers": actors, "finalCounter": value, "expectedCounter": actors},
			map[string]any{"barrier": "all writers reached the update boundary"}, nil))
	}
	return result, nil
}
