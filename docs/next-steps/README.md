# Current Handoff And Next Steps

## Snapshot

- Recorded: 2026-07-22 12:05:13 KST (`Asia/Seoul`, UTC+09:00).
- Branch: `feat/visual-experiment-observability`.
- HEAD before the requested delivery commit:
  `27316c5da92407ede637f5daa91d7a39b8c3a4e8`.
- Base: up-to-date `main` at the same commit when the branch was created.
- State: the visual experiment observability implementation, runtime
  acceptance, screenshots, validation, and durable documentation are complete.
- Delivery intent: stage only task files, commit, push, and open a ready PR.
  Do not merge the PR. Preserve unrelated `default.profraw`.

## Concise Project State

The shared Go runtime now exposes bounded experiment replay and sandbox
topology DTOs. Monitoring and workload samples carry chart-ready PostgreSQL
evidence, including state/wait distributions, exact interval counters,
histograms, worker/pool state, and bounded hot targets. The eleven-page
React/Vite dashboard renders this evidence through reusable charts, timelines,
wait graphs, actor lanes, plan trees/diffs, schema maps, heatmaps, and a shared
Experiment Workspace. Missing historical measurements render as unavailable,
not zero.

The local API and dashboard run on the named `pg-consistency-lab-net` Docker
network and use container DNS, while ports remain loopback-only. Real workload,
composition, deadlock, plan/index, replay, topology, responsive-layout, and
proxy flows were exercised. Temporary scenario objects, managed backends, and
the acceptance index are absent; the existing smoke sandbox is preserved.

## Completed Work And Exact Paths

- Replay composition: `internal/visualization/service.go` and
  `internal/visualization/service_test.go`.
- Bounded experiment event lookup: `internal/control/store.go`.
- Structured sandbox topology: `internal/sandbox/manager.go` and
  `internal/sandbox/manager_integration_test.go`.
- Monitoring distributions/index metadata/measurement scope:
  `internal/monitoring/service.go` and
  `internal/monitoring/service_test.go`.
- Exact workload interval telemetry and durable report restoration:
  `internal/workload/manager.go`, `internal/workload/manager_test.go`, and
  `internal/workload/manager_integration_test.go`.
- Shared runtime and HTTP replay/topology routes:
  `internal/platform/runtime.go`, `internal/api/server.go`, and
  `internal/api/experiments_integration_test.go`.
- Typed frontend contracts and client state: `dashboard/src/domain.ts`,
  `dashboard/src/api/client.ts`, and `dashboard/src/hooks/useLab.tsx`.
- Reusable visual system: `dashboard/src/visualization/model.ts`,
  `model.test.ts`, `Primitives.tsx`, `Graphs.tsx`, and `EvidenceViews.tsx`.
- Experiment Workspace and resilient lazy page shell:
  `dashboard/src/pages/ExperimentWorkspacePage.tsx`,
  `dashboard/src/components/ErrorBoundary.tsx`, and `dashboard/src/App.tsx`.
- Evidence-focused page upgrades: every file under `dashboard/src/pages/` for
  Overview, Sandboxes, Scenarios, Lock Lab, Workload, Query, Index, Function,
  Monitoring, and History.
- Responsive/accessibility presentation: `dashboard/src/styles.css`.
- Chart dependency/build graph: `dashboard/package.json` and
  `dashboard/package-lock.json`.
- Deterministic local container networking: `Makefile` and
  `dashboard/vite.config.ts`.
- Architecture and operating rules: `AGENTS.md`, `README.md`,
  `docs/README.md`, `docs/architecture.md`, `docs/benchmarking.md`,
  `docs/development.md`, `docs/design/experiment-platform.md`, and
  `docs/launching/README.md`.
- Complete implementation record and five browser captures:
  `docs/implementations/0005-visual-experiment-observability/README.md` and its
  `screenshots/` directory.

## Observed Validation And Runtime Results

Fresh checks on this working tree:

```text
rtk make fmt                                      passed
rtk make test                                     passed
rtk make test-integration                         passed
selected real-PostgreSQL race suites              passed (5 packages)
rtk make dashboard-typecheck                      passed
rtk make dashboard-test                           3 files / 9 tests passed
rtk make dashboard-build                          passed, 611 modules
containerized go vet ./...                        passed
containerized go mod verify                       all modules verified
API health                                        ready, mutations enabled
dashboard /api proxy                              passed
mobile document width                             430 px at 430 px viewport
```

Build output: CSS 29.84 kB / 7.31 kB gzip; initial application chunk
205.03 kB / 64.95 kB gzip; lazy chart primitive chunk 411.33 kB / 116.15 kB
gzip; lazy page chunks 4.61–15.16 kB.

Real acceptance evidence:

- flash-sale workload `exp_b4afa81d1bf6243ef95acca2`: 8,646 attempted,
  8,643 succeeded, three failed/timed out, one retry, 8,643 commits, one
  rollback, 6,362 affected rows, p95 6.237 ms, and 1,886,284 observed WAL
  bytes;
- row-lock composition `exp_f5aa0c10ff5809a82aa852b3`: 10/10 steps and
  actor cleanup;
- deadlock scenario `exp_7227ec05de6b14cdc53346e3`: one `40P01` victim
  under opposite ordering and two commits under stable ordering;
- plan comparison: parallel sequential root cost 4,907 changed to indexed
  root cost 8.34, matched root delta -4,898.49; the temporary index was dropped;
- topology: 11 tables, 15 foreign keys, and the baseline 36 indexes after
  acceptance cleanup.

