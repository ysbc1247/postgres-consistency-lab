# Scenario: Lost Update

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

## Fixes To Compare

1. Optimistic lock with `version`.
2. `SELECT ... FOR UPDATE`.
3. Atomic update: `UPDATE accounts SET balance = balance + 10`.
4. SERIALIZABLE transaction with retry.

## Evidence To Collect

- final balance.
- number of committed updates.
- retries.
- p50/p95/p99 latency.
- lock wait time for pessimistic locking.
