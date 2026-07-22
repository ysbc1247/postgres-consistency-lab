# Scenario: Lost Update

## Status

Implemented with five deterministic strategies: broken read-modify-write,
atomic SQL update, optimistic version check, `SELECT FOR UPDATE`, and
SERIALIZABLE with retry.

## Story

Two API requests update the same account balance at the same time. Both read the same starting value, both compute a new value, and the later commit overwrites the earlier one.

This appears in real systems as:

- wallet balance update races.
- inventory decrement races.
- reservation count synchronization bugs.
- profile counter updates.

## Invariant

If two committed transactions each add `10` to a starting balance of `100`, the final balance must be `120`.

The broken implementation can end at `110`.

## Broken Shape

```sql
BEGIN;
SELECT balance FROM accounts WHERE id = 1;
-- app computes balance + 10
UPDATE accounts SET balance = 110 WHERE id = 1;
COMMIT;
```

The implementation does not use sleeps. Each Go actor reads `100`, signals that it reached the barrier, and waits. Only after both reads complete does the coordinator release the updates. Both transactions commit `110`, deterministically producing a final balance of `110`.

## Fixes To Compare

1. Atomic update: `UPDATE accounts SET balance = balance + 10`.
2. Optimistic lock with a `version` predicate and retry.
3. `SELECT ... FOR UPDATE` before application-side computation.
4. SERIALIZABLE transaction with SQLSTATE `40001` retry.

All four fixes are implemented. The serializable strategy uses a deterministic
barrier to force the serialization conflict before exercising the retry path.

## Evidence To Collect

- final balance.
- number of committed updates.
- retries.
- p50/p95/p99 latency.
- lock wait time for pessimistic locking.

## Run It

```bash
make run ARGS="run tx-lost-update"
```

The expected final states are:

| Strategy | Committed actors | Final balance | Invariant |
| --- | ---: | ---: | --- |
| `broken` | 2 | 110 | violated as expected |
| `atomic` | 2 | 120 | preserved as expected |
| `optimistic_version` | 2 | 120 | preserved as expected |
| `select_for_update` | 2 | 120 | preserved as expected |
| `serializable_retry` | 2 | 120 | preserved as expected |

Use `--format json` to obtain the structured result used by transport adapters
and automation. The result includes retries and SQLSTATE counts.
