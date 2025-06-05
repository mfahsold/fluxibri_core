# Projektstatus 2025-06-05 – Detailanalyse

Diese Version fasst den aktuellen Entwicklungsstand anhand des Backlogs und der tatsächlichen Codebasis zusammen. Die Kategorien entsprechen dem README:

- **✔ Stabil:** Funktion vorhanden und durch Tests abgedeckt.
- **⚠ Kritisch:** Implementiert, aber mit offenen Risiken (Performance, fehlende Integration).
- **⏳ Offen:** Noch nicht umgesetzt oder nur als Platzhalter.

## Orchestrator (ORC)

| ID | Feature | Bewertung |
|----|---------|-----------|
| ORC-02 | gRPC-Health-Service | ✔ Stabil – siehe `grpc_server.py` und `test_health_check.py` |
| ORC-03 | Neue RPCs (GenerateStream, Ping, WakeWorker) | ✔ Stabil – implementiert in `service_impl.py` und getestet |

## Worker (WRK)

| ID | Feature | Bewertung |
|----|---------|-----------|
| WRK-03 | Echtzeit-Token-Stream in Phi-3 | ✔ Stabil – `generate_stream()` mit Test `test_grpc_token_stream.py` |
| WRK-04 | Big-Worker (Mistral-Stub) anschließen | ⚠ Kritisch – läuft im Test (`test_roundtrip_big.py`), RAM‑Bedarf prüfen |
| WRK-07 | Multi-CPU-Threading auf Pi 5 | ⏳ Offen |
| WRK-10 | Autostart via systemd --user | ⏳ Offen |

## Retrieval (CTX)

Alle Backlog-Punkte der Retrieval-Kategorie sind aktuell **offen**. In der Codebasis existiert nur der Grundgerüst-Retriever (`llama_index_retriever.py`).

## Energy Manager (ENG)

Die API-Aufrufe sind als Platzhalter vorhanden (`energy/manager.py`), jedoch ohne echte Sensor-Anbindung. Sämtliche Punkte bleiben **offen**.

## CLI & Tools

| ID | Feature | Bewertung |
|----|---------|-----------|
| CLI-09 | `llm_local run` mit Live-Stream | ⏳ Offen – kein entsprechender Subcommand vorhanden |
| CLI-11 | Naming-Workshop-Stub | ⚠ Kritisch – CLI `workshop` vorhanden, aber ohne eigene Tests |
| CLI-14 | Alpha-Workshop | ⚠ Kritisch – Script `alpha_workshop.py` vorhanden, Testabdeckung fehlt |
| CLI-15 | Alpha-Name-Planner | ⚠ Kritisch – Script `alpha_name_planner.py` vorhanden, Tests fehlen |

## Container & Monitoring

| ID | Feature | Bewertung |
|----|---------|-----------|
| CNT-10 | Dockerfile + Compose für Worker | ✔ Stabil – Dockerfiles und Compose vorhanden |
| MON-11 | Prometheus-Exporter | ✔ Stabil – `prom_exporter.py` und Test `test_prom_exporter.py` |

## CI & Testing

| ID | Feature | Bewertung |
|----|---------|-----------|
| CI-07 | GitHub CI Badge & 85 % Coverage Badge | ⏳ Offen – Coverage aktuell 46 % |
| TST-06 | bg_process Fixture CI-Runtime < 60 s | ✔ Stabil – Fixture in `conftest.py` wird genutzt |
| QA-08 | Chaos-Monkey-Cron (kill -9 Worker) | ⏳ Offen |
| QA-10 | RediSearch-Failover-Tests | ⏳ Offen |
| QA-13 | Energy-Regression-Alert via Prometheus Rule | ⏳ Offen |
| QA-15 | Windows-Runner-Smoke (optional) | ⏳ Offen |

### Offene Risiken

- Mistral-basierter Big-Worker benötigt viel RAM und lädt langsam.
- Energy-API existiert nur als Dummy; reale Messwerte fehlen.
- RAG-Stack-Migration zu LlamaIndex/Docling ist noch nicht abgeschlossen.
