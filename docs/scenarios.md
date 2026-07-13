# Scenario Catalog

This document is the backlog for the lab. Each row should eventually become an executable scenario plus a markdown report.

## Transaction Anomalies

| ID | Scenario | Failure | Isolation levels | Fixes to compare |
| --- | --- | --- | --- | --- |
| `tx-lost-update` | Two requests update the same account balance | Last writer silently overwrites first writer | READ COMMITTED, REPEATABLE READ | **Implemented:** atomic update. Planned: optimistic version column, `SELECT FOR UPDATE`, SERIALIZABLE |
| `tx-write-skew` | Two doctors both go off call after checking another doctor is available | Constraint across rows is violated | READ COMMITTED, REPEATABLE READ, SERIALIZABLE | SERIALIZABLE, explicit lock row, materialized invariant |
| `tx-phantom-capacity` | Two reservations both see remaining capacity and insert | Capacity limit exceeded | READ COMMITTED, REPEATABLE READ, SERIALIZABLE | counter row lock, exclusion/unique constraint, SERIALIZABLE retry |
| `tx-idempotency-race` | Two duplicate API requests share the same idempotency key | Duplicate business side effect | READ COMMITTED | unique key ledger, insert-on-conflict, status polling |

## Locks And Queues

| ID | Scenario | Failure | Evidence to collect | Fixes to compare |
| --- | --- | --- | --- | --- |
| `lock-deadlock-order` | Two transactions update rows in opposite order | PostgreSQL deadlock abort | error code, lock graph | stable lock ordering |
| `lock-hot-row-counter` | Many workers update one counter row | high p95/p99 latency | latency, lock wait | sharded counter, append-only events |
| `queue-double-claim` | Multiple workers claim the same job | duplicate processing | job history | `FOR UPDATE SKIP LOCKED`, lease token |
| `queue-stuck-lease` | Worker dies after claiming job | job never retries | lease age | heartbeat, lease expiry, retry count |

## Index And Query Plan

| ID | Scenario | Failure | Evidence to collect | Fixes to compare |
| --- | --- | --- | --- | --- |
| `idx-bad-composite-order` | Query filters by tenant and time but index order is wrong | sequential scan or high buffer reads | `EXPLAIN ANALYZE BUFFERS` | correct composite index order |
| `idx-partial-status` | Hot query filters active rows in a large table | index too large and slow | index size, buffers | partial index |
| `idx-covering-read` | API list endpoint repeatedly hits heap | high heap fetches | heap fetch count | covering index with `INCLUDE` |
| `idx-write-amplification` | Too many indexes slow writes | insert latency grows | write latency, index size | remove redundant index |

## Event Consistency

| ID | Scenario | Failure | Evidence to collect | Fixes to compare |
| --- | --- | --- | --- | --- |
| `event-missing-after-commit` | DB commit succeeds but event publish fails | downstream service never learns state | event gap | transactional outbox |
| `event-duplicate-consume` | Consumer retries after partial success | duplicate side effect | side-effect count | idempotent consumer ledger |
| `event-schema-evolution` | Producer adds field or changes enum | consumer breaks | deserialization failure | compatible schema migration |

## Scenario Priority

Start with:

1. `tx-lost-update`
2. `tx-idempotency-race`
3. `lock-deadlock-order`
4. `queue-double-claim`
5. `idx-bad-composite-order`

These five scenarios cover the most common backend interview and production debugging questions.

## Implementation Status

| ID | Status | Runnable strategies |
| --- | --- | --- |
| `tx-lost-update` | Implemented | `broken`, `atomic` |
| Remaining catalog | Planned | none |

The CLI is the source of truth for current executable status:

```bash
make run ARGS="list"
```
