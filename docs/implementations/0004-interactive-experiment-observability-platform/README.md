# 0004 - Interactive PostgreSQL Experiment And Observability Platform

## Status

Merged into `main` by PR #6 as commit
`5354ea71eb7b71f9cc837527c76de2df260c09a4` on 2026-07-22 KST. This record
describes the delivered shared runtime, all 16 executable catalog scenarios,
transaction composer, HTTP/SSE and MCP adapters, CLI, React dashboard, and
observed local PostgreSQL 16 behavior.

## Problem And Production Motivation

The prior repository could seed and inspect a sandbox and reproduce a small
lost update, but it could not own long transactions, show a real blocker chain,
run production-shaped pressure, compare plans and indexes, coordinate reusable
multi-actor schedules, or execute most of its advertised catalog. A visually
complete dashboard without real PostgreSQL state would conceal the precise
failure modes the lab exists to teach.

Production incidents cross boundaries: application requests own connection-
bound transactions; one session blocks another; retries meet uniqueness and
serialization rules; queues need exclusive leases; indexes exchange read work
for WAL and write latency; a business commit can lose its event. The platform
therefore needs one reusable service path that preserves PostgreSQL truth and
safe ownership across CLI, HTTP/SSE, MCP, and the browser.

## Goals, Non-Goals, And Acceptance Criteria

### Goals

- Isolate every mutation in a marked, registered `lab_sbx_*` schema and a
  generated non-login runtime role.
- Own TTL-bounded actor sessions with stable backend PIDs, asynchronous
  blocking operations, cancellation, lock observation, and idempotent cleanup.
- Run all 16 named catalog scenarios as deterministic broken/fixed comparisons
  with structured invariant evidence and artifacts.
- Compose one to eight actors with up to 64 explicit transaction, operation,
  barrier, release, SQLSTATE, and invariant steps.
- Generate bounded traffic with real workers/connections, phases, retries,
  budgets, percentiles, SQLSTATEs, and PostgreSQL counter deltas.
- Execute one bounded extended-protocol statement, preserve JSON plans, and
  perform typed sandbox index changes.
- Expose one shared runtime through CLI, loopback REST/SSE, 32 MCP stdio tools,
  and ten real-data dashboard pages.
- Audit every adapter mutation, preserve durable history and evidence, and
  provide one aggregate emergency stop that touches only lab-owned work.

### Non-Goals

- Remote or production database access, remote authentication, or multi-user
  tenancy.
- General PostgreSQL administration, arbitrary server/role/database control,
  unrestricted extension/DDL execution, or caller-supplied PID termination.
- Persisting open transactions across process restart.
- Production capacity claims from smoke datasets or local Docker timing.
- A heavy profile, markdown report export, or a full SQL parser.

### Acceptance Criteria

- Every catalog entry is `implemented`, runs its declared strategies through
  real PostgreSQL, meets its expected broken/fixed result, and cleans up.
- A composer integration run records the exact actor blocker edge, commits its
  schedule, asserts final state, and leaves zero actors.
- HTTP and MCP start scenario/composition experiments through the same runtime
  and produce audit rows; the dashboard runs and inspects the same artifacts.
- Uncached integration tests pass as one concurrent `./...` run, selected
  concurrency packages pass under `-race`, and frontend type/test/build checks
  pass.
- Emergency stop rejects concurrent new mutations, cancels active managed
  work, waits for cleanup, and never affects unrelated PostgreSQL sessions.

## Architecture And Component Boundaries

```text
CLI ─────────────────────────┐
                             │
MCP stdio (32 tools) ────────┼── internal/platform.Runtime ── PostgreSQL 16
                             │         │                          │
React dashboard ── HTTP REST ┘         ├─ scenario/execution      ├─ lab_control
                  └─ ordered SSE       ├─ composer/actor          └─ lab_sbx_*
                                      ├─ workload/querylab
                                      └─ monitoring/control
```

`internal/platform.Runtime` is the composition root used by API, MCP, and CLI.
Adapters translate requests and results; they do not assemble partial service
graphs or execute SQL independently. Core packages do not import transport or
dashboard types.

PostgreSQL workload rows, `lab_control` metadata, and bounded artifacts have
separate ownership. The runtime pool is privileged only inside the Go process;
user-supplied sandbox SQL assumes the generated role before execution. HTTP and
MCP mutations take a runtime read lease. Emergency stop takes the write side,
sets the stopping state, waits for in-flight mutations, cancels managed owners,
verifies cleanup, and then re-enables mutations.

