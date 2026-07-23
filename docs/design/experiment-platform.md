# Experiment Platform Design

## Purpose

The project should grow into an interactive PostgreSQL laboratory with two first-class clients:

1. a custom web dashboard for visual experimentation;
2. a custom MCP server for agent-driven experimentation.

Both clients must be able to create isolated sandboxes, seed production-shaped data, start concurrent database actors, hold and release transactions, create tables/indexes/functions, execute bounded queries, inspect real PostgreSQL state, generate workload pressure, compare results, and stop unsafe runs.

The clients must not implement database behavior independently. They share one Go control plane so safety, audit, lifecycle, and result semantics remain consistent.

## Implementation Status

The local experiment platform is implemented through the complete interactive
vertical slice: managed actors and real lock evidence, a bounded multi-actor
transaction composer, all 16 deterministic broken-versus-fixed catalog
scenarios, durable audit/events and SSE replay, bounded workloads, Query Lab,
typed index changes, PostgreSQL monitoring, history/cancellation, aggregate
emergency stop, structured experiment replay and sandbox topology, an
eleven-workspace React dashboard, and 32 MCP stdio tools over shared Go
services. The dashboard now provides time-windowed charts, wait graphs, actor
lanes, plan trees/diffs, topology maps, workload histograms/heatmaps, and a
correlated Experiment Workspace without synthesizing missing evidence.
Function creation, arbitrary server control, heavy scale,
cross-process emergency coordination, and remote security remain out of scope.
See [implementation 0004](../implementations/0004-interactive-experiment-observability-platform/README.md)
and [implementation 0005](../implementations/0005-visual-experiment-observability/README.md).

## Assumptions

- The first deployment target is one developer machine using Docker Compose.
- PostgreSQL is the only database initially.
- The lab may perform destructive DDL only inside disposable, marked sandboxes.
- The default data volume should be production-shaped but locally manageable.
- Larger profiles are opt-in and require explicit resource confirmation.
- The dashboard is an operational instrument, not a customer-facing product.
- MCP starts as a local stdio server. Remote HTTP MCP is deferred.
- API access is necessary because the dashboard must not hold database credentials or duplicate safety logic.

## Non-Goals

- Connecting to a real production database.
- Providing a general-purpose database administration platform.
- Replacing `psql`, pgAdmin, Grafana, or a full APM product.
- Supporting every PostgreSQL extension immediately.
- Persisting open transactions across control-plane process restarts.
- Simulating production scale by default when production-shaped skew and access patterns provide the required diagnostic value.

## Design Principles

### One Control Plane

CLI, HTTP, dashboard, and MCP must call the same Go services. Adapters own serialization and transport only.

### Real PostgreSQL Evidence

Displayed lock chains, query plans, statistics, and final states come from PostgreSQL views and commands, not from an in-memory model that merely predicts them.

### Isolation By Construction

All mutating operations require a registered sandbox. The service builds qualified identifiers from sandbox metadata and refuses arbitrary databases.

### Managed Long-Lived State

Intentional locks require long-lived database sessions. They are represented by managed actor handles with TTL, cancellation, audit, and cleanup.

### Asynchronous Experiments

Workloads, large seeds, index builds, and multi-actor scenarios return run identifiers. Clients inspect or subscribe instead of holding one request open indefinitely.

### Safe Defaults, Explicit Escalation

Small limits are default. Heavy profiles, DDL, long transactions, and write-heavy tests require explicit request fields and remain bounded.

## System Architecture

```mermaid
flowchart LR
    CLI["CLI"] --> APP["Go application services"]
    API["HTTP REST and SSE"] --> APP
    MCP["MCP stdio server"] --> APP
    UI["React dashboard"] --> API

    APP --> SANDBOX["Sandbox service"]
    APP --> ACTOR["Actor service"]
    APP --> SCENARIO["Scenario service"]
    APP --> WORKLOAD["Workload service"]
    APP --> SCHEMA["Schema service"]
    APP --> OBSERVE["Observation service"]
    APP --> REPORT["Report service"]

    SANDBOX --> PG["PostgreSQL lab instance"]
    ACTOR --> PG
    SCENARIO --> PG
    WORKLOAD --> PG
    SCHEMA --> PG
    OBSERVE --> PG

    APP --> CONTROL["lab_control metadata"]
    REPORT --> FILES["reports and benchmarks"]
```

## Repository Direction

