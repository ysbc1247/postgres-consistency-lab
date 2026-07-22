package lostupdate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/scenario"
)

const (
	scenarioID           = "tx-lost-update"
	brokenStrategy       = "broken"
	atomicStrategy       = "atomic"
	optimisticStrategy   = "optimistic_version"
	rowLockStrategy      = "select_for_update"
	serializableStrategy = "serializable_retry"
	actorCount           = 2
	startingBalance      = int64(100)
	increment            = int64(10)
	scenarioLockID       = int64(7_810_520_241)
	cleanupTimeout       = 2 * time.Second
)

type Runner struct {
	pool *pgxpool.Pool
}

type actorResult struct {
	committed bool
	err       error
}

func New(pool *pgxpool.Pool) *Runner {
	return &Runner{pool: pool}
}

func (runner *Runner) Metadata() scenario.Metadata {
	metadata, _ := scenario.Lookup(scenarioID)
	return metadata
}

func (runner *Runner) Strategies() []string {
	return []string{brokenStrategy, atomicStrategy, optimisticStrategy, rowLockStrategy, serializableStrategy}
}

func (runner *Runner) Run(ctx context.Context, strategy string) (scenario.Result, error) {
	if runner.pool == nil {
		return scenario.Result{}, errors.New("lost-update runner requires a PostgreSQL pool")
	}
	expectedInvariantHolds, ok := map[string]bool{
		brokenStrategy:       false,
		atomicStrategy:       true,
		optimisticStrategy:   true,
		rowLockStrategy:      true,
		serializableStrategy: true,
	}[strategy]
	if !ok {
		return scenario.Result{}, fmt.Errorf("%w: %s", scenario.ErrUnknownStrategy, strategy)
	}

	guard, err := runner.pool.Acquire(ctx)
	if err != nil {
		return scenario.Result{}, fmt.Errorf("acquire scenario guard connection: %w", err)
	}
	defer guard.Release()

	if _, err := guard.Exec(ctx, "select pg_advisory_lock($1)", scenarioLockID); err != nil {
		return scenario.Result{}, fmt.Errorf("lock scenario: %w", err)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		_, _ = guard.Exec(cleanupCtx, "select pg_advisory_unlock($1)", scenarioLockID)
	}()

	if err := resetFixture(ctx, guard); err != nil {
		return scenario.Result{}, err
	}

	started := time.Now()
	var committed int
	retries := 0
	sqlstates := make(map[string]int)
	switch strategy {
	case brokenStrategy:
		committed, err = runner.runBrokenActors(ctx)
	case atomicStrategy:
		committed, err = runner.runAtomicActors(ctx)
	case optimisticStrategy:
		committed, err = runner.runOptimisticActors(ctx)
	case rowLockStrategy:
		committed, err = runner.runRowLockActors(ctx)
	case serializableStrategy:
		committed, retries, sqlstates, err = runner.runSerializableActors(ctx)
	}
	duration := time.Since(started)
	if err != nil {
		return scenario.Result{}, err
	}

	var finalBalance int64
	if err := guard.QueryRow(ctx, "select balance from consistency_lab.accounts where id = 1").Scan(&finalBalance); err != nil {
		return scenario.Result{}, fmt.Errorf("read final balance: %w", err)
	}
	expectedBalance := startingBalance + actorCount*increment
	invariantHolds := committed == actorCount && finalBalance == expectedBalance

	return scenario.Result{
		ScenarioID:             scenarioID,
		Strategy:               strategy,
		ExpectedBalance:        expectedBalance,
		FinalBalance:           finalBalance,
		CommittedActors:        committed,
		InvariantHolds:         invariantHolds,
		ExpectedInvariantHolds: expectedInvariantHolds,
		ExpectationMet:         invariantHolds == expectedInvariantHolds,
		DurationMS:             float64(duration) / float64(time.Millisecond),
		Retries:                retries,
		SQLStates:              sqlstates,
	}, nil
}