## Exact Implementation Surface

### Files And Packages

- Composition roots: `cmd/pg-consistency-api/main.go`,
  `cmd/pg-consistency-mcp/main.go`, `internal/platform/runtime.go`.
- PostgreSQL/bootstrap: `docker-compose.yml`,
  `db/bootstrap/001_lab_control.sql`, `internal/database/postgres.go`.
- Sandboxes and production-shaped seed: `internal/sandbox/manager.go`,
  `profile.go`, and `basic_template.go`.
- Managed sessions: `internal/actor/manager.go`, `observation.go`, and real
  PostgreSQL integration tests.
- Durable lifecycle: `internal/control/store.go`.
- Workload and evidence: `internal/workload/manager.go`.
- Query, plans, and indexes: `internal/querylab/service.go`.
- Operational views: `internal/monitoring/service.go`.
- Scenario metadata and runners: `internal/scenario/catalog.go` and
  `internal/scenario/execution/{manager,helpers,transaction_scenarios,queue_event_scenarios,index_scenarios}.go`.
- Transaction composer: `internal/composer/manager.go`.
- Adapters: `internal/api/server.go`, `internal/mcpserver/server.go`, and
  `internal/cli/cli.go`.
- Dashboard: `dashboard/src/{App,domain,styles}.tsx` where applicable plus
  `api/`, `hooks/`, `components/`, and `pages/`.
- Tests: package unit tests, `*_integration_test.go` files in actor, API, CLI,
  composer, control, lab, MCP, platform, querylab, sandbox, scenario execution,
  and workload; `dashboard/src/api/client.test.ts` and
  `dashboard/src/components/Sparkline.test.tsx`.

### Durable Control Tables

The bootstrap creates/verifies `public.pg_consistency_lab_marker`, enables
`pg_stat_statements`, and owns these `lab_control` tables:

- `sandboxes` with the generated runtime role;
- `experiments` with scenario/composition/workload/query lifecycle and JSONB
  configuration/invariant/SQLSTATE fields;
- `experiment_events` and its ordered identity;
- `actors` and `actor_operations` with backend ownership and cleanup state;
- `workload_runs` and bounded `workload_metric_samples`;
- `artifacts` for scenario/composition/query/plan reports;
- `audit_log` with source, parameters, timing, outcome, and error code.

Indexes cover sandbox/creation, experiment event order, actor state, workload
creation/sample order, artifact creation, and audit creation queries. Bootstrap
is idempotent and migrates the experiment type check to include `composition`.

### Basic Sandbox Objects

The seeded basic profile owns 11 related tables: `tenants`, `users`,
`products`, `inventory`, `orders`, `order_items`, `payments`,
`idempotency_keys`, `job_queue`, `outbox_events`, and `api_requests`. It creates
constraint, composite, partial, covering, GIN, and BRIN access paths; functions
`touch_updated_at`, `reserve_inventory`, and `claim_jobs`; and update triggers
on `orders` and `payments`. `smoke` is bounded and fast. Seeded `local` requires
explicit `confirmLocal`; `custom` creates only the registered schema/role.

### Executable Scenarios

All entries below are routed by `internal/scenario/execution`:

| Scenario | Strategies |
| --- | --- |
| `tx-lost-update` | `broken`, `atomic`, `optimistic_version`, `select_for_update`, `serializable_retry` |
| `tx-write-skew` | `broken_repeatable_read`, `serializable_retry` |
| `tx-capacity-phantom` | `broken_check_then_insert`, `locked_capacity_counter` |
| `tx-idempotency-race` | `broken_check_then_insert`, `unique_ledger` |
| `lock-deadlock-order` | `opposite_order`, `stable_order` |
| `lock-hot-row-contention` | `broken_read_modify_write`, `atomic_update` |
| `queue-double-claim` | `broken_unlocked_select`, `skip_locked_claim` |
| `queue-skip-locked` | `blocking_for_update`, `for_update_skip_locked` |
| `queue-stuck-lease` | `broken_ready_only`, `expired_lease_recovery` |
| `idx-bad-composite-order` | `wrong_column_order`, `tenant_time_order` |
| `idx-partial-comparison` | `full_status_index`, `partial_pending_index` |
| `idx-covering-comparison` | `non_covering_index`, `covering_include_index` |
| `idx-write-amplification` | `minimal_indexes`, `five_secondary_indexes` |
| `event-missing-after-commit` | `commit_then_publish`, `transactional_outbox` |
| `event-transactional-outbox` | `split_transactions`, `same_transaction` |
| `event-idempotent-consumer` | `broken_at_least_once`, `idempotent_consumer_ledger` |

