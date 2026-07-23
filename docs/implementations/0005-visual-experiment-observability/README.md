# Visual Experiment And Diagnosis Environment

## Problem And Production Motivation

The interactive platform delivered real PostgreSQL state, but its dashboard was
still primarily a collection of metric cards, JSON blocks, and wide tables. A
user could operate the lab, yet reconstructing an incident required mentally
joining lifecycle events, workload phases, tail latency, connection pressure,
lock evidence, query plans, indexes, and durable history.

Production database diagnosis is temporal and relational. Engineers need to
see what changed, which sessions waited, whether latency shifted with a phase,
which targets became hot, how a plan changed, and what evidence is missing. The
dashboard therefore needed a reusable visualization system backed by explicit,
bounded server contracts—not frontend guesses or fabricated zero values.

## Goals, Non-Goals, And Acceptance Criteria

### Goals

- Add a synchronized Experiment Workspace with a shared cursor, time window,
  pause/resume, phase bands, durable events, workload metrics, lock snapshots,
  actor lanes, plans, and evidence inspection.
- Convert core pages from card/table-only presentation into live and historical
  PostgreSQL views while preserving every existing operation.
- Add bounded server DTOs for historical replay and sandbox topology.
- Persist real workload interval deltas, latency histograms, worker states,
  connection-pool pressure, hot targets, and operation/SQLSTATE deltas.
- Label scope, sampling interval, PostgreSQL version, cumulative values, rates,
  and unavailable evidence explicitly.
- Use one maintained chart library for standard charts and small domain SVG
  views for wait graphs, transaction lanes, plan trees, and schema topology.
- Keep retained data and render work bounded, accessible, responsive, and
  usable with reduced motion.

### Non-Goals

- Replacing Grafana, pgAdmin, or a production APM service.
- Claiming exact workload attribution for cluster-wide WAL, temp, or database
  counters.
- Persisting high-frequency raw samples without limits.
- Inferring historical lock state where no snapshot was captured.
- Building a general graph editor or unrestricted SQL/DDL console.
- Making synchronous typed index builds asynchronous; that remains a later
  control-plane task.

### Acceptance Criteria

1. A flash-sale run renders real throughput, error, retry, percentile,
   distribution, worker-state, hot-target, pool, and budget evidence.
2. A row-lock composition and a deadlock scenario produce visual wait and
   broken-versus-fixed evidence.
3. Query Lab renders a plan tree and relative-work view and compares a before
   and after plan without string-parsing CLI output.
4. Sandbox inspection renders real tables, foreign keys, heap/index/TOAST
   ownership, columns, indexes, functions, and triggers.
5. Experiment History replays lifecycle events, metrics, and captured lock
   evidence after refresh and after API restart.
6. Missing evidence is labeled unavailable; it is never silently mapped to
   zero.
7. Unit, real-PostgreSQL integration, dashboard typecheck/test/build, selected
   race, vet, and module verification pass.
8. Desktop and 430-pixel responsive browser checks complete without document
   horizontal overflow or visible server errors.

## Architecture And Component Boundaries

```text
PostgreSQL catalogs / control records / live sessions
                         │
       ┌─────────────────┼─────────────────┐
       │                 │                 │
 sandbox.Topology  monitoring.Snapshot  control events + artifacts
       │                 │                 │
       └────────────── visualization.Replay ───────────────┐
                                                           │
              GET /sandboxes/{id}/topology                 │
              GET /experiments/{id}/replay                 │
                                                           ▼
React LabProvider ── bounded live buffers ── shared time selection
                                                           │
                        ┌──────────────────────────────────┼─────────┐
                        │                                  │         │
                 Recharts primitives                domain SVG   inspectors
                 time/area/bar/line               locks/schema   raw detail
```

`internal/visualization` is an application service. It composes durable control
records, exact experiment events, workload reports, saved plan artifacts,
captured lock snapshots, phase ranges, and optional live monitoring. It does
not import HTTP or dashboard types.

`internal/sandbox` owns catalog topology because sandbox identity and qualified
schema ownership live there. `internal/monitoring` owns live state semantics and
PostgreSQL catalog/statistics snapshots. `internal/workload` owns workload
telemetry at the point where operations and worker states are actually known.

The dashboard's `visualization/` directory owns pure evidence transforms and
reusable presentation. Recharts 3.10.0 is the single standard chart dependency.
Wait graphs, transaction lanes, topology, plan trees, heatmaps, and state
matrices use bounded native SVG/HTML because their semantics are domain-specific
and do not justify another graph library.

