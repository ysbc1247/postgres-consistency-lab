# Current Handoff And Next Steps

## Snapshot

- Recorded: 2026-07-22 10:45 KST (`Asia/Seoul`, UTC+09:00).
- Branch: `main`.
- HEAD and `origin/main`: `5354ea71eb7b71f9cc837527c76de2df260c09a4`.
- Delivery: PR #6, `Build interactive PostgreSQL experiment platform`, was
  squash-merged into `main` at 2026-07-22 10:18 KST. The delivered source
  commit was `757985d5a4bdf891e06adbb939e888f598db22fe`.
- State: the production-shaped local PostgreSQL experiment platform, all 16
  scenario runners, transaction composer, adapters, dashboard, tests, and
  durable documentation are implemented and merged.
- This `save` changed documentation only. It did not commit, push, merge,
  deploy, stop services, delete data, or change runtime behavior.

## Concise Project State

One `internal/platform.Runtime` backs the loopback HTTP/SSE API, 32-tool MCP
stdio adapter, CLI scenario execution, and ten-page React dashboard. The
runtime owns marked sandboxes, generated non-login roles, durable control
metadata, real connection-bound PostgreSQL actors, lock evidence, a bounded
transaction composer, all 16 broken-versus-fixed scenarios, bounded workloads,
Query Lab, typed indexes, monitoring, ordered event replay, artifacts, audit,
cancellation, and aggregate emergency stop.

The complete implementation is on `main`. The next implementation slice is
asynchronous cancellable index work plus structured plan comparison. Current
save documentation remains deliberately uncommitted under the repository save
contract.

## Completed Work And Exact Paths

- Composition and safety boundary:
  `internal/platform/runtime.go`, `internal/database/postgres.go`, and
  `AGENTS.md`.
- Durable PostgreSQL control plane:
  `db/bootstrap/001_lab_control.sql` and `internal/control/store.go`.
- Sandbox roles, profiles, and production-shaped seed:
  `internal/sandbox/manager.go`, `internal/sandbox/profile.go`, and
  `internal/sandbox/basic_template.go`.
- Managed actors and PostgreSQL wait graph: `internal/actor/`.
- Bounded multi-actor composer: `internal/composer/manager.go`.
- Catalog plus all 16 real scenario runners:
  `internal/scenario/catalog.go` and `internal/scenario/execution/`.
- Workloads, monitoring, query plans, and typed indexes:
  `internal/workload/`, `internal/monitoring/`, and
  `internal/querylab/`.
- HTTP/SSE, MCP, and CLI adapters: `internal/api/server.go`,
  `internal/mcpserver/server.go`, `internal/cli/cli.go`, and `cmd/`.
- React dashboard: `dashboard/src/App.tsx`, `dashboard/src/domain.ts`,
  `dashboard/src/styles.css`, `dashboard/src/api/`,
  `dashboard/src/hooks/`, `dashboard/src/components/`, and
  `dashboard/src/pages/`.
- PostgreSQL evidence/runtime configuration: `docker-compose.yml` and
  `Makefile`.
- Durable design and operating documentation: `README.md`,
  `docs/architecture.md`, `docs/scenarios.md`,
  `docs/benchmarking.md`, `docs/design/experiment-platform.md`,
  `docs/design/production-workload-model.md`,
  `docs/launching/README.md`, and
  `docs/implementations/0004-interactive-experiment-observability-platform/README.md`.
- This save updated implementation 0004, this canonical handoff,
  `docs/README.md`, and the identical timestamped history file
  `docs/next-steps/history/2026-07-22-1045-interactive-platform-merged.md`.

## Executable Scenario Contract

Every catalog entry is `implemented` and produces a persisted
`scenario_report`:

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

Broken strategies must reproduce their declared invariant failure. Fixed
strategies must preserve it. Scenario cleanup owns only exact tracked
`scenario_*` fixtures and experiment-named sessions.

## Fresh Validation On Merged Main

The save reran these checks against exact merged commit
`5354ea71eb7b71f9cc837527c76de2df260c09a4` before editing documentation:

```text
rtk make test                                      passed
uncached integration go test ./...                 passed
rtk make dashboard-typecheck                       passed
rtk make dashboard-test                            2 files / 4 tests passed
rtk make dashboard-build                           30 modules passed
containerized go vet ./...                         passed
containerized go mod verify                        all modules verified
API health                                         ready, mutations enabled
dashboard proxy profiles                           passed on final check
```

The exact uncached integration command was
`go test -count=1 -tags=integration ./...` in `golang:1.25-alpine`.
Observed package times were actor 7.806 s, API 0.357 s, CLI 0.245 s, composer
5.683 s, control 0.073 s, lab 0.402 s, MCP 7.568 s, platform 6.157 s, Query
Lab 0.491 s, sandbox 5.907 s, scenario execution 3.188 s, and workload
11.860 s.

