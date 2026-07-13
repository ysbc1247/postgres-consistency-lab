# Current Next Steps

## Handoff Metadata

- Updated: 2026-07-14 08:05:48 KST
- Branch: `feat/init-go-lab`
- HEAD before current uncommitted work: `8c3f451`
- Repository: `/Users/theokim/Documents/github/postgres-consistency-lab`
- State: active implementation branch with the Go core, first scenario, local sandbox control plane, HTTP API, MCP adapter, dashboard, tests, and documentation uncommitted

This is the current working handoff. It was updated as part of implementation 0003; it is not a `save` archive. An explicit user `save` command must refresh runtime and Git details and archive a timestamped copy under `docs/next-steps/history/`.

## Current Project State

The repository is now a Go/PostgreSQL consistency lab with two working vertical slices:

1. deterministic lost-update reproduction and atomic fix;
2. disposable production-shaped sandbox lifecycle shared by a loopback API, local dashboard, and MCP stdio server.

Built-in and empty custom schemas coexist. The built-in `smoke` profile is tested. The larger `local` profile is selectable and requires explicit confirmation for built-in seeding, but its actual seed time and disk footprint have not been measured.

## Completed Work

### Repository Policy

- Root `AGENTS.md` contains the four exact user-supplied Andrej Karpathy rules.
- Branches beginning with `codex/` are prohibited.
- Every implementation requires a detailed `docs/implementations/*/README.md`.
- Exact `save` and `save:` messages trigger the documented handoff protocol.
- Validation is local-only unless the user explicitly changes scope.

### Go Core And Scenario

- Go 1.25 module with `pgx` and containerized Make targets.
- CLI scenario catalog and structured text/JSON output.
- Deterministic two-actor lost-update failure: final `110`, expected `120`, both commits succeed.
- Atomic update fix: final `120`.
- Unit, integration, repeatability, race, vet, and module verification paths.

### Sandbox Control Plane

- Idempotent database bootstrap and required lab marker.
- `lab_control.sandboxes` registry and audit-log schema groundwork.
- Generated, registered `lab_sbx_*` workload schemas.
- `basic` built-in template and empty `custom` kind.
- Shared `smoke` and `local` scale profiles.
- Explicit confirmation guard for built-in local seeding.
- Transactional create/delete and PostgreSQL catalog inspection.
- Real integration cleanup that leaves no test sandboxes behind.

### Built-In Schema

- 11 related tables spanning tenants, users, products, inventory, orders, items, payments, idempotency, jobs, outbox, and API request history.
- Primary, unique, composite, partial, covering, GIN, and BRIN access paths.
- `touch_updated_at`, `reserve_inventory`, and `claim_jobs` functions.
- Deterministic set-based seed and sandbox-only `ANALYZE`.

### Clients

- Go API on `127.0.0.1:8080` with health, profile, create, list, inspect, and delete endpoints.
- Go MCP stdio server with five equivalent structured tools.
- React/TypeScript/Vite dashboard on `127.0.0.1:5173` with sandbox kind, scale, seed, confirmation, inventory, inspection, and deletion controls.
- Dashboard source has no remote font dependency.

## Last Observed Validation

- Basic smoke sandbox: 11 tables, 36 catalog index relations, 3 functions, 195,005 estimated rows.
- One observed smoke sandbox size: 46,940,160 table relation bytes.
- Empty custom schema coexisted with the basic schema.
- Unconfirmed basic/local API create returned HTTP 409 and `confirmation_required`.
- API health returned `{"status":"ok"}`.
- Dashboard returned HTTP 200 and its `/api/v1/profiles` proxy reached the Go API.
- Real PostgreSQL integration cleanup left `GET /api/v1/sandboxes` as `[]`.

The final validation commands for the current working tree are recorded in [implementation 0003](../implementations/0003-local-sandbox-control-plane/README.md) and should be rerun after any further edit.

## Current Runtime

- PostgreSQL 16 Alpine: `localhost:54329`, container `pg-consistency-lab`.
- Database/user/password: `consistency_lab` / `lab` / `lab`, sourced from `docker-compose.yml` and `.env.example`.
- Go API: `http://127.0.0.1:8080`.
- Dashboard: `http://127.0.0.1:5173`.
- MCP: local stdio, started on demand.

