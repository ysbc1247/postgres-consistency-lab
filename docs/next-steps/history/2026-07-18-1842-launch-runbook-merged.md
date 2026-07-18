# Current Next Steps

## Handoff Metadata

- Saved: 2026-07-18 18:42:09 KST (`+09:00`)
- Repository: `/Users/theokim/Documents/github/postgres-consistency-lab`
- Current checkout branch: `docs/full-stack-launch-runbook`
- Current checkout HEAD: `2e858e5cc70b3d0185eb837cbb9867b9af364b08`
- Branch upstream: `origin/docs/full-stack-launch-runbook`, synchronized at
  `+0/-0`
- Remote default branch: `origin/main` at
  `dde0c0736dc42a8719239b14aa55dffa3b7a763b`
- Current branch versus `origin/main`: one commit on each side because PR #4
  was squash-merged
- Merged pull request:
  [#4 - docs: add complete local launch runbook](https://github.com/ysbc1247/postgres-consistency-lab/pull/4)
- PR #4 source commit: `2e858e5`
- PR #4 squash commit on `main`: `dde0c07`

The working tree was clean before this explicit `save`. The save protocol
intentionally leaves the canonical handoff, this archived copy, and the
documentation index uncommitted. It does not commit, push, merge, deploy, or
delete work.

## Concise Project State

The repository is a Go/PostgreSQL consistency lab with two implemented vertical
slices and one completed operational-documentation slice:

1. a deterministic lost-update reproduction and atomic-update fix;
2. a marked, disposable, production-shaped sandbox lifecycle shared by the Go
   API, React dashboard, and MCP stdio adapter;
3. one canonical runbook for launching, verifying, stopping, resetting, and
   troubleshooting every local entry point.

`origin/main` contains all three slices. The current checkout remains on the
source branch of the squash-merged launch-runbook PR. There were no open pull
requests after PR #4 merged.

## Completed Work

### Go Core And Lost-Update Scenario

- `cmd/pg-consistency-lab/main.go` composes the one-shot CLI.
- `internal/cli/cli.go` provides scenario discovery and text/JSON output.
- `internal/lab/service.go` owns the shared scenario execution path.
- `internal/scenario/transaction/lostupdate/runner.go` deterministically
  reproduces a final value of `110` instead of `120`, then demonstrates the
  atomic strategy preserving `120`.
- `scenarios/lost-update.md` and
  `docs/implementations/0001-go-core-lost-update/README.md` explain the
  invariant, concurrency flow, and evidence.

### Local Sandbox Control Plane

- `db/bootstrap/001_lab_control.sql` defines the required lab marker,
  `lab_control.sandboxes`, and audit-table groundwork.
- `internal/sandbox/manager.go`, `profile.go`, and `basic_template.go` own
  bounded sandbox lifecycle, profile enforcement, the 11-table built-in
  commerce schema, deterministic seeding, inspection, and cleanup.
- `internal/api/server.go` and `cmd/pg-consistency-api/main.go` expose the
  loopback REST API.
- `internal/mcpserver/server.go` and `cmd/pg-consistency-mcp/main.go` expose the
  same service through five MCP stdio tools.
- `dashboard/` contains the React/TypeScript/Vite sandbox client.
- `docs/implementations/0003-local-sandbox-control-plane/README.md` remains the
  detailed implementation record.

### Launch Runbook And Delivery Policy

PR #4 added or updated:

- `docs/launching/README.md`: canonical launch order for PostgreSQL, API,
  dashboard, CLI, and MCP; health checks; data-preserving shutdown; destructive
  reset; and launch troubleshooting.
- `README.md`, `docs/README.md`, and `docs/development.md`: links to the
  canonical runbook.
- `AGENTS.md`: repository-changing tasks now default to a scoped branch,
  validation, commit, push, and ready-for-review pull request unless the user
  explicitly opts out.
- `docs/implementations/0002-agent-rules-platform-plan/README.md`: matching
  documentation for the delivery contract.

The delivery contract does not authorize merge, deployment, production or
CI/CD changes, branch deletion, destructive Git actions, or inclusion of
unrelated files. The exact `save` command remains a documented non-publishing
exception.

## Observed Validation

Validation was rerun during this save on 2026-07-18 KST.

### Go Unit Tests

```bash
rtk make test
```

Result: passed for every package. Some results were served from the Go test
cache; no package failed.

### Real PostgreSQL Integration Tests

The normal `make test-integration` prerequisite was bypassed because the
already-running PostgreSQL container has an empty `/bootstrap` bind mount. The
database marker was independently verified before testing.

```bash
rtk docker run --rm --add-host=host.docker.internal:host-gateway \
  -e DATABASE_URL="postgres://lab:lab@host.docker.internal:54329/consistency_lab?sslmode=disable" \
  -v "pg-consistency-lab-go-mod:/go/pkg/mod" \
  -v "pg-consistency-lab-go-build:/root/.cache/go-build" \
  -v "$PWD:/workspace" -w /workspace golang:1.25-alpine \
  go test -count=1 -tags=integration ./...
```

Result: passed without the test cache. The real sandbox integration package
completed in approximately 2.0 seconds. A post-test database query confirmed
the lab marker is present and the sandbox registry contains zero rows, so the
integration cleanup completed.

### Dashboard Build

```bash
rtk make dashboard-build
```

Result: passed. `npm ci` installed 24 packages, reported zero vulnerabilities,
TypeScript compiled, and Vite produced the production bundle.

### Documentation And Runtime Checks

- PR #4 is `MERGED`; no open PR remained after the merge.
- PostgreSQL reports healthy through Docker Compose.
- `public.pg_consistency_lab_marker` contains the required lab marker.
- The dashboard root returned HTTP 200.
- The API health endpoint was unreachable because the API process is stopped.
- The dashboard `/api/v1/profiles` proxy returned HTTP 502 for the same reason.
- `/bootstrap` inside the long-running PostgreSQL container was empty even
  though the host file `db/bootstrap/001_lab_control.sql` exists.

These results prove the current code passes unit, real-database integration, and
dashboard build validation against the existing marked database. They do not
prove that the current container can rerun the normal bootstrap target until
its bind mount is repaired, that the unmeasured `local` profile is safe for
routine use, or that the API/dashboard/MCP adapters have production security.

## Current Services And Credentials

### Running

- PostgreSQL 16 Alpine:
  - container: `pg-consistency-lab`
  - container ID observed: `6ec9a758c16f`
  - address: `localhost:54329`
  - state: healthy
  - database: `consistency_lab`
  - user/password: `lab` / `lab`
  - marker: present
  - registered sandboxes after validation: `0`
- Dashboard:
  - container: `dreamy_archimedes`
  - container ID observed: `7cc3cb4776fa`
  - address: `http://127.0.0.1:5173`
  - root response: HTTP 200
  - API proxy response while API is stopped: HTTP 502

### Not Running

- Go API at `http://127.0.0.1:8080`
- MCP stdio server
- Scenario CLI process

Credentials and default ports are sourced from `docker-compose.yml`,
`.env.example`, and the Makefile `DATABASE_URL` default. They are local lab
credentials, not production credentials.

## Uncommitted, Staged, And Untracked Changes

Before this save:

- staged files: none;
- unstaged tracked files: none;
- untracked files: none.

After this save, the expected worktree is:

- unstaged modified: `docs/README.md`;
- unstaged modified: `docs/next-steps/README.md`;
- untracked:
  `docs/next-steps/history/2026-07-18-1842-launch-runbook-merged.md`;
- staged files: none.

These handoff files must be preserved. Do not discard them when realigning the
checkout with `origin/main`.

## Decisions And Reasoning

1. **Keep one canonical launch runbook.** Startup instructions had been spread
   across the root README, development guide, implementation record, and
   next-steps file. `docs/launching/README.md` now owns the complete procedure;
   shorter documents link to it.
2. **Deliver repository changes through PRs by default.** Requiring a task
   branch without requiring commit, push, and PR allowed completed work to
   remain local and invisible to review. The new rule closes that gap while
   retaining explicit opt-outs.
3. **Keep merge authorization separate.** Publishing a reviewable branch is a
   routine delivery step. Merging changes shared repository state and still
   requires a direct user request.
4. **Preserve the running PostgreSQL volume.** The empty `/bootstrap` mount is
   repairable by recreating the container without `-v`. This save did not
   disrupt the four-day-old container or delete its data merely to validate
   documentation.
5. **Use the verified marked database for integration evidence.** The uncached
   integration suite exercised real PostgreSQL while bypassing only the broken
   bootstrap prerequisite. The handoff records exactly what this does and does
   not prove.

## Known Bugs, Risks, And Incomplete Areas

### Immediate Operational Issues

- The PostgreSQL container sees an empty `/bootstrap` directory. A normal
  `make bootstrap`, `make api`, `make run`, `make mcp`, or
  `make test-integration` will fail at the SQL-file step until the container is
  safely recreated or Docker Desktop file sharing is repaired.
- The dashboard is running without the API, so its proxied data requests return
  HTTP 502.
- The current checkout is the merged PR source branch, not `main`; it and
  `origin/main` diverge by one commit each because GitHub squash-merged PR #4.
- The save handoff changes are intentionally uncommitted and must be moved onto
  a fresh branch based on `origin/main` without being discarded.

### Platform Gaps

- `lab_control.audit_log` exists but lifecycle mutations do not write it.
- Managed actors, session TTLs, session timeouts, lock graphs, SSE, and
  emergency stop are not implemented.
- Profile worker, actor, and duration limits remain metadata until their
  services exist.
- Sandbox creation is synchronous and holds one transaction through seeding.
- The guarded `local` profile has not been seeded or measured for time, disk,
  or planner behavior.
- Deleting an already deleted sandbox returns not found rather than idempotent
  success.
- Sandbox deletion has no active-actor protection.
- API security depends on loopback binding; there is no authentication.
- MCP transport tests use a fake service while real PostgreSQL behavior is
  verified at the shared manager boundary; an end-to-end MCP-to-database test
  remains.

## Exact Next Tasks In Priority Order

1. Preserve and publish this save handoff on a fresh `docs/` branch based on
   `origin/main`. Do not lose the three uncommitted handoff/index files.
2. When it is safe to restart PostgreSQL, recreate only its container without
   deleting the named volume, verify `/bootstrap/001_lab_control.sql`, and rerun
   `make bootstrap`.
3. Start the Managed Lock Lab on a fresh `feat/` branch from updated `main`:
   registered transaction actors with owner, purpose, backend PID, isolation,
   state, TTL, and cancellation context.
4. Apply profile-bounded `statement_timeout`, `lock_timeout`, and
   `idle_in_transaction_session_timeout` to every managed connection.
5. Add deterministic blocker/blocked orchestration and map real
   `pg_stat_activity`/`pg_locks` evidence back to actor handles.
6. Write mutation audit records and implement emergency stop that rolls back
   managed actors and never touches an unregistered backend PID.
7. Expose the smallest shared HTTP, SSE, MCP, and dashboard slice over the same
   actor/lock services.
8. Validate with uncached real PostgreSQL integration tests, targeted race
   coverage, adapter tests, dashboard build, and a new
   `docs/implementations/0004-*/README.md`.

## Exact Resume Commands

Inspect the saved state:

```bash
rtk git status --short --branch
rtk git diff -- docs/README.md docs/next-steps/README.md
rtk git fetch origin --prune
rtk git rev-list --left-right --count HEAD...origin/main
```

Safely move the uncommitted handoff onto a fresh branch based on merged `main`:

```bash
rtk git stash push --include-untracked -m "save handoff 2026-07-18"
rtk git switch -c docs/save-handoff-2026-07-18 origin/main
rtk git stash apply
rtk git status --short --branch
```

Keep the stash until the handoff diff is verified and delivered. Follow
`AGENTS.md` to validate, commit, push, and open the handoff PR.

Repair the bootstrap mount later, without deleting the data volume:

```bash
rtk docker compose up -d --wait --force-recreate postgres
rtk docker compose exec -T postgres ls -la /bootstrap
rtk make bootstrap
```

If `/bootstrap` is still empty, verify Docker Desktop repository-path sharing
before retrying.

## Exact Validation Commands

```bash
rtk make test
rtk make test-integration
rtk make dashboard-build
rtk git diff --check
```

For an explicitly uncached real-database run:

```bash
rtk docker run --rm --add-host=host.docker.internal:host-gateway \
  -e DATABASE_URL="postgres://lab:lab@host.docker.internal:54329/consistency_lab?sslmode=disable" \
  -v "pg-consistency-lab-go-mod:/go/pkg/mod" \
  -v "pg-consistency-lab-go-build:/root/.cache/go-build" \
  -v "$PWD:/workspace" -w /workspace golang:1.25-alpine \
  go test -count=1 -tags=integration ./...
```

## Exact Service Commands

Start the clients in separate terminals after bootstrap is repaired:

```bash
rtk make api
rtk make dashboard
rtk make mcp
```

Verify:

```bash
rtk docker compose ps
rtk curl -fsS http://127.0.0.1:8080/api/v1/health
rtk curl -fsS http://127.0.0.1:5173/api/v1/profiles
```

Stop the currently running dashboard container if its owning terminal is not
available:

```bash
rtk docker stop dreamy_archimedes
```

Stop PostgreSQL while preserving data:

```bash
rtk docker compose stop postgres
```

Delete all local database data only when explicitly intended:

```bash
rtk make clean
```

## Ready-To-Paste Next Session Prompt

```text
Read AGENTS.md, docs/launching/README.md, docs/implementations/0002-agent-rules-platform-plan/README.md, docs/implementations/0003-local-sandbox-control-plane/README.md, and docs/next-steps/README.md completely. The current checkout is docs/full-stack-launch-runbook at 2e858e5; PR #4 was squash-merged into origin/main at dde0c07. Preserve the uncommitted save changes in docs/README.md, docs/next-steps/README.md, and docs/next-steps/history/2026-07-18-1842-launch-runbook-merged.md. First move those changes safely onto a fresh docs branch based on origin/main, validate them, and deliver the handoff PR without merging it unless explicitly asked. Then repair the empty PostgreSQL /bootstrap bind mount by recreating only the container without deleting its volume, and verify make bootstrap. The next implementation is the Managed Lock Lab: profile-bounded managed transaction actors with TTL/session timeouts, deterministic blocker and blocked orchestration, real pg_stat_activity/pg_locks mapping, mutation audit, and an emergency stop that only affects registered lab sessions. Expose the same services through minimal HTTP, SSE, MCP, and dashboard controls, use uncached real PostgreSQL integration and race coverage, and create docs/implementations/0004-*/README.md with exact observed results.
```
