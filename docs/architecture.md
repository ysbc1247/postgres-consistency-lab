# Architecture

## Goal

The lab makes PostgreSQL correctness failures, lock behavior, plan changes, and
operational pressure reproducible, measurable, and explainable. Adapters never
own database behavior; one shared runtime makes CLI, HTTP/SSE, MCP, and the
dashboard observe the same invariants and safety rules.

## Runtime Boundaries

```text
CLI ─────────────────────────┐
                             │
MCP stdio (32 tools) ────────┼── internal/platform.Runtime ── PostgreSQL 16
                             │                │                    │
React dashboard ── HTTP REST ┘                │                    ├─ lab_control metadata
                  └─ ordered SSE              │                    └─ lab_sbx_* schemas
                                              │
                     ┌────────────────────────┼────────────────────────┐
                     │                        │                        │
            scenario/composer          actor/workload       query/monitoring/visualization
```

Go owns the services and PostgreSQL access. The React/Vite dashboard calls the
loopback API and never receives database credentials. REST handles commands and
snapshots; durable ordered SSE events invalidate client state. MCP uses stdio
and invokes the same in-process services. CLI scenario comparisons use the
same runtime and structured scenario reports.

## Component Responsibilities

### Sandboxes And Database Boundary

`internal/sandbox` verifies the lab marker, creates opaque `lab_sbx_*` schemas,
and grants a generated non-login runtime role only its schema. Query Lab and
composer invariant assertions use PostgreSQL extended-protocol execution under
that role, a sandbox search path, read/write mode, timeouts, and result bounds.
Typed index operations construct identifiers from inspected catalog metadata.

### Control Plane

`internal/control` persists experiments, ordered events, actors, actor
operations, workload samples, artifacts, and mutation audit in `lab_control`.
State transitions use compare-and-update checks. Events are written before SSE
fan-out and replay in sequence. Workload rows and scenario fixtures remain in
disposable sandbox schemas; evidence remains in the control schema.

### Managed Actors And Composer

Each actor owns one PostgreSQL connection, backend PID, cancellation context,
TTL, and transaction state. Blocking operations return an operation handle
instead of holding an adapter request. Observation joins `pg_stat_activity`,
`pg_locks`, and `pg_blocking_pids` to registered identities.

`internal/composer` opens one to eight actors and executes one to 64 explicit
steps: begin, typed operation, barrier arrival/release, commit, rollback,
SQLSTATE assertion, or read-only invariant assertion. An `expectBlocked`
barrier polls until the exact actor is blocked and stores a snapshot filtered
to the composition's actor IDs. Every exit path rolls back and closes actors.

### Scenario Execution

`internal/scenario` owns stable story, invariant, strategy, evidence, family,
and status metadata. `internal/scenario/execution` owns the 16 asynchronous
real-PostgreSQL comparison runners. Each strategy has deterministic barriers or
catalog evidence, declares whether the invariant should hold, and returns
metrics/evidence. Runners create only exact `scenario_*` objects inside one
sandbox, store `scenario_report`, and remove those objects and sessions.

### Workloads, Queries, And Monitoring

`internal/workload` runs 12 presets or custom mixes over 14 reviewed operations
with separate worker/connection limits, explicit phases, retries, SQLSTATEs,
percentiles, operation/row/WAL/temp budgets, cancellation, and cleanup.
Database WAL/temp deltas are conservative cluster-wide signals, not exact
attribution.

`internal/querylab` executes one bounded statement, captures structured JSON
plans, and performs typed create/drop index operations. `internal/monitoring`
labels live gauges, cumulative counters, derived rates, sessions, locks, top
queries, relations, functions, triggers, maintenance progress, state
distributions, and wait-event distributions. `internal/workload` stores exact
interval counters, histogram buckets, worker/pool states, and bounded hot
targets rather than asking the dashboard to infer them from totals.

`internal/visualization` is a read-only evidence composition boundary. It joins
one experiment with bounded chronological events, artifacts, plans, workload
samples, phase ranges, composer lock snapshots, and optional live monitoring.
It marks absent historical sources explicitly as unavailable. Sandbox topology
inspection separately returns bounded catalog DTOs for tables, columns,
foreign keys, indexes, functions, and triggers.

The dashboard resolves one shared interval from the evidence retained by the
active page. Relative 1m/5m/15m windows anchor to the latest retained timestamp,
not wall-clock time, so the same control works for live views and durable
replays. Full-retention and validated absolute ranges use the same inclusive
filter for charts, phase bands, events, lock snapshots, latency histograms,
worker states, and hot targets. Current gauges and cumulative run totals remain
explicitly labeled instead of being misrepresented as historical values.

### Aggregate Safety

HTTP and MCP mutations take a shared runtime read lease. Emergency stop takes
the write side, rejects new mutations, cancels active scenario/composition/
workload/query work, rolls back registered actors, and verifies only lab-owned
backends. No API accepts an arbitrary backend PID. Sandbox deletion refuses
while a managed owner is active.

## Package Direction

```text
cmd/
├── pg-consistency-lab/       CLI composition root
├── pg-consistency-api/       loopback HTTP/SSE composition root
└── pg-consistency-mcp/       stdio MCP composition root

internal/
├── actor/                    managed connections, operations, lock evidence
├── api/                      REST and replayable SSE adapter
├── cli/                      scenario-list/run adapter
├── composer/                 bounded multi-actor scheduler and assertions
├── control/                  durable lifecycle, events, audit, artifacts
├── database/                 marked PostgreSQL pool configuration
├── lab/                      legacy lost-update service facade
├── mcpserver/                32-tool structured stdio adapter
├── monitoring/               PostgreSQL operational snapshots
├── platform/                 shared service composition and emergency lease
├── querylab/                 bounded SQL, plans, typed indexes
├── sandbox/                  disposable schema/profile lifecycle
├── scenario/
│   ├── execution/            all catalog comparison runners
│   └── transaction/lostupdate/
├── visualization/            bounded experiment replay composition
└── workload/                 bounded concurrent traffic and evidence
```

Core services do not import dashboard, HTTP, MCP, or CLI transport types.

## Public Adapter Contracts

- CLI: `list`; `run <scenario> [--strategy ...] [--format text|json]`.
- HTTP: discovery/sandboxes, `POST /scenario-runs`, `POST /compositions`,
  experiments/artifacts, actors/operations/locks, workloads, queries/indexes,
  monitoring, sandbox topology, experiment replay, SSE, and emergency stop
  under `/api/v1`.
- MCP: 32 structured tools including `lab_run_scenario` and
  `lab_run_composition`; no shell or CLI-output parsing.
- Dashboard: eleven evidence-backed pages. Scenarios runs all 16 comparisons;
  Transaction & Lock Lab includes direct actor controls and JSON composition;
  Experiment Workspace correlates replay, phases, workload metrics, locks,
  plans, topology, and raw evidence under one shared cursor.

## Design Constraints

- Prefer explicit barriers and state machines over sleeps.
- Use real PostgreSQL for behavior evidence.
- A broken strategy must violate its invariant in the expected way.
- A fixed strategy must preserve the invariant and expose its trade-off.
- Do not infer production capacity from smoke latency or warm-cache plans.
- Missing historical measurements are unavailable, never numeric zero.
- Retain and return bounded event, sample, histogram, topology, and browser
  windows; downsample before increasing a bound.
- Browser monitoring history is capped at 360 snapshots and reset when sandbox
  identity changes. Time-range controls never combine evidence across sandboxes.
- Keep every mutation bounded, audited, cancellable where asynchronous, and
  scoped to registered lab ownership.
