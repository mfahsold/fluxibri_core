---
title: Testdokumentation
summary: Übersicht über die Testsuite und deren Struktur.
updated: 2025-06-06
---

# Testdokumentation

Diese Datei sammelt alle Informationen rund um die Testsuite von **Fluxibri**. Sie dient der Analyse und Nachvollziehbarkeit. Ergebnisse lokaler Testläufe findest du in [LocalEnvResults.md](LocalEnvResults.md), inklusive Details zur genutzten Container-Umgebung.

## Testbasis

Die Suite umfasst aktuell folgende Hauptdateien:
- `test_worker_roundtrip.py`
- `test_generate_response.py`
- `test_health_check.py`
- `test_prom_exporter.py`
- `test_llama_retriever.py`
- `test_grpc_token_stream.py`
- `test_cli.py`
- `test_retriever_service.py` (Failover-Szenarien)
- `retriever/test_redis_restart.py` (Reconnect bei Redis-Neustart)

Damit sind Roundtrip, gRPC‑Health, Streaming, Antwort-Generierung und Monitoring abgedeckt.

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
- Keine Bandit-High-Findings
- Benchmarks dürfen nicht mehr als 10 % langsamer sein

Für lokale Läufe genügt ein `poetry run pytest -q`. Benchmarks und Docker-Tests laufen zusätzlich im CI.

### Pytest-Markierungen

Zusätzliche Marker grenzen Teilbereiche der Suite ab:

- `integration` – Tests mit externen Diensten wie Redis oder gRPC
- `contract` – Pact-Broker-basierte Verträge
- `cli` – Kommandozeilenwerkzeuge
- `worker` – Hintergrundprozesse und Worker

Beispiel für einen gezielten Lauf:

```bash
poetry run pytest -m cli
```

## Integrations-Setup

Die Datei `tests/nodes.yaml` listet IP- und MAC-Adressen aller Knoten. Die Tests
in `test_nodes_integration.py` stellen sicher, dass jeder Node über seine IP
erreichbar ist und das `WakeWorker`‑RPC mit der hinterlegten MAC-Adresse
erfolgreich antwortet. Ein laufender Orchestrator ist Voraussetzung. Die Tests
werden beispielsweise mit `poetry run pytest -m integration` ausgeführt.

## Chaos-Monkey aktivieren

Für Stress- und Neustarttests kann ein kleiner Chaos-Monkey eingesetzt werden.
Das Skript `scripts/chaos_monkey.py` beendet in regelmäßigen Abständen zufällig
`worker_small` oder `worker_big` per `SIGKILL`.
Ein Beispiel für einen systemd-Timer liegt unter `infra/chaos-monkey.timer`.
Die einmalige Ausführung erfolgt über `--once`.

```bash
sudo cp infra/chaos-monkey.* /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now chaos-monkey.timer
```

Das Intervall kann in der Timer-Datei angepasst oder über `--interval` 
beim Skriptaufruf gesetzt werden.

## Load-Tests

Eine Anleitung zum Lasttest mit Locust findest du in [LoadTests.md](LoadTests.md).

## Retrieval-Benchmarks

Wie schnell und präzise der Retriever arbeitet, zeigt das Skript
[bench_retrieval.py](RetrievalBenchmarks.md). Es misst Latenz und Recall@k anhand
der Pact-Daten in `tests/pacts/` und schreibt die Ergebnisse nach `reports/`.