Inspect running services with:

```bash
rtk docker compose ps
rtk curl -sS http://127.0.0.1:8080/api/v1/health
rtk curl -sS -I http://127.0.0.1:5173/
```

## Immediate Next Implementation: Managed Lock Lab

Build the next narrow vertical slice on top of registered sandboxes.

### 1. Managed Transaction Actors

- Actor identity, sandbox ownership, purpose, backend PID, isolation level, state, start time, and TTL.
- Dedicated PostgreSQL connection per active actor.
- Session-level `statement_timeout`, `lock_timeout`, and `idle_in_transaction_session_timeout` derived from the selected profile.
- Begin, bounded execute, commit, rollback, close, and automatic expiry.

Verify with real PostgreSQL that abandoned actors roll back and release their connection before their TTL budget expires.

### 2. Deterministic Blocking And Observation

- Start one actor, update a known row, and deliberately hold the transaction.
- Start a second actor against the same row with a deterministic readiness barrier.
- Read real `pg_stat_activity` and `pg_locks` state and map database PIDs back to registered actor handles.
- Return blocker, blocked actor, lock mode, query age, wait age, and transaction age.

Verify that the graph identifies the expected handles and clears immediately after rollback.

### 3. Audit And Emergency Stop

- Write every API and MCP mutation to `lab_control.audit_log` with source, parameters, timing, outcome, and errors.
- Cancel only registered lab-owned backends.
- Roll back all managed actors and cancel active lab runs through one emergency operation.
- Never terminate an unknown PID.

Verify with an unrelated PostgreSQL connection that emergency stop leaves it untouched.

### 4. Shared Adapters

- Add the smallest HTTP actor/lock/emergency endpoints.
- Add SSE for actor and lock state changes.
- Add equivalent MCP tools over the same actor service.
- Extend the dashboard with visible actor cards and a blocker chain.

Verify cross-adapter ownership: create through HTTP, inspect/rollback through MCP, and observe the same result in the dashboard/API snapshot.

## Deferred Work

1. Measure `local` profile seed time, disk size, and planner behavior.
2. Async seed/workload run lifecycle with progress and cancellation.
3. Typed custom table, index, and function operations.
4. Bounded custom SQL after parsing, qualification, result caps, audit, and cancellation exist.
5. DAU and traffic-shape generator.
6. Query/Index/Function Labs and `pg_stat_statements` evidence.
7. Deadlock, queue, outbox, idempotency, and hot-row scenarios.
8. Markdown benchmark report generation.

## Known Risks And Gaps

- Audit table exists but mutations do not write it yet.
- Profile actor/worker/duration limits are metadata until their services exist.
- Sandbox creation is synchronous and holds one transaction through seeding.
- The local profile is guarded but unmeasured.
- Deleting an already deleted sandbox returns not found rather than success.
- No active-actor protection exists around sandbox deletion yet.
- API security currently depends on loopback binding; there is no authentication.
- MCP protocol tests use a fake service while real PostgreSQL behavior is tested at the shared manager boundary; a combined MCP-to-database test remains.

## Resume Commands

```bash
rtk git status --short --branch
rtk make bootstrap
rtk make test
rtk make test-integration
rtk make dashboard-build
```

Start the local clients in separate terminals:

```bash
rtk make api
rtk make dashboard
rtk make mcp
```

Stop the API and dashboard with `Ctrl-C`. Stop PostgreSQL without deleting its volume:

```bash
rtk docker compose stop postgres
```

Only remove the database volume when intentionally resetting all lab data:

```bash
rtk make clean
```

## Ready-To-Paste Next Session Prompt

```text
Read AGENTS.md, docs/implementations/0003-local-sandbox-control-plane/README.md, and docs/next-steps/README.md completely. Continue on the current non-codex gitflow branch. Implement the Managed Lock Lab vertical slice: registered transaction actors with profile-bounded session timeouts and TTL cleanup, deterministic blocker/blocked orchestration, real pg_stat_activity/pg_locks observation, audit writes, and an emergency stop that touches only lab-owned sessions. Expose the same service through minimal HTTP, SSE, MCP, and dashboard controls. Use real PostgreSQL integration tests and local-only validation. Create the next detailed docs/implementations README and update affected architecture/scenario/development docs.
```
