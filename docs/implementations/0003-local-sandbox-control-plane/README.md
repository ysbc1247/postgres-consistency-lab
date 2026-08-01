# 0003 - Local Sandbox Control Plane

## Problem And Production Motivation

The lab needs more than one hard-coded consistency scenario. It needs disposable PostgreSQL environments that can model a production-shaped application while remaining safe on a developer machine. The same environment lifecycle must be available to a human through a dashboard and to an agent through MCP; otherwise the two clients would acquire different safety rules and produce incomparable results.

This implementation establishes that shared control plane. It creates marked, registered workload schemas; installs a non-trivial commerce and reservation template; supports an empty custom schema alongside it; exposes bounded scale profiles; and provides HTTP, dashboard, and MCP adapters over one Go service.

## Goals

- Run entirely on the local machine and bind network listeners only to loopback.
- Refuse mutations when the PostgreSQL database is not explicitly marked as a lab.
- Keep control metadata in `lab_control` and workload objects in generated `lab_sbx_*` schemas.
- Support a built-in complex schema and coexisting empty custom schemas.
- Give the dashboard and MCP server the same `smoke` and `local` profile definitions.
- Require explicit confirmation before seeding the large built-in `local` profile.
- Create, list, inspect, and delete sandboxes through real PostgreSQL operations.
- Seed deterministic data with set-based SQL and refresh planner statistics.
- Prove lifecycle and cleanup behavior with a real PostgreSQL integration test.

## Non-Goals

- Arbitrary custom DDL, SQL, index, or function execution.
- Managed transaction actors, intentional lock holding, or emergency stop.
- Workload generation, DAU simulation, or live SSE updates.
- Authentication or a remotely reachable dashboard/API/MCP service.
- Running or benchmarking the `local` dataset during routine validation.
- Persisting dashboard UI state.

## Acceptance Criteria

1. Bootstrap is idempotent and installs the lab marker and control tables.
2. A missing or invalid lab marker blocks sandbox mutation.
3. A `basic`/`smoke` sandbox creates the expected production-shaped objects and deterministic row volume.
4. A `custom` sandbox remains empty and can coexist with a basic sandbox.
5. An unconfirmed `basic`/`local` request fails before schema creation or seeding.
6. Deleting a registered sandbox removes its owned schema and control-plane row.
7. HTTP and MCP call the same `sandbox.Manager` operations.
8. The dashboard can select kind, profile, seed, confirmation, inspection, and deletion.
9. Unit tests, real-PostgreSQL integration tests, dashboard build, vet, and repository checks pass locally.

## Architecture And Boundaries

```text
React dashboard :15174 ──HTTP proxy──┐
                                    ├── sandbox.Manager ── PostgreSQL :54329
Go HTTP API :18082 ─────────────────┤          │
                                    │          ├── public lab marker
MCP stdio server ───────────────────┘          ├── lab_control metadata
                                               └── lab_sbx_* workload schemas
```

`internal/sandbox.Manager` owns lifecycle and safety behavior. `internal/api` and `internal/mcpserver` only translate transport requests and structured results. The dashboard calls the HTTP API and never receives PostgreSQL credentials. The MCP server uses stdio and writes logs to stderr so protocol messages on stdout are not corrupted.

## Database Bootstrap

`db/bootstrap/001_lab_control.sql` creates:

- `public.pg_consistency_lab_marker`, containing the single required `environment = 'lab'` marker;
- `lab_control.sandboxes`, the registry for generated schema names, kind, profile, state, seed, expected rows, and timestamps;
- `lab_control.audit_log`, reserved for mutation audit records;
- `audit_log_sandbox_created_idx`, supporting sandbox/time audit lookup.

The bootstrap runs in a transaction and uses `IF NOT EXISTS` plus an idempotent marker insert. `docker-compose.yml` mounts the directory read-only at `/bootstrap`, and `make bootstrap` applies the SQL with `ON_ERROR_STOP=1`.

The audit table is intentionally only schema groundwork in this slice. Lifecycle mutations do not write audit rows yet; that is a known safety gap to close with managed actors.

## Sandbox Lifecycle

### Creation

