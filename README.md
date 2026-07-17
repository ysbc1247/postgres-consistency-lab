# Postgres Consistency Lab

Deterministic PostgreSQL transaction, lock, queue, and index failure lab for backend engineering interviews and production-readiness practice.

## Why This Exists

Most backend bugs that survive code review are not syntax bugs. They are race conditions, transaction-boundary mistakes, lock contention, indexing regressions, retry bugs, and "works on my machine" assumptions about isolation levels.

This lab is a reproducible playground for those failures. Each scenario should make a correctness problem fail first, then compare practical fixes with measured trade-offs.

## What This Project Should Prove

- Transaction isolation behavior under concurrent requests.
- Locking and deadlock behavior in PostgreSQL.
- Correctness differences between optimistic locks, pessimistic locks, unique constraints, advisory locks, and serializable transactions.
- Index choice effects on query plans, latency, and write overhead.
- How to turn a bug report into a deterministic test, benchmark, and engineering write-up.

## Core Lab Families

| Family | Example failures | Example fixes |
| --- | --- | --- |
| Transaction anomalies | lost update, write skew, phantom read | `SELECT FOR UPDATE`, optimistic locking, serializable isolation |
| Lock contention | deadlock, lock wait timeout, hot row updates | lock ordering, shorter transactions, queueing, partitioning |
| Uniqueness races | duplicate reservation, duplicate idempotency key | unique constraints, insert-on-conflict, idempotency ledger |
| Queue claiming | double worker claim, stuck job lease | `SKIP LOCKED`, leases, heartbeat, retry policy |
| Index regressions | sequential scan, bad composite index, write amplification | query-plan review, covering index, partial index |
| Event consistency | committed row but missing event | outbox, polling publisher, CDC, idempotent consumer |

## Quick Start

Run the first implemented scenario. Docker is the only required host dependency:

```bash
make run ARGS="run tx-lost-update"
```

Expected result:

```text
STRATEGY       FINAL  EXPECTED  COMMITS  INVARIANT   EXPECTATION
broken         110    120       2        violated    met
atomic         120    120       2        preserved   met
```

The broken strategy is a successful reproduction: both transactions commit, but one increment is lost. The atomic strategy preserves the invariant.

Other useful commands:

```bash
make run ARGS="list"
make run ARGS="run tx-lost-update --strategy atomic --format json"
make test
make test-integration
```

Start the local sandbox platform in two terminals:

```bash
rtk make api
rtk make dashboard
```

Open `http://127.0.0.1:5173` to create either the built-in complex commerce schema or an empty coexisting custom schema. The API remains loopback-only at `http://127.0.0.1:8080`. Start the same sandbox service as an MCP stdio server with `rtk make mcp`.

See the [complete local launch runbook](docs/launching/README.md) for startup,
verification, shutdown, reset, and troubleshooting steps. See
[docs/development.md](docs/development.md) for the broader development workflow.

## Repository Layout

```text
.
├── README.md
├── docker-compose.yml
├── go.mod
├── Makefile
├── cmd/
│   ├── pg-consistency-api/
│   ├── pg-consistency-lab/
│   └── pg-consistency-mcp/
├── dashboard/
├── db/bootstrap/
├── internal/
│   ├── api/
│   ├── cli/
│   ├── database/
│   ├── lab/
│   ├── mcpserver/
│   ├── sandbox/
│   └── scenario/
├── docs/
│   ├── README.md
│   ├── architecture.md
│   ├── benchmarking.md
│   ├── scenarios.md
│   ├── portfolio-plan.md
│   ├── adr/
│   ├── design/
│   ├── implementations/
│   ├── launching/
│   └── next-steps/
├── scenarios/
│   └── lost-update.md
├── benchmarks/
│   └── README.md
└── reports/generated/
```

## Why Go

