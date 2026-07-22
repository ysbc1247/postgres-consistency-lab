# Current Handoff And Next Steps

## Snapshot

- Recorded: 2026-07-22 10:10 KST (`Asia/Seoul`, UTC+09:00).
- Branch: `feat/interactive-experiment-platform`.
- Base and pre-delivery HEAD: `02ac2216604bcbd21b0f096427318a0013c49b51`.
- Delivery: this branch is committed, pushed to `origin`, and submitted as a
  ready pull request against `main` by the task delivery workflow. Use
  `git rev-parse HEAD`, `git status --short`, and `gh pr view` for the exact
  post-delivery commit and PR URL; embedding the commit containing this file
  would be self-referential.
- State: the requested production-shaped local PostgreSQL experiment platform,
  complete 16-scenario runner, transaction composer, adapters, dashboard,
  tests, and documentation are implemented and locally validated.

## Concise Project State

One `internal/platform.Runtime` now backs the API/SSE server, 32-tool MCP stdio
adapter, and CLI scenario execution. The platform owns isolated sandbox roles,
real PostgreSQL actors and locks, a bounded transaction composer, all 16
broken-versus-fixed catalog comparisons, 12 workload presets/14 operations,
bounded SQL/JSON plans, typed indexes, DB monitoring, ordered event replay,
audit, history/artifacts, cancellation, and aggregate emergency stop.

The React/Vite dashboard has ten evidence-backed pages. Scenarios can run and
inspect every catalog report. Transaction & Lock Lab supports direct actors and
a JSON schedule with one to eight actors and up to 64 steps. No frontend value
is simulated.

## Completed Work And Exact Paths

- Shared composition/safety: `internal/platform/runtime.go`,
  `internal/database/postgres.go`, `AGENTS.md`.
- Durable control plane: `db/bootstrap/001_lab_control.sql`,
  `internal/control/store.go`.
- Sandbox roles, seed schema, profiles: `internal/sandbox/`.
- Actors and PostgreSQL wait graph: `internal/actor/`.
- Composer and actor-scoped evidence: `internal/composer/manager.go` plus its
  integration test.
- Catalog and all runners: `internal/scenario/catalog.go` and
  `internal/scenario/execution/`.
- Workload/monitoring/query/index: `internal/workload/`,
  `internal/monitoring/`, `internal/querylab/`.
- HTTP/SSE, MCP, CLI: `internal/api/server.go`,
  `internal/mcpserver/server.go`, `internal/cli/cli.go`, and `cmd/` roots.
- Dashboard: `dashboard/src/App.tsx`, `domain.ts`, `styles.css`, `api/`,
  `hooks/`, `components/`, and `pages/`; package and lock files.
- PostgreSQL evidence configuration: `docker-compose.yml` and `Makefile`.
- Tests: new/updated Go unit and real-PostgreSQL integration tests across all
  service/adapters plus dashboard API/component Vitest tests.
- Durable documentation: root README, `docs/architecture.md`,
  `docs/scenarios.md`, `docs/benchmarking.md`, platform/workload design,
  development/launching, this handoff, and implementation 0004.

## Executable Scenario Contract

All are status `implemented` and produce a `scenario_report`:

```text
tx-lost-update              tx-write-skew
tx-capacity-phantom         tx-idempotency-race
lock-deadlock-order         lock-hot-row-contention
queue-double-claim          queue-skip-locked
queue-stuck-lease           idx-bad-composite-order
idx-partial-comparison      idx-covering-comparison
idx-write-amplification     event-missing-after-commit
event-transactional-outbox event-idempotent-consumer
```

The suite intentionally requires expected invariant failure in the broken
strategy and preservation in the fixed strategy. It cleans only exact tracked
`scenario_*` fixtures and experiment-named sessions.

## Observed Validation And Runtime Results

Final clean validation on 2026-07-22:

```text
make fmt                                           passed
make test                                          passed
go test -count=1 -tags=integration ./...           passed, uncached/concurrent
selected go test -race -count=1 -tags=integration passed
make dashboard-typecheck                           passed
make dashboard-test                                2 files / 4 tests passed
make dashboard-build                               30 modules
go vet ./...                                       passed
go mod tidy                                        no module diff
go mod verify                                      all modules verified
git diff --check                                   passed
```

