# Implementation 0001: Go Core And Deterministic Lost Update

> Historical slice: this record describes the original two-strategy implementation.
> The current five lost-update strategies and the complete 16-scenario runner
> are documented in implementation 0004 and `docs/scenarios.md`.

## Summary

This implementation replaces the original minimal Kotlin/Gradle anchor with a Go 1.25 application and delivers the first real PostgreSQL consistency experiment. It provides a reusable domain service, a CLI adapter, structured results, database-free unit tests, and a real PostgreSQL integration test.

The implemented scenario is `tx-lost-update`. It compares:

- `broken`: application-side read-modify-write under `READ COMMITTED`;
- `atomic`: `UPDATE ... SET balance = balance + $1` under the same isolation level.

The broken strategy deterministically produces a final balance of `110` after two committed increments against a starting balance of `100`. The atomic strategy produces the correct final balance of `120`.

## Production Motivation

Lost updates appear when multiple requests read the same state, calculate new values independently, and write those values back. Common examples include:

- wallet and credit balance changes;
- inventory and reservation counts;
- profile, quota, and rate-limit counters;
- aggregate status fields maintained by application code.

The dangerous property is that both transactions can commit successfully. There may be no SQL error, rollback, or obvious application exception even though one business operation disappears from the final state.

## Goals

- Replace the placeholder JVM code with a small Go foundation.
- Use a PostgreSQL-native Go driver.
- Keep scenario logic independent of CLI and future MCP or HTTP transports.
- Reproduce the failure deterministically without sleeps.
- Compare the broken path with one correct fix.
- Return structured results that future adapters can expose directly.
- Validate behavior against a real PostgreSQL container.

## Non-Goals

- Full benchmark reporting is not implemented yet.
- Optimistic locking, `SELECT FOR UPDATE`, and serializable retry strategies remain planned.
- No HTTP API, dashboard, or MCP server is implemented in this change.
- The measured durations are smoke evidence, not production capacity claims.

## Language And Driver Decision

The project uses Go 1.25 and `github.com/jackc/pgx/v5`.

Go was selected because goroutines and channels make concurrent actor coordination visible without a large runtime framework. `pgx` exposes PostgreSQL-specific transactions, error codes, pooling, and protocol features that will be needed for locks, `COPY`, query tracing, and later observability work.

The module path is:

```text
github.com/ysbc1247/postgres-consistency-lab
```

## Component Boundaries

```text
cmd/pg-consistency-lab
        |
        v
internal/cli
        |
        v
internal/lab.Service
        |
        v
scenario.Runner interface
        |
        v
transaction/lostupdate.Runner
        |
        v
pgxpool -> PostgreSQL 16
```

### CLI Adapter

`internal/cli` parses commands and formats results. It does not implement scenario behavior.

Supported commands:

```bash
pg-consistency-lab list
pg-consistency-lab run tx-lost-update
pg-consistency-lab run tx-lost-update --strategy atomic
pg-consistency-lab run tx-lost-update --format json
```

Planned scenarios fail during preflight before a database connection is opened.

### Lab Service

`internal/lab.Service` maps stable scenario identifiers to transport-neutral runners. Future HTTP and MCP adapters should construct this service and call it directly.

The service owns:

- runner registration;
- implemented-versus-planned enforcement;
- strategy discovery;
- scenario execution.

It deliberately does not own output formatting.

### Scenario Contract

`internal/scenario` defines:

- metadata and implementation status;
- structured result fields;
- runner interface;
- stable errors for unknown scenarios, planned scenarios, and unknown strategies.

The result includes expected and final balance, committed actor count, invariant outcome, expected outcome, expectation match, and duration in milliseconds.

## PostgreSQL Fixture

The scenario creates the following disposable table:

```sql
create table consistency_lab.accounts (
    id bigint primary key,
    balance bigint not null,
    version bigint not null default 0
);
```

Every strategy resets the table and inserts:

```sql
insert into consistency_lab.accounts (id, balance) values (1, 100);
```

The `version` column is present for the planned optimistic-locking strategy but is not used by the current two strategies.

## Deterministic Concurrency Flow

The broken strategy uses two independent connections and transactions.

