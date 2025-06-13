---
title: Test Documentation
summary: Overview of the test suite and its structure.
updated: 2025-06-06
---

# Test documentation

This file collects all information about the **Fluxibri** test suite. It serves for analysis and traceability. Results of local test runs can be found in [LocalEnvResults.md](LocalEnvResults.md) including details about the container environment used.

## Test basis

The suite currently includes the following main files:
- `test_worker_roundtrip.py`
- `test_generate_response.py`
- `test_health_check.py`
- `test_prom_exporter.py`
- `test_llama_retriever.py`
- `test_grpc_token_stream.py`
- `test_cli.py`
- `test_retriever_service.py` (failover scenarios)
- `retriever/test_redis_restart.py` (reconnect after Redis restart)
- `pkg/noderegistry/registry_test.go` (Go unit tests)
- `pkg/noderegistry/service_test.go` (gRPC service tests)
- `cmd/energy_manager/main_test.go` (Go energy manager helpers and configuration checks)
- tests/test_energy_manager.py removed after migrating functionality to Go tests

This covers roundtrip, gRPC health, streaming, response generation and monitoring.

## CI & Testing Backlog

| ID    | Kurzbeschreibung                            | Status |
|-------|---------------------------------------------|--------|
| CI-07 | GitHub CI Badge & 85 % Coverage Badge       | ✔ Implementiert |
| TST-06| bg_process Fixture CI-Runtime < 60 s; neue running_worker_* Fixtures empfohlen | ✔ Stabil |
| QA-08 | Chaos-Monkey-Cron (kill -9 Worker)          | ⏳ Offen |
| QA-10 | RediSearch-Failover-Tests                   | ✔ Implementiert |
| QA-13 | Energy-Regression-Alert via Prometheus Rule | ⏳ Offen |
| QA-15 | Windows-Runner-Smoke (optional)             | ⏳ Offen |
| QA-16 | Redis-Restart-Reconnect-Tests              | ✔ Implementiert |


## Test concept

The test pyramid ranges from isolated unit tests to integration and chaos tests. Benchmarks additionally measure token rate and energy usage.

### Tool stack
- **pytest** for unit and service tests
- **coverage.py** with pytest-cov
- **mutmut** for mutation analysis
- **mypy**, **flake8**, **bandit** for static checks
- **pytest-benchmark** and **pyRAPL** for performance and energy
- **Testcontainers-Python** for Redis-based setups

### Mocking & Simulation
- `fakeredis` replaces Redis in unit tests
- `failover_setup` launches a second Redis instance for failover tests
- `redis_server()` allows restart tests with a real instance
- gRPC stubs are generated automatically
- The energy manager uses YAML examples
- A UDP listener simulates Wake-on-LAN

### Fixtures

`bg_process` starts arbitrary callables as a background process and optionally
waits for an open port. The fixtures built on top of it,
`running_worker_small` and `running_worker_big`, provide a worker for integration
tests. They are used with `with running_worker_small():` or
`with running_worker_big():` and terminate the process automatically after the
test.

### CI-Gates
- Coverage threshold: 85%
- No Bandit high findings
- Benchmarks must not be more than 10% slower

For local runs `poetry run pytest -q` is enough. Benchmarks and Docker tests also run in CI.

### Pytest markers

Additional markers separate parts of the suite:

- `integration` – tests with external services like Redis or gRPC
- `contract` – Pact Broker based contracts
- `cli` – command line tools
- `worker` – background processes and workers

Example for a targeted run:

```bash
poetry run pytest -m cli
```

## Test-Driven Development


Fluxibri follows a "tests first" approach for new features. With the ongoing
migration the Go code is the primary focus. Write failing Go tests before
implementing the logic. The code can be checked with


```bash
go test ./...
```

The new Buildx pipeline runs this command automatically via
`scripts/build_everything.sh` before container images are built. To verify a
local change quickly, run `go test ./...` manually and then invoke the build
script to cross‑compile the binaries.


The remaining Python helpers are verified with


```bash
poetry run pytest -q
```

Aim to keep coverage above 85 % and add regression tests whenever bugs are
fixed.

## Integration setup

The file `tests/nodes.yaml` lists IP and MAC addresses of all nodes. The tests
in `test_nodes_integration.py` ensure each node is reachable via its IP and that
the `WakeWorker` RPC answers with the stored MAC address. A running orchestrator
is required. Run them with `poetry run pytest -m integration`.

## Enable chaos monkey

For stress and restart tests you can use a small chaos monkey. The script
`scripts/chaos_monkey.py` randomly kills `worker_small` or `worker_big` via
`SIGKILL`. An example systemd timer is available under `infra/chaos-monkey.timer`.
Run it once with `--once`.

```bash
sudo cp infra/chaos-monkey.* /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now chaos-monkey.timer
```

Adjust the interval in the timer file or set it with `--interval` on the command line.

## Load-Tests

Instructions for load tests with Locust are in [LoadTests.md](LoadTests.md).

## Retrieval-Benchmarks

The script [bench_retrieval.py](RetrievalBenchmarks.md) shows how fast and
precise the retriever works. It measures latency and Recall@k based on the pact
data in `tests/pacts/` and writes the results to `reports/`.