```text
cmd/
├── pg-consistency-lab/       CLI
├── pg-consistency-api/       HTTP API composition root
└── pg-consistency-mcp/       MCP stdio composition root

internal/
├── actor/                    managed database sessions and lock evidence
├── api/                      HTTP and SSE adapter
├── cli/                      CLI adapter
├── composer/                 bounded multi-actor barrier scheduler
├── control/                  lifecycle, events, audit, artifacts
├── database/                 connection and transaction primitives
├── lab/                      application facade
├── mcpserver/                MCP adapter
├── monitoring/               pg_stat and lock collectors
├── platform/                 shared composition and emergency-stop lease
├── querylab/                 bounded SQL, plans, and typed indexes
├── sandbox/                  disposable schema lifecycle
├── scenario/execution/       predefined deterministic scenario runners
├── visualization/            bounded replay/evidence composition
└── workload/                 data generation and traffic execution

dashboard/src/
├── api/
├── components/
├── hooks/
├── pages/
├── visualization/
└── domain.ts

db/bootstrap/
└── 001_lab_control.sql
```

This tree is implemented. New boundaries should still be created only with
their first real vertical slice.

## PostgreSQL Ownership Boundaries

### Lab Instance Marker

The database must contain a marker created by local setup, for example:

```sql
create table if not exists public.pg_consistency_lab_marker (
    marker_id boolean primary key default true check (marker_id),
    instance_id uuid not null,
    created_at timestamptz not null default now(),
    environment text not null check (environment = 'lab')
);
```

Every mutating service validates this marker after connecting. A missing or invalid marker is a hard refusal.

### Control Schema

`lab_control` stores durable metadata, not workload rows.

Implemented tables:

| Table | Purpose |
| --- | --- |
| `sandboxes` | sandbox identity, schema, profile, status, expiry |
| `experiments` | run identity, scenario, parameters, status, timing |
| `actors` | actor handles, backend PID, transaction state, TTL |
| `experiment_events` | ordered state changes and evidence references |
| `workload_runs` | workload profile, rates, counters, cancellation |
| `audit_log` | every mutating API, dashboard, CLI, and MCP operation |
| `artifacts` | report, explain, lock snapshot, and log metadata |

The control plane must not store secrets or raw database passwords.

### Sandbox Schemas

Each sandbox receives a generated schema such as:

```text
lab_sbx_01j2abc345...
```

User-provided names are labels, not SQL identifiers. Generated schema identifiers prevent injection and collision.

A sandbox owns all experiment-created tables, indexes, views, sequences, functions, triggers, and types. Dropping a sandbox drops the schema with `CASCADE` after managed sessions are closed.

## Core Domain Objects

### Sandbox

Important fields:

- opaque sandbox ID;
- generated schema name;
- human label;
- data profile;
- lifecycle status;
- created, last-used, and expiry times;
- row and disk budget;
- active actor and workload counts;
- deterministic seed;
- schema revision.

Statuses:

```text
creating -> ready -> busy -> cleaning -> deleted
                    |           ^
                    v           |
                  failed -------+
```

### Experiment

An experiment coordinates a scenario, composition, workload, query, index, or
manual operation.

Fields include:

- experiment ID and sandbox ID;
- type: scenario, composition, workload, schema, query, function, or manual;
- definition and normalized parameters;
- invariant and expected outcome;
- status and cancellation reason;
- start/end timestamps;
- metrics and evidence references;
- error code and safe error detail.

### Actor

An actor represents one owned PostgreSQL connection. It exists because a transaction and its locks are connection-bound.

Fields include:

- opaque actor handle;
- sandbox and experiment IDs;
- display name and role;
- PostgreSQL backend PID;
- connection acquisition time;
- transaction status and isolation level;
- current statement category;
- created time, last activity, and TTL deadline;
- cancellation and cleanup state.

Actor handles never reveal connection strings or credentials.

### Workload Run

A workload run defines:

- traffic shape;
- operation mix;
- target request rate or concurrency;
- warm-up, measurement, and cool-down durations;
- random seed;
- maximum errors and latency threshold;
- row, WAL, temporary file, and disk budgets;
- live counters and final summary.

## Managed Actor State Machine

```mermaid
stateDiagram-v2
    [*] --> Open
    Open --> InTransaction: begin
    InTransaction --> InTransaction: execute
    InTransaction --> Holding: hold lock or barrier
    Holding --> InTransaction: release barrier
    InTransaction --> Committed: commit
    InTransaction --> RolledBack: rollback
    Holding --> RolledBack: rollback or TTL
    Open --> Closed: close
    Committed --> Closed
    RolledBack --> Closed
    Open --> Expired: TTL
    InTransaction --> Expired: TTL
    Holding --> Expired: TTL
    Expired --> Closed: forced rollback and release
```

