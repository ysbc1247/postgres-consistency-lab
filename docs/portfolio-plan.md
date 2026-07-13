# Portfolio Plan

This project should become a flagship backend systems artifact.

## Recruiter-Level Summary

One sentence:

> Built a PostgreSQL consistency lab that reproduces transaction anomalies, lock contention, queue-claiming races, and index regressions with deterministic tests, benchmark reports, and practical fixes.

## Interview-Level Claims

The project should eventually support these claims:

- I can reproduce concurrency bugs deterministically.
- I understand PostgreSQL isolation levels and lock behavior.
- I can choose between optimistic locking, pessimistic locking, unique constraints, and serializable transactions.
- I can read query plans and explain index trade-offs.
- I can design idempotent backend workflows.
- I can explain correctness, latency, and operational cost together.

## Portfolio Page Structure

1. Problem: why backend correctness bugs are hard.
2. Architecture: CLI, scenarios, fixtures, actors, probes, reports.
3. Scenario table: failures and fixes.
4. Deep dive: one transaction anomaly.
5. Deep dive: one lock/queue scenario.
6. Deep dive: one index regression.
7. Benchmark table.
8. What I learned.
9. What I would change for production.

## Blog Series

Suggested posts:

1. Reproducing a lost update in PostgreSQL without sleeps.
2. Idempotency keys are not just UUIDs.
3. `SELECT FOR UPDATE SKIP LOCKED` and the worker queue problem.
4. Why the wrong composite index still looks reasonable in code review.
5. Serializable transactions are not magic: retries and trade-offs.

## Screenshots And Diagrams

Useful visual assets:

- transaction timeline diagram.
- lock wait graph.
- query plan before/after.
- benchmark table.
- architecture diagram.

## Done Enough To Show Recruiters

Do not wait for every scenario. The project is portfolio-ready when it has:

- three executable scenarios.
- one benchmark report.
- one architecture diagram.
- one blog post.
- one-command local correctness and integration tests.

## Optional MCP Extension

After the core lab has at least three stable scenarios, add a small MCP stdio server that lets an agent list scenarios, run a bounded scenario, and read generated reports. This is useful as an interface demonstration, but it should not become the project's main claim. PostgreSQL correctness evidence remains the flagship signal.
