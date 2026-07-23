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

If a result is used in an external report, label its execution environment clearly:

- local Docker result.
- CI result.
- cloud instance result.

## Interactive Workload Measurement

The workload engine records three distinct windows:

- baseline snapshot before workers start;
- active measurement window after warm-up;
- recovery snapshot after cool-down and cleanup.

Per-operation latency and connection-acquisition latency are summarized as
p50/p95/p99/max. SQLSTATE and retry counts are operation-attributed. WAL and
database-wide transaction/block counters are interval deltas and may include
control-plane or unrelated local traffic; they are evidence of observed change,
not exact workload attribution. Samples are bounded, and a result must record
the termination reason and cleanup state.

Visual evidence keeps the same semantics. Each workload sample records exact
interval attempted/succeeded/failed/retried/timed-out, commit/rollback, and row
deltas; operation/SQLSTATE deltas; fixed latency-histogram buckets; actual
worker and pool state; and bounded hot targets. A chart may downsample a
bounded window but must not transform an absent historical field into zero.
Experiment replay reports unavailable sources explicitly and aligns evidence
to stored event and phase timestamps.

The 2026-07-22 flash-sale acceptance run in implementation 0004 is a smoke
demonstration, not a capacity benchmark: four workers and two connections
completed 2,388 of 2,390 attempted operations, reported p95 9.153 ms and
805,310 bytes of experiment-window WAL, and cleaned up all managed sessions.
Hardware noise, Docker scheduling, shared database counters, and the short
window prevent production extrapolation.

Implementation 0005 repeated a visual flash-sale acceptance with four workers
and two connections: 8,646 attempted, 8,643 succeeded, three failed/timed out,
one retry, 8,643 commits, one rollback, 6,362 affected rows, p95 6.237 ms, and
1,886,284 observed WAL bytes. It is likewise local smoke evidence, not a
capacity result.

## Deterministic Scenario Comparisons

Every executable catalog scenario stores one `scenario_report` artifact with
the production story, invariant, exact broken and fixed strategy names,
expectation, observed invariant state, duration, metrics, and structured
evidence. Transaction and lock scenarios use explicit barriers or PostgreSQL
lock observation; queue and event scenarios report ownership/row parity; index
scenarios preserve flattened JSON plan nodes, buffers, index bytes, latency,
and WAL where relevant. A report passes only when the broken path fails in the
expected way, the fixed path preserves the invariant, and cleanup succeeds.

These comparisons are correctness demonstrations, not capacity benchmarks.
The write-amplification scenario uses real cluster WAL movement, which is a
conservative shared signal when other local work is running. Plan and latency
results depend on the smoke dataset, cache, PostgreSQL version, and host.

## Future Benchmark Targets

- Local Docker PostgreSQL for development.
- Fixed EC2 instance for heavier latency comparisons.

Routine verification is intentionally local. Cloud benchmark runs should be explicit experiments with recorded hardware, not a hidden CI workload.
