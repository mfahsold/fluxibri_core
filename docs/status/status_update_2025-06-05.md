---
title: Projektstatus 2025-06-05
summary: Tagesaktueller Projektstatus mit Fortschrittsmarkierungen.
updated: 2025-06-06
---

# Projektstatus 2025-06-05

Diese Übersicht fasst den aktuellen Stand des Backlogs laut README zusammen. Die Einträge sind entsprechend ihres Fortschritts markiert:

- **✔ Stabil:** Feature läuft in der Praxis und besitzt Tests.
- **🧪 Noch testen:** Feature implementiert, jedoch noch nicht ausreichend validiert.
- **⏳ Offen:** Umsetzung steht noch aus oder es bestehen offene Probleme.

## Orchestrator (ORC)

| ID | Kurzbeschreibung | Status |
|----|-----------------|--------|
| ORC-02 | gRPC-Health-Service | ✔ Stabil |
| ORC-03 | Neue RPCs (GenerateStream, Ping, WakeWorker) | ✔ Stabil |

## Worker (WRK)

| ID | Kurzbeschreibung | Status |
|----|-----------------|--------|
| WRK-03 | Echtzeit-Token-Stream in Phi-3 | ✔ Stabil |
| WRK-04 | Big-Worker (Mistral-Stub) anschließen | 🧪 Noch testen – RAM-Verbrauch beobachten |
| WRK-07 | Multi-CPU-Threading auf Pi 5 aktivieren | ⏳ Offen |
| WRK-10 | Autostart via systemd --user | ⏳ Offen |

## Retrieval (CTX)

- Alle Einträge sind noch offen und benötigen Implementierung:
- CTX-07 Embedding-Cache in RedisSearch – 🧪 Noch testen
- CTX-09 Tabellen-Aware Chunking-Heuristik
- CTX-11 Benchmark-Suite: Recall@k & Latenz
- CTX-14 LangChain-Agent für Shell-Tools
- CTX-16 Cross-Encoder-Reranking für Top-K Ergebnisse
- CTX-17 Selbstreflexive Retrieval-Schleife evaluieren (Alpha Evolve Prototyp)
- CTX-19 MP4-Vektor-Speicher (Memvid) evaluieren
- CTX-20 Memvid-Reindex bei voller Batterie
- CTX-21 Inkrementelles Update des Memvid-Index
- CTX-22 HybridRetriever parallelisieren
- CTX-23 Besserer Hinweis bei fehlendem Memvid

## Energy Manager (ENG)

- ENG-02 PV-Forecast API einbinden – ⏳ Offen
- ENG-04 Battery degradation learning – ⏳ Offen
- ENG-06 Grafana dashboard exportieren – ⏳ Offen

## CLI & Tools

- CLI-09 `Fluxibri run` mit Live-Stream – 🧪 Noch testen
- CLI-11 Naming-Workshop-Stub – 🧪 Noch testen
- CLI-14 Alpha-Workshop – 🧪 Noch testen
- CLI-15 Alpha-Name-Planner – 🧪 Noch testen

## Container & Monitoring

| ID | Kurzbeschreibung | Status |
|----|-----------------|--------|
| CNT-10 | Dockerfile + Compose für Worker | ✔ Stabil |
| MON-11 | Prometheus-Exporter | ✔ Stabil |

## CI & Testing

| ID | Kurzbeschreibung | Status |
|----|-----------------|--------|
| CI-07 | GitHub CI Badge & 85 % Coverage Badge | ✔ Fertig |
| TST-06 | bg_process Fixture CI-Runtime < 60 s; running_worker_* Fixtures empfohlen | ✔ Stabil |
| QA-08 | Chaos-Monkey-Cron (kill -9 Worker) | ⏳ Offen |
| QA-10 | RediSearch-Failover-Tests | ⏳ Offen |
| QA-13 | Energy-Regression-Alert via Prometheus Rule | ⏳ Offen |
| QA-15 | Windows-Runner-Smoke (optional) | ⏳ Offen |

### Offene Risiken

- Big-Worker benötigt viel RAM und lädt langsam (siehe README Abschnitt *Haupt-Risiken*).
- Energy-API existiert nur als Dummy; reale Sensor-Anbindung steht aus.
- RAG-Stack-Migration zu LlamaIndex/Docling läuft noch.

