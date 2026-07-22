@/Users/theokim/.codex/RTK.md

# Postgres Consistency Lab Agent Rules

This file is the repository-local source of truth for coding agents. Read it before changing code, schema, infrastructure, experiments, or documentation.

## Project Thesis

This repository is a production-shaped PostgreSQL experimentation platform. It must make transaction anomalies, locks, concurrency, workload pressure, index behavior, functions, queues, and operational evidence reproducible and understandable.

Keep the project focused on database correctness, performance, observability, and failure behavior. Do not turn it into a generic CRUD product or a dashboard whose visuals are disconnected from real PostgreSQL state.

## Working Rules

- Prefix every shell command with `rtk` as required by the included RTK instructions.
- Inspect the real code, SQL, configuration, and runtime state before proposing a change.
- Start repository-changing work from up-to-date `main` on a fresh gitflow branch unless continuing an existing task branch.
- Never create or use a branch whose name starts with `codex/`.
- Use the appropriate branch prefix: `feat/`, `fix/`, `docs/`, `refactor/`, `test/`, `chore/`, or `experiment/`.
- Preserve unrelated user changes and untracked files. Never rewrite user history or discard changes without explicit authorization.
- Use `apply_patch` for text-file edits. Use destructive filesystem or Git commands only when the user explicitly authorizes the exact cleanup.
- Prefer local CLI, unit, integration, and race-detector validation. Do not add or inspect CI/CD, deployment state, or live production systems unless the user explicitly asks.
- Use real PostgreSQL for behavior tests. Mocks are acceptable only for transport or pure error-path tests, never as evidence of PostgreSQL locking or isolation behavior.
- Prefer deterministic barriers, actor state machines, and explicit timeouts over sleeps.
- Keep core scenario and experiment packages independent of dashboard, HTTP, and MCP transport types.
- Make a narrow, reversible change first. Expand only after the invariant and measurement path are working.

## Repository Change Delivery

A user request that changes repository files is standing authorization for the
standard delivery workflow for those task-scoped changes:

1. create or continue the required non-`codex/` task branch;
2. validate the completed change proportionately;
3. stage only files that belong to the task;
4. commit the task changes;
5. push the task branch to `origin`;
6. open a pull request against the repository's default branch.

Open the pull request as ready for review when the requested work is complete.
Use a draft only when the work is intentionally incomplete or the user asks for
one. Do not report a repository-changing task as complete while its task-scoped
changes remain only in the local working tree.

This standing authorization does not include merging the pull request,
deploying, modifying production or CI/CD state, deleting branches, or including
unrelated user changes. Those actions still require explicit user instruction.
If the user says the work must remain local, must not be committed, must not be
pushed, or must not have a pull request, follow that explicit exception.

The exact `save` handoff command is also an exception: follow its non-publishing
rules unless the same user message separately asks for commit, push, or a pull
request. If authentication, validation, branch protection, or another external
blocker prevents delivery, preserve the local work and report the exact blocker.

## Andrej Karpathy Rules

### 1. Think Before Coding

Don't assume. Don't hide confusion. Surface tradeoffs.

Before implementing:

- State your assumptions explicitly. If uncertain, ask.
- If multiple interpretations exist, present them - don't pick silently.
- If a simpler approach exists, say so. Push back when warranted.
- If something is unclear, stop. Name what's confusing. Ask.

### 2. Simplicity First

Minimum code that solves the problem. Nothing speculative.

- No features beyond what was asked.
- No abstractions for single-use code.
- No "flexibility" or "configurability" that wasn't requested.
- No error handling for impossible scenarios.
- If you write 200 lines and it could be 50, rewrite it.
- Ask yourself: "Would a senior engineer say this is overcomplicated?" If yes, simplify.

### 3. Surgical Changes

Touch only what you must. Clean up only your own mess.

When editing existing code:

- Don't "improve" adjacent code, comments, or formatting.
- Don't refactor things that aren't broken.
- Match existing style, even if you'd do it differently.
- If you notice unrelated dead code, mention it - don't delete it.

When your changes create orphans:

- Remove imports/variables/functions that YOUR changes made unused.
- Don't remove pre-existing dead code unless asked.
- The test: Every changed line should trace directly to the user's request.

### 4. Goal-Driven Execution

Define success criteria. Loop until verified.

Transform tasks into verifiable goals:

- "Add validation" -> "Write tests for invalid inputs, then make them pass"
- "Fix the bug" -> "Write a test that reproduces it, then make it pass"
- "Refactor X" -> "Ensure tests pass before and after"

For multi-step tasks, state a brief plan:

1. `[Step]` -> verify: `[check]`
2. `[Step]` -> verify: `[check]`
3. `[Step]` -> verify: `[check]`

Strong success criteria let you loop independently. Weak criteria ("make it work") require constant clarification.

## Mandatory Documentation For Every Implementation

Every implementation change must create or update dedicated documentation in:

```text
docs/implementations/<sequence>-<implementation-slug>/README.md
```

Documentation is part of the implementation, not an optional follow-up. A code, SQL, schema, API, MCP, dashboard, infrastructure, workload, or operational change is incomplete without its implementation README.

Each implementation README must explain, in detail:

1. problem and production-style motivation;
2. goals, non-goals, and acceptance criteria;
3. architecture and component boundaries;
4. exact files, packages, commands, endpoints, tools, tables, indexes, functions, and configuration changed;
5. request, transaction, concurrency, and data flow;
6. invariants and expected failure modes;
7. safety limits, timeouts, cancellation, and cleanup behavior;
8. test strategy and exact validation commands;
9. observed results, including what the results do not prove;
10. design decisions, alternatives, and trade-offs;
11. known limitations and operational risks;
12. concrete next steps for a later Codex session.