Rules:

- one actor owns exactly one acquired pool connection;
- statements on one actor execute serially;
- an actor may not change sandbox;
- begin sets transaction-local timeouts;
- TTL reaper rolls back and releases abandoned actors;
- process shutdown rolls back all actors before closing the pool;
- emergency stop cancels actor contexts and rolls back managed transactions;
- a client may inspect but not operate another experiment's actor without an explicit capability check.

## Intentional Lock Workflow

Example dashboard or MCP sequence:

1. Create sandbox.
2. Seed an `accounts` or `inventory` table.
3. Open Actor A and Actor B.
4. Begin both with `READ COMMITTED`.
5. Actor A updates row 1 and holds the transaction.
6. Actor B attempts an update on row 1 asynchronously.
7. Observation service reads `pg_stat_activity`, `pg_locks`, and `pg_blocking_pids`.
8. Clients display Actor A as blocker and Actor B as waiting.
9. Commit or rollback Actor A.
10. Actor B completes or times out.
11. Close both actors and verify no managed backend remains.

The service must not make the Actor B HTTP or MCP call wait indefinitely. It returns an operation ID and publishes completion through polling or SSE.

## Observation Service

The service should collect live PostgreSQL truth from:

- `pg_stat_activity`;
- `pg_locks`;
- `pg_blocking_pids(pid)`;
- `pg_stat_database`;
- `pg_stat_user_tables`;
- `pg_stat_user_indexes`;
- `pg_statio_user_tables`;
- `pg_statio_user_indexes`;
- `pg_stat_statements` after enabled;
- `pg_stat_progress_create_index`;
- `pg_stat_progress_vacuum`;
- `pg_stat_progress_analyze`;
- `pg_stat_progress_cluster`;
- `pg_stat_progress_copy` where supported.

Snapshots should include collection time and PostgreSQL version. The UI must distinguish live values, cumulative statistics, and experiment-window deltas.

## HTTP API

The loopback HTTP API owns input validation, safety checks, stable errors,
async lifecycle, and SSE publication. It has no remote authentication; adding
a remote deployment requires a separate security design.

### Response Shape

Commands return domain objects or operation handles. Errors use a stable shape:

```json
{
  "error": {
    "code": "actor_expired",
    "message": "Actor is no longer active",
    "details": {
      "actorId": "act_..."
    }
  }
}
```

Raw PostgreSQL messages should be sanitized but SQLSTATE should be retained when useful.

### Implemented Endpoint Groups

| Method and path | Purpose |
| --- | --- |
| `GET /api/v1/health`, `/profiles`, `/capabilities`, `/scenarios` | readiness and discovery |
| `POST /api/v1/scenario-runs` | start one asynchronous broken/fixed catalog comparison |
| `POST /api/v1/compositions` | start one bounded actor/barrier/assertion schedule |
| `GET, POST /api/v1/sandboxes` | list or create sandboxes |
| `GET /api/v1/sandboxes/{id}/schema` | tables, indexes, functions, and sizes |
| `DELETE /api/v1/sandboxes/{id}` | idempotent protected cleanup |
| `GET /api/v1/experiments[/{id}]` | list or inspect durable experiments |
| `POST /api/v1/experiments/{id}/cancel` | cancel a managed workload/query experiment |
| `GET /api/v1/experiments/{id}/artifacts` | bounded evidence artifacts |
| `GET, POST /api/v1/actors` | list or open actors |
| `GET, DELETE /api/v1/actors/{id}` | inspect or close actor |
| `POST /api/v1/actors/{id}/{begin,commit,rollback,cancel}` | transaction and cancellation lifecycle |
| `POST /api/v1/actors/{id}/operations` | submit an asynchronous bounded operation |
| `GET /api/v1/actor-operations/{id}` | inspect operation completion |
| `GET /api/v1/locks`, `/activity` | managed activity and lock graph |
| `GET /api/v1/workload-presets` | predefined bounded configurations |
| `GET, POST /api/v1/workloads` | list or start workloads |
| `GET /api/v1/workloads/{id}` | live/durable workload evidence |
| `POST /api/v1/workloads/{id}/cancel` | stop and await worker cleanup |
| `GET /api/v1/monitoring` | labeled PostgreSQL operational snapshot |
| `POST /api/v1/queries` | start bounded SQL or JSON `EXPLAIN` |
| `GET /api/v1/queries/{id}` | inspect query/plan result |
| `POST /api/v1/queries/{id}/cancel` | cancel a running statement |
| `POST /api/v1/indexes`, `DELETE /api/v1/indexes/{name}` | typed index operations |
| `GET /api/v1/events` | replayable SSE stream |
| `POST /api/v1/emergency-stop` | stop all process-owned managed operations |