Each comparison stores expectation, actual invariant state, duration, metrics,
summary, and typed evidence in `scenario_report`. Deadlock evidence includes
SQLSTATE `40P01`; blocking queue evidence includes `55P03`; serializable paths
include `40001`; index paths preserve real JSON-plan nodes, buffers, size,
latency, heap fetches, and WAL where applicable.

### Transaction Composer

A request contains `sandboxId`, name, TTL, one to eight unique actors, and one
to 64 steps. Supported actions are `begin`, `execute_operation`,
`wait_at_barrier`, `release_barrier`, `commit`, `rollback`, `assert_sqlstate`,
and `assert_invariant`. Operations reuse the actor type allowlist. An invariant
is one bounded read-only `SELECT` under the sandbox role. `expectBlocked`
polls real locks for the exact actor and saves evidence filtered to the
composition's actor IDs. Reports use artifact type `composition_report`.

### Workload, Query, Index, And Monitoring Surface

The 12 workload presets are steady traffic, peak hour, flash sale, hot tenant,
hot product, queue burst, reporting-versus-OLTP, index-build-under-load,
function regression, connection saturation, WAL-heavy writes, and large
sort/hash. Fourteen reviewed operations cover point/list reads, activity and
inventory writes, orders/payments/idempotency, `SKIP LOCKED` queue work,
outbox publishing, aggregates, history scans, large sorts, and a custom
one-statement `SELECT`. The custom query uses the extended protocol in a
read-only transaction under the sandbox role and is capped at 1,000 rows and
1 MiB. Custom batch size executes one to 100 same-operation statements in one
transaction; logical operation counters count statements while commits count
transactions. Uniform/Zipf-like key selection and bounded payload bytes affect
real queries/writes.

Query Lab uses the extended protocol to enforce one statement and records SQL
digest/preview, rows/bytes, SQLSTATE, JSON plans, buffers, WAL, timing, and
artifacts. Read mode is transaction-read-only. Typed index creation validates
table/columns/method/predicate and refuses constraint-owned drops.

Monitoring reads PostgreSQL version/uptime/size, sessions, locks, blockers,
database counters/rates, top normalized statements, table/index statistics,
functions, triggers, and active index/vacuum/analyze progress. It labels live
gauges, cumulative counters, rates, experiment delta, and recovery delta.

### HTTP Endpoints And SSE

All paths are under `/api/v1`:

- discovery: `GET /health`, `/profiles`, `/capabilities`, `/scenarios`;
- sandbox: `GET,POST /sandboxes`, schema inspect, protected delete;
- scenarios/composer: `POST /scenario-runs`, `POST /compositions`;
- evidence: experiment list/get/cancel and artifact list;
- actors: list/open/get/begin/operations/commit/rollback/cancel/close and
  operation inspection;
- observation: `GET /locks`, `/activity`, `/monitoring`;
- workload: preset/list/start/get/cancel;
- query/index: query start/get/cancel and typed index create/drop;
- events/safety: replayable `GET /events`, `POST /emergency-stop`.

Mutations accept at most 64 KiB JSON, reject unknown fields, use stable safe
errors, and audit `dashboard` via `X-Lab-Source` or default `http`. SSE stores
events before fan-out, replays at most 500 by `Last-Event-ID`/query fallback,
and heartbeats every 15 seconds. Scenario status and composer barrier/step
events cause the dashboard to refetch authoritative snapshots.

### MCP Tools

The stdio server exposes 32 structured tools:

- five sandbox/profile tools;
- capability and scenario discovery;
- `lab_run_scenario` and `lab_run_composition`;
- actor list/open/inspect/begin/execute/commit/rollback/cancel/close and lock
  inspection;
- workload list/start/get/cancel;
- query start/get/cancel and index create/drop;
- database inspection, experiment/artifact get, experiment cancel, and
  emergency stop.