These are local Docker smoke results. They do not prove production capacity or
exact per-workload attribution for database-wide WAL/temp counters.

## Services, URLs, Ports, Database, And Credentials

- PostgreSQL 16.14: healthy `pg-consistency-lab`,
  `127.0.0.1:54329`, database `consistency_lab`.
- PostgreSQL data remains in named volume
  `postgres-consistency-lab_pg-consistency-data`.
- API: `pg-consistency-api` on `pg-consistency-lab-net`,
  `http://127.0.0.1:18082`; health is ready.
- Dashboard: `pg-consistency-dashboard` on the same network,
  `http://127.0.0.1:15174`; `/api/v1/profiles` proxy passed.
- MCP: no persistent process or network port.
- Credentials source: local defaults in `docker-compose.yml` and the Makefile
  `DATABASE_URL` (`lab` / `lab`). The browser receives no database credential.
- Preserved sandbox: `sbx_1003a7ccbd43d1f4`, `My experiment`, `smoke`, ready.
- Control/runtime cleanup: zero active experiments, zero active workloads,
  zero `pcl/%` backends, zero `scenario_*` tables, and zero
  `pcl_visual_duration_idx` indexes. Durable actors contain 150 closed, 20
  expired, and 21 rolled-back terminal records.
- Unrelated `pharmacy-local-*` containers were not changed.

## Git And Working Tree State At Save Time

- No staged files.
- Task-scoped tracked modifications and untracked files are the implementation
  and documentation paths listed above.
- `dashboard/dist` is generated and ignored.
- Unrelated untracked `default.profraw` is preserved and must remain excluded.
- The user separately requested commit, push, and a ready PR, so the task files
  will be published after this handoff; publication does not authorize merge.

## Decisions And Reasoning

1. A backend replay DTO owns evidence joins so the browser does not infer
   history from asynchronous generic endpoints.
2. Missing historical evidence is explicitly unavailable; zero remains a real
   measurement.
3. Recharts handles conventional charts; bounded native SVG handles PostgreSQL
   wait, plan, topology, and actor relationships.
4. Samples, events, histograms, hot targets, and browser history are bounded;
   downsampling preserves interaction without unbounded memory growth.
5. Exact interval counters and durable workload reports prevent chart drift
   after process restart.
6. Existing API/domain services remain the mutation path; visualization is a
   read-only composition boundary.
7. Lazy pages isolate the chart dependency from the initial application chunk.
8. Container DNS on a named network avoids intermittent Docker Desktop
   host-hairpin proxy timeouts while retaining loopback-only exposure.

## Known Bugs, Risks, And Incomplete Areas

- Generic scenario history does not persist a full lock snapshot stream or all
  actor lifecycle metadata; those replay sections are unavailable when absent.
- Workload samples created before this implementation have no new histogram or
  worker-state fields.
- Monitoring history is browser-memory-only; durable experiment replay is the
  historical boundary.
- Plan matching does not yet relate every scan-strategy replacement or compute
  estimate-vs-actual error.
- Typed index create/drop remains synchronous and lacks a cancellable handle.
- Direct SQL routine comparison is unavailable because Function Lab exposes no
  safe typed invocation endpoint.
- The lazy Recharts chunk remains 411.33 kB minified.
- WAL, temp, and database counters remain conservative cluster-wide evidence.

## Exact Next Tasks In Priority Order

1. Review the ready PR and its screenshots/acceptance evidence; do not merge
   until explicitly requested.
2. Persist sampled lock snapshots and actor lifecycle metadata throughout
   compositions and lock scenarios.
3. Make typed index builds asynchronous/cancellable and bind progress to the
   shared timeline.
4. Add relation-aware plan matching and estimate-vs-actual error views.
5. Add per-digest `pg_stat_statements` experiment windows and `pg_stat_io`
   evidence where PostgreSQL exposes it.
6. Add artifact export and multi-experiment comparison sets.

## Exact Resume, Validate, And Stop Commands

Run from `/Users/theokim/Documents/github/postgres-consistency-lab`:

```bash
rtk git status --short --branch
rtk git log -1 --oneline
rtk make bootstrap
rtk make api
rtk make dashboard
```

API and dashboard are foreground commands and need separate terminals.

```bash
rtk make fmt
rtk make test
rtk make test-integration
rtk make dashboard-typecheck
rtk make dashboard-test
rtk make dashboard-build
rtk curl -fsS http://127.0.0.1:18082/api/v1/health
rtk curl -fsS http://127.0.0.1:15174/api/v1/profiles
```

Stop services without deleting data:

```bash
rtk docker stop pg-consistency-dashboard pg-consistency-api
rtk docker compose stop postgres
```

Do not run `rtk make clean` unless deleting the named PostgreSQL volume is
explicitly intended.

## Ready-To-Paste Prompt For The Next Codex Session

```text
Continue in /Users/theokim/Documents/github/postgres-consistency-lab. Read
AGENTS.md and docs/next-steps/README.md first. Inspect the ready visual
experiment observability PR and current branch before editing. Preserve the
untracked default.profraw and the existing smoke sandbox. Do not merge without
explicit authorization. Next, persist bounded lock snapshots plus actor
lifecycle metadata through composer and lock-scenario execution so historical
Experiment Workspace replay can render complete actor lanes and wait graphs.
Use real PostgreSQL, deterministic barriers, explicit unavailable semantics,
bounded retention, dedicated implementation documentation, full unit and
integration validation, and selected race coverage.
```