The dashboard build produced 13.79 kB CSS (4.01 kB gzip) and 261.44 kB
JavaScript (75.38 kB gzip). `npm ci` reported zero vulnerabilities.

The save did not rerun the race detector. The earlier selected race suites
passed on the delivered feature source tree; squash merge changed commit
metadata, not the source tree. See implementation 0004 for exact historical
race and browser acceptance results.

Post-validation database inspection found:

- marker `local-docker-postgres-16` with environment `lab`;
- preserved ready sandboxes `sbx_1003a7ccbd43d1f4`
  (`basic`/`smoke`) and `sbx_9bd76acc7fae22c7`
  (`custom`/`local`);
- zero active experiments;
- zero active actors;
- zero active workloads;
- zero remaining `scenario_*` fixture tables;
- zero PostgreSQL backends with `application_name like 'pcl/%'`.

These local Docker results demonstrate repeatable behavior and cleanup, not
production capacity. WAL, temp, and database counters remain cluster-wide and
conservative.

## Current Services, URLs, Ports, Database, And Credentials

- PostgreSQL 16.14: healthy container `pg-consistency-lab`, loopback
  `127.0.0.1:54329`, database `consistency_lab`.
- PostgreSQL data: named volume
  `postgres-consistency-lab_pg-consistency-data`; it remains intact.
- API: running disposable container `tender_shannon` from
  `go run ./cmd/pg-consistency-api`, loopback
  `http://127.0.0.1:8080`. Final health was
  `status=ok`, database ready, mutations enabled.
- Dashboard: running disposable container `fervent_darwin` from
  `npm run dev -- --host 0.0.0.0`, loopback
  `http://127.0.0.1:5173`. Its final `/api/v1/profiles` proxy check passed.
- MCP: no persistent process or port was observed. `rtk make mcp` creates one
  stdio process per client.
- Credentials source: local defaults in `docker-compose.yml` and Makefile
  `DATABASE_URL`: user `lab`, password `lab`. The dashboard never
  receives database credentials.

One dashboard proxy request initially returned HTTP 502 while Vite logged a
Docker host-route `ETIMEDOUT`. The API remained healthy, a direct request from
the dashboard container succeeded, and the immediate proxy retry and final
check passed. Treat recurrence as a local Docker host-routing issue to inspect,
not as a confirmed application regression.

Unrelated running `pharmacy-local-*` containers were observed and were not
inspected, changed, or stopped.

## Git And Working Tree State

Before the save:

- `main` and `origin/main` both pointed to
  `5354ea71eb7b71f9cc837527c76de2df260c09a4`;
- there were no staged changes;
- there were no tracked unstaged changes;
- unrelated `default.profraw` was the only untracked file.

The save intentionally leaves these unstaged documentation changes:

- modified
  `docs/implementations/0004-interactive-experiment-observability-platform/README.md`;
- modified `docs/next-steps/README.md`;
- modified `docs/README.md`;
- untracked
  `docs/next-steps/history/2026-07-22-1045-interactive-platform-merged.md`;
- unrelated untracked `default.profraw`, preserved and excluded.

No files are staged. No save-created commit or push exists. Do not discard or
silently include `default.profraw` in a future commit.

## Decisions And Reasoning

1. One shared runtime prevents HTTP, MCP, CLI, and dashboard semantics or safety
   from drifting.
2. One PostgreSQL connection per actor preserves real transaction, backend PID,
   and lock identity.
3. Deterministic barriers and catalog polling are the concurrency evidence
   boundary; scheduler sleeps are not.
4. Scenario fixtures are exact disposable sandbox objects so acceptance runs do
   not mutate seed or user data.
5. The composer remains a bounded reviewed state machine, not a general SQL
   workflow engine.
6. Composer lock evidence is filtered to its exact actor IDs so concurrent lab
   work cannot leak into an artifact.
7. Generated roles, PostgreSQL privileges, transaction mode, extended protocol,
   and explicit bounds are the SQL safety boundary; lexical inspection is only
   defense in depth.
8. Worker count and connection-pool size remain separate to expose acquisition
   pressure.
9. WAL and temp counters are conservatively database-wide; tests avoid claiming
   exact workload attribution.
10. Typed index operations trade unrestricted DDL flexibility for identifier,
    predicate, and constraint safety.
11. Events are persisted before SSE fan-out so reconnect replay is ordered.
12. Emergency stop serializes mutations and touches only registered lab owners.
13. The save records merged state without committing because the repository save
    contract explicitly forbids commit, push, merge, deployment, or deletion as
    an implicit side effect.

## Known Bugs, Risks, And Incomplete Areas

- Index create/drop remains synchronous; there is no cancellable index-operation
  handle.
- JSON plans lack a visual node-diff tree and per-digest experiment-window
  `pg_stat_statements` delta.
- Function Lab lacks reviewed creation, trigger-free clone comparison, and
  durable recent error history.
- Monitoring lacks the full `pg_stat_io` breakdown, COPY progress, time
  windows, pause/resume, and chart tooltips.
