# Postgres Consistency Lab

An executable PostgreSQL failure-engineering platform for reproducing transaction anomalies, inspecting live contention, comparing query and index strategies, generating bounded workload pressure, and preserving the database evidence behind every result.

The project runs against real PostgreSQL 16. It combines a Go control plane, a React/TypeScript dashboard, a CLI, REST and SSE interfaces, and an MCP stdio server. All clients use the same services, safety limits, sandbox model, and durable experiment records.

**16 deterministic scenarios · 12 workload presets · 14 workload operations · 11 dashboard workspaces · 32 MCP tools**

![Experiment Workspace showing a completed flash-sale workload replay](docs/assets/readme/experiment-workspace.jpg)

The Experiment Workspace aligns lifecycle events, workload samples, worker states, PostgreSQL waits, and saved plans on one inspection timeline. Missing historical evidence is labeled unavailable; it is never rendered as a synthetic zero.

## Navigate

- [Capabilities](#capabilities)
- [Dashboard walkthrough](#dashboard-walkthrough)
- [Quick start](#quick-start)
- [Deterministic scenario catalog](#deterministic-scenario-catalog)
- [Workload engine](#workload-engine)
- [Architecture](#architecture)
- [Interfaces](#interfaces)
- [Safety model](#safety-model)
- [Evidence and measurement semantics](#evidence-and-measurement-semantics)
- [Validation](#validation)
- [Documentation](#documentation)

## Why This Project Exists

Database failures usually emerge at boundaries: two requests observe the same state, transactions acquire locks in a different order, a queue lease outlives its worker, an index helps reads while multiplying write cost, or an event publish escapes the transaction that produced it.

Postgres Consistency Lab turns those failures into controlled experiments. A run is useful only when it makes the invariant explicit, reproduces the broken behavior deterministically, executes a practical fix through the same PostgreSQL path, records structured evidence, and cleans up its exact sandbox resources.

This is not a generic CRUD application, a synthetic chart demo, or a production administration console. It is a loopback-only local platform for database correctness, performance, concurrency, and observability work.

## Capabilities

| Area | What the platform does | Evidence produced |
| --- | --- | --- |
| Deterministic scenarios | Runs broken and fixed strategies for transaction, lock, queue, index, and event-consistency failures | Invariant state, SQLSTATEs, commits, retries, timings, plan nodes, row ownership, WAL, and cleanup outcome |
| Managed transactions | Opens TTL-bounded actors backed by dedicated PostgreSQL connections; begins, executes, commits, rolls back, cancels, and closes them independently | Backend PID, transaction state, lock ownership, wait event, blocker identity, operation status |
| Transaction composer | Executes explicit multi-actor schedules with barriers, assertions, and reusable contention templates | Ordered actor steps, barrier state, assertions, locks, failures, and final cleanup |
| Workload Studio | Runs production-shaped operation mixes with configurable concurrency, pool pressure, skew, isolation, retry policy, rate, and safety budgets | Throughput, p50/p95/p99, acquisition latency, SQLSTATEs, retries, WAL/temp deltas, worker states, histograms, and hot targets |
| Query Lab | Parses and executes one extended-protocol statement under a generated sandbox role with mode, time, row, and byte bounds | Bounded rows, result bytes, SQLSTATE, WAL delta, normalized query, and structured JSON plan |
| Index Studio | Creates typed sandbox indexes and drops only confirmed non-constraint indexes | Index definition, size, usage, build status, and before/after plan evidence |
| PostgreSQL DBM | Reads current sessions, locks, wait events, database counters, statement statistics, relations, indexes, functions, triggers, and maintenance progress | Labeled gauges, cumulative counters, interval rates, wait-for topology, and bounded time series |
| Experiment replay | Persists experiment state, events, artifacts, phases, plans, and workload observations | Synchronized replay DTOs with explicit source availability and retained-time bounds |
| Sandbox topology | Inspects the real schema graph instead of reconstructing it from display labels | Tables, foreign keys, indexes, functions, triggers, and row estimates |
| Operational controls | Audits mutations, cancels owned work, expires abandoned actors, and provides a global emergency stop | Action parameters, outcome, safe error code, cancellation reason, and verified cleanup |

## Dashboard Walkthrough

### Deterministic failure and fix comparison

![Deadlock comparison showing opposite and stable lock ordering](docs/assets/readme/deadlock-comparison.jpg)

The deadlock scenario runs two transactions against the same rows. Opposite lock ordering records PostgreSQL `40P01` and a deadlock victim; stable ordering preserves both commits. The artifact keeps expectation, observed invariant, metrics, SQLSTATE summary, strategy evidence, duration, and cleanup status together.

### Bounded workload pressure

![Workload Studio showing the flash-sale preset and retained telemetry](docs/assets/readme/workload-studio.jpg)

Workload Studio exposes the complete traffic and safety envelope. The flash-sale preset concentrates writes on a small inventory set while the result view correlates success and failure rates, latency percentiles, histogram buckets, worker states, pool pressure, hot keys, SQLSTATEs, rows, WAL, and the safety limit that ended the run.

### PostgreSQL database monitoring

![Database monitoring showing rates, counters, and shared time controls](docs/assets/readme/database-monitoring.jpg)

DBM keeps current gauges, cumulative PostgreSQL counters, and derived interval rates visibly distinct. Charts and replays share `1m`, `5m`, `15m`, all-retained, and custom absolute time ranges. Live capture can be paused without changing the selected range or inventing missed samples.

### Eleven evidence-backed workspaces

| Workspace | Primary use |
| --- | --- |
| Overview | Platform health, active sandbox, limits, service readiness, and recent experiment state |
| Experiment Workspace | Correlated lifecycle, metrics, waits, actor lanes, plans, and event inspection |
| Sandboxes | Create, seed, select, inspect, and delete isolated schemas and runtime roles |
| Scenarios | Browse and run all broken-versus-fixed comparisons and open saved artifacts |
| Transaction & Lock Lab | Hold real transactions, execute blocking operations, inspect wait chains, and compose schedules |
| Workload Studio | Configure and run bounded traffic profiles, then inspect live and durable telemetry |
| Query Lab | Execute role-isolated statements and inspect tree, flame, diff, and JSON plan views |
| Index Studio | Inspect index inventory and perform validated create/drop operations |
| Function Lab | Inspect PostgreSQL functions, volatility, parallel safety, definitions, and triggers |
| Database Monitoring | Inspect sessions, locks, queries, tables, indexes, functions, progress, and rates |
| Experiment History | Review durable status, artifacts, cancellation state, and replayable evidence |

The dashboard uses no fixture or demo telemetry. Empty, incomplete, and unavailable states reflect the backend contract directly.

## Quick Start

Docker with Compose is the only required host dependency. The Makefile runs Go and Node tooling in versioned containers and publishes every service on loopback only.

Start the API:

```bash
make api
```

In a second terminal, start the dashboard:

```bash
make dashboard
```

Open [http://127.0.0.1:15174](http://127.0.0.1:15174). The API is available at [http://127.0.0.1:18082/api/v1/health](http://127.0.0.1:18082/api/v1/health), and PostgreSQL is published at `127.0.0.1:54329`.

A useful first run is:

1. Create a seeded `smoke` sandbox.
2. Open **Scenarios** and run `tx-lost-update` or `lock-deadlock-order`.
3. Inspect the comparison artifact.
4. Open **Workload Studio**, choose a preset, and start a bounded run.
5. Correlate the run in **Experiment Workspace** and **Database Monitoring**.

For startup, verification, shutdown, reset, and troubleshooting details, use the [complete local launch runbook](docs/launching/README.md).

### Run scenarios from the CLI

List the catalog and execute a full comparison:

```bash
make run ARGS="list"
make run ARGS="run tx-lost-update"
```

Run one strategy and return structured JSON:

```bash
make run ARGS="run tx-lost-update --strategy serializable_retry --format json"
make run ARGS="run queue-skip-locked --format json"
```

The CLI creates a disposable smoke sandbox, runs the scenario through the same domain service used by the API and MCP server, emits the result, and removes only that scenario's exact objects and sessions.

### Start the MCP server

```bash
make mcp
```

The stdio server exposes 32 structured tools for sandbox, scenario, composition, actor, lock, workload, query, index, monitoring, experiment, and emergency-stop operations. It calls the shared Go runtime directly; it does not shell out to the CLI or parse console output.

## Deterministic Scenario Catalog

Every catalog entry is implemented and runs a broken-versus-fixed comparison against real PostgreSQL.

| Family | Scenario | Comparison |
| --- | --- | --- |
| Transaction | `tx-lost-update` | stale read/overwrite vs atomic update, optimistic versioning, `SELECT FOR UPDATE`, and serializable retry |
| Transaction | `tx-write-skew` | repeatable-read write skew vs serializable retry |
| Transaction | `tx-capacity-phantom` | check-then-insert capacity race vs locked capacity counter |
| Transaction | `tx-idempotency-race` | concurrent existence check vs unique idempotency ledger |
| Lock | `lock-deadlock-order` | opposite row order vs stable row order |
| Lock | `lock-hot-row-contention` | read-modify-write counter vs atomic update |
| Queue | `queue-double-claim` | unlocked selection vs `FOR UPDATE SKIP LOCKED` claim |
| Queue | `queue-skip-locked` | blocking `FOR UPDATE` vs independent `SKIP LOCKED` progress |
| Queue | `queue-stuck-lease` | ready-only claim vs expired-lease recovery |
| Index | `idx-bad-composite-order` | wrong leading column vs tenant/time access order |
| Index | `idx-partial-comparison` | full status index vs predicate-matched partial index |
| Index | `idx-covering-comparison` | heap-dependent scan vs `INCLUDE` covering index |
| Index | `idx-write-amplification` | minimal indexes vs five secondary indexes under writes |
| Event | `event-missing-after-commit` | process-local publish after commit vs transactional outbox |
| Event | `event-transactional-outbox` | split transactions vs business row and event in one transaction |
| Event | `event-idempotent-consumer` | repeated side effect vs consumer ledger deduplication |

Scenario runners use explicit barriers or observed PostgreSQL lock state instead of timing sleeps. A report passes only when the broken path fails in the expected way, the fixed path preserves the invariant, and cleanup succeeds.

## Workload Engine

The workload runner has separate warm-up, measurement, and cool-down windows. It can rate-limit traffic or run as fast as the configured worker and connection envelope permits.

| Preset | Pressure shape |
| --- | --- |
| `steady-traffic` | Read-heavy product, order, session, queue, and outbox traffic |
| `peak-hour` | Recent-order and checkout pressure with tenant skew |
| `flash-sale` | Write-heavy contention on a deliberately tiny inventory set |
| `hot-tenant` | One tenant dominates reads, order lists, and writes |
| `hot-product` | One product dominates point reads and version updates |
| `queue-burst` | Concurrent `SKIP LOCKED` claims, completion, and outbox publication |
| `reporting-vs-oltp` | Historical aggregation competes with point reads and writes |
| `index-build-under-load` | Steady reads and writes during an index-build comparison |
| `function-regression` | Stored inventory function calls compete with direct updates |
| `connection-saturation` | Short transactions expose acquisition and pool pressure |
| `wal-heavy-writes` | Sustained writes generate measurable WAL deltas |
| `large-sort-hash` | Analytical queries expose temporary-file activity |

Custom mixes can combine these 14 operations:

```text
product_point_read     recent_orders           activity_update
inventory_reservation hot_inventory_update    order_create
payment_callback      idempotency_acquire      queue_claim_complete
outbox_publish        analytical_aggregation  historical_scan
large_sort            custom_sandbox_query
```

Configuration includes workers, connection-pool size, target operations per second, statements per transaction, isolation level, deterministic seed, uniform or Zipf-like distribution, hot-key and hot-tenant ratios, payload size, think time, retry count/backoff, statement and lock timeouts, and operation/WAL/temp/row budgets.

The custom SQL operation is read-only, accepts one `SELECT`, executes under the generated non-login sandbox role, and stops at bounded row and byte limits.

## Architecture

```mermaid
flowchart LR
    UI["React + TypeScript dashboard"] -->|REST commands and snapshots| API["Go HTTP API"]
    API -->|ordered SSE events| UI
    CLI["Go CLI"] --> RUNTIME["internal/platform.Runtime"]
    MCP["MCP stdio server"] --> RUNTIME
    API --> RUNTIME

    RUNTIME --> SANDBOX["Sandbox and control metadata"]
    RUNTIME --> ACTORS["Actors and transaction composer"]
    RUNTIME --> SCENARIOS["Deterministic scenario runners"]
    RUNTIME --> WORKLOADS["Workloads and monitoring"]
    RUNTIME --> QUERY["Query, index, and visualization services"]

    SANDBOX --> PG[("PostgreSQL 16")]
    ACTORS --> PG
    SCENARIOS --> PG
    WORKLOADS --> PG
    QUERY --> PG

    PG --> CONTROL["lab_control schema"]
    PG --> DATA["lab_sbx_* disposable schemas"]
```

### Component boundaries

- Go owns PostgreSQL access, orchestration, safety, durable experiment state, HTTP, SSE, CLI, and MCP composition.
- React owns interaction and visualization. It never connects to PostgreSQL and never reconstructs database evidence from labels or transport text.
- `lab_control` owns sandbox registrations, actors, experiments, events, artifacts, audits, and workload samples.
- Each disposable `lab_sbx_*` schema owns its workload data and is paired with a generated non-login runtime role.
- Scenario and experiment packages return structured domain results; transport adapters only translate those results.
- Recharts handles conventional time series. Native SVG renders PostgreSQL-specific wait graphs, plan trees, actor lanes, topology maps, histograms, and heatmaps.

## Interfaces

| Interface | Role |
| --- | --- |
| CLI | Catalog discovery and deterministic scenario execution, including JSON output |
| REST | Commands and current/durable snapshots under `/api/v1` |
| SSE | Ordered live and replayed experiment events from `/api/v1/events` |
| Dashboard | Complete local operator interface over REST and SSE |
| MCP stdio | Structured agent access over the same in-process services |

High-value REST groups:

| Route family | Operations |
| --- | --- |
| `/api/v1/sandboxes` | List, create, inspect schema/topology, and delete |
| `/api/v1/scenario-runs`, `/api/v1/compositions` | Start deterministic comparisons and actor schedules |
| `/api/v1/actors`, `/api/v1/locks` | Manage sessions and inspect live blocking evidence |
| `/api/v1/workloads` | List, start, inspect, and cancel bounded workloads |
| `/api/v1/monitoring` | Read PostgreSQL instance, session, lock, statement, relation, function, and progress state |
| `/api/v1/queries`, `/api/v1/indexes` | Run bounded statements and perform typed index changes |
| `/api/v1/experiments` | List, inspect, cancel, replay, and retrieve artifacts |
| `/api/v1/events` | Consume ordered SSE with bounded replay |
| `/api/v1/emergency-stop` | Cancel and clean up only lab-owned work |

See [the platform design](docs/design/experiment-platform.md) for service responsibilities and [the architecture overview](docs/architecture.md) for the runtime and data boundaries.

## Safety Model

Real locks, long transactions, DDL, pressure, and failure are useful only inside enforceable boundaries.

| Guardrail | Enforcement |
| --- | --- |
| Lab identity | Every mutating operation verifies the database-level lab marker |
| Isolation | Mutations target registered sandbox schemas through generated non-login roles |
| Managed sessions | Actor owner, purpose, backend PID, start time, TTL, cancellation, and state are registered |
| Time bounds | Statement, lock, idle-in-transaction, actor TTL, query, composition, and workload durations are capped |
| Resource bounds | Profiles cap actors, workers, connections, steps, rows, result bytes, WAL, temp usage, and concurrent work |
| Query boundary | One extended-protocol statement, explicit mode, generated role, bounded results, and sandbox-qualified objects |
| Cancellation | Workloads, queries, experiments, and registered actor operations have explicit cancellation paths |
| Emergency stop | Cancels workloads, rolls back actors, and cancels only registered lab-owned backend PIDs |
| Cleanup | Exact scenario objects and sessions are removed; abandoned actors expire idempotently |
| Audit | Every API and MCP mutation records parameters, sandbox, timing, outcome, and safe error code |

Heavy scale is never the default. Larger profiles and extended limits require explicit confirmation. The platform does not expose PostgreSQL superuser credentials to the dashboard or MCP client and never terminates an unregistered backend PID.

## Evidence and Measurement Semantics

- Workload results separate baseline, active measurement, and recovery windows.
- Latency and connection acquisition are summarized as p50/p95/p99/max and retained in fixed histogram buckets.
- Operation and SQLSTATE counters are attributed per interval; worker and pool states are sampled explicitly.
- PostgreSQL WAL, transaction, block, and temp counters are interval deltas but may include other local control-plane activity. They show observed change, not perfect per-workload attribution.
- Query plans are preserved as structured JSON and flattened plan nodes, not parsed terminal output.
- SSE replay is bounded to 500 events; workload history is bounded to 600 samples per run; browser monitoring history is bounded to 360 snapshots.
- Time-series controls select recent `1m`, `5m`, `15m`, all retained evidence, or an absolute custom range. Downsampling never changes totals or fills missing history.
- Local Docker results compare strategies under one controlled environment. They are not production capacity claims.

The full methodology and acceptance-run caveats are in [docs/benchmarking.md](docs/benchmarking.md).

## Seeded PostgreSQL Model

The default smoke profile creates a connected commerce and operations model with 11 tables, including tenants, users, products, inventory, orders, order items, payments, idempotency keys, jobs, outbox events, and API request history. It also installs index-rich access paths, three functions, two triggers, queue behavior, and deterministic skew.

This data shape supports point reads, tenant feeds, inventory reservations, callbacks, deduplication, queue claims, outbox publication, historical scans, aggregations, sorts, function calls, and index comparisons without turning the default launch into a scale test.

See [the production workload model](docs/design/production-workload-model.md) for table contracts, traffic shapes, and profile limits.

## Validation

Run the complete local validation surface:

```bash
make test
make test-integration
make dashboard-typecheck
make dashboard-test
make dashboard-build
```

`make test-integration` uses the real Docker PostgreSQL instance. Mocks are not accepted as evidence for locking, isolation, queue ownership, query plans, or other PostgreSQL behavior.

## Repository Layout

```text
.
├── cmd/
│   ├── pg-consistency-api/       # REST + SSE process
│   ├── pg-consistency-lab/       # scenario CLI
│   └── pg-consistency-mcp/       # MCP stdio process
├── dashboard/                    # React, TypeScript, Vite, Recharts, native SVG
├── db/bootstrap/                 # lab marker and control-plane schema
├── internal/
│   ├── actor/                    # managed PostgreSQL sessions
│   ├── api/                      # HTTP transport
│   ├── composer/                 # bounded multi-actor schedules
│   ├── control/                  # experiments, events, artifacts, audit
│   ├── mcpserver/                # structured MCP adapter
│   ├── monitoring/               # PostgreSQL DBM snapshots
│   ├── platform/                 # shared runtime composition root
│   ├── querylab/                 # role-isolated statement execution
│   ├── sandbox/                  # schema, role, profile, and seed lifecycle
│   ├── scenario/execution/       # deterministic scenario runners
│   ├── visualization/            # replay and topology DTOs
│   └── workload/                 # bounded operation-mix runner
├── docs/
│   ├── adr/                      # architecture decisions
│   ├── assets/readme/            # verified project screenshots
│   ├── design/                   # platform and workload contracts
│   ├── implementations/          # detailed implementation records
│   └── launching/                # local operations runbook
├── scenarios/                    # scenario write-ups
├── benchmarks/                   # benchmark artifact guidance
└── reports/generated/            # generated experiment reports
```

## Documentation

- [Documentation index](docs/README.md)
- [Complete local launch runbook](docs/launching/README.md)
- [Architecture overview](docs/architecture.md)
- [Experiment platform design](docs/design/experiment-platform.md)
- [Production workload model](docs/design/production-workload-model.md)
- [Scenario catalog](docs/scenarios.md)
- [Benchmarking methodology](docs/benchmarking.md)
- [Development and validation workflow](docs/development.md)
- [Implementation records](docs/implementations/)

The implementation records contain exact changed files, endpoints, invariants, failure modes, safety limits, validation commands, observed results, trade-offs, limitations, and follow-up work for each shipped vertical slice.
