# Postgres Consistency Lab

Transaction, lock, and index failure simulator for backend engineering interviews and production-readiness practice.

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

Start PostgreSQL:

```bash
docker compose up -d postgres
```

Run the future CLI once a Gradle wrapper is added:

```bash
gradle run --args="list"
gradle test
```

For now, the repository is intentionally scaffolded around design and scenario contracts. The implementation should grow scenario by scenario.

See [docs/development.md](docs/development.md) for local development workflow.

## Repository Layout

```text
.
├── README.md
├── docker-compose.yml
├── build.gradle.kts
├── settings.gradle.kts
├── docs/
│   ├── architecture.md
│   ├── benchmarking.md
│   ├── scenarios.md
│   ├── portfolio-plan.md
│   └── adr/
├── scenarios/
│   └── lost-update.md
├── benchmarks/
│   └── README.md
└── src/
    ├── main/kotlin/com/theokim/pgconsistency/
    └── test/kotlin/com/theokim/pgconsistency/
```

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
- Minimal Kotlin skeleton.

### M1: Transaction Anomalies

- Lost update.
- Write skew.
- Phantom read.
- Duplicate insert race.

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
- GitHub Actions CI.
- One architecture diagram.
- One long-form blog post.

## Documentation

- [Architecture](docs/architecture.md)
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
