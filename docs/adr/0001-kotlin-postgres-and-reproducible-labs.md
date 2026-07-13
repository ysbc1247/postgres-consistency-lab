# ADR 0001: Use Kotlin, PostgreSQL, And Reproducible Scenario Modules

## Status

Superseded by [ADR 0002](0002-use-go-and-keep-mcp-as-an-adapter.md).

## Context

The lab is intended to support backend/cloud engineering interviews. It should exercise the same tools and concepts used in production backend systems while staying small enough to run locally.

## Decision

Use:

- Kotlin/JVM for the harness.
- PostgreSQL as the primary database.
- Docker Compose for local database setup.
- Gradle for builds.
- Scenario modules with explicit correctness invariants.

## Consequences

Benefits:

- Kotlin aligns with target backend roles and existing project experience.
- PostgreSQL makes transaction, lock, and index behavior concrete.
- Scenario modules keep the project extensible.

Trade-offs:

- The first version will not compare MySQL or SQL Server.
- Docker is required for local reproduction.
- Heavy benchmarks may need a fixed cloud instance later.
