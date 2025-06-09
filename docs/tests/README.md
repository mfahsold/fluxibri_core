---
title: Test Documentation
summary: Overview of the test suite and its structure.
updated: 2025-06-06
---

# Test documentation

This file collects all information about the **Fluxibri** test suite. It serves for analysis and traceability. Results of local test runs can be found in [LocalEnvResults.md](LocalEnvResults.md) including details about the container environment used.

## Testbasis

The suite currently includes the following main files:
- `test_worker_roundtrip.py`
- `test_generate_response.py`
- `test_health_check.py`
- `test_prom_exporter.py`
- `test_llama_retriever.py`
- `test_grpc_token_stream.py`
- `test_cli.py`
- `test_retriever_service.py` (Failover-Szenarien)
- `retriever/test_redis_restart.py` (Reconnect bei Redis-Neustart)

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


## Testkonzept

Die Testpyramide reicht von isolierten Unit-Tests bis zu Integrations- und Chaos-Tests. Benchmarks messen zusätzlich Tokenrate und Energiebedarf.

### Werkzeug-Stack
- **pytest** für Unit- und Service-Tests
- **coverage.py** samt pytest-cov
- **mutmut** zur Mutationsanalyse
- **mypy**, **flake8**, **bandit** für statische Prüfungen
- **pytest-benchmark** und **pyRAPL** für Performance und Energie
- **Testcontainers-Python** für Redis-basiertes Setup

### Mocking & Simulation
- `fakeredis` ersetzt Redis in Unit-Tests
- `failover_setup` startet eine zweite Redis-Instanz für Failover-Tests
- `redis_server()` ermöglicht Neustart-Tests mit einer echten Instanz
- gRPC-Stubs werden automatisch generiert
- Der Energy-Manager nutzt YAML-Beispiele
- Ein UDP-Listener simuliert Wake-on-LAN

### Fixtures

`bg_process` startet beliebige Callables als Hintergrundprozess und wartet
optional auf einen offenen Port. Darauf aufbauend stellen die Fixtures
`running_worker_small` und `running_worker_big` je einen Worker für
Integrationstests bereit. Sie werden mit `with running_worker_small():` bzw.
`with running_worker_big():` verwendet und beenden den Prozess nach dem Test
automatisch.

### CI-Gates
- Coverage-Grenze: 85 %
- No Bandit high findings
- Benchmarks must not be more than 10 % slower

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

## Integrations-Setup

The file `tests/nodes.yaml` lists IP and MAC addresses of all nodes. The tests
in `test_nodes_integration.py` ensure each node is reachable via its IP and that
the `WakeWorker` RPC answers with the stored MAC address. A running orchestrator
is required. Run them with `poetry run pytest -m integration`.

## Chaos-Monkey aktivieren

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

