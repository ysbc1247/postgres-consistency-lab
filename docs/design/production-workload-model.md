# Production Workload Model

## Implementation Status

The initial built-in template now implements the core tenant, user, product, inventory, order, payment, idempotency, queue, outbox, and request-history model as 11 related tables. Smoke seeding, index-rich access paths, three functions, and shared smoke/local profile metadata are available through the sandbox service, API, dashboard, and MCP. The local profile is guarded but has not yet been seeded or measured during validation. Reservations as a separate table, traffic generators, workload runs, configurable index profiles, custom DDL, and heavy scale remain future work. See [implementation 0003](../implementations/0003-local-sandbox-control-plane/README.md).

## Purpose

The lab needs more than toy tables. It should reproduce production-like cardinality, skew, write amplification, historical growth, hot keys, queues, idempotency, and multi-step transactions while remaining deterministic and safe on a developer machine.

The proposed workload is a multi-tenant commerce and reservation system. It is broad enough to support transaction, lock, queue, index, function, outbox, analytics, and operational experiments without creating unrelated application features.

## Production-Shaped Versus Production-Sized

Production-shaped means the model includes:

- tenant and user skew;
- hot and cold rows;
- high-cardinality history tables;
- mutable state plus append-only events;
- composite, partial, covering, and redundant indexes;
- synchronous transactions plus asynchronous jobs;
- idempotency and outbox records;
- realistic query mixes and time distributions;
- long-tail latency and lock contention;
- enough rows for the planner to choose meaningfully different plans.

Production-sized means tens or hundreds of millions of rows and significant disk. That is opt-in. Shape comes first.

## Logical Schemas

Each sandbox contains:

```text
<sandbox>.core_*       primary business entities
<sandbox>.event_*      append-only events and outbox
<sandbox>.job_*        asynchronous work queues
<sandbox>.audit_*      audit and request history
```

Actual PostgreSQL objects should remain in the generated sandbox schema. Prefixes make families recognizable without creating nested schemas.

## Core Tables

### `core_tenants`

Purpose: multi-tenant partitioning and skew.

Key columns:

- `tenant_id bigint generated always as identity primary key`
- `slug text unique not null`
- `plan text not null`
- `region text not null`
- `status text not null`
- `created_at timestamptz not null`

Experiments:

- hot tenant versus many small tenants;
- tenant-first composite index order;
- plan/status partial indexes;
- row-level security in a later optional scenario.

### `core_users`

Key columns:

- `user_id bigint generated always as identity primary key`
- `tenant_id bigint not null`
- `external_key text not null`
- `email text not null`
- `status text not null`
- `last_seen_at timestamptz`
- `created_at timestamptz not null`
- `profile jsonb not null default '{}'`

Candidate indexes:

- unique `(tenant_id, external_key)`;
- unique lower-cased email per tenant where active;
- `(tenant_id, last_seen_at desc)`;
- GIN on selected JSONB experiments only.

### `core_user_sessions`

Append-heavy table representing DAU and active sessions.

Columns include session token hash, user, tenant, device, IP network, started, last activity, expiry, and revoked time.

Experiments:

- active-session partial index;
- expiry cleanup;
- hot-user session updates;
- time-range scans;
- index write amplification.

### `core_products`

Columns include tenant, SKU, name, category, price, status, attributes JSONB, and timestamps.

Experiments:

- tenant/category/time composite indexes;
- JSONB and trigram search;
- covering list indexes;
- partial active-product indexes;
- over-indexing impact on catalog writes.

### `core_inventory`

Mutable hot rows:

- tenant, product, warehouse;
- available, reserved, sold quantities;
- version;
- updated timestamp.

Primary key: `(tenant_id, product_id, warehouse_id)`.

Experiments:

- lost updates;
- optimistic locking;
- `SELECT FOR UPDATE`;
- atomic conditional decrement;
- hot-row contention;
- inventory sharding;
- reservation expiry.

### `core_reservations`

Columns include reservation ID, tenant, user, product, quantity, status, expiry, idempotency key, and timestamps.

Experiments:

- capacity write skew;
- duplicate reservation races;
- expiry workers with `SKIP LOCKED`;
- partial indexes for active reservations;
- unique business constraints.

### `core_orders`

Columns include order ID, tenant, user, status, currency, amounts, version, idempotency key, created, and updated times.

Experiments:

- state transition locking;
- idempotent creation;
- tenant/time list queries;
- status partial indexes;
- covering indexes;
- order-history growth.

### `core_order_items`

High-volume child rows with order, product, quantity, unit price, discount, and tax.

Experiments:

- foreign-key indexing;
- order detail joins;
- product sales aggregations;
- partitioning candidates at heavy scale.

### `core_payments`

