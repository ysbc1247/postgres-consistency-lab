package com.theokim.pgconsistency

fun main(args: Array<String>) {
    val command = args.firstOrNull() ?: "help"

    when (command) {
        "list" -> ScenarioCatalog.stableScenarios.forEach { scenario ->
            println("${scenario.id} [${scenario.family}] - ${scenario.title}")
        }
        else -> {
            println("Postgres Consistency Lab")
            println()
            println("Available commands:")
            println("  list        List planned stable scenarios")
            println()
            println("Next implementation target: tx-lost-update")
        }
    }
}
