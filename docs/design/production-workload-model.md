# Production-Shaped Workload Model

## Status And Purpose

The built-in basic template is implemented. It provides 11 related commerce,
queue, outbox, and request-history tables; composite/partial/covering/GIN/BRIN
indexes; three functions; two triggers; deterministic smoke/local profiles;
and 12 bounded workload presets over 14 real operation types.

Production-shaped means relationships, skew, hot/cold access, mutable and
append-only data, idempotency, queues, events, indexes, and operational history
behave like a production system. It does not mean the default dataset is
production-sized. The local profile is guarded; no heavy profile is enabled.

## Sandbox And Ownership Boundary

Every sandbox has an opaque ID, generated `lab_sbx_*` schema, and generated
non-login role. User labels never become SQL identifiers. Workload data and
functions live only in that schema. `lab_control` owns lifecycle/audit/evidence,
not business rows. Query, actor, scenario, and workload execution assumes the
sandbox role and bounded search path.

`custom` creates an empty registered schema. `basic` installs and seeds the
model below. Seed timestamps and random choices are deterministic from the
request seed.

## Implemented Tables And Access Paths

### Tenancy And Catalog

- `tenants`: plan, region, status, creation time; unique slug.
- `users`: tenant/external key/email/status/activity/profile; tenant/external
  uniqueness, active tenant/email partial unique index, tenant/activity index.
- `products`: tenant/SKU/name/category/price/status/JSON attributes; tenant/SKU
  uniqueness, tenant/category/status composite index, active covering index,
  and attributes GIN index.

These tables create tenant cardinality, recent-user lists, product filters,
JSON predicates, and covering/partial-index experiments.

### Inventory, Orders, And Payments

- `inventory`: tenant/product/warehouse primary key plus available/reserved/
  sold/version/update time; product/warehouse lookup index.
- `orders`: tenant/user/status/amount/version/idempotency/timestamps; unique
  tenant/idempotency key, tenant/time and user/time indexes, and an open-order
  covering partial index.
- `order_items`: order/product/quantity/price with order and product lookup
  indexes.
- `payments`: tenant/order/provider/status/amount/attempts/timestamps; unique
  tenant/provider key and order/time index.

The version and uniqueness columns support optimistic concurrency and retry
experiments; update triggers make timestamp overhead observable.

### Idempotency, Queue, Events, And History

- `idempotency_keys`: tenant/key primary key plus operation, request hash,
  status, response, expiry, and creation time; expiry index.
- `job_queue`: tenant/queue/payload/priority/status/attempts/availability and
  lease owner/expiry; ready partial composite index and leased-expiry partial
  index.
- `outbox_events`: tenant/aggregate/type/payload/occurred/published/attempts;
  unpublished partial index and aggregate history index.
- `api_requests`: tenant/user/route/method/status/duration/database/query count/
  creation time; BRIN time index plus tenant/time and route/time indexes.

These support duplicate requests, `SKIP LOCKED`, stuck leases, outbox polling,
idempotent consumption, recent-heavy history, analytics, and index trade-offs.

## Implemented Functions And Triggers

| Object | Contract | Experiment use |
| --- | --- | --- |
| `touch_updated_at()` | assigns `clock_timestamp()` in a row trigger | function/trigger timing and write cost |
| `reserve_inventory(...)` | atomic conditional reserve and version increment | contention and atomicity |
| `claim_jobs(queue, limit, owner)` | ordered batch lease with `FOR UPDATE SKIP LOCKED` | queue concurrency and fairness |
| `orders_touch_updated_at` | before-update trigger on `orders` | trigger evidence |
| `payments_touch_updated_at` | before-update trigger on `payments` | trigger evidence |

Function Lab inspects source, language, volatility, parallel safety, security
mode, owner, calls, total/self time, and trigger wiring. Reviewed execution
uses Query Lab. Creating arbitrary functions is not exposed.

## Scale Profiles

| Profile | Tenants | Users | Products | Orders | History rows | Workers | Actors | Duration |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `smoke` | 5 | 1,000 | 2,000 | 10,000 | 100,000 | 4 | 8 | 60 s |
| `local` | 25 | 100,000 | 100,000 | 1,000,000 | 5,000,000 | 32 | 64 | 900 s |

`ExpectedRows` also includes inventory, two order items per order, payments,
idempotency, queue, and outbox proportions. A basic `local` seed requires
`confirmLocal`; it is not silently created. Heavy workload mode affects traffic
bounds only, requires `confirmHeavy`, and remains capped at 64 workers and 900
seconds. There is no built-in heavy seed profile.

## Implemented Data Shape

The seeder uses a fixed random source and deterministic time base. It produces:

- multiple tenants with repeatable assignment;
- tenant-scoped users/products/orders;
- recent and historical timestamps;
- multiple warehouses and mutable inventory;
- realistic order/payment/status proportions;
- duplicate-safe idempotency rows;
- ready/leased queue rows and unpublished/published outbox rows;
- large append-style request history;
- JSON product/user/request payloads used by real query paths.