## Exact Files, Packages, Endpoints, And Configuration

### Go service and transport

- `internal/visualization/service.go` adds `Replay`, `MeasurementScope`,
  `PhaseRange`, and categorized `TimelineEvent` contracts.
- `internal/control/store.go` adds exact-experiment event listing with a hard
  maximum of 500 chronological events.
- `internal/sandbox/manager.go` adds `InspectTopology` and bounded catalog DTOs
  for tables, columns, foreign keys, indexes, functions, and triggers.
- `internal/monitoring/service.go` adds PostgreSQL version, sampling interval,
  measurement scope, session-state distribution, wait-event distribution,
  heap/index/TOAST bytes, and structured index metadata.
- `internal/workload/manager.go` adds interval operation/error/transaction/row
  deltas, 14 fixed latency buckets, worker-state snapshots, pool pressure, and
  a top-12 view over a 512-key bounded hot-target map. Persisted reads restore
  the complete durable `workload_report`, not only the summary columns in
  `lab_control.workload_runs`.
- `internal/platform/runtime.go` composes one visualization service with the
  same control, workload, and monitoring instances used by adapters.
- `internal/api/server.go` adds:
  - `GET /api/v1/experiments/{experimentId}/replay`;
  - `GET /api/v1/sandboxes/{sandboxId}/topology`;
  - `visualization_replay` and `sandbox_topology` capabilities.

### Dashboard

- `dashboard/src/visualization/model.ts` contains bounded retention,
  downsampling, windowing, phase construction, histogram/state transforms,
  plan parsing, semantic node matching, and timeline selection.
- `dashboard/src/visualization/Primitives.tsx` contains panels, time controls,
  missing-evidence state, and synchronized line/area/bar charts.
- `dashboard/src/visualization/Graphs.tsx` contains the experiment timeline,
  wait-for graph, actor lanes, and schema topology.
- `dashboard/src/visualization/EvidenceViews.tsx` contains latency heatmaps,
  worker matrices, budgets, hot targets, plan tree/flame/diff views.
- `dashboard/src/pages/ExperimentWorkspacePage.tsx` is the new synchronized
  workspace.
- `OverviewPage.tsx`, `SandboxesPage.tsx`, `ScenariosPage.tsx`,
  `LockLabPage.tsx`, `WorkloadPage.tsx`, `QueryPage.tsx`, `IndexPage.tsx`,
  `FunctionPage.tsx`, `MonitoringPage.tsx`, and `HistoryPage.tsx` now consume the
  shared visual system while retaining their original controls.
- `dashboard/src/hooks/useLab.tsx` originally retained at most 240 live monitoring snapshots
  and 500 SSE events, rejects duplicate tail entries, and owns the shared time
  selection. Implementation 0006 increases only the monitoring bound to 360 and
  replaces the original window selector with the shared range contract.
- `dashboard/src/components/ErrorBoundary.tsx` contains page-level render
  failures and exposes an accessible recovery action.
- `dashboard/src/App.tsx` adds the eleventh page and lazy-loads every page so
  Recharts is not part of the initial application chunk.
- `dashboard/src/styles.css` defines evidence semantics, responsive layouts,
  focus states, horizontal inner scrolling for dense SVG/table content, and a
  `prefers-reduced-motion` override.
- `dashboard/package.json` and `package-lock.json` pin Recharts 3.10.0 and the
  matching React 19 `react-is` runtime.
- `Makefile` and `dashboard/vite.config.ts` place the API and dashboard on the
  idempotent `pg-consistency-lab-net` Docker network. The dashboard proxies to
  `http://pg-consistency-api:8080`, while both published ports remain bound to
  `127.0.0.1`. This removes the intermittent Docker Desktop host-hairpin timeout
  observed on the earlier proxy path.

## Request, Transaction, Concurrency, And Data Flow

### Historical replay

1. The client selects one durable experiment.
2. The API loads its experiment row, at most 500 exact events, all bounded
   artifacts, an optional durable workload report and samples, and PostgreSQL
   version.
3. Composer step evidence is decoded only when it is a real captured
   `LockSnapshot`; absent snapshots remain absent.
4. The service derives explicit setup/warm-up/measurement/recovery ranges from
   actual experiment and workload timestamps.
5. Active experiments may include one live monitoring snapshot; completed
   experiments never present current state as historical evidence.