- Startup reconciliation for durable active records left by a process crash is
  pending.
- Event-retention pruning is approximate and runs every 100 publishes.
- The guarded local profile has not been separately reseeded and
  performance-characterized; no confirmed heavy profile exists.
- Artifacts are bounded JSON; Markdown export is pending.
- API/MCP remain local-only without remote authentication or cross-process
  emergency-stop coordination.
- The one transient Vite proxy timeout should be watched if Docker
  `host.docker.internal` routing becomes unstable.

## Exact Next Tasks In Priority Order

1. Decide how to deliver the uncommitted save documentation; preserve
   `default.profraw` and do not mix it into that commit.
2. Start the next implementation from updated `main` on a fresh gitflow branch.
3. Make typed index builds asynchronous and cancellable.
4. Add structured before/after plan-node diffing and per-digest metric windows.
5. Add startup reconciliation for durable active records without live
   registered owners.
6. Add a visual composition timeline and versioned user-saved templates.
7. Expand monitoring with `pg_stat_io`, COPY progress, time windows,
   pause/resume, and interactive sample charts.
8. Add Markdown export from existing bounded artifacts.
9. Measure and document the guarded local profile before considering an
   explicitly confirmed heavy profile.

## Exact Resume Commands

Run from
`/Users/theokim/Documents/github/postgres-consistency-lab`:

```bash
rtk git status --short --branch
rtk git rev-parse HEAD
rtk git rev-parse origin/main
rtk git diff --stat
rtk git diff --cached --stat
rtk gh pr view 6
rtk docker compose ps
rtk docker ps
rtk curl -fsS http://127.0.0.1:8080/api/v1/health
rtk curl -fsS http://127.0.0.1:5173/api/v1/profiles
```

If services are not running:

```bash
rtk make bootstrap
rtk make api
```

In another terminal:

```bash
rtk make dashboard
```

## Exact Validation Commands

```bash
rtk make test
rtk docker run --rm --add-host=host.docker.internal:host-gateway -e DATABASE_URL='postgres://lab:lab@host.docker.internal:54329/consistency_lab?sslmode=disable' -v 'pg-consistency-lab-go-mod:/go/pkg/mod' -v 'pg-consistency-lab-go-build:/root/.cache/go-build' -v '/Users/theokim/Documents/github/postgres-consistency-lab:/workspace' -w /workspace golang:1.25-alpine go test -count=1 -tags=integration ./...
rtk make dashboard-typecheck
rtk make dashboard-test
rtk make dashboard-build
rtk docker run --rm --add-host=host.docker.internal:host-gateway -v 'pg-consistency-lab-go-mod:/go/pkg/mod' -v 'pg-consistency-lab-go-build:/root/.cache/go-build' -v '/Users/theokim/Documents/github/postgres-consistency-lab:/workspace' -w /workspace golang:1.25-alpine go vet ./...
rtk docker run --rm --add-host=host.docker.internal:host-gateway -v 'pg-consistency-lab-go-mod:/go/pkg/mod' -v '/Users/theokim/Documents/github/postgres-consistency-lab:/workspace' -w /workspace golang:1.25-alpine go mod verify
rtk git diff --check
```

The selected integration race command in implementation 0004 uses
`golang:1.25-bookworm`; Alpine lacks the required C compiler.

## Exact Stop Commands

Stop only the current disposable lab API and dashboard containers, then stop
PostgreSQL while preserving its named volume:

```bash
rtk docker stop tender_shannon
rtk docker stop fervent_darwin
rtk docker compose stop postgres
```

If the foreground owner terminals are still available, `Ctrl-C` is preferred
for API/dashboard/MCP. Do not run `rtk make clean` unless deletion of every
sandbox and the named PostgreSQL volume is explicitly intended.

## Ready-To-Paste Prompt For The Next Codex Session

```text
Continue in /Users/theokim/Documents/github/postgres-consistency-lab. Read AGENTS.md, docs/implementations/0004-interactive-experiment-observability-platform/README.md, and docs/next-steps/README.md completely before acting. Current main and origin/main are at merged PR #6 commit 5354ea71eb7b71f9cc837527c76de2df260c09a4. The save handoff documentation is intentionally uncommitted; inspect and preserve it, and do not include unrelated default.profraw. Preserve sandboxes sbx_1003a7ccbd43d1f4 and sbx_9bd76acc7fae22c7 plus the PostgreSQL named volume. First resolve delivery of the save-only documentation with the user. Then start new implementation work from updated main on a fresh non-codex gitflow branch. The highest-priority slice is asynchronous cancellable typed index operations plus structured before/after plan-node diffing and per-digest experiment metric windows. Keep the shared runtime, generated sandbox-role, bounded SQL, audit, cancellation, and exact-cleanup boundaries. Use real PostgreSQL, add deterministic integration and relevant race/browser coverage, update AGENTS.md only if a durable rule changes, update the dedicated implementation documentation, and do not merge unless explicitly asked.
```