`Manager.Create` performs these steps in order:

1. Query the database marker and reject an unmarked database.
2. Resolve the requested scale profile.
3. Validate `basic` or `custom` kind.
4. Require `confirmLocal=true` for `basic` plus `local`.
5. Validate a trimmed display name of 1 to 80 characters.
6. Default a zero seed to `42`.
7. Generate an opaque `sbx_<16 hex characters>` ID and corresponding `lab_sbx_<16 hex characters>` schema.
8. In one PostgreSQL transaction, register state `creating` and create the schema.
9. For `basic`, install and seed the template and run sandbox-only `ANALYZE`.
10. Mark the sandbox `ready` and commit.

If template installation, seeding, or registration fails, the transaction rolls back both the schema and registry mutation. Custom sandboxes intentionally create no workload objects and report zero expected rows.

### Inspection

`Manager.InspectSchema` reads PostgreSQL catalogs for:

- ordinary and partitioned table count;
- index relation count, including primary-key and unique-constraint indexes;
- function count;
- planner-estimated rows after `ANALYZE`;
- total table relation bytes, including associated storage reported by `pg_total_relation_size`.

These are observed PostgreSQL values, not dashboard estimates. `expectedRows` remains a deterministic plan declared by the profile; `estimatedRows` is the catalog observation.

### Deletion

Deletion first loads the registered sandbox and refuses any schema name without the `lab_sbx_` prefix. It then drops that schema with `CASCADE` and deletes the registry row in one transaction. Unknown IDs return a stable not-found error. Cleanup calls are safe for known registered sandboxes, but repeated deletion currently returns not found rather than treating absence as success.

## Built-In Complex Schema

`internal/sandbox/basic_template.go` installs 11 related tables:

| Table | Production-style purpose |
| --- | --- |
| `tenants` | tenant boundaries, plans, and regions |
| `users` | tenant-scoped identities, status, recency, and JSON profile data |
| `products` | tenant catalog, price, lifecycle, and JSON attributes |
| `inventory` | warehouse stock, reservations, sold count, and optimistic version |
| `orders` | order lifecycle, idempotency, totals, and optimistic version |
| `order_items` | multi-row order/product fan-out |
| `payments` | provider uniqueness, attempts, and payment state |
| `idempotency_keys` | request/result deduplication ledger |
| `job_queue` | priority, availability, lease, retry, and worker claiming state |
| `outbox_events` | unpublished/published transactional event history |
| `api_requests` | high-volume route, latency, database time, and query-count history |

The schema contains primary and unique indexes plus explicit B-tree, partial, covering, GIN, and BRIN indexes. It is deliberately index-rich so later Query and Index Labs can measure both read benefits and write amplification. The smoke sandbox produced 36 catalog index relations in validation.

Three functions are installed:

- `touch_updated_at()` updates mutation timestamps through order and payment triggers;
- `reserve_inventory(...)` performs a guarded atomic reservation and version increment;
- `claim_jobs(...)` claims priority jobs using `FOR UPDATE SKIP LOCKED` and a 30-second lease.

Set-based `generate_series` statements seed fixed timestamps and deterministic skew. The numeric seed currently influences recency and request-duration distributions; it does not randomize every column.

## Scale Profiles

| Profile | Tenants | Users | Products | Orders | History rows | Max workers | Max actors | Max duration |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `smoke` | 5 | 1,000 | 2,000 | 10,000 | 100,000 | 4 | 8 | 60 s |
| `local` | 25 | 100,000 | 100,000 | 1,000,000 | 5,000,000 | 32 | 64 | 900 s |

For the built-in template, `smoke` plans 195,005 rows. `local` plans more than 10 million rows and is guarded by explicit confirmation in the manager, API, MCP input, and dashboard UI. Custom schemas may select `local` without confirmation because this slice seeds no rows into them; the profile becomes metadata for future bounded operations.

The worker, actor, and duration fields are published now so later workload and lock services can consume one profile definition. They are not enforcement evidence for actors or workloads because those services do not exist yet.

## HTTP API

The Go API defaults to the immutable `127.0.0.1:18082`. The Docker target publishes `127.0.0.1:18082` while the process keeps its container-internal `8080` listener.

