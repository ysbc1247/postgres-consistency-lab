# Scenario: Lost Update

## Status

Implemented for `READ COMMITTED` with the broken read-modify-write strategy and an atomic SQL update fix.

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

1. Atomic update: `UPDATE accounts SET balance = balance + 10`. **Implemented.**
2. Optimistic lock with `version`. Planned.
3. `SELECT ... FOR UPDATE`. Planned.
4. SERIALIZABLE transaction with retry. Planned.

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

Use `--format json` to obtain the structured result that a future MCP adapter will return directly.
