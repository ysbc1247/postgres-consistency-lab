# Architecture

## Goal

The lab should make database failure modes reproducible, measurable, and explainable. The architecture favors small scenario modules over a large framework so that each failure can be understood independently.

## Components

```text
CLI
 └── ScenarioRunner
      ├── ScenarioCatalog
      ├── DatabaseFixture
      ├── ConcurrentActors
      ├── ProbeCollectors
      └── ReportWriter
```

### CLI

The CLI should support:

- `list`: show available scenarios.
- `run <scenario>`: run one scenario.
- `run-all`: run all stable scenarios.
- `report <scenario>`: write a markdown report with correctness and timing results.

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
com.theokim.pgconsistency
├── cli
├── db
├── scenario
├── scenario.transaction
├── scenario.lock
├── scenario.index
├── probe
└── report
```

## Scaling Path

The project should start as a single-process test harness. Only add distributed workers when a scenario actually needs them.

Future scaling options:

- run scenarios against multiple PostgreSQL versions.
- compare PostgreSQL and MySQL behavior.
- publish benchmark artifacts as GitHub Actions artifacts.
- run heavier benchmarks on an EC2 instance with fixed instance type.

## Design Constraints

- Prefer deterministic barriers over sleeps.
- Prefer real PostgreSQL over mocks.
- Each scenario must fail before it is fixed.
- A benchmark without correctness checks is not accepted.
- A correctness test without a production-style story is not accepted.