| Method and path | Behavior |
| --- | --- |
| `GET /api/v1/health` | liveness response |
| `GET /api/v1/profiles` | shared bounded scale profiles |
| `GET /api/v1/sandboxes` | registered sandboxes |
| `POST /api/v1/sandboxes` | create basic or custom sandbox |
| `GET /api/v1/sandboxes/{id}/schema` | observed schema summary |
| `DELETE /api/v1/sandboxes/{id}` | drop one registered sandbox |

Request bodies are limited to 16 KiB and unknown JSON fields are rejected. Domain errors map to stable JSON codes such as `lab_not_initialized`, `unknown_profile`, `invalid_kind`, `confirmation_required`, and `sandbox_not_found`. The HTTP server has header, read, write, idle, and shutdown timeouts. Creation is synchronous in this slice, so the write timeout is 20 minutes to permit an explicitly confirmed local seed.

## MCP Tools

`cmd/pg-consistency-mcp` starts the official Go MCP SDK over stdio and exposes:

- `lab_list_scale_profiles`;
- `lab_list_sandboxes`;
- `lab_create_sandbox`;
- `lab_inspect_sandbox_schema`;
- `lab_delete_sandbox`.

Tool results are typed JSON structures. `lab_create_sandbox` accepts the same `displayName`, `kind`, `profile`, `seed`, and `confirmLocal` semantics as HTTP. Transport tests run the server and client over an in-memory MCP connection; real database behavior is proved separately through the shared manager integration test.

## Dashboard

The React/TypeScript/Vite dashboard runs at the immutable `http://127.0.0.1:15174`. Its development server proxies `/api` to the local Go API. It provides:

- basic complex or empty custom schema selection;
- smoke or local profile selection with displayed profile limits;
- deterministic seed input;
- a required acknowledgement for the built-in local seed;
- live sandbox inventory refresh;
- PostgreSQL-backed schema inspection;
- sandbox deletion.

The dashboard uses system fonts and local source assets, so rendering does not depend on a remote font CDN. It displays planned row count separately from catalog inspection results.

## Exact Files Added Or Changed

- `db/bootstrap/001_lab_control.sql`: marker and control-plane schema.
- `internal/sandbox/profile.go`: scale profile definitions.
- `internal/sandbox/manager.go`: lifecycle, marker, ownership, and inspection logic.
- `internal/sandbox/basic_template.go`: schema, functions, indexes, seed, and analyze operations.
- `internal/sandbox/profile_test.go`: profile expectations.
- `internal/sandbox/manager_integration_test.go`: real database coexistence, safety, evidence, and cleanup.
- `internal/api/server.go` and `server_test.go`: HTTP adapter and transport tests.
- `cmd/pg-consistency-api/main.go`: loopback API composition root.
- `internal/mcpserver/server.go` and `server_test.go`: MCP adapter and protocol tests.
- `cmd/pg-consistency-mcp/main.go`: stdio MCP composition root.
- `dashboard/`: local dashboard source, package lock, Vite configuration, and styles.
- `docker-compose.yml`: bootstrap mount and loopback-only PostgreSQL port publication.
- `Makefile`: bootstrap, API, MCP, and dashboard workflows.
- `.env.example` and `.gitignore`: local configuration and generated artifact handling.

## Safety, Timeouts, Cancellation, And Cleanup

- Network ports are published only on `127.0.0.1`.
- MCP uses local stdio and exposes no socket.
- Every sandbox mutation verifies the database marker.
- Only registered `lab_sbx_*` schemas can be deleted.
- Dynamic schema identifiers are sanitized with `pgx.Identifier`.
- Basic schema creation and seeding occur in one transaction.
- A context deadline cancels integration operations.
- Large built-in seeding requires explicit confirmation.
- Integration tests use deferred deletion while the pool is still open and verify that no test schemas remain.
- `rtk make clean` is destructive because it removes the PostgreSQL volume; it should only be run intentionally.

The slice does not yet enforce disk budgets, actor limits, session timeouts, TTLs, emergency stop, or audit writes because it has no actor or workload service. Those are required before exposing intentional lock and heavy workload controls.