When an implementation changes behavior described elsewhere, update the relevant architecture, scenario, development, benchmark, and top-level README documents in the same change.

## The `save` Handoff Command

The explicit handoff keyword is `save`, case-insensitive. Treat it as invoked only when the user's message is exactly `save` or starts with `save:`. Do not trigger it merely because a user discusses the word, as in this rule definition.

When `save` is invoked:

1. Inspect the current branch, commit, Git status, staged and unstaged diffs, running services, and validation state.
2. Update every affected `docs/implementations/*/README.md` so it matches the actual implementation.
3. Rewrite `docs/next-steps/README.md` as the canonical current handoff.
4. Archive the same handoff under `docs/next-steps/history/<YYYY-MM-DD-HHMM>-<slug>.md` so older handoffs are not lost.
5. The handoff must contain:
   - timestamp and timezone;
   - branch and HEAD commit;
   - concise project state;
   - completed work with exact file paths;
   - observed test and runtime results;
   - current services, URLs, ports, databases, and credentials source;
   - uncommitted, staged, and untracked changes;
   - decisions and their reasoning;
   - known bugs, risks, and incomplete areas;
   - exact next tasks in priority order;
   - exact commands to resume, validate, and stop services;
   - a ready-to-paste prompt for the next Codex session.
6. Update `docs/README.md` if new documentation was added.
7. Run proportionate local validation and record the results truthfully. Never invent or copy stale results.
8. Do not commit, push, merge, deploy, or delete work merely because `save` was invoked. Perform those actions only if the user separately asks.

## Production-Shaped Lab Safety

The lab should permit realistic DDL, functions, indexes, long transactions, lock contention, concurrency, queue pressure, and heavy queries inside controlled sandboxes. It must not expose unrestricted server or host control.

Required guardrails:

- Verify a database-level lab marker before every mutating operation.
- Separate control-plane schemas from disposable workload schemas.
- Use managed actor/session handles with owner, purpose, backend PID, start time, TTL, and cancellation context.
- Set `statement_timeout`, `lock_timeout`, and `idle_in_transaction_session_timeout` for every managed session.
- Cap actor count, connection count, rows generated, disk budget, experiment duration, result rows, and concurrent workloads by profile.
- Provide one emergency-stop operation that cancels workloads, rolls back managed actors, and cancels only lab-owned PostgreSQL backends.
- Audit every dashboard, API, and MCP mutation with parameters, target sandbox, start/end time, outcome, and error.
- Default SQL execution to one statement, bounded results, explicit mode, and sandbox-qualified objects.
- Allow extensions only from a reviewed allowlist.
- Never expose PostgreSQL superuser credentials to the dashboard or MCP client.
- Never terminate an unregistered backend PID.
- Cleanup must be idempotent and must expire abandoned actor sessions automatically.

## Default Platform Boundaries

- Go owns the domain service, experiment orchestrator, PostgreSQL access, HTTP API, and MCP server.
- The dashboard uses React and TypeScript with Vite unless a later ADR changes the choice.
- The dashboard talks to the Go API. It never connects directly to PostgreSQL.
- REST handles commands and snapshots; Server-Sent Events handle live experiment, actor, lock, and workload updates.
- MCP starts with stdio transport and calls the same in-process services as HTTP.
- API and MCP adapters return structured domain results; they never parse CLI output.
- PostgreSQL workload data, control metadata, and generated report artifacts have separate ownership boundaries.
- API, MCP, and CLI composition roots must construct the same `internal/platform.Runtime`; adapters may translate requests but must not assemble partial, behaviorally different service graphs.
- User-supplied sandbox SQL must execute through PostgreSQL's extended protocol under a generated, non-login, sandbox-scoped role. Statement parsing, one-statement enforcement, role privileges, timeouts, result bounds, and transaction mode are layered controls; regex matching is never the security boundary.
- Every catalog entry marked `implemented` must have a deterministic runner in `internal/scenario/execution`, compare explicit broken and fixed strategies, store a `scenario_report`, and remove only its exact sandbox `scenario_*` objects and sessions.
- Transaction compositions belong to `internal/composer`; keep them bounded to profile limits, eight actors, 64 explicit steps, and 120 seconds. Barrier evidence must be scoped to the composition's registered actor IDs, and all exit paths must roll back and close those actors.
- Visualization and replay views must consume explicit backend DTOs from `internal/visualization`, sandbox topology, monitoring, and workload services. Never reconstruct durable PostgreSQL evidence from labels or transport text.
- Missing historical evidence is `unavailable`, never zero. Keep monitoring, event, histogram, target, and browser-retention windows explicitly bounded and downsample before increasing those limits.
- Use Recharts for conventional dashboard charts and small native SVG components for PostgreSQL-specific graphs such as wait chains, plan trees, actor lanes, and topology maps.
- Local API and dashboard containers must share the named `pg-consistency-lab-net` Docker network and address each other by container DNS while all published ports remain loopback-only.

## Definition Of Done

An implementation is complete only when:

- the production-style invariant and failure are explicit;
- the code or SQL is implemented through the real service path;
- safety, cancellation, and cleanup are implemented proportionately;
- unit and real PostgreSQL integration tests pass;
- concurrency code receives race-detector coverage where practical;
- structured output is suitable for CLI, API, dashboard, and MCP reuse;
- the dedicated implementation README is complete and accurate;
- relevant architecture and scenario documentation is updated;
- local validation commands and observed results are recorded.