## SSE Event Model

SSE supplies live one-way updates. Events contain an increasing PostgreSQL
identity and reconnect through `Last-Event-ID` or the query fallback.

Event types:

- `sandbox.status.changed`;
- `experiment.status.changed`;
- `composer.barrier.arrived`;
- `composer.barrier.released`;
- `composer.step.completed`;
- `actor.status.changed`;
- `actor.operation.completed`;
- `lock.graph.changed`;
- `workload.metrics.sampled`;
- `workload.status.changed`;
- `schema.operation.progress`;
- `safety.limit.reached`;
- `emergency_stop.completed`.

SSE is not the audit log. Events are persisted before fan-out, retain a bounded
database window, and replay at most 500 rows; mutation audit is stored
separately in `lab_control.audit_log`.

## MCP Server

The MCP server is an adapter over application services. It must not execute shell commands or parse CLI output.

### Initial Transport

- stdio only;
- one local operator;
- structured tool results;
- progress notifications for long operations when supported;
- no remote OAuth until an HTTP deployment exists.

### Implemented Tool Groups

Discovery and inspection:

- `lab_list_capabilities`
- `lab_list_scenarios`
- `lab_run_scenario`
- `lab_run_composition`
- `lab_list_scale_profiles`
- `lab_list_sandboxes`
- `lab_inspect_sandbox_schema`
- `lab_inspect_locks`
- `lab_inspect_database`
- `lab_get_experiment`
- `lab_get_workload`

Sandbox and data:

- `lab_create_sandbox`
- `lab_delete_sandbox`

Managed actors:

- `lab_open_actor`
- `lab_list_actors`
- `lab_inspect_actor`
- `lab_begin_actor`
- `lab_execute_actor`
- `lab_commit_actor`
- `lab_rollback_actor`
- `lab_cancel_actor`
- `lab_close_actor`

Scenarios and workloads:

- `lab_list_workloads`
- `lab_start_workload`
- `lab_cancel_workload`
- `lab_cancel_experiment`

Schema and query experimentation:

- `lab_create_index`
- `lab_drop_index`
- `lab_start_query`
- `lab_get_query`
- `lab_cancel_query`

Safety:

- `lab_emergency_stop`

Large results should become resources or artifacts rather than oversized tool responses.

### MCP Actor Handles

MCP tool calls are individually stateless, but the server process maintains actor handles. Every actor tool requires the opaque handle returned by `lab_open_actor`. Handles expire, and the server returns a stable expired-handle error after cleanup.

## Dashboard

The dashboard is organized around experiments, not database administration menus.

Every visual uses typed control-plane or PostgreSQL evidence. A shared cursor,
pause control, 1m/5m/15m recent presets, full retained history, and validated
absolute ranges let the operator correlate events, phases, throughput, latency,
worker/pool state, locks, plans, and topology under one resolved interval.
Historical gaps render as unavailable; they are never substituted with zero or
fabricated samples. Conventional charts use Recharts, while bounded native SVG
components render PostgreSQL-specific topology, lock, plan, and actor graphs.

### Overview

Shows:

- PostgreSQL version and uptime;
- sandbox and active experiment counts;
- active connections and transaction states;
- transactions per second and error rate;
- blocked and blocking session counts;
- top queries by total time and mean time;
- database, table, index, WAL, and temporary-file growth;
- safety limits and emergency-stop status.

### Scenario Catalog

Shows all 16 predefined scenarios, stories, invariants, broken/fixed strategies,
evidence contracts, live status, run controls, and the latest report artifact.

### Lock Lab

Provides actor controls and a live wait graph:

- actor name, handle, PID, isolation, transaction age;
- current SQL category;
- granted and waiting lock modes;
- blocker chain and wait duration;
- begin, execute, hold, commit, rollback, close;
- emergency stop.

The same page also provides a JSON transaction composer for one to eight actors
and up to 64 begin, operation, barrier, release, commit, rollback, SQLSTATE, and
invariant steps. Expected-blocked barriers preserve an actor-scoped real lock
snapshot before release. Reviewed templates cover row blocking, bounded lock
timeout, long and idle transactions, opposite-order deadlock, stable ordering,
advisory contention, DDL blocking, and four-actor hot-row pressure.

### Workload Studio

Configures:

- dataset profile;
- traffic shape;
- operation mix;
- rate or concurrency;
- duration and random seed;
- hot-key and tenant skew;
- retry and timeout policy;
- live throughput, latency, error, connection, lock, WAL, and temporary-file charts.