The MCP adapter never runs a shell, parses CLI text, accepts credentials, or
accepts arbitrary PIDs. Durable JSONB is returned as embedded JSON objects,
not byte arrays in the generated output schema.

### CLI And Dashboard

`pg-consistency-lab list` shows all 16 implemented entries. `run` preserves
single-strategy selection for legacy lost update. Other scenarios run all
broken/fixed strategies in an exact temporary custom smoke sandbox, poll the
durable experiment, print text or JSON, audit creation/start/deletion, and
remove the sandbox.

The dashboard has Overview, Sandboxes, Scenarios, Transaction & Lock Lab,
Workload Studio, Query Lab, Index Studio, Function Lab, Database Monitoring,
and Experiment History. Scenarios renders story/invariant/strategies/evidence,
runs all 16 entries, and opens the stored report. Transaction & Lock Lab keeps
direct actor controls and adds the JSON composer. Its reviewed templates cover
row blocking, lock timeout, long-running and idle transactions, opposite-order
deadlock, stable ordering, advisory contention, DDL blocking, and four-actor
hot-row contention. All telemetry comes from API snapshots/artifacts; there is
no fake data.

## Request, Transaction, Concurrency, And Data Flow

### Scenario Run

1. Adapter takes a mutation lease and validates request/source.
2. Scenario manager verifies marker, sandbox, catalog status, profile duration,
   and one active scenario per sandbox.
3. A durable experiment is created and changed to `running`.
4. The runner assumes the sandbox role on named `pcl/scenario/<experiment>`
   connections, builds exact `scenario_*` fixtures, and coordinates actors by
   barriers, operation state, or catalog observation.
5. Every strategy records expected and actual invariant state plus evidence.
6. Exact tracked fixtures are dropped and connections released.
7. `scenario_report` is stored; experiment becomes completed/failed/cancelled;
   SSE and audit records are published.

### Composition Run

1. Manager validates actor/step/TTL/profile bounds and creates a durable
   `composition` experiment.
2. Every actor opens one registered connection and begins only when instructed.
3. Typed operations are asynchronous. Barrier steps wait for operation start;
   expected blocking polls the actor-scoped wait graph before release.
4. Commit/rollback waits for the last actor operation. Assertions check the
   last SQLSTATE or a bounded role-isolated scalar `SELECT`.
5. Completion, cancellation, validation failure, timeout, shutdown, and
   emergency stop all roll back/close every opened actor.

### Workload And Emergency Stop

Workers acquire at most the configured connection-pool semaphore, use seeded
per-worker random sources, execute real transactions, and sample phases. Safety
checks cancel on operation/row/WAL/temp/error/latency bounds. WAL and temp
counters are PostgreSQL-wide conservative guards. Emergency stop serializes
against mutations, cancels scenarios/compositions/workloads/queries, rolls back
actors, and verifies registered managed backends before returning evidence.

## Invariants And Expected Failure Modes

- Broken scenarios must violate their declared invariant in the declared way;
  an unexpected pass is a failed reproduction.
- Fixed scenarios must preserve the invariant and report any retries,
  conflicts, waits, or costs needed to do so.
- One idempotency key/consumer ledger entry maps to at most one side effect;
  one active queue lease maps to one owner; business/outbox state has declared
  parity; capacity and balance reflect committed work.
- Actor connection, transaction, PID, TTL, cancellation, and cleanup identity
  never detach from the registered handle.
- A composition barrier cannot release before an actor arrives; paused actors
  cannot perform other steps; expected blocking must match its exact actor.
- One statement, one sandbox role, and bounded results apply to user SQL.
- Failures surface safe error codes plus useful SQLSTATEs, while raw secrets,
  database URLs, and unrestricted SQL/server control remain unavailable.

Expected PostgreSQL failure evidence includes `40001` serialization failure,
`40P01` deadlock victim, `55P03` lock timeout/not available, and `57014`
statement cancellation. Timeouts, safety stops, explicit cancel, TTL expiry,
process shutdown, and invariant mismatch are terminal states with cleanup.

## Safety Limits, Cancellation, And Cleanup