Uncached package observations: actor 6.537 s, API 0.324 s, CLI 0.218 s,
composer 4.849 s, MCP 5.290 s, platform 5.036 s, scenario execution 3.231 s,
and workload 10.155 s. Race observations: actor 7.604 s, API 1.466 s, composer
5.597 s, control 1.193 s, MCP 6.431 s, platform 5.837 s, scenario execution
4.150 s; the final custom-query/batch workload race rerun passed in 9.115 s.
Dashboard output was 13.79 kB CSS (4.01 kB gzip)
and 261.44 kB JS (75.38 kB gzip).

Real acceptance evidence:

- All 16 scenarios completed with matching strategy counts and expectations;
  no tracked tables or scenario sessions remained.
- Lost update was 110/120 broken and 120/120 for four fixes; serializable retry
  recorded one `40001`. Deadlock recorded `40P01`; queue blocking recorded
  `55P03`.
- Browser `event-idempotent-consumer` showed two broken side effects versus one
  fixed side effect and one ledger row, then opened the persisted artifact.
- Composer integration captured the real blocker edge, committed both actors,
  asserted version `2`, and left zero actors. Browser composition completed in
  about 96 ms in exact temporary sandbox `sbx_b0a9ffc6c315e51d`, which was
  deleted after returning to zero actors.
- Browser DDL composition held `AccessExclusiveLock` on `products`, showed the
  query's ungranted `AccessShareLock`, `wait_event=relation`, one scoped edge,
  released by rollback, completed in about 156 ms, and deleted exact temporary
  sandbox `sbx_031a14350dbd250c` after zero-actor cleanup.
- Browser lock flow observed PIDs 4114/4161, a `transactionid` wait, ungranted
  `ShareLock`, blocker edge, and TTL cleanup.
- Flash sale: 2,390 attempts, 2,388 successes, two `57014`, one retry, p50
  6.371 ms, p95 9.153 ms, p99 12.087 ms, max 22.182 ms, 805,310 bytes of
  database-wide WAL movement.
- Query/index: sequential scan plus sort at 1.461 ms/144 hits changed to index
  scan at 0.155 ms/8 hits/2 reads, with both JSON plans stored.
- Emergency stop completed in about 517 ms and left zero `pcl/%` backends.
- MCP exercised a real workload, emergency cleanup, scenario, structured
  artifact output, and MCP-source audit.

These are local Docker correctness/smoke observations, not production capacity
claims. WAL/temp/database counters are cluster-wide and conservative.

## Services, URLs, Ports, Databases, And Credentials

- PostgreSQL 16.14: healthy `pg-consistency-lab`, loopback
  `127.0.0.1:54329`, database `consistency_lab`.
- API: running disposable container `tender_shannon`,
  `http://127.0.0.1:8080`; health is `ok`, database ready, mutations enabled.
- Dashboard: running disposable container `fervent_darwin`,
  `http://127.0.0.1:5173`, proxying `/api` to the API.
- MCP: no persistent port/service; `rtk make mcp` creates one stdio process per
  client.
- Credentials source: local defaults in `docker-compose.yml` and Makefile
  `DATABASE_URL` (`lab`/`lab`). The dashboard never receives them.
- PostgreSQL named volume remains intact.
- Preserved user sandboxes:
  `sbx_1003a7ccbd43d1f4` (`basic`/`smoke`) and
  `sbx_9bd76acc7fae22c7` (`custom`/`local`).
- Final runtime inspection must show no active workload/experiment/actor or
  `pcl/%` backend. Exact test/browser sandboxes were removed.

## Working Tree And Delivery Scope

All task files are staged/committed by the delivery workflow. The unrelated
untracked root file `default.profraw` predates this task and remains excluded.
Use `git status --short`, `git diff --cached --stat`, and `git show --stat HEAD`
as the exact post-delivery source of truth. No user sandbox, named volume,
production/CI state, or unrelated repository was deleted or reset.

## Decisions And Reasoning

1. One shared runtime prevents transport-specific safety and semantics drift.
2. One connection per actor preserves transaction/PID/lock identity.
3. Explicit barriers and catalog observation replace scheduler sleeps.
4. Scenario fixtures are exact disposable sandbox objects, so comparisons do
   not mutate seeded/user tables and cleanup is narrow.