Go keeps concurrency orchestration small and visible, `pgx` exposes PostgreSQL-specific behavior, and the program builds as a single binary. It also has an official MCP SDK for the planned server adapter. Rust remains a reasonable future choice for a separate low-level component, but using both languages in the initial harness would dilute the database-correctness focus.

## Local Experiment Platform

The first platform slice is implemented: a custom operational dashboard and custom MCP server share the same Go sandbox service.

- The loopback Go API creates, lists, inspects, and deletes marked sandbox schemas.
- The React/TypeScript dashboard selects built-in or custom schemas and bounded scale profiles.
- The Go MCP stdio server exposes the same lifecycle through five structured tools.
- The built-in smoke profile provides 11 related tables, index-heavy access paths, three functions, queues, outbox events, and API request history.
- The larger local profile requires explicit confirmation; it has not yet been seeded as part of routine validation.
- Managed transaction actors, intentional locks, workload pressure, custom DDL, audit writes, and SSE are the next vertical slices.

The dashboard and MCP server will never connect around the service boundary or parse CLI text. See the [experiment platform design](docs/design/experiment-platform.md) and [production workload model](docs/design/production-workload-model.md).

## Definition Of Done For A Scenario

Every scenario must include:

1. The production-style story.
2. The database schema.
3. A deterministic failing test.
4. A correct fix.
5. A benchmark or latency comparison.
6. Lock/query-plan evidence where relevant.
7. A short write-up explaining when the fix is appropriate.

## Milestones

### M0: Scaffolding

- Project README.
- Scenario catalog.
- Architecture and benchmark methodology docs.
- Docker Compose PostgreSQL.
- Go CLI and reusable lab service.
- Deterministic `tx-lost-update` reproduction and atomic fix.

### M1: Transaction Anomalies

- Lost update: optimistic lock, row lock, and serializable variants.
- Write skew.
- Phantom read.
- Duplicate insert race.

### M1.5: Lock Lab Vertical Slice

- Marked sandbox and control schema.
- Managed transaction actors with TTL.
- Intentional blocker and blocked actor workflow.
- Real lock graph and activity inspection.
- Emergency stop.
- HTTP, SSE, MCP, and dashboard adapters over the same services.

### M2: Lock And Queue Behavior

- Deadlock reproduction.
- Hot-row contention.
- Worker queue claiming with and without `SKIP LOCKED`.
- Lease expiry and stuck worker recovery.

### M3: Index And Query Plan Lab

- Single-column vs composite index.
- Partial index.
- Covering index.
- Write amplification benchmark.

### M4: Portfolio-Grade Release

- CLI report generator.
- Markdown benchmark reports.
- MCP server adapter.
- One architecture diagram.
- One long-form blog post.

### M5: Production-Shaped Experiment Platform

- Deterministic commerce/reservation dataset profiles.
- DAU and traffic-shape workload generator.
- Query, Index, and Function Labs.
- Custom dashboard with live PostgreSQL evidence.
- Custom MCP tools for sandboxed schema, actor, workload, and query experiments.
- Opt-in heavy dataset and workload profiles with resource budgets.

## Documentation

- [Documentation index](docs/README.md)
- [Complete local launch runbook](docs/launching/README.md)
- [Architecture](docs/architecture.md)
- [Experiment platform design](docs/design/experiment-platform.md)
- [Production workload model](docs/design/production-workload-model.md)
- [Implementation records](docs/implementations/)
- [Current next steps](docs/next-steps/README.md)
- [Scenario catalog](docs/scenarios.md)
- [Benchmarking methodology](docs/benchmarking.md)
- [Development workflow](docs/development.md)
- [Portfolio plan](docs/portfolio-plan.md)

## Hiring Signal

This project is designed to support backend/cloud applications by showing concrete evidence of:

- Database correctness.
- Concurrency reasoning.
- Operational debugging.
- Benchmark discipline.
- Trade-off communication.

It should become a stronger interview artifact than another CRUD web service.
