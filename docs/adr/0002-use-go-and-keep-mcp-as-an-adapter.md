# ADR 0002: Use Go And Keep MCP As An Adapter

## Status

Accepted.

## Context

The first scaffold used a minimal Kotlin anchor. Before scenario implementation began, the project direction changed toward Go or Rust and added a future custom MCP server as a goal.

The lab needs to make concurrent database actors explicit without turning language or framework mechanics into the main subject. The future MCP server should expose the lab, but the lab must remain usable from tests and a CLI without MCP.

## Decision

Use:

- Go 1.25 for the scenario harness and CLI.
- `pgx` for PostgreSQL-specific transaction, error, and protocol access.
- goroutines plus channel barriers for deterministic actor coordination.
- an in-process `lab.Service` API shared by current and future adapters.
- a CLI adapter now and an MCP stdio adapter later.

The MCP server will call the service directly. It will not shell out to the CLI or parse human-readable output.

## Consequences

Benefits:

- concurrent actors and synchronization stay visible in a small amount of code.
- one binary can host the CLI today and an MCP transport later.
- the official Go MCP SDK can be adopted without changing scenario packages.
- PostgreSQL-specific evidence remains available through `pgx`.

Trade-offs:

- the project no longer uses the original Kotlin/JVM harness.
- Go's type system is less expressive than Rust's for some state-machine designs.
- Rust would provide stronger compile-time ownership guarantees, but introducing a second runtime would increase adoption and operational complexity.