This is sufficient for planner differences and contention in local smoke tests.
It does not model every production distribution or guarantee real-world
cardinality estimates.

## Workload Presets

| Preset | Shape |
| --- | --- |
| steady traffic | balanced read-heavy application traffic |
| peak hour | higher connection concurrency and recent-order pressure |
| flash sale | extreme hot inventory/product skew and retries |
| hot tenant | concentrated tenant activity |
| hot product | concentrated counter/row contention |
| queue burst | concurrent ready-job claim/complete |
| reporting versus OLTP | aggregation/history reads mixed with writes |
| index build under load | writes/read pressure around schema work |
| function regression | function-heavy reservation/queue paths |
| connection saturation | workers exceed the workload connection pool |
| WAL-heavy writes | write-dominant transaction pressure |
| large sort/hash | bounded analytical memory/temp behavior |

Custom workload requests can replace the mix while retaining validation and
profile limits.

## Operation Types

The operation mix percentages must total 100. Supported operations are:

```text
product_point_read       recent_orders
activity_update          inventory_reservation
hot_inventory_update     order_create
payment_callback         idempotency_acquire
queue_claim_complete     outbox_publish
analytical_aggregation   historical_scan
large_sort
custom_sandbox_query
```

`custom_sandbox_query` requires one `SELECT` statement, executes through the
extended protocol in a read-only transaction under the sandbox role, and caps
the result at 1,000 rows/1 MiB plus the configured statement timeout.

Each worker uses its own seeded random source. Worker count and connection-pool
size are separate so acquisition pressure is measurable. Operations run inside
real transactions using the configured isolation, statement/lock timeouts,
one to 100 same-operation statements per transaction, retry count, and
backoff. Uniform selection covers the full key space; Zipf-like selection uses
a deterministic low-ID long-tail bias. `payloadBytes` materializes bounded JSON
padding on idempotency writes instead of being a display-only setting.

## Lifecycle, Metrics, And Safety

```text
created -> warming_up -> measuring -> cooling_down -> completed
                       \-> cancelling -> cancelled
                       \-> safety_stopped | failed
```

Zero-length warm-up/cool-down phases are skipped. Results contain attempts,
successes, failures, retries, timeouts, commits, rollbacks, rows, operation
counts, SQLSTATEs, p50/p95/p99/max execution-unit and acquisition latency, phase
samples, baseline, experiment delta, 500 ms recovery delta, termination cause,
and cleanup result. Evidence retains at most 600 samples and 50,000 latency
observations.

An execution-unit latency is one operation when `transactionBatchSize=1` (all
built-in presets) and the full transaction duration when a custom batch is
larger. Attempt/success/failure/operation counts still count the logical
statements inside the batch; commits and rollbacks count transactions.

Safety validation requires positive operation, row, WAL, and temp budgets;
maximum operations is 5,000,000, target rate is at most 10,000 ops/s, batch is
at most 100, and retry count is at most 10. Error/latency thresholds and profile
duration/worker limits are enforced. Cancellation waits for workers and returns
connections. Emergency stop serializes against new mutations and verifies
registered backend cleanup.

PostgreSQL WAL, temp, commit, block, and row deltas are database-wide signals.
They can include control-plane or unrelated local work, so WAL/temp budgets are
conservative safety guards rather than exact per-workload accounting. Operation
latency, result counts, SQLSTATE, retry, and row effects are run-attributed.

## Query, Index, Queue, And Event Scenarios

The same shape backs interactive Query/Index Lab and workload operations. The
catalog's index scenarios use their own exact disposable `scenario_*` fixtures
to make plan/index comparisons deterministic without changing user seed data.
Queue and event scenarios likewise use isolated fixtures for double claim,
`SKIP LOCKED`, expired lease, missing event, transactional outbox, and
idempotent consumer comparisons.

## Validation And Interpretation

`internal/sandbox/manager_integration_test.go` validates exact row counts,
schema isolation, confirmation, and deletion. Workload integration validates
natural completion, explicit cancellation, operation safety stop, a dedicated
WAL safety stop, samples/deltas, and zero named backends. Scenario integration
runs all 16 comparisons and verifies cleanup.

Local Docker results compare behavior inside one environment. They do not
prove production capacity, cloud I/O behavior, or universal plan selection.
The guarded local profile was preserved rather than reseeded during
implementation 0004.

## Remaining Extensions

- measure and document local-profile disk/time before a heavy seed profile;
- add deterministic target-rate pacing rather than only bounded concurrency;
- add reservation/session/history tables only when a concrete scenario needs
  them;
- expose more `pg_stat_io`/COPY progress and per-query metric windows;
- add markdown comparison export from durable artifacts.