| Boundary | Implemented limit |
| --- | --- |
| shared Go pool | 80 connections, 2 minimum, 5-minute idle lifetime |
| smoke profile | 4 workers, 8 actors, 60 seconds |
| local profile | 32 workers, 64 actors, 900 seconds; seeded basic requires confirmation |
| actor | profile cap, maximum 300-second TTL, one pending operation |
| actor operation | 60 seconds, 100 rows, 64 KiB result |
| composer | maximum 8 actors, 64 steps, 120 seconds and profile cap |
| scenario | one active per sandbox, profile/120-second cap, exact tracked objects |
| workload | 10,000 ops/s, 100 batch, 10 retries, 5,000,000 operations plus explicit row/WAL/temp budgets |
| workload evidence | 600 samples and 50,000 latency observations |
| Query Lab | 30 seconds, 1,000 rows, 1 MiB result, 32 KiB SQL |
| event/audit/artifact | 64 KiB event, 500 replay, 16 KiB audit parameters, 2 MiB artifact |

Managed sessions set statement, lock, and idle-in-transaction timeouts.
Cleanup is idempotent, never terminates an unregistered PID, and removes a
connection from the pool if role/session reset fails. Scenario cleanup drops
only tracked `scenario_*` objects; composer cleanup only owns its actor IDs.
Sandbox deletion is refused while actors, workloads, scenarios, or
compositions remain active.

## PostgreSQL Observability Configuration

`docker-compose.yml` starts PostgreSQL 16 with
`shared_preload_libraries=pg_stat_statements`, `track_io_timing=on`,
`track_wal_io_timing=on`, `track_functions=all`, `compute_query_id=on`,
`log_lock_waits=on`, `deadlock_timeout=200ms`,
`pg_stat_statements.track=all`, and `pg_stat_statements.max=5000`. These are lab
evidence settings, not blanket production recommendations.

## Test Strategy And Exact Commands

Unit tests cover catalog contracts, validation, adapter routes, result schemas,
and frontend clients/components. Real PostgreSQL tests cover actor blocking,
deadlocks, TTL, composer barriers, all 16 scenario reports, workload phases and
budgets, Query/Index boundaries, audit/events/SSE, API/MCP parity, cancellation,
emergency stop, CLI temporary sandbox cleanup, and profile seeding.

```bash
rtk make fmt
rtk make test
rtk make bootstrap
rtk docker run --rm --add-host=host.docker.internal:host-gateway \
  -e DATABASE_URL='postgres://lab:lab@host.docker.internal:54329/consistency_lab?sslmode=disable' \
  -v 'pg-consistency-lab-go-mod:/go/pkg/mod' \
  -v 'pg-consistency-lab-go-build:/root/.cache/go-build' \
  -v "$PWD:/workspace" -w /workspace golang:1.25-alpine \
  go test -count=1 -tags=integration ./...
rtk docker run --rm --add-host=host.docker.internal:host-gateway \
  -e DATABASE_URL='postgres://lab:lab@host.docker.internal:54329/consistency_lab?sslmode=disable' \
  -v 'pg-consistency-lab-go-mod:/go/pkg/mod' \
  -v 'pg-consistency-lab-go-build:/root/.cache/go-build' \
  -v "$PWD:/workspace" -w /workspace golang:1.25-bookworm \
  go test -race -count=1 -tags=integration \
  ./internal/actor ./internal/api ./internal/composer ./internal/control \
  ./internal/mcpserver ./internal/platform ./internal/scenario/execution \
  ./internal/workload
rtk make dashboard-typecheck
rtk make dashboard-test
rtk make dashboard-build
rtk docker run --rm --add-host=host.docker.internal:host-gateway \
  -v 'pg-consistency-lab-go-mod:/go/pkg/mod' \
  -v 'pg-consistency-lab-go-build:/root/.cache/go-build' \
  -v "$PWD:/workspace" -w /workspace golang:1.25-alpine go vet ./...
rtk docker run --rm --add-host=host.docker.internal:host-gateway \
  -v 'pg-consistency-lab-go-mod:/go/pkg/mod' \
  -v 'pg-consistency-lab-go-build:/root/.cache/go-build' \
  -v "$PWD:/workspace" -w /workspace golang:1.25-alpine go mod tidy
rtk docker run --rm --add-host=host.docker.internal:host-gateway \
  -v 'pg-consistency-lab-go-mod:/go/pkg/mod' \
  -v "$PWD:/workspace" -w /workspace golang:1.25-alpine go mod verify
rtk git diff --check
```

The race command uses Debian because Alpine lacks the C compiler required by
Go's race detector.

## Observed Results

### Scenario And Composer Evidence