6. The browser applies a shared cursor to timeline, charts, and the nearest
   captured lock snapshot.

### Workload telemetry

Each worker records its actual state transitions (`rate_wait`, `pool_wait`,
`connection_acquire`, `executing`, `retry_backoff`, `think_time`, `finished`).
Connection-slot waiting and use are atomic gauges. Operations record the real
tenant/product/queue target selected by the seeded worker RNG. Completion
records exact latency, transaction outcome, SQLSTATE, and rows. Every one-second
sample snapshots interval deltas and histogram values, copies the current
worker/hot-target state, and clears only the interval latency buffer. The final
report retains cumulative values and database baseline/experiment/recovery
deltas.

### Lock and scenario evidence

The visual wait graph uses only `pg_stat_activity`, `pg_locks`, and
`pg_blocking_pids` DTOs. Edges point from blocked PID to blocker PID and show
wait event and duration. Scenario comparison cards use the structured
`scenario_report`: expected invariant state, observed state, expectation,
duration, retries, SQLSTATE, metrics, evidence, and cleanup.

### Plan and index flow

Query Lab parses PostgreSQL `FORMAT JSON` nodes recursively. Tree and flame
views expose node type, relation, index, cost or actual time, rows, loops, and
buffers when present. The diff matches semantically stable node fingerprints;
new or removed scan strategies remain explicitly unmatched. Index Studio shows
heap-to-index ownership and a guided before/build/after/under-load sequence.

## Invariants And Expected Failure Modes

- A visual value comes from a server DTO, a documented pure transform, or is
  labeled unavailable.
- Cumulative PostgreSQL counters are not presented as interval rates.
- Current monitoring is not substituted for completed experiment history.
- Replay filters by exact experiment ID and never crosses sandbox ownership.
- Topology queries are qualified to one registered sandbox and return bounded
  catalog collections.
- Workload telemetry remains bounded even under five million allowed
  operations: 50,000 cumulative latencies, 10,000 interval latencies, 512 hot
  targets, 600 durable samples, and 12 returned hot targets.
- The browser originally retained at most 240 monitoring snapshots and 500
  events; implementation 0006 raises the monitoring cap to 360 for the 15-minute
  preset. Charts still render at most 180 or 240 downsampled points.
- A rendering fault stays inside its page boundary instead of unmounting the
  entire dashboard.

Expected failure modes include an unavailable historical lock graph for
experiments that never captured a lock snapshot, no worker matrix for older
workload samples, an unmatched plan node after a strategy change, and a live
monitoring gap while the API is restarting. Each is surfaced directly.

## Safety, Timeouts, Cancellation, And Cleanup

This change does not weaken the existing lab marker, runtime role, schema,
statement timeout, lock timeout, actor TTL, workload budget, cancellation, or
emergency-stop boundaries. Topology and replay are read-only. New workload
telemetry stores identifiers chosen inside an already registered sandbox and
never exposes arbitrary SQL or a backend control handle.

The acceptance index `pcl_visual_duration_idx` was created twice through the
typed index API and dropped after each comparison. The smoke sandbox and its
seed data were preserved. The row-lock composition rolled back/closed all
actors. The deadlock scenario removed its exact fixtures and connections.

## Test Strategy And Exact Validation Commands

```bash
rtk make fmt
rtk make test
rtk make test-integration
rtk make dashboard-typecheck
rtk make dashboard-test
rtk make dashboard-build
```

Additional delivery validation uses containerized `go vet ./...`,
`go mod verify`, selected `-race -count=1 -p 1 -tags=integration` packages,
API/proxy health checks, and browser acceptance at 1280×720 and 430×900.

Focused tests cover:

- exact replay phase ranges, event categories, and lock-snapshot extraction;
- monitoring session-state/wait-event aggregation;
- real sandbox topology including columns, indexes, foreign keys, functions,
  triggers, and classifications;
- durable workload-report restoration after a fresh manager instance;
- interval histogram and sparse map deltas;
- dashboard retention/downsampling, phases, histograms, worker states, plan
  parsing/diff matching, and timeline bounds.

## Observed Results

The final validation table is intentionally local and bounded:

