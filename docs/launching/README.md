# Launching The Complete Local Lab

This runbook starts every executable part of the repository and explains which
parts must remain running. Run all commands from the repository root.

## What Gets Launched

| Component | Command | Lifecycle | Local address or transport |
| --- | --- | --- | --- |
| PostgreSQL and control-plane bootstrap | `make bootstrap` | PostgreSQL stays in the background | `localhost:54329` |
| Go HTTP API | `make api` | Foreground; keep its terminal open | `http://127.0.0.1:18082` |
| React dashboard | `make dashboard` | Foreground; keep its terminal open | `http://127.0.0.1:15174` |
| Scenario CLI | `make run ARGS="..."` | One command, then exits | Terminal output |
| Go MCP server | `make mcp` | Foreground; owned by one MCP client | stdio, with no network port |

The browser stack consists of PostgreSQL, the API, and the dashboard. The CLI
and MCP server are additional entry points over the same PostgreSQL-backed Go
services; neither is required to keep the dashboard running.

## Prerequisites

- Docker Engine or Docker Desktop is running.
- Docker Compose v2 is available as `docker compose`.
- `make` is installed.
- Immutable ports `54329`, `18082`, and `15174` are not occupied by unrelated processes.
  An existing PostgreSQL container from this Compose project is safe to reuse.

Go and Node.js are not required on the host. The Makefile runs Go 1.25 and
Node.js 24 in containers and downloads their images and dependencies on the
first launch.

Confirm the required host tools:

```bash
docker info
docker compose version
make --version
```

## Complete Browser Stack

### 1. Start And Bootstrap PostgreSQL

```bash
make bootstrap
```

This command:

1. starts the PostgreSQL 16 container and waits for its health check;
2. applies `db/bootstrap/001_lab_control.sql` with `ON_ERROR_STOP=1`;
3. creates or verifies the database-level lab marker and `lab_control` schema.

The bootstrap is idempotent and returns to the shell. PostgreSQL continues in
the background with its named data volume.

Default local connection values:

```text
host: localhost
port: 54329
database: consistency_lab
user: lab
password: lab
```

The credentials are local lab defaults from `docker-compose.yml`. The API,
dashboard, and MCP server remain loopback-only or stdio-only; they are not
configured for remote or production use.

### 2. Start The API In Terminal 1

```bash
make api
```

Keep this terminal open. The target verifies the bootstrap again, then starts
the Go API as `pg-consistency-api` on the idempotent named Docker network
`pg-consistency-lab-net`, published only on `http://127.0.0.1:18082`.

Wait for an `API listening` log entry, then verify it from another terminal:

```bash
curl -fsS http://127.0.0.1:18082/api/v1/health
```

Expected response:

```json
{"database":{"ready":true},"mutationsEnabled":true,"status":"ok"}
```

### 3. Start The Dashboard In Terminal 2

```bash
make dashboard
```

Keep this terminal open. The target runs `npm ci` and starts Vite in a
container named `pg-consistency-dashboard` on the same named network. Open:

```text
http://127.0.0.1:15174
```

The browser calls `/api`; Vite proxies those requests to
`http://pg-consistency-api:8080` through container DNS. This avoids Docker
Desktop host-hairpin routing while keeping both host ports loopback-only.
Verify the complete browser-to-dashboard-to-API path:

```bash
curl -fsS http://127.0.0.1:15174/api/v1/profiles
```

A JSON array containing the `smoke` and `local` profiles confirms that
PostgreSQL, the API, the dashboard server, and the proxy path are all
available.

## Run The Scenario CLI

The CLI is a one-shot process. PostgreSQL must be available, but the API and
dashboard are not required.

List scenarios:

```bash
make run ARGS="list"
```

Run the complete lost-update comparison:

```bash
make run ARGS="run tx-lost-update"
```

Run one strategy with structured output:

```bash
make run ARGS="run tx-lost-update --strategy atomic --format json"
```

Each `make run` invocation verifies the database bootstrap, runs the requested
command, and exits.

## Launch The MCP Server

The MCP server is an alternative adapter, not another HTTP service. It has no
URL or listening port and communicates exclusively over stdin and stdout.

Launch it from an MCP-capable client, or start it in Terminal 3 to verify that
the process initializes:

```bash
make mcp
```

Keep the process attached for as long as its MCP client needs it. The server
exposes 32 tools spanning profiles, capabilities, executable scenarios,
transaction compositions, sandboxes, actors, locks, workloads, bounded
queries, typed indexes, monitoring, experiment
artifacts/cancellation, and emergency stop. Application logs go to stderr so
stdout remains available for the MCP protocol. Press `Ctrl-C` to stop a manual
launch.

Only one client should own a given MCP process. The API, dashboard, and MCP
server may run at the same time because they share the sandbox service through
separate processes.

## Check Everything That Is Running

```bash
docker compose ps
curl -fsS http://127.0.0.1:18082/api/v1/health
curl -fsS http://127.0.0.1:15174/api/v1/profiles
curl -fsS http://127.0.0.1:18082/api/v1/capabilities
curl -fsS http://127.0.0.1:18082/api/v1/monitoring
```

Expected state:

- `pg-consistency-lab` is healthy and publishes port `54329` on
  `127.0.0.1`;
- the API health request returns `{"status":"ok"}`;
- the dashboard proxy returns the profile array;
- capabilities and PostgreSQL monitoring return structured live snapshots;
- any CLI command has exited after printing its result;
- an MCP process is present only while an MCP client is using it.

## Stop Without Deleting Data

Stop the foreground API, dashboard, and MCP processes with `Ctrl-C` in their
terminals. The API and dashboard containers use `--rm` and are removed when
their processes exit. If a terminal was lost, stop only these exact containers:

```bash
docker stop pg-consistency-dashboard pg-consistency-api
```

Then stop PostgreSQL while preserving its named volume:

```bash
docker compose stop postgres
```

The external `pg-consistency-lab-net` network may remain for the next run and
contains no database data.

The next `make bootstrap`, `make api`, `make run`, or `make mcp` invocation
starts PostgreSQL again and preserves existing sandboxes.

## Reset All Local Lab Data

Use this only when a clean database is intentional:

```bash
make clean
```

`make clean` runs `docker compose down -v`. It removes the PostgreSQL container,
network, and named data volume, including all sandbox schemas and control-plane
records. The next launch must begin with `make bootstrap`.

## Common Launch Failures

### The Dashboard Opens But Data Requests Fail

The dashboard server can start without the API. Start `make api`, confirm the
health endpoint on port 18082, and retry the dashboard proxy request.

### A Port Is Already In Use

Inspect running containers before starting a duplicate process:

```bash
docker ps
docker compose ps
```

Stop only the process already using the affected port. Do not run
`make clean` merely to release an API or dashboard port.

### `/bootstrap/001_lab_control.sql` Is Missing In The Container

Inspect the read-only bind mount:

```bash
docker compose exec -T postgres ls -la /bootstrap
```

If the directory is stale or empty, recreate only the PostgreSQL container
while preserving its named data volume, then bootstrap again:

```bash
docker compose up -d --wait --force-recreate postgres
make bootstrap
```

If the directory remains empty, verify that Docker Desktop can share the
repository path and restart Docker Desktop before retrying. Do not add `-v` or
run `make clean` unless deleting all database data is intended.

### First Launch Is Slow

The first run may pull the PostgreSQL, Go, and Node images and populate named Go
module/build caches. `make dashboard` also runs a clean `npm ci` before every
Vite launch. Subsequent starts reuse Docker images, the PostgreSQL data volume,
and the Go caches.