```text
Coordinator        Actor A                 Actor B
    |                  |                       |
    |              BEGIN RC                BEGIN RC
    |                  |                       |
    |              SELECT 100              SELECT 100
    |                  |                       |
    |<------------- ready                   ready ------------>|
    |                  |                       |
    |------------ close release barrier ---------------------->|
    |                  |                       |
    |              UPDATE 110              UPDATE 110 waits
    |              COMMIT                  lock acquired
    |                                      UPDATE 110
    |                                      COMMIT
    |                  |                       |
    |---------------- read final 110 -------------------------->|
```

No scheduler timing assumption is required. The coordinator releases updates only after both transactions have read `100`.

The atomic strategy begins both transactions, waits at the same barrier, and executes:

```sql
update consistency_lab.accounts
set balance = balance + $1
where id = 1;
```

PostgreSQL serializes row updates, and each statement evaluates against the current row version, so both increments are reflected.

## Scenario Serialization

The runner holds a PostgreSQL advisory lock for the scenario while it resets the fixture and runs actors. This prevents two executions of the same scenario from dropping or reseeding the shared fixture concurrently.

The guard connection is distinct from the two actor connections. The pool allows four connections so the guard and actors can coexist.

## Invariants And Expectations

The business invariant is:

```text
final balance = starting balance + sum of all committed increments
```

For two committed increments of `10`:

```text
expected balance = 100 + 2 * 10 = 120
```

The broken strategy expects the invariant to be violated. Reproducing `110` is a successful experiment outcome. The atomic strategy expects the invariant to hold. The CLI exits unsuccessfully if a strategy no longer produces its declared outcome.

## Safety And Cleanup

- The fixture is isolated under the `consistency_lab` schema.
- Scenario execution is serialized with an advisory lock.
- The advisory lock cleanup uses a bounded background context.
- Each actor defers transaction rollback so incomplete transactions are cleaned up.
- Integration tests use a 30-second context timeout.
- The runner does not accept arbitrary table names or SQL.

Future actor-session and arbitrary SQL functionality requires stronger sandbox markers, TTLs, statement timeouts, and emergency cancellation before it is exposed through API or MCP.

## Files Added

- `go.mod` and `go.sum`
- `Makefile`
- `cmd/pg-consistency-lab/main.go`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/database/postgres.go`
- `internal/lab/service.go`
- `internal/lab/service_integration_test.go`
- `internal/scenario/catalog.go`
- `internal/scenario/catalog_test.go`
- `internal/scenario/transaction/lostupdate/runner.go`
- `docs/adr/0002-use-go-and-keep-mcp-as-an-adapter.md`

## Files Removed

- tracked Kotlin source and tests;
- Gradle build settings;
- obsolete GitHub Actions workflow;
- untracked Gradle wrapper files after explicit user approval.

## Local Commands

The host does not need a Go installation. Make targets use `golang:1.25-alpine`.

```bash
make fmt
make test
make test-integration
make run ARGS="list"
make run ARGS="run tx-lost-update"
make run ARGS="run tx-lost-update --format json"
```

PostgreSQL runs at `localhost:54329` with credentials from `.env.example` or the Docker Compose defaults.

## Validation Performed

- database-free Go tests passed;
- real PostgreSQL integration tests passed;
- the broken strategy reproduced final balance `110` ten consecutive times;
- the atomic strategy preserved final balance `120`;
- Go race detector passed for the integration package;
- `go vet ./...` passed;
- `go mod verify` passed;
- PostgreSQL 16 container reported healthy.

## What The Results Do Not Prove

- The recorded durations do not establish production throughput or latency.
- One local PostgreSQL version does not prove identical behavior across all supported versions.
- The atomic update is not a universal replacement for complex business transitions.
- The current scenario does not measure lock wait duration or capture `pg_locks` evidence.
- The current pool and actor counts are deliberately small.

## Known Limitations

- The shared fixture is recreated for each strategy instead of cloning a versioned sandbox.
- No run history is persisted.
- No report writer exists.
- No API, SSE event stream, dashboard, or MCP transport exists.
- No emergency-stop registry exists because current runs are bounded and synchronous.

## Next Steps

1. Implement the control-plane domain model and sandbox marker.
2. Add API and MCP-neutral experiment, actor, workload, schema, and inspection services.
3. Add managed transaction actor handles with TTL and cleanup.
4. Add PostgreSQL observability collectors for activity, locks, blocked chains, query statistics, and explain plans.
5. Add the HTTP API, then the MCP adapter, then the dashboard.
