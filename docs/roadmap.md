---
title: Development Roadmap
summary: Current roadmap and backlog for Fluxibri.
updated: 2025-06-20
---

# Roadmap Essentials (v0.2 → v0.4)

Sprint | Focus | Key Deliverables
---- | ---- | ----
1 | Core stabilization | Token stream, Health service, central settings
2 | CI & health | GH-Actions, big-worker tests
3 | Energy stub | Wake-on-LAN, Energy API
4 | Container beta | Dockerfiles, Compose
5 | Docs & ADR | design documentation, queue pattern

# Backlog (Stand > v0.2.2)

### Orchestrator (ORC)

| ID | Short description | Prio | Status |
| --- | ---------------- | ---- | ------ |
| ORC-02 | gRPC-Health-Service | P0 | ✔ |
| ORC-03 | Neue RPCs (GenerateStream, Ping, WakeWorker) | P0 | ✔ |
| ORC-04 | Dynamische Node-Verwaltung über NodeRegistry (Auto-Register, Heartbeat) | P2 | |

### Worker (WRK)

| ID | Short description | Prio | Status |
| --- | ---------------- | ---- | ------ |
| WRK-03 | Echtzeit-Token-Stream in Phi-3 | P0 | ✔ |
| WRK-04 | Big-Worker (Mistral-Stub) anschließen | P0 | ✔ |
| WRK-07 | Multi-CPU-Threading auf Pi 5 aktivieren | P1 | |
| WRK-10 | Autostart via systemd --user | P2 | |

### Retrieval (CTX)

| ID | Short description | Prio |
| --- | --- | --- |
| CTX-07 | Embedding-Cache in RedisSearch | P1 |
| CTX-09 | Tabellen-Aware Chunking-Heuristik | P1 |
| CTX-11 | Benchmark-Suite: Recall@k & Latenz | P2 |
| CTX-14 | LangChain-Agent für Shell-Tools | P3 |
| CTX-16 | Cross-Encoder-Reranking für Top-K Ergebnisse | P1 |
| CTX-17 | Selbstreflexive Retrieval-Schleife evaluieren _(Alpha Evolve Prototyp)_ | P2 |
| CTX-18 | gRPC-Backchannel: Worker kann Kontext dynamisch nachladen; Redis dient als Zwischenspeicher. Neuere RAG-Forschung (2024) zeigt klaren Qualitätsgewinn durch solche Retrieval-Loops. | P2 |
| CTX-19 | MP4-Vektor-Speicher (Memvid) evaluieren | P2 |
| CTX-20 | Memvid-Reindex bei voller Batterie | P2 |
| CTX-21 | Inkrementelles Update des Memvid-Index | P3 |
| CTX-22 | HybridRetriever parallelisieren | P3 |
| CTX-23 | Besserer Hinweis bei fehlendem Memvid | P2 |

Mehr Details zu experimentellen Ideen wie dem [gRPC-Backchannel](concepts/FutureFeatures.md#grpc-backchannel), der [LangGraph-Orchestrierung](concepts/FutureFeatures.md#langgraph-fur-multi-agenten-orchestrierung) und einem [antizipierenden Energie-Manager](concepts/FutureFeatures.md#antizipierender-energie-manager) finden sich in den Future Features.

### Energy Manager (ENG)

| ID | Short description | Prio |
| --- | --- | --- |
| ENG-02 | Integrate PV forecast API | P1 |
| ENG-04 | Battery degradation learning | P2 |
| ENG-06 | Export Grafana dashboard | P2 |

### CLI & Tools

| ID | Short description | Prio |
| --- | --- | --- |
| CLI-09 | `Fluxibri run` with live stream | P2 |
| CLI-11 | Naming workshop stub (`Fluxibri workshop [--stream]`) | P3 |
| CLI-14 | Alpha workshop (`alpha-workshop`) | P3 |
| CLI-15 | Alpha name planner (`alpha-name-planner`) | P3 |

### Container & Monitoring

| ID | Short description | Prio | Status |
| --- | --- | --- | --- |
| CNT-10 | Dockerfile + Compose für Worker | P3 | ✔ |
| MON-11 | Prometheus-Exporter | P3 | ✔ |

### Deployment & K3s

| ID | Short description | Prio |
| --- | --- | --- |
| DEP-01 | Evaluate k3s as lightweight orchestrator | P2 |
| DEP-02 | Provide manifests for orchestrator and workers | P2 |
| DEP-03 | Guide for installing k3s and deploying Fluxibri | P2 |

### CI & Testing

| ID | Short description | Prio | Status |
| --- | --- | --- | --- |
| CI-07 | GitHub CI Badge & 85 % Coverage Badge | P1 | ✔ |
| TST-06 | bg_process Fixture CI-Runtime < 60 s | P1 | ✔ |
| QA-08 | Chaos-Monkey-Cron (kill -9 Worker) | P1 | |
| QA-10 | RediSearch-Failover-Tests | P2 | ✔ |
| QA-13 | Energy-Regression-Alert via Prometheus Rule | P2 | |
| QA-15 | Windows-Runner-Smoke (optional) | P3 | |

### Business & Licensing

| ID | Short description | Prio |
| --- | --- | --- |
| BIZ-01 | Evaluate token-based compute marketplace prototype | P2 |
| BIZ-02 | Define dual-license or pro-module scheme | P2 |

## Modular Code Tree (Essentials)

```
fluxibri/
├ orchestrator/  # gRPC-API, CLI, Settings
├ llm_service/   # Worker-Module
├ context_builder/  # LlamaIndex / LangChain-RAG
├ infra/         # Compose & Deployment
deploy/compose/  # Beispiel-Compose
```

## Best-Practice Foundation

Versions-Pinning mit monatlichem Upgrade-Slot; Poetry-Lock geprüft per CI.
Docker Multi-Arch Buildx + QEMU (arm64 / amd64).
Systemd-Restart + Prometheus hooks für alle Dienste.

Full history is preserved in [docs/archive/roadmap_archive.md](archive/roadmap_archive.md).
