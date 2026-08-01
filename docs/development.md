# Development Workflow

For the exact startup order for PostgreSQL, the API, dashboard, CLI, and MCP
server, see the [complete local launch runbook](launching/README.md).

## Local Requirements

- Docker
- Docker Compose
- `make`

Go 1.25 is optional on the host because every Make target runs the toolchain in a container. If Go 1.25 is installed, the equivalent native commands work too.

## Fastest Start

```bash
make run ARGS="run tx-lost-update"
```

## Start PostgreSQL

```bash
rtk make bootstrap
```

Database defaults:

```text
host: localhost
port: 54329
database: consistency_lab
user: lab
password: lab
```

## Run Checks

```bash
make fmt
make test
make test-integration
make dashboard-typecheck
make dashboard-test
make dashboard-build
```

`make test` runs database-free unit tests. `make test-integration` starts
PostgreSQL and runs the real concurrency, workload, query, API, platform, and
MCP integration tests against it. Targeted race coverage should use
`go test -race -count=1 -p 1 -tags=integration` for the concurrency-owning
packages as recorded in implementation 0004.

## Run The CLI

```bash
make run ARGS="list"
make run ARGS="run tx-lost-update"
make run ARGS="run tx-lost-update --strategy atomic --format json"
make run ARGS="run event-transactional-outbox --format json"
```

If using a host Go installation:

```bash
rtk docker compose up -d --wait postgres
rtk go run ./cmd/pg-consistency-lab run tx-lost-update
```

The CLI reads `DATABASE_URL` first, then standard `PGHOST`, `PGPORT`, `PGDATABASE`, `PGUSER`, and `PGPASSWORD` variables.

## Run The Local Dashboard And API

Start the API in one terminal:

```bash
rtk make api
```

Start the dashboard in another terminal:

```bash
rtk make dashboard
```

The dashboard is available at `http://127.0.0.1:15174`. The API is published at
`http://127.0.0.1:18082`; the API and dashboard containers join the idempotent
named network `pg-consistency-lab-net`; Vite
proxies `/api` to `http://pg-consistency-api:8080`. Both published ports remain
loopback-only, and the browser never receives PostgreSQL credentials. Fixed
container names (`pg-consistency-api` and `pg-consistency-dashboard`) make
restart and cleanup commands deterministic.

Build the dashboard without starting it:

```bash
rtk make dashboard-build
```

## Run The MCP Server

```bash
rtk make mcp
```

The MCP server uses stdio, composes the same platform runtime as the API, and
logs only to stderr. Its 32 structured tools cover profiles, capabilities,
executable scenarios, transaction compositions, sandboxes, actors, locks,
workloads, bounded queries, typed indexes,
database/function/trigger inspection, experiment history/artifacts,
cancellation, and emergency stop.

## Sandbox Profiles

- `smoke` is the default fast correctness and schema-exploration profile.
- `local` provides materially larger planner and workload scale. A built-in `basic` sandbox requires explicit `confirmLocal` acknowledgement before seeding.
- `custom` creates an empty registered schema. Query Lab provides bounded SQL
  and Index Studio provides typed create/drop operations; arbitrary DDL and
  function creation are intentionally not exposed.

## Scenario Implementation Workflow

1. Add or update the scenario write-up under `scenarios/`.
2. Add story, invariant, strategy, and evidence metadata to `ScenarioCatalog`.
3. Implement the fixture and runner in `internal/scenario/execution`.
4. Write the deterministic real-PostgreSQL failing and fixed test.
5. Verify cleanup removes exact `scenario_*` objects and sessions.
6. Expose the same structured result through CLI, HTTP/SSE, MCP, and dashboard.
7. Update the implementation record and `docs/scenarios.md`.

The broken implementation is expected to violate its invariant. The test passes only when that violation is reproduced exactly; unexpected success is also a failure because it means the scenario stopped being deterministic.

## Branch Naming

Suggested branches:

```text
feat/tx-lost-update
feat/tx-idempotency-race
experiment/lock-deadlock-order
experiment/queue-double-claim
experiment/idx-bad-composite-order
```

Never use a branch name beginning with `codex/`.

## Commit Style

Use small commits that preserve a reviewable engineering trail:

```text
docs: define lost-update scenario
test: reproduce lost-update anomaly
fix: add optimistic version guard
bench: compare lost-update fixes
```

## Review Checklist

Before merging a scenario:

- The failure is deterministic.
- The invariant is explicit.
- The fix is compared against the broken implementation.
- The report says what the result does not prove.
- The scenario can run locally from a clean database.

## Validation Scope

Routine checks are local by design. Do not add a CI workflow as a substitute for the integration command; the database behavior should be reproducible directly from this repository.
