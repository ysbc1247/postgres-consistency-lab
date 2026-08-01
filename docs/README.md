# Documentation Index

This directory is the canonical map for architecture, implementation history, scenario behavior, development, benchmarking, and session continuation.

## Start Here

- [Complete local launch runbook](launching/README.md)
- [Architecture overview](architecture.md)
- [Experiment platform design](design/experiment-platform.md)
- [Production workload model](design/production-workload-model.md)
- [Scenario catalog](scenarios.md)
- [Development workflow](development.md)
- [Current next steps](next-steps/README.md)

## Implementation Records

Every implementation has a dedicated, detailed record:

- [0001 - Go core and deterministic lost update](implementations/0001-go-core-lost-update/README.md)
- [0002 - Agent rules and experiment platform plan](implementations/0002-agent-rules-platform-plan/README.md)
- [0003 - Local sandbox control plane](implementations/0003-local-sandbox-control-plane/README.md)
- [0004 - Interactive experiment and observability platform](implementations/0004-interactive-experiment-observability-platform/README.md)
- [0005 - Visual experiment observability](implementations/0005-visual-experiment-observability/README.md)
- [0006 - Workload visualization safety and dashboard time ranges](implementations/0006-workload-visualization-time-ranges/README.md)
- [0007 - Dashboard navigation and responsive UX](implementations/0007-dashboard-navigation-and-responsive-ux/README.md)
- [0008 - Immutable local ports](implementations/0008-immutable-local-ports/README.md)

Future implementation documents must use the next sequence number and live at:

```text
docs/implementations/<sequence>-<implementation-slug>/README.md
```

## Architecture Decisions

- [ADR 0001 - Original Kotlin scaffold, superseded](adr/0001-kotlin-postgres-and-reproducible-labs.md)
- [ADR 0002 - Go core and MCP adapter boundary](adr/0002-use-go-and-keep-mcp-as-an-adapter.md)

## Scenario And Benchmark Material

- [Scenario catalog](scenarios.md)
- [Lost update scenario](../scenarios/lost-update.md)
- [Benchmarking methodology](benchmarking.md)
- [Benchmark artifact directory](../benchmarks/README.md)

## Session Handoffs

`next-steps/README.md` is the current canonical handoff. When the user invokes `save`, the agent must update it and archive the same snapshot under `next-steps/history/`.

- [2026-07-18 18:42 KST - Launch runbook merged](next-steps/history/2026-07-18-1842-launch-runbook-merged.md)
- [2026-07-22 10:45 KST - Interactive platform merged](next-steps/history/2026-07-22-1045-interactive-platform-merged.md)
- [2026-07-22 12:05 KST - Visual experiment observability](next-steps/history/2026-07-22-1205-visual-experiment-observability.md)