Columns include payment ID, tenant, order, provider key, status, amount, attempt count, last error, and timestamps.

Experiments:

- duplicate provider callbacks;
- idempotent state transitions;
- write skew between order and payment state;
- retry queues;
- unique provider keys.

### `core_idempotency_keys`

Columns include tenant, key, operation, request hash, status, response JSONB, owner token, expiry, and timestamps.

Primary key: `(tenant_id, key)`.

Experiments:

- concurrent acquisition;
- `INSERT ... ON CONFLICT`;
- stale in-progress owners;
- response replay;
- cleanup and partial indexes.

## Event And History Tables

### `event_outbox`

Columns include event ID, tenant, aggregate type/id, event type, payload JSONB, occurred time, published time, attempt count, and lease fields.

Experiments:

- transactional outbox correctness;
- polling with `FOR UPDATE SKIP LOCKED`;
- stuck leases;
- duplicate publication;
- partial unpublished index;
- index pressure on append rate.

### `event_domain_events`

Append-only durable event history. Suitable for high row counts, BRIN versus B-tree comparisons, time partitioning, tenant scans, and retention experiments.

### `audit_changes`

Records actor, operation, table family, entity key, before/after summary, request ID, and timestamp.

Experiments:

- trigger cost;
- append throughput;
- JSONB index cost;
- retention and partitioning;
- audit query plans.

### `audit_api_requests`

Represents request traffic:

- request ID;
- tenant/user;
- route and method;
- status code;
- duration;
- database time;
- query count;
- response size;
- trace ID;
- timestamp.

This table supports DAU, route skew, latency analysis, BRIN indexes, partitions, and large sequential scans.

## Queue Tables

### `job_queue`

Columns include job ID, tenant, queue, payload, priority, status, attempts, available time, lease owner/token/expiry, and timestamps.

Experiments:

- double claim;
- `SKIP LOCKED`;
- priority starvation;
- lease expiry;
- poison jobs;
- hot queue contention;
- partial ready-job indexes;
- ordering trade-offs.

### `job_attempts`

Append-only attempt history with worker, start/end, outcome, error class, and duration.

## Baseline Functions And Triggers

Functions are part of the experiment surface, not mandatory business architecture. Seed profiles may optionally install them.

Planned functions:

| Function | Purpose | Experiments |
| --- | --- | --- |
| `reserve_inventory` | atomic conditional reservation | contention, atomicity, function timing |
| `create_order` | order and item transaction | transaction scope, exception handling |
| `transition_order` | guarded state transition | optimistic version, row locking |
| `claim_jobs` | batch queue claim | `SKIP LOCKED`, fairness |
| `acquire_idempotency_key` | claim/replay operation | duplicate races |
| `append_outbox_event` | insert transactional event | missing-event prevention |
| `expire_reservations` | release expired inventory | batch locks, deadlocks |

Optional triggers:

- update timestamps;
- inventory audit append;
- order outbox append;
- user activity history;
- deliberately expensive audit trigger for before/after comparison.

Function Lab must display volatility, parallel safety, security mode, owner, source, dependencies, and call timing when tracking is enabled.

## Index Families

### Correct Baseline Indexes

- primary and unique business constraints;
- foreign-key lookup indexes used by deletes or joins;
- tenant/time indexes matching list queries;
- partial indexes for active, ready, unpublished, or unexpired rows;
- covering indexes only for demonstrated read paths.

### Intentional Bad Indexes

Profiles may create opt-in bad indexes:

- reversed composite order;
- redundant prefix indexes;
- low-selectivity status-only index;
- oversized JSONB GIN index;
- multiple overlapping covering indexes;
- index on frequently updated column;
- missing foreign-key index;
- expression index that does not match query expression;
- partial index with a predicate that queries cannot imply.

Each bad index needs a label and explanation so the dashboard can compare it without pretending every unused index is automatically wrong.

## Query Families

### Point Reads

- user by tenant/external key;
- product by tenant/SKU;
- order by ID;
- idempotency key lookup;
- inventory row lookup.

### Tenant Lists

- recent orders by tenant and status;
- active products by category;
- active reservations expiring soon;
- sessions by recent activity;
- ready jobs by priority and availability.

### Write Transactions

- create user/session;
- reserve inventory;
- create order and items;
- apply payment callback;
- transition order;
- claim and complete job;
- publish outbox batch.

### Analytical And Operational Queries

- DAU by tenant/day;
- route latency percentiles;
- inventory hot products;
- order totals by category;
- queue age and retry distribution;
- unpublished outbox age;
- table/index size and scan ratios;
- blocker chains and long transaction age.

## Data Distributions

Uniform random data is insufficient. Generators should implement:

- Zipf-like tenant sizes;
- a few hot products receiving most writes;
- daily and weekly traffic curves;
- recent-heavy timestamps plus older history;
- realistic status ratios;
- a small set of high-activity users;
- route-specific latency and query counts;
- rare large JSON payloads;
- expired and stale leases;
- controlled duplicate idempotency requests;
- deterministic random seeds.

## Scale Profiles

Values are targets, not yet implementation constants. Actual disk estimates must be measured before enabling a profile.

| Profile | Users | Products | Orders | History/events | Concurrent workers | Purpose |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| `smoke` | 1,000 | 2,000 | 10,000 | 100,000 | 4 | correctness and fast tests |
| `local` | 100,000 | 100,000 | 1,000,000 | 5,000,000 | 32 | planner, index, and workload experiments |
| `heavy` | 1,000,000 | 500,000 | 10,000,000 | 50,000,000+ | 128 | explicit opt-in stress testing |

The default is `smoke`. `local` requires a disk estimate and confirmation in the dashboard, API, or MCP request. `heavy` requires explicit user confirmation and a configured resource budget.

## Traffic Profiles

### Steady DAU

Moderate read-heavy traffic with session updates, product reads, order lists, and background queue/outbox work.

### Peak Hour

Higher connection concurrency and recent-order reads with increased writes.

### Flash Sale

Extreme skew toward a few inventory rows, reservation inserts, idempotency duplicates, and order creation.

### Hot Tenant

One tenant dominates reads and writes, exposing composite-index, cache, and lock behavior.

### Queue Burst

Large ready-job backlog with multiple claimers and variable processing time.

### Reporting Scan

Analytical queries compete with OLTP traffic, showing buffer, I/O, temporary file, and latency effects.

### Index Build Under Load

Create standard or concurrent indexes while read/write traffic runs. Observe progress, locks, WAL, and latency.

### Function Regression

Compare direct SQL with a PL/pgSQL function or trigger-heavy path under an identical workload.

## Workload Metrics

Every workload summary should include:

- operations attempted, succeeded, failed, and timed out;
- throughput by operation;
- p50, p95, p99, and maximum latency;
- SQLSTATE counts;
- retry count;
- connection acquisition time;
- lock wait time where attributable;
- blocked and blocking session samples;
- transaction commits and rollbacks;
- rows read, inserted, updated, and deleted where measurable;
- shared/local/temp block evidence;
- WAL bytes where measurable;
- database, table, and index size delta;
- invariant outcome.

## Generation Strategy

### Small Profiles

Use SQL set generation and `COPY` from deterministic Go generators. Prefer batch operations over row-at-a-time inserts.

### Large Profiles

- generate parent entities first;
- use deterministic ID ranges;
- load child and history tables with `COPY`;
- defer nonessential secondary indexes until after bulk load when the experiment allows;
- analyze after seeding;
- record seed duration, row counts, relation sizes, PostgreSQL version, and generator seed;
- support cancellation between batches;
- leave a failed sandbox marked for cleanup rather than pretending it is ready.

## Data Correctness Checks

After seeding:

- tenant and foreign-key relationships are valid;
- order totals match item totals within the model's rules;
- inventory quantities are nonnegative and internally consistent;
- active reservations have future expiry;
- completed payments reference valid orders;
- idempotency keys are unique per tenant;
- outbox events reference existing aggregates when expected;
- ready jobs are not leased;
- exact row counts and deterministic checksums are recorded.

## Safety Limits

Each profile declares:

- maximum rows;
- estimated and maximum disk bytes;
- maximum concurrent workers;
- maximum open actors;
- maximum experiment duration;
- statement and lock timeouts;
- maximum query result rows/bytes;
- maximum WAL growth when measurable;
- cancellation grace period.

The workload engine stops when a hard limit is reached and records the limit as the termination reason.

## Implementation Order

1. Define the `smoke` schema and deterministic seed.
2. Add invariants and row-count verification.
3. Implement one steady workload and one flash-sale workload.
4. Expose structured progress and cancellation.
5. Capture metrics and experiment-window deltas.
6. Add index profiles and Query/Index Studio support.
7. Measure disk and seed time before enabling `local`.
8. Add `heavy` only after resource configuration and cleanup are proven.

## Acceptance Criteria For The First Dataset Slice

- `smoke` seeds from an empty sandbox using a fixed seed.
- Rerunning with the same seed produces the same logical counts and distributions.
- Core invariants pass.
- Seed can be cancelled and cleaned up.
- A flash-sale workload creates measurable contention on selected inventory rows.
- A partial or composite index change produces observable plan/statistic differences.
- The dashboard and MCP can inspect the same dataset metadata through shared services.
- The implementation includes its own detailed `docs/implementations/*/README.md`.
