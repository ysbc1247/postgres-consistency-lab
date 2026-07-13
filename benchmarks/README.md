# Benchmarks

Benchmark reports will live here as markdown artifacts.

Expected naming:

```text
benchmarks/
├── tx-lost-update-local-postgres16.md
├── lock-deadlock-order-local-postgres16.md
└── idx-bad-composite-order-local-postgres16.md
```

Each report should follow `docs/benchmarking.md`.

Generate raw structured output for the first scenario with:

```bash
make run ARGS="run tx-lost-update --format json"
```