### Query Lab

Supports bounded SQL, explain plans, buffer evidence, query statistics, and before/after comparisons. It must show whether a plan was estimated or actually executed.

### Index Studio

Shows table access patterns, current indexes, sizes, scans, tuple fetches, bloat evidence, and index-build progress. Controls create/drop only sandbox indexes and require explicit confirmation for large builds.

### Function Lab

Shows sandbox functions and triggers, source, language, volatility, security mode, dependencies, calls, timing when available, and errors. Creation is limited to allowed languages and sandbox-qualified objects.

### Experiment History

Shows parameters, environment, start/end, status, metrics, invariant outcome, explain artifacts, lock snapshots, and generated report links.

## Bounded SQL Execution

Arbitrary experimentation needs SQL access, but the first implementation must be constrained:

- one statement per request;
- explicit mode: read, write, DDL, maintenance;
- sandbox ID required;
- generated `search_path` and qualified object checks;
- result row and byte limit;
- statement and lock timeout;
- reject transaction control because actor tools own transaction lifecycle;
- reject role, database, tablespace, filesystem, server configuration, replication, and unreviewed extension operations;
- audit normalized statement, not secrets;
- optional `EXPLAIN` preview before expensive execution.

The implemented boundary uses the PostgreSQL extended protocol, one statement,
an explicit execution mode, a sandbox non-login role, `search_path`, timeouts,
and row/byte limits. A conservative lexical classifier rejects transaction,
role, database, server, filesystem, replication, and extension control. This is
a local guardrail, not a substitute for a full PostgreSQL parser or remote
tenant isolation; schema mutations that need stronger guarantees use typed
index operations.

## Safety And Emergency Stop

### Session Settings

Each managed connection sets application name and timeouts. Example defaults:

| Setting | Interactive actor | Query operation | Workload worker |
| --- | ---: | ---: | ---: |
| `statement_timeout` | 30 s | 10 s | 5 s |
| `lock_timeout` | 5 s unless intentional wait | 2 s | 1 s |
| `idle_in_transaction_session_timeout` | actor TTL, max 5 min | 15 s | 15 s |

Intentional lock waits use an experiment-specific override with a hard ceiling.

### Emergency Stop Sequence

1. Mark the control plane as stopping and reject new mutations.
2. Cancel workload contexts.
3. Cancel pending actor operations.
4. Roll back all managed actors.
5. Use `pg_cancel_backend` only for registered managed backend PIDs still running.
6. Use `pg_terminate_backend` only as an explicit final lab-only escalation.
7. Mark unfinished runs cancelled.
8. Publish completion event with cleanup evidence.
9. Re-enable mutations only after no managed active backend remains.

## Local Deployment

Initial Docker Compose services:

- PostgreSQL;
- Go API;
- React dashboard development server or static build.

The MCP stdio server runs as a local binary or `go run` command and connects to the same PostgreSQL instance. It does not need to be a long-running Docker service initially.

Potential PostgreSQL configuration:

- `shared_preload_libraries=pg_stat_statements`;
- `track_io_timing=on`;
- `track_functions=all` for Function Lab experiments;
- controlled `log_lock_waits` and `deadlock_timeout`;
- reviewed extensions such as `pg_stat_statements`, `pg_buffercache`, `pgstattuple`, `pageinspect`, and `pg_trgm` where available.

Configuration changes require their own implementation document because they affect measured behavior and resource overhead.

## Implementation Order

1. Sandbox marker and control schema.
2. Managed actors, TTL cleanup, lock inspection, and emergency stop.
3. HTTP endpoints and SSE for the Lock Lab slice.
4. MCP tools for the same slice.
5. Lock Lab dashboard.
6. Workload data model and seed profiles.
7. Workload engine and metrics.
8. Query, Index, and Function Labs.
9. Report writer and experiment history.
10. Opt-in heavy profiles and multi-version PostgreSQL runs.

Each phase must remain usable before the next begins.

## Acceptance Criteria For The First Vertical Slice

- A marked sandbox can be created and deleted safely.
- Two named actors can begin real transactions.
- Actor A can intentionally block Actor B on a row.
- The service reports the real blocker chain from PostgreSQL.
- Actor A can commit or rollback and Actor B's outcome is observed.
- TTL cleanup releases abandoned locks.
- Emergency stop clears managed actors without touching an unrelated control connection.
- The same operation is reachable through service tests, HTTP, MCP, and the dashboard in that order.
- All behavior has real PostgreSQL integration tests and dedicated implementation documentation.
