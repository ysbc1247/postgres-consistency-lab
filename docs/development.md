# Development Workflow

## Local Requirements

- Docker
- Java 21+
- Gradle 8.10.x or a future Gradle wrapper

The CI workflow installs Gradle 8.10.2 directly. A Gradle wrapper can be added later with:

```bash
gradle wrapper --gradle-version 8.10.2
```

## Start PostgreSQL

```bash
docker compose up -d postgres
```

Database defaults:

```text
host: localhost
port: 54329
database: consistency_lab
user: lab
password: lab
```

## Run Checks

```bash
gradle test
gradle run --args="list"
```

## Scenario Implementation Workflow

1. Add or update the scenario write-up under `scenarios/`.
2. Add metadata to `ScenarioCatalog`.
3. Create the failing database fixture.
4. Write the deterministic failing test.
5. Implement one fix.
6. Add benchmark/report output.
7. Update `docs/scenarios.md` with current status.

## Branch Naming

Suggested branches:

```text
scenario/tx-lost-update
scenario/tx-idempotency-race
scenario/lock-deadlock-order
scenario/queue-double-claim
scenario/idx-bad-composite-order
```

## Commit Style

Use small commits that preserve the learning path:

```text
docs: define lost-update scenario
test: reproduce lost-update anomaly
fix: add optimistic version guard
bench: compare lost-update fixes
```

## Review Checklist

Before merging a scenario:

- The failure is deterministic.
- The invariant is explicit.
- The fix is compared against the broken implementation.
- The report says what the result does not prove.
- The scenario can run locally from a clean database.