| Check | Observed result |
| --- | --- |
| Go unit suite | passed across all packages |
| Real PostgreSQL integration suite | passed after the durable-report regression assertion |
| Selected integration race suites | workload, monitoring, sandbox, API, and visualization passed under `-race -count=1 -p 1` |
| Go static/module checks | `go vet ./...` passed; `go mod verify` reported all modules verified |
| Dashboard typecheck | passed |
| Dashboard unit tests | 3 files, 9 tests passed |
| Dashboard production build | lazy chunks; initial app 205.03 kB / 64.95 kB gzip; chart chunk 411.33 kB / 116.15 kB gzip; each page 4.61–15.16 kB |
| Flash-sale workload | 8,646 attempted, 8,643 succeeded, 3 timed out, 1 retry, 8,643 commits, 1 rollback, 6,362 rows, p95 6.237 ms, 1,886,284 WAL bytes |
| Row-lock composition | completed, 10/10 steps, cleanup reported |
| Deadlock comparison | opposite order: one `40P01` victim and one commit; stable order: two commits and no victim; expectation passed |
| Plan comparison | parallel sequential plan root cost 4,907 changed to indexed root cost 8.34; matched root delta −4,898.49 |
| Responsive browser | 430 px viewport and 430 px document width; no document overflow |
| Local proxy | named-network health and browser checks passed without a new visible error after restart |

These values demonstrate correct local evidence plumbing and deterministic lab
behavior. They do not establish production capacity, production latency, or
exact per-workload attribution for cluster-wide counters.

## Browser Acceptance Screenshots

![Experiment Workspace](screenshots/experiment-workspace.png)

![Deadlock comparison](screenshots/deadlock-comparison.png)

![Query plan diff](screenshots/query-plan-diff.png)

![Sandbox topology](screenshots/sandbox-topology.png)

![430 pixel Experiment Workspace](screenshots/mobile-workspace.png)

## Design Decisions, Alternatives, And Trade-Offs

1. **Backend replay contract over frontend joins.** Joining generic endpoints
   in the browser would create timing and missing-data ambiguity. One bounded
   DTO provides explicit semantics and reduces request fan-out.
2. **Recharts plus native domain views.** Recharts provides maintained,
   accessible standard charts. Lock/plan/schema relationships have small,
   known limits and clearer bespoke semantics than a general graph engine.
3. **Interval histograms at the source.** Reconstructing a distribution from
   p50/p95/p99 is mathematically invalid. Workers retain bounded actual
   latencies and emit fixed buckets.
4. **Hot-target aggregation, not raw request logs.** The top-target view is
   diagnostically useful without creating an unbounded or privacy-sensitive
   operation trace.
5. **Lazy pages instead of one dashboard bundle.** The chart dependency is
   paid only on pages that need it; individual page chunks remain small.
6. **Explicit unavailable state.** A zero can mean a measured absence; missing
   history cannot. Separate rendering prevents false certainty.
7. **Named local Docker network.** Direct container DNS avoids the intermittent
   Docker Desktop host-hairpin path while retaining loopback port publication.

## Known Limitations And Operational Risks

- Historical lock snapshots exist only where composer or a future capture path
  stored them. Ordinary scenario reports do not yet persist the full lock
  evolution.
- Actor lanes for completed compositions cannot reconstruct every actor state
  from generic events because actor metadata is not yet embedded in replay.
- Histogram and worker-state fields are unavailable for workload samples
  created before this implementation.
- Workload instrumentation adds a small mutex operation per statement to
  aggregate hot targets; local acceptance includes that overhead.
- The Recharts lazy chunk is 411.33 kB minified (116.15 kB gzip). It is isolated
  from the 205.03 kB initial application chunk, but further chart-level
  tree-shaking could reduce it.
- Plan matching intentionally leaves scan-strategy replacements unmatched;
  deeper relation-level matching and row-estimate error deltas remain useful
  future work.
- Typed index create/drop remains synchronous and lacks a cancellable operation
  handle.
- Monitoring history remains browser-memory-only and starts when the page is
  open; experiment replay is the durable path.
- WAL, temp, and database counters remain cluster-wide conservative evidence.

## Concrete Next Steps

1. Persist sampled lock snapshots throughout compositions and lock scenarios,
   with actor lifecycle metadata for full historical lanes.
2. Make typed index builds asynchronous/cancellable and bind their progress to
   the shared timeline.
3. Add relation-aware plan-node matching, estimate-vs-actual error views, and
   per-digest `pg_stat_statements` experiment windows.
4. Add `pg_stat_io` and COPY progress when the configured PostgreSQL version
   exposes them.
5. Add artifact export and comparison sets that reopen multiple experiments in
   one workspace.
6. Measure the confirmed local-scale profile before increasing visual retention
   or workload defaults.
