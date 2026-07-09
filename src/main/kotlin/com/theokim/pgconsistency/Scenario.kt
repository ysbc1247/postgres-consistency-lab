package com.theokim.pgconsistency

data class Scenario(
    val id: String,
    val family: String,
    val title: String,
    val invariant: String,
)

object ScenarioCatalog {
    val stableScenarios = listOf(
        Scenario(
            id = "tx-lost-update",
            family = "transaction",
            title = "Lost update under concurrent balance changes",
            invariant = "All committed increments must be reflected in the final balance.",
        ),
        Scenario(
            id = "tx-idempotency-race",
            family = "transaction",
            title = "Duplicate idempotency key race",
            invariant = "One idempotency key must create at most one business side effect.",
        ),
        Scenario(
            id = "lock-deadlock-order",
            family = "lock",
            title = "Deadlock caused by inconsistent row update order",
            invariant = "Transactions that update the same rows should acquire locks in a stable order.",
        ),
        Scenario(
            id = "queue-double-claim",
            family = "lock",
            title = "Queue job double-claim without SKIP LOCKED",
            invariant = "A leased job must be owned by at most one active worker.",
        ),
        Scenario(
            id = "idx-bad-composite-order",
            family = "index",
            title = "Bad composite index order for tenant time-series query",
            invariant = "The query plan should match the access pattern and avoid unnecessary heap work.",
        ),
    )
}
