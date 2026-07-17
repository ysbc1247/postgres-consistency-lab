# Implementation 0002: Agent Rules And Experiment Platform Plan

## Summary

This implementation establishes durable repository instructions and a detailed system design for the future custom dashboard and MCP server.

It adds:

- a root `AGENTS.md`;
- the exact four user-supplied Andrej Karpathy engineering rules;
- a strict prohibition on `codex/` branch names;
- a default branch, commit, push, and pull-request delivery contract for
  repository-changing tasks;
- mandatory implementation documentation rules;
- the explicit `save` handoff protocol;
- production-shaped lab safety boundaries;
- default Go, React, HTTP, SSE, and MCP component boundaries;
- detailed dashboard, API, MCP, database, workload, and safety designs;
- the canonical documentation index and next-session handoff.

## Problem

The project is expanding from one CLI scenario into an experimentation platform. Without explicit working rules, implementation records, and a handoff protocol, later sessions could:

- overbuild speculative abstractions;
- silently choose among ambiguous interpretations;
- mix dashboard or MCP types into core database behavior;
- create unsafe long-lived transactions;
- lose decisions and test evidence between sessions;
- create inconsistent branches;
- leave completed repository changes uncommitted and unavailable for review;
- implement features without explaining how they work.

## Goals

- Make agent behavior predictable and reviewable.
- Ensure completed repository changes reach a reviewable pull request unless
  the user explicitly requests local-only work.
- Require detailed documentation for every implementation.
- Make `save` produce a complete continuation package.
- Define a production-shaped but isolated lab architecture.
- Provide enough detail for a later session to begin implementation without rediscovering the design.

## Non-Goals

- This implementation does not build the HTTP API, MCP server, or dashboard.
- It does not seed production-scale data yet.
- It does not expose arbitrary SQL or create managed transaction handles yet.
- It does not choose final dashboard visual styling.

## Rules Stored In `AGENTS.md`

### Branching

- Branch names must never begin with `codex/`.
- Allowed gitflow prefixes are `feat/`, `fix/`, `docs/`, `refactor/`, `test/`, `chore/`, and `experiment/`.
- The active branch was renamed from `codex/init-go-lab` to `feat/init-go-lab`.

### Repository Change Delivery

A request that changes repository files authorizes the standard delivery path
for only those task-scoped files:

1. work on the required gitflow task branch;
2. validate the completed change;
3. stage and commit only the task files;
4. push the branch to `origin`;
5. open a pull request against the default branch.

Completed work defaults to a ready-for-review pull request. Drafts are reserved
for intentionally incomplete work or an explicit user request. The user can
opt out by asking for local-only, uncommitted, unpushed, or no-PR work.

This contract does not authorize merging, deployment, production or CI/CD
changes, branch deletion, destructive Git operations, or inclusion of unrelated
working-tree changes. The exact `save` command retains its non-publishing
semantics unless that same message separately asks to publish. Authentication,
validation, or branch-protection failures must be reported as blockers without
discarding local work.

### Four Engineering Rules

The file stores exactly the four supplied rule groups:

1. Think Before Coding
2. Simplicity First
3. Surgical Changes
4. Goal-Driven Execution

No unrelated Karpathy repository rules are included.

### Documentation Contract

Every implementation must create or update:

```text
docs/implementations/<sequence>-<implementation-slug>/README.md
```

The required content covers problem, goals, architecture, exact changes, data and concurrency flow, invariants, safety, tests, results, trade-offs, limitations, and next steps.

### `save` Contract

An exact `save` message or a message beginning with `save:` triggers the handoff workflow. Merely discussing the word does not trigger it.

The workflow updates the current handoff, archives it, records real repository and runtime state, and provides an exact next-session prompt. It does not implicitly commit, push, merge, deploy, or delete.

## Platform Decisions Captured

- Go remains the control-plane language.
- The dashboard default is React, TypeScript, and Vite.
- The dashboard uses a Go HTTP API rather than direct database access.
- REST is used for commands and snapshots.
- Server-Sent Events are used for live one-way updates.
- MCP starts over stdio and shares the same Go services.
- Managed transaction actors use opaque handles and TTLs.
- Workloads and DDL operate only in marked sandboxes.
- The system provides a single emergency-stop path.

## Safety Decisions

The phrase "everything should be possible" is interpreted as broad PostgreSQL experimentation inside an isolated lab, not unrestricted host or server-superuser access.

The design permits:

- tables, constraints, indexes, functions, triggers, and views;
- long transactions and intentional locks;
- concurrent actors and workload pressure;
- bounded SQL and explain plans;
- queue, outbox, idempotency, and index experiments;
- vacuum, analyze, and reviewed extensions where supported.

The design prohibits:

- arbitrary external DSNs;
- production databases;
- unbounded transactions and workloads;
- dashboard or MCP access to superuser credentials;
- terminating PostgreSQL sessions not registered by the lab;
- host filesystem or network escape through database features.

## Documentation Added

- `AGENTS.md`
- `docs/README.md`
- `docs/design/experiment-platform.md`
- `docs/design/production-workload-model.md`
- `docs/implementations/0001-go-core-lost-update/README.md`
- `docs/implementations/0002-agent-rules-platform-plan/README.md`
- `docs/next-steps/README.md`

## Validation

Validation for this implementation is documentation- and repository-focused:

- verify no `codex/` branch is active;
- verify `AGENTS.md` contains all four supplied sections;
- verify the old autoresearch interpretation is absent;
- verify implementation and next-step directories exist;
- verify the repository-change delivery contract requires branch, scoped
  commit, push, and pull request while preserving explicit opt-outs;
- run `git diff --check`;
- rerun existing Go unit and integration tests to confirm documentation and cleanup did not disturb the executable project.

## Trade-Offs

### API Before Dashboard

The dashboard could directly connect to PostgreSQL, but that would duplicate safety logic and expose credentials. A Go API adds implementation work but creates one enforceable control plane shared by UI and MCP.

### SSE Before WebSocket

Most live dashboard traffic is server-to-client status. SSE is smaller and easier to operate. WebSocket should be added only if later interaction requires true bidirectional streaming.

### Production-Shaped Before Production-Sized

Realistic skew, indexes, functions, history tables, and query mixes matter more initially than hundreds of millions of rows. Scale profiles allow the same model to grow without making the default local run dangerous or slow.

## Known Limitations

- Exact dashboard styling remains undecided.
- Hardware-specific heavy profile limits are not known yet.
- The API and MCP schemas remain design contracts, not generated code.
- SQL sandbox validation strategy needs an implementation decision when arbitrary SQL work begins.
- Automatic pull-request delivery still depends on working GitHub
  authentication, remote access, successful validation, and repository branch
  protections.

## Next Steps

Implement the smallest vertical slice:

1. sandbox marker and control-plane schema;
2. experiment and actor domain types;
3. lock/activity inspection service;
4. managed actor begin/execute/commit/rollback with TTL;
5. HTTP endpoints for that slice;
6. matching MCP tools;
7. dashboard Lock Lab page consuming the API and SSE events.