## Test Strategy And Commands

```bash
rtk make fmt
rtk make test
rtk make test-integration
rtk make dashboard-build
rtk docker run --rm --add-host=host.docker.internal:host-gateway \
  -v "pg-consistency-lab-go-mod:/go/pkg/mod" \
  -v "pg-consistency-lab-go-build:/root/.cache/go-build" \
  -v "$PWD:/workspace" -w /workspace golang:1.25-alpine go vet ./...
rtk docker run --rm --add-host=host.docker.internal:host-gateway \
  -v "pg-consistency-lab-go-mod:/go/pkg/mod" \
  -v "pg-consistency-lab-go-build:/root/.cache/go-build" \
  -v "$PWD:/workspace" -w /workspace golang:1.25-alpine go mod verify
rtk git diff --check
```

Runtime verification:

```bash
rtk make api
rtk make dashboard
rtk curl -sS http://127.0.0.1:18082/api/v1/health
rtk curl -sS http://127.0.0.1:15174/api/v1/profiles
```

## Observed Results

On PostgreSQL 16 Alpine using the smoke profile:

- a basic and custom sandbox coexisted;
- the custom schema contained 0 tables and 0 functions;
- the basic schema contained 11 tables, 36 index relations, and 3 functions;
- planner estimates totaled 195,005 rows after `ANALYZE`;
- one observed basic schema occupied 46,940,160 table relation bytes;
- an unconfirmed basic/local request returned HTTP 409 with `confirmation_required`;
- API health and profile responses succeeded through both direct port 18082 and the dashboard proxy on port 15174;
- integration cleanup left the sandbox registry empty.

The observed byte count is environment-specific and is not a capacity guarantee. The results do not prove local-profile seed time or disk use, sustained DAU throughput, actor limits, lock safety, MCP-to-real-database lifecycle behavior as one protocol test, or remote security.

## Decisions, Alternatives, And Trade-Offs

- Go remains the control plane because the existing scenario runner and official MCP SDK fit one compact service boundary. Adding Rust now would duplicate database and lifecycle code without improving this slice.
- Schema-per-sandbox makes ownership and cleanup visible and simple. Database-per-sandbox would isolate more strongly but make local lifecycle and connection management heavier.
- A synchronous create operation is the minimum useful implementation. Large seeds should become asynchronous runs before profiles grow further.
- Set-based SQL is much faster and more reproducible than application-side row loops, but creates uniform synthetic shapes unless distributions are deliberately encoded.
- Custom schemas start empty. Arbitrary DDL was deferred because safe statement parsing, qualification, result bounds, audit, and cancellation need their own vertical slice.
- Two named profiles are simpler and safer than accepting arbitrary row counts. Future profile changes should follow observed local resource measurements.

## Known Limitations And Operational Risks

- `lab_control.audit_log` is not populated.
- The local profile is defined and guarded but has not been seeded or measured in validation.
- Sandbox creation holds one database transaction for the entire seed and is synchronous.
- The API has no authentication; loopback binding is therefore a required boundary.
- The database port is exposed on the host for local tools.
- Deletion has no active-actor check because managed actors are not implemented.
- Cleanup is not absence-idempotent: deleting an already deleted ID returns not found.
- Custom table/index/function operations and arbitrary SQL do not exist.
- Profile worker, actor, and duration caps are descriptive until their services exist.
- MCP transport is protocol-tested with a fake service and shares the real manager used by database integration tests, but no combined stdio-to-PostgreSQL integration test exists yet.

## Next Steps

1. Implement managed transaction actors with owner, backend PID, isolation level, TTL, session timeouts, and rollback cleanup.
2. Add deterministic blocker/blocked orchestration and real lock graph observation.
3. Write audit records for every API and MCP mutation.
4. Add an emergency stop that affects only registered lab sessions.
5. Expose the actor and lock lifecycle through HTTP, SSE, MCP, and the dashboard.
6. Measure local-profile seed time and disk footprint before treating it as a routine workload profile.
7. Add typed custom table, index, and function operations before considering bounded custom SQL.
