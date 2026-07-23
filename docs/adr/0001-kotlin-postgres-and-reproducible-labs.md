# ADR 0001: Use Kotlin, PostgreSQL, And Reproducible Scenario Modules

## Status

Superseded by [ADR 0002](0002-use-go-and-keep-mcp-as-an-adapter.md).

## Context

The lab is intended to make production-style database correctness and failure behavior reproducible on one developer machine. It should exercise the same PostgreSQL mechanisms used by backend systems while remaining locally bounded.

## Decision

Use:

- Kotlin/JVM for the harness.
- PostgreSQL as the primary database.
- Docker Compose for local database setup.
- Gradle for builds.
- Scenario modules with explicit correctness invariants.

## Consequences

Benefits:

- Kotlin provides a concise JVM foundation for the original harness.
- PostgreSQL makes transaction, lock, and index behavior concrete.
- Scenario modules keep the project extensible.

Trade-offs:

- The first version will not compare MySQL or SQL Server.
- Docker is required for local reproduction.
- Heavy benchmarks may need a fixed cloud instance later.
