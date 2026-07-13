# Architecture

## Goal

The lab should make database failure modes reproducible, measurable, and explainable. The architecture favors small scenario modules over a large framework so that each failure can be understood independently.

## Components

```text
CLI adapter ───────────────┐
                           │
MCP stdio adapter ─────────┼── Go Application Services ── PostgreSQL
                           │          │                         │
React dashboard ── HTTP API┘          │                         ├── Workload sandboxes
                    └── SSE           │                         ├── Managed actors
                                     │                         └── Control metadata
                                     ├── Scenario runners
                                     ├── Sandbox and actor services
                                     ├── Workload and schema services
                                     └── Observation and report services
```

The service boundary is the important part. Adapters translate input and output; they do not own scenario behavior.

### CLI

The CLI supports:

- `list`: show available scenarios.
- `run <scenario>`: run one scenario with all or one strategy.
- `--format json`: return structured results for automation.

Planned commands:

- `run-all`: run all stable scenarios.
- `report <scenario>`: write a markdown report with correctness and timing results.

### Dashboard, API, And MCP Adapters

The custom dashboard and MCP server share the same Go application services.

- The implemented dashboard uses REST for sandbox commands and snapshots; SSE is deferred until live experiments exist.
- The implemented MCP adapter uses stdio transport and exposes the same sandbox manager as HTTP.
- Mutations require registered, disposable sandbox schemas and a valid database marker.
- The current adapters create, list, inspect, and delete built-in or custom sandboxes using shared scale profiles.
- Long-lived transactions, actor TTL cleanup, live locks, workloads, typed custom DDL, and audit writes remain future slices.

The complete contracts, lifecycle, endpoint groups, MCP tool groups, dashboard modules, and safety model are specified in [Experiment Platform Design](design/experiment-platform.md). The proposed production-shaped schema, indexes, functions, data distributions, workload profiles, and scale levels are specified in [Production Workload Model](design/production-workload-model.md).

### ScenarioCatalog

The catalog owns scenario metadata:

- stable scenario id.
- failure family.
- isolation levels to test.
- expected failing behavior.
- implemented fixes.
- benchmark notes.

### DatabaseFixture

Each scenario owns its schema and seed data. Fixtures should be reset before each run so the same scenario can run in CI, local Docker, or a later cloud environment.

### ConcurrentActors

Actors represent concurrent clients, workers, or transactions. They should use explicit barriers so failures are deterministic instead of timing accidents.

For `tx-lost-update`, both actor transactions read the original balance and acknowledge a channel barrier before either update is released. This guarantees that the failure is caused by transaction behavior rather than scheduler luck.

### ProbeCollectors

Probes should collect:

- transaction outcome.
- final row state.
- latency.
- lock wait time when available.
- `EXPLAIN (ANALYZE, BUFFERS)` output for index scenarios.
- PostgreSQL error codes.

### ReportWriter

Reports should be markdown-first so they can be pasted into blog posts and portfolio pages.

## Package Direction

```text
cmd/
├── pg-consistency-lab/       # CLI composition root
├── pg-consistency-api/       # local HTTP composition root
└── pg-consistency-mcp/       # local stdio MCP composition root

internal/
├── actor/                    # future managed transaction actors
├── api/                      # implemented sandbox HTTP adapter; SSE future
├── cli/                      # human-facing adapter
├── database/                 # PostgreSQL configuration
├── experiment/               # future run lifecycle
├── lab/                      # transport-neutral application service
├── mcpserver/                # implemented sandbox MCP adapter
├── observation/              # future PostgreSQL evidence collectors
├── sandbox/                  # implemented disposable schema lifecycle and profiles
├── scenario/                 # metadata, results, runner contract
│   ├── transaction/
│   ├── lock/
│   └── index/
├── probe/                    # future evidence collectors
├── report/                   # future report writer/repository
├── schema/                   # future table/index/function operations
└── workload/                 # future data and traffic generator
```

Create these directories only when their first vertical slice is implemented.

## Scaling Path

The project should start as a single-process test harness. Only add distributed workers when a scenario actually needs them.

Future scaling options:

- run scenarios against multiple PostgreSQL versions.
- compare PostgreSQL and MySQL behavior.
- publish selected, reviewed benchmark artifacts with tagged releases.
- run heavier benchmarks on an EC2 instance with fixed instance type.

## Design Constraints

- Prefer deterministic barriers over sleeps.
- Prefer real PostgreSQL over mocks.
- Each scenario must fail before it is fixed.
- A benchmark without correctness checks is not accepted.
- A correctness test without a production-style story is not accepted.
- Core packages must not depend on CLI or MCP transport types.