func resetFixture(ctx context.Context, connection *pgxpool.Conn) error {
	statements := []string{
		"create schema if not exists consistency_lab",
		"drop table if exists consistency_lab.accounts",
		`create table consistency_lab.accounts (
			id bigint primary key,
			balance bigint not null,
			version bigint not null default 0
		)`,
		"insert into consistency_lab.accounts (id, balance) values (1, 100)",
	}
	for _, statement := range statements {
		if _, err := connection.Exec(ctx, statement); err != nil {
			return fmt.Errorf("reset lost-update fixture: %w", err)
		}
	}
	return nil
}

func (runner *Runner) runBrokenActors(ctx context.Context) (int, error) {
	return runner.runActors(ctx, func(ctx context.Context, ready chan<- struct{}, release <-chan struct{}) actorResult {
		tx, err := runner.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			ready <- struct{}{}
			return actorResult{err: err}
		}
		defer tx.Rollback(ctx) //nolint:errcheck

		var balance int64
		if err := tx.QueryRow(ctx, "select balance from consistency_lab.accounts where id = 1").Scan(&balance); err != nil {
			ready <- struct{}{}
			return actorResult{err: err}
		}
		ready <- struct{}{}
		if err := waitForRelease(ctx, release); err != nil {
			return actorResult{err: err}
		}

		if _, err := tx.Exec(ctx, "update consistency_lab.accounts set balance = $1 where id = 1", balance+increment); err != nil {
			return actorResult{err: err}
		}
		if err := tx.Commit(ctx); err != nil {
			return actorResult{err: err}
		}
		return actorResult{committed: true}
	})
}

func (runner *Runner) runAtomicActors(ctx context.Context) (int, error) {
	return runner.runActors(ctx, func(ctx context.Context, ready chan<- struct{}, release <-chan struct{}) actorResult {
		tx, err := runner.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			ready <- struct{}{}
			return actorResult{err: err}
		}
		defer tx.Rollback(ctx) //nolint:errcheck

		ready <- struct{}{}
		if err := waitForRelease(ctx, release); err != nil {
			return actorResult{err: err}
		}
		if _, err := tx.Exec(ctx, "update consistency_lab.accounts set balance = balance + $1 where id = 1", increment); err != nil {
			return actorResult{err: err}
		}
		if err := tx.Commit(ctx); err != nil {
			return actorResult{err: err}
		}
		return actorResult{committed: true}
	})
}

func (runner *Runner) runOptimisticActors(ctx context.Context) (int, error) {
	return runner.runActors(ctx, func(ctx context.Context, ready chan<- struct{}, release <-chan struct{}) actorResult {
		tx, err := runner.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			ready <- struct{}{}
			return actorResult{err: err}
		}
		defer tx.Rollback(ctx) //nolint:errcheck

		var balance, version int64
		if err := tx.QueryRow(ctx, "select balance, version from consistency_lab.accounts where id = 1").Scan(&balance, &version); err != nil {
			ready <- struct{}{}
			return actorResult{err: err}
		}
		ready <- struct{}{}
		if err := waitForRelease(ctx, release); err != nil {
			return actorResult{err: err}
		}
		command, err := tx.Exec(ctx, `update consistency_lab.accounts
			set balance = $1, version = version + 1 where id = 1 and version = $2`, balance+increment, version)
		if err != nil {
			return actorResult{err: err}
		}
		if command.RowsAffected() == 0 {
			if err := tx.QueryRow(ctx, "select balance, version from consistency_lab.accounts where id = 1").Scan(&balance, &version); err != nil {
				return actorResult{err: err}
			}
			command, err = tx.Exec(ctx, `update consistency_lab.accounts
				set balance = $1, version = version + 1 where id = 1 and version = $2`, balance+increment, version)
			if err != nil || command.RowsAffected() != 1 {
				return actorResult{err: errors.Join(err, errors.New("optimistic retry did not update one row"))}
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return actorResult{err: err}
		}
		return actorResult{committed: true}
	})
}