The uncached `TestAllCatalogScenariosProduceRealComparisonReports` ran all 16
entries against one exact custom smoke sandbox. Every experiment completed,
every broken/fixed expectation matched, artifact comparison count matched the
catalog, and zero tracked scenario tables or experiment sessions remained.

Lost update produced 110/120 for `broken` and 120/120 for all four fixes;
serializable retry observed one `40001`. The deadlock runner observed a real
`40P01`. Queue blocking observed `55P03`. Index comparisons used real JSON
plans and sizes. Browser execution of `event-idempotent-consumer` showed two
side effects for two broken deliveries versus one side effect and one ledger
row for the fixed strategy, then opened the stored report.

The composer integration recorded a real blocker edge, committed two row
updates, asserted inventory version `2`, and left zero actors. The browser ran
the same default composition in temporary sandbox
`sbx_b0a9ffc6c315e51d`; it completed in approximately 96 ms, returned to zero
actors, and the exact temporary sandbox was deleted. The two pre-existing user
sandboxes were not modified by this acceptance run.

A second browser run selected the DDL template. Actor A held an
`AccessExclusiveLock` on `products`; Actor B's real `SELECT` showed an
ungranted `AccessShareLock`, `wait_event=relation`, one scoped blocker edge,
and sanitized query evidence. Rollback released the query, the experiment
completed in about 156 ms, both actors closed, and exact temporary sandbox
`sbx_031a14350dbd250c` was deleted.

### Workload, Query, Lock, And Emergency Evidence

- Browser actor acceptance used PIDs 4114 and 4161, one `transactionid` wait,
  an ungranted `ShareLock`, one blocker edge, and TTL cleanup to zero backends.
- Flash sale: 2,390 attempts, 2,388 successes, two `57014` timeouts, one retry,
  p50 6.371 ms, p95 9.153 ms, p99 12.087 ms, max 22.182 ms, and 805,310 bytes
  of database-wide WAL movement.
- Query/index: the same digest changed from sequential scan plus sort at
  1.461 ms/144 shared hits to index scan at 0.155 ms/8 hits/2 reads; both plans
  were stored.
- A custom serializable workload reached 2,944 successes while two workers
  were visible. Emergency stop completed in about 517 ms and left zero
  `pcl/%` backends.
- MCP integration started/observed/emergency-stopped a real workload, then ran
  a real capacity scenario and verified MCP-source audits.

### Final Validation

The 2026-07-22 clean pass produced:

- `make test`: all database-free packages passed;
- uncached `go test -count=1 -tags=integration ./...`: all packages passed in
  one concurrent run; actor 6.537 s, API 0.324 s, CLI 0.218 s, composer
  4.849 s, MCP 5.290 s, platform 5.036 s, scenario execution 3.231 s, and
  workload 10.155 s;
- race run: actor 7.604 s, API 1.466 s, composer 5.597 s, control 1.193 s,
  MCP 6.431 s, platform 5.837 s, scenario execution 4.150 s; the final custom-
  query/batch workload race rerun passed in 9.115 s;
- dashboard type check passed;
- Vitest: 2 files and 4 tests passed;
- production build: 30 modules, CSS 13.79 kB (4.01 kB gzip), JS 261.44 kB
  (75.38 kB gzip);
- `go vet ./...`, `go mod tidy`, `go mod verify`, and `git diff --check`
  passed.

The full concurrent suite initially exposed two real isolation problems: a
natural workload test used a 64 MiB cluster-WAL budget while index scenarios
ran, and composer artifacts included unrelated global actor edges. Lifecycle
tests now use a high shared-counter ceiling plus a dedicated 1-byte WAL-stop
run, and composer snapshots filter to exact composition actor IDs. The repeated
uncached suite then passed.

### Save-Time Validation On Merged Main

The 2026-07-22 10:45 KST handoff reran validation against the exact squash-
merged `main` tree:

- `make test` passed;
- uncached `go test -count=1 -tags=integration ./...` passed; actor 7.806 s,
  API 0.357 s, CLI 0.245 s, composer 5.683 s, control 0.073 s, lab 0.402 s,
  MCP 7.568 s, platform 6.157 s, Query Lab 0.491 s, sandbox 5.907 s,
  scenario execution 3.188 s, and workload 11.860 s;
