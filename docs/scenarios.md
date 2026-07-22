# Executable Scenario Catalog

All 16 catalog entries are implemented and integration-tested against real
PostgreSQL. Each run creates only exact `scenario_*` objects inside the selected
registered sandbox, executes deterministic broken and fixed strategies, stores
a bounded `scenario_report` artifact, and removes its objects and sessions.

Run the catalog through the CLI:

```bash
make run ARGS="list"
make run ARGS="run tx-write-skew --format json"
make run ARGS="run queue-skip-locked --format json"
make run ARGS="run idx-write-amplification --format json"
```

The dashboard's Scenarios page and the `lab_run_scenario` MCP tool start the
same asynchronous runner in an existing sandbox.

## Transaction Anomalies

| ID | Production failure and invariant | Broken strategy | Fixed strategy and evidence |
| --- | --- | --- | --- |
| `tx-lost-update` | Concurrent balance changes overwrite a commit; every committed increment must appear in the final balance. | `broken` | `atomic`, `optimistic_version`, `select_for_update`, `serializable_retry`; final balance, commits, retries, SQLSTATE `40001` |
| `tx-write-skew` | Two doctors independently go off call; at least one qualified row must remain available. | `broken_repeatable_read` | `serializable_retry`; on-call rows, serialization failure, retry count |
| `tx-capacity-phantom` | Two reservations both observe spare capacity; committed reservations must not exceed capacity. | `broken_check_then_insert` | `locked_capacity_counter`; capacity, reservation count, commits |
| `tx-idempotency-race` | Duplicate requests share an idempotency key; one key may create at most one business side effect. | `broken_check_then_insert` | `unique_ledger`; ledger rows, side-effect rows, unique conflict evidence |

## Locks And Queues

| ID | Production failure and invariant | Broken strategy | Fixed strategy and evidence |
| --- | --- | --- | --- |
| `lock-deadlock-order` | Two transfers lock a pair of rows in opposite order; shared rows should be acquired in a stable order. | `opposite_order` | `stable_order`; real SQLSTATE `40P01`, victim, commits |
| `lock-hot-row-contention` | Many checkout workers race on one counter; all committed changes must remain correct and latency measurable. | `broken_read_modify_write` | `atomic_update`; expected/final counter and per-strategy latency |
| `queue-double-claim` | Two workers select the same ready job; a lease may have one active owner. | `broken_unlocked_select` | `skip_locked_claim`; claim history, worker ownership, job state |
| `queue-skip-locked` | A worker holding the first job blocks independent work; each ready job should be claimed once without serialization. | `blocking_for_update` | `for_update_skip_locked`; SQLSTATE `55P03`, claimed IDs, worker progress |
| `queue-stuck-lease` | A worker dies with a lease; expired work must recover without stealing live work. | `broken_ready_only` | `expired_lease_recovery`; lease age, claimed rows, new token |

## Query And Index Behavior

| ID | Production failure and invariant | Baseline strategy | Improved strategy and evidence |
| --- | --- | --- | --- |
| `idx-bad-composite-order` | A tenant feed index leads with the wrong column; the plan should match tenant/time access. | `wrong_column_order` | `tenant_time_order`; plan nodes, index name, buffers, execution time |
| `idx-partial-comparison` | A small pending subset lives in a large history table; the predicate contract must match the query. | `full_status_index` | `partial_pending_index`; plan, index bytes, buffers |
| `idx-covering-comparison` | A projected list query repeatedly reaches the heap; included columns should reduce heap work when visibility permits. | `non_covering_index` | `covering_include_index`; `Index Scan`/`Index Only Scan`, heap fetches, buffers |
| `idx-write-amplification` | Speculative secondary indexes slow OLTP writes; read value must be weighed against write cost. | `minimal_indexes` | `five_secondary_indexes`; insert latency, cluster WAL movement, index bytes |

## Event Consistency

| ID | Production failure and invariant | Broken strategy | Fixed strategy and evidence |
| --- | --- | --- | --- |
| `event-missing-after-commit` | Business state commits before process-local publish fails; every transition needs a publishable event. | `commit_then_publish` | `transactional_outbox`; business rows, outbox rows, event gap |
| `event-transactional-outbox` | Business state and event are written in split transactions; they must commit or roll back together. | `split_transactions` | `same_transaction`; rollback state, committed state, outbox parity |
| `event-idempotent-consumer` | A crash causes duplicate delivery; repeated delivery may create at most one side effect. | `broken_at_least_once` | `idempotent_consumer_ledger`; deliveries, side effects, consumer ledger |

## Result Contract

A comparison records `expectedInvariantHolds`, `invariantHolds`,
`expectationMet`, duration, metrics, summary, and scenario-specific evidence.
The experiment is `completed` only when every comparison meets its expectation
and cleanup succeeds. The broken strategy intentionally violates the invariant;
unexpected success is a failed reproduction.

Index latency and plan observations are local smoke evidence, not production
capacity claims. WAL and temporary-file counters are PostgreSQL-wide and may
include concurrent local activity. The uncached integration test
`TestAllCatalogScenariosProduceRealComparisonReports` runs all 16 entries and
asserts artifacts, expectations, table cleanup, and exact scenario-session
cleanup.
