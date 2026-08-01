# 0008 - Immutable Local Ports

## Problem and motivation

The API and dashboard previously used common development ports `8080` and
`5173`. Other repositories under `/Users/theokim/Documents/github` declare the
same host ports, so DevBerth could attribute an unrelated listener to this lab
and a launch could fail or connect to the wrong process.

## Goals, non-goals, and acceptance criteria

The lab owns immutable loopback host ports `54329` for PostgreSQL, `18082` for
the API, and `15174` for the dashboard. Launchers, direct-process defaults,
proxy defaults, repository rules, and current documentation must agree. This
change does not alter the API contract, database schema, experiment behavior,
or the API container's internal port `8080`.

Acceptance requires configuration checks, Go tests, dashboard checks, and a
fresh scan showing no non-frozen cross-project host-port collision.

## Architecture and boundaries

`make api` publishes `127.0.0.1:18082` to the API container's internal `8080`.
`make dashboard` publishes and runs Vite on `127.0.0.1:15174`. The dashboard
container continues to proxy through container DNS at
`http://pg-consistency-api:8080`. PostgreSQL remains at `127.0.0.1:54329`.

## Changed files and configuration

- `Makefile` owns Docker host publication.
- `cmd/pg-consistency-api/main.go` owns the direct API default.
- `dashboard/vite.config.ts` owns the direct dashboard and proxy defaults.
- `AGENTS.md`, `README.md`, `docs/development.md`, and
  `docs/launching/README.md` make the assignments durable.
- Current implementation and handoff documentation now uses the registered
  host addresses; historical handoffs remain unchanged.

## Request and data flow

The browser connects to `15174`, Vite forwards `/api` through the named Docker
network to `pg-consistency-api:8080`, and the API uses PostgreSQL through the
existing database URL. Direct API clients connect to host port `18082`.

## Invariants and failure modes

- Published ports are loopback-only.
- Registered host ports are never auto-incremented or silently replaced.
- A listener owned by another project is a launch blocker, not a fallback
  trigger.
- Container DNS and internal API port `8080` remain separate from host-port
  ownership.

## Safety, timeouts, cancellation, and cleanup

The change introduces no new processes or privileges. Existing Make targets
retain deterministic container names, foreground cancellation, and cleanup.
`make down` remains the normal stop path; database volume deletion is not part
of this migration.

## Test strategy and validation commands

```bash
rtk make fmt
rtk make test
rtk make dashboard-typecheck
rtk make dashboard-test
rtk make dashboard-build
rtk docker compose config --quiet
```

Runtime validation, when the stack is launched, uses:

```bash
rtk curl -fsS http://127.0.0.1:18082/api/v1/health
rtk curl -fsS http://127.0.0.1:15174/api/v1/profiles
```

## Observed results

On 2026-08-01, `make fmt` and `make test` passed, the dashboard typecheck passed,
all 18 dashboard tests across six files passed, the production dashboard build
completed, `docker compose config --quiet` succeeded, and `git diff --check`
reported no whitespace errors. Static configuration checks do not prove that
unrelated workstation software will never occupy a registered port; the global
registry and pre-launch owner check provide that workstation-level guard.

## Decisions, alternatives, and trade-offs

Changing only Docker publication would leave direct Go and Vite runs on the
conflicting defaults. The selected design aligns both direct and containerized
paths. Random ports and automatic fallback were rejected because they make
documentation, DevBerth ownership, and reproducibility drift.

## Known limitations and risks

Historical handoffs intentionally retain the ports observed when those
snapshots were written. External scripts outside this repository must use the
new registered URLs. A manually started unrelated process can still occupy a
port temporarily, in which case launch must stop rather than reassign it.

## Next steps

Keep any later port-related change synchronized with DevBerth, the global
registry, and this implementation record.