func (runner *Runner) runRowLockActors(ctx context.Context) (int, error) {
	return runner.runActors(ctx, func(ctx context.Context, ready chan<- struct{}, release <-chan struct{}) actorResult {
		tx, err := runner.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			ready <- struct{}{}
			return actorResult{err: err}
		}
		defer tx.Rollback(ctx) //nolint:errcheck
		ready <- struct{}{}
		if err := waitForRelease(ctx, release); err != nil {
			return actorResult{err: err}
		}
		var balance int64
		if err := tx.QueryRow(ctx, "select balance from consistency_lab.accounts where id = 1 for update").Scan(&balance); err != nil {
			return actorResult{err: err}
		}
		if _, err := tx.Exec(ctx, "update consistency_lab.accounts set balance = $1 where id = 1", balance+increment); err != nil {
			return actorResult{err: err}
		}
		if err := tx.Commit(ctx); err != nil {
			return actorResult{err: err}
		}
		return actorResult{committed: true}
	})
}

func (runner *Runner) runSerializableActors(ctx context.Context) (int, int, map[string]int, error) {
	ready := make(chan struct{}, actorCount)
	release := make(chan struct{})
	done := make(chan actorResult, actorCount)
	for range actorCount {
		go func() {
			tx, err := runner.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
			if err != nil {
				ready <- struct{}{}
				done <- actorResult{err: err}
				return
			}
			defer tx.Rollback(ctx) //nolint:errcheck
			var balance int64
			if err := tx.QueryRow(ctx, "select balance from consistency_lab.accounts where id = 1").Scan(&balance); err != nil {
				ready <- struct{}{}
				done <- actorResult{err: err}
				return
			}
			ready <- struct{}{}
			if err := waitForRelease(ctx, release); err != nil {
				done <- actorResult{err: err}
				return
			}
			if _, err := tx.Exec(ctx, "update consistency_lab.accounts set balance = $1 where id = 1", balance+increment); err != nil {
				done <- actorResult{err: err}
				return
			}
			if err := tx.Commit(ctx); err != nil {
				done <- actorResult{err: err}
				return
			}
			done <- actorResult{committed: true}
		}()
	}
	for range actorCount {
		<-ready
	}
	close(release)
	committed := 0
	serializationFailures := 0
	var unexpected []error
	for range actorCount {
		result := <-done
		if result.committed {
			committed++
			continue
		}
		var pgErr *pgconn.PgError
		if errors.As(result.err, &pgErr) && pgErr.Code == "40001" {
			serializationFailures++
			continue
		}
		unexpected = append(unexpected, result.err)
	}
	if err := errors.Join(unexpected...); err != nil {
		return committed, 0, nil, fmt.Errorf("serializable actors: %w", err)
	}
	for range serializationFailures {
		tx, err := runner.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return committed, serializationFailures, map[string]int{"40001": serializationFailures}, err
		}
		if _, err := tx.Exec(ctx, "update consistency_lab.accounts set balance = balance + $1 where id = 1", increment); err != nil {
			_ = tx.Rollback(ctx)
			return committed, serializationFailures, map[string]int{"40001": serializationFailures}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return committed, serializationFailures, map[string]int{"40001": serializationFailures}, err
		}
		committed++
	}
	return committed, serializationFailures, map[string]int{"40001": serializationFailures}, nil
}

func (runner *Runner) runActors(
	ctx context.Context,
	actor func(context.Context, chan<- struct{}, <-chan struct{}) actorResult,
) (int, error) {
	ready := make(chan struct{}, actorCount)
	release := make(chan struct{})
	done := make(chan actorResult, actorCount)

	for range actorCount {
		go func() {
			done <- actor(ctx, ready, release)
		}()
	}

	for range actorCount {
		<-ready
	}
	close(release)

	var actorErrors []error
	committed := 0
	for range actorCount {
		result := <-done
		if result.committed {
			committed++
		}
		if result.err != nil {
			actorErrors = append(actorErrors, result.err)
		}
	}
	if err := errors.Join(actorErrors...); err != nil {
		return committed, fmt.Errorf("run concurrent actors: %w", err)
	}
	return committed, nil
}

func waitForRelease(ctx context.Context, release <-chan struct{}) error {
	select {
	case <-release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
