# Benchmarking Methodology

## Principles

- Correctness first, speed second.
- Compare failure mode and fix under the same data shape.
- Use repeatable seeds and explicit concurrency.
- Report p50, p95, p99, error count, and final database state.
- Include query plans for index scenarios.

## Minimum Report Fields

Every benchmark report should include:

| Field | Meaning |
| --- | --- |
| Scenario ID | Stable scenario identifier |
| PostgreSQL version | Exact database version |
| Hardware | Local machine or cloud instance type |
| Dataset size | Row count and cardinality |
| Concurrency | Number of actors/workers |
| Isolation level | Transaction isolation used |
| Correctness result | pass/fail and invariant |
| Latency | p50/p95/p99 |
| Errors | SQLSTATE and count |
| Query plan | For index/query scenarios |
| Interpretation | What the result means and does not mean |

## Correctness Invariants

Examples:

- final balance equals expected sum of all committed updates.
- no more reservations than capacity.
- every idempotency key maps to one business side effect.
- each queue job is processed at most once per lease token.
- every committed domain event appears in the outbox.

## Local Benchmark Warning

Local laptop benchmarks are useful for comparing alternatives inside the same scenario. They are not production capacity claims.

If a result is used in a portfolio post, label it clearly:

- local Docker result.
- CI result.
- cloud instance result.

## Future Benchmark Targets

- Local Docker PostgreSQL for development.
- Fixed EC2 instance for heavier latency comparisons.

Routine verification is intentionally local. Cloud benchmark runs should be explicit experiments with recorded hardware, not a hidden CI workload.