- dashboard type checking passed;
- Vitest passed 2 files and 4 tests;
- the production build passed with 30 modules, 13.79 kB CSS (4.01 kB gzip),
  and 261.44 kB JavaScript (75.38 kB gzip);
- `go vet ./...` and `go mod verify` passed;
- the post-suite database audit found two preserved ready sandboxes, zero
  active experiments, actors, workloads, scenario fixture tables, and
  `pcl/%` PostgreSQL backends;
- the API health endpoint and dashboard proxy both passed at final inspection.

One dashboard proxy request initially returned HTTP 502 while Vite recorded a
Docker host-route `ETIMEDOUT`. Direct API and dashboard-container-to-API health
requests succeeded, and the immediate dashboard proxy retry and final check
both passed. This is recorded as a transient local runtime observation, not a
reproduced application failure.

## What The Results Do Not Prove

- Smoke rows, warm local caches, and short Docker windows do not predict
  production capacity or tail latency.
- WAL/temp/database deltas are cluster-wide correlation, not attribution to a
  single workload or index strategy.
- One plan change does not prove an index is best across tenant cardinalities,
  cache states, PostgreSQL versions, and write mixes.
- Registered-backend cleanup proves lab-owned sessions were removed, not that
  unrelated sessions are idle.
- The bounded lexical SQL classifier is defense in depth; the role,
  transaction mode, extended protocol, privileges, and bounds are the actual
  safety layers, not a claim of complete SQL parsing.

## Design Decisions, Alternatives, And Trade-Offs

- One shared runtime prevents HTTP/MCP/CLI safety drift. Separate adapter SQL
  paths were rejected despite lower initial wiring cost.
- One connection per actor preserves the true transaction/PID/lock identity.
  Stateless transaction emulation cannot reproduce blocking correctly.
- Deterministic barriers and catalog polling replace sleep-based scheduling.
- Scenario runners create disposable fixtures inside the selected sandbox
  instead of mutating shared seed tables; exact tracked cleanup preserves user
  data and supports repeatability.
- Composer is a small validated JSON state machine rather than a general SQL
  workflow language. It reuses typed actor operations and bounded assertions.
- Extended protocol plus sandbox roles is the SQL boundary. A full AST parser
  remains useful future defense but is not required to prevent cross-schema or
  server control in this local design.
- Worker and connection counts are separate so acquisition pressure remains
  measurable.
- Cluster WAL/temp budgets are intentionally conservative. Exact per-workload
  WAL attribution would require a different instrumentation contract.
- Typed index operations trade flexibility for safe identifiers, reviewed
  predicates, and constraint protection.
- Durable ordered events precede SSE fan-out; in-memory-only notification
  cannot support reconnect replay.
- Compact SVG sparklines avoid a dashboard chart dependency while retaining
  real measurements.

## Known Limitations And Operational Risks

- Index create/drop is synchronous at the adapter boundary; PostgreSQL progress
  is visible but no cancellable index-operation handle exists.
- JSON plans do not yet have a visual node-diff tree or per-digest
  experiment-window `pg_stat_statements` delta.
- Function execution uses Query Lab; function creation, trigger-free clone
  comparison, and durable recent-function-error history are absent.
- Monitoring does not expose every `pg_stat_io` dimension, COPY progress,
  selectable time ranges, pause/resume, or chart tooltips.
- A process crash may leave a durable active record even though PostgreSQL
  disconnected and rolled back; startup reconciliation is pending.
- Event retention cleanup is approximate and runs every 100 publishes.
- The guarded local profile was preserved rather than reseeded in this change;
  a separately confirmed heavy profile is not implemented.
- Scenario/composer artifacts are bounded JSON; markdown export is pending.
- The API is loopback-only, MCP is local stdio, and cross-process coordinated
  emergency stop/authentication are not implemented.

## Concrete Next Steps

1. Make index builds asynchronous/cancellable and add a structured before/
   after plan-node diff with per-digest metric windows.
2. Reconcile durable active experiment/workload records against registered
   backends during process startup.
3. Add a visual composition timeline and versioned user-saved templates over
   the existing reviewed built-in schedules.
4. Expand DBM with `pg_stat_io`, COPY progress, time windows, pause/resume, and
   interactive real-sample charts.
5. Add markdown report export from existing bounded scenario/composition/query
   artifacts.
6. Measure and document the guarded local profile before considering an
   explicitly confirmed heavy profile.