5. Composer remains a small bounded step machine over typed actor operations,
   not a general unrestricted workflow/SQL engine.
6. Expected-blocked evidence is filtered to exact composition actor IDs; the
   concurrent integration suite found and verified this boundary.
7. Sandbox roles, privileges, extended protocol, transaction mode, and bounds
   are the SQL safety boundary; lexical inspection is defense in depth.
8. Worker count and connection count are separate to expose acquisition
   pressure.
9. PostgreSQL WAL/temp counters are shared conservative guards. Lifecycle tests
   use a high ceiling and a separate 1-byte WAL-stop test so unrelated index
   work cannot falsify the lifecycle result.
10. Typed index operations protect constraints and identifiers at the cost of
    general DDL flexibility.
11. Events are persisted before SSE fan-out for ordered reconnect replay.
12. Emergency stop serializes mutations and operates only on registered owners.

## Known Bugs, Risks, And Incomplete Areas

- Index create/drop is synchronous; progress is visible but no cancellable
  index-operation handle exists.
- Plans are structured JSON without a node-diff UI or per-digest experiment
  window from `pg_stat_statements`.
- Function execution reuses Query Lab; reviewed function creation, isolated
  trigger comparison, and durable recent-function-error history are missing.
- DBM lacks the full `pg_stat_io` breakdown, COPY progress, time ranges,
  pause/resume, and chart tooltips.
- A process crash can leave durable active records requiring startup
  reconciliation even though PostgreSQL disconnects/rolls back sessions.
- Event retention pruning is approximate and runs every 100 publishes.
- The guarded local profile was preserved, not reseeded or performance-tested;
  no separately confirmed heavy profile exists.
- Reports are bounded JSON artifacts; markdown export is pending.
- API/MCP are local-only with no remote auth or cross-process emergency-stop
  coordination.

## Next Tasks In Priority Order

1. Make index builds asynchronous/cancellable and add plan-node before/after
   diff plus per-digest metric windows.
2. Add startup reconciliation for durable active records without registered
   live owners.
3. Add a visual composition timeline and versioned user-saved templates over
   the existing reviewed built-in schedules.
4. Expand DBM with `pg_stat_io`, COPY progress, time windows, pause/resume, and
   interactive real-sample charts.
5. Generate markdown reports from bounded artifacts.
6. Measure/document the guarded local profile before any opt-in heavy profile.

## Exact Resume, Validate, And Stop Commands

Run from `/Users/theokim/Documents/github/postgres-consistency-lab`:

```bash
rtk git status --short
rtk git branch --show-current
rtk git rev-parse HEAD
rtk gh pr view
rtk make bootstrap
rtk make api
```

In another terminal:

```bash
rtk make dashboard
rtk curl -fsS http://127.0.0.1:8080/api/v1/health
rtk curl -fsS http://127.0.0.1:5173/api/v1/capabilities
rtk make run ARGS="run queue-skip-locked --format json"
```

Full validation commands are in implementation 0004. The race command must use
`golang:1.25-bookworm`; the Alpine image lacks the required C compiler.

Stop foreground API/dashboard/MCP owners with `Ctrl-C`. To stop PostgreSQL while
preserving the named volume:

```bash
rtk docker compose stop postgres
```

Do not run `make clean` unless deleting every sandbox and the named volume is
explicitly intended.

## Ready-To-Paste Prompt For The Next Codex Session

```text
Continue in /Users/theokim/Documents/github/postgres-consistency-lab. Read AGENTS.md, docs/implementations/0004-interactive-experiment-observability-platform/README.md, and docs/next-steps/README.md completely. Inspect the delivered PR/branch before editing. Preserve user sandboxes sbx_1003a7ccbd43d1f4 and sbx_9bd76acc7fae22c7, the PostgreSQL named volume, and unrelated default.profraw. Implement the highest-priority remaining slice: asynchronous cancellable typed index operations plus a structured before/after plan-node diff and per-digest experiment metric window. Keep the shared runtime and sandbox-role boundaries, use real PostgreSQL, make cancellation/cleanup exact, update AGENTS.md only for durable rules, add/update a dedicated docs/implementations README, run uncached integration and relevant race/browser validation, then commit, push, and open a ready PR without merging.
```
