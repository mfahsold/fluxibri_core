---
title: "Fluxibri Runtime Modes (Minimal)"
summary: "Local-first Start mit Docker Compose und klarer Übergang in den Cluster-Modus"
updated: 2026-03-05
---

## Fluxibri - 2 Betriebsmodi (abstrahiert)

Fluxibri hat bewusst nur zwei Modi:

1. **Local-first (Docker Compose, minimal)** ✅ **ACTIVE & TESTED (2026-03-05)**
2. **Cluster (K3s, volle Features)**

> **See Also**: [DEPLOYMENT_STATUS_LOCAL_COMPOSE.md](../../DEPLOYMENT_STATUS_LOCAL_COMPOSE.md) for full local deployment status and test results. [DEPLOYMENT_SUMMARY_2026_03_05.md](../../DEPLOYMENT_SUMMARY_2026_03_05.md) for canonical deployment documentation.

## Modus A: Local-first (jetzt relevant)

Ziel: System **minimal** lokal starten, ohne Cluster.

### Enthalten (Minimum)

- `litellm` (Gateway): `http://localhost:4000`
- `llama-box` (Inference): `http://localhost:8080`

### Optional

- `open-webui` nur bei Bedarf (Profile `ui`)

## Quick Start (minimal in Docker)

### 1) Modell bereitstellen

Siehe `models/README.md`.

### 2) llama-box Image lokal bauen

```bash
cd deploy/compose
docker build -t fluxibri-llama-box:local -f ../../images/llama-cpp/Dockerfile ../../images/llama-cpp
```

### 3) Nur Core starten (ohne UI)

```bash
docker compose up -d litellm llama-box
```

### 4) Prüfen

```bash
curl http://localhost:4000/health
curl http://localhost:4000/v1/models
```

### 5) Test-Request

```bash
curl -X POST http://localhost:4000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"eco","messages":[{"role":"user","content":"Hallo"}]}'
```

## Optional: UI dazunehmen

```bash
docker compose --profile ui up -d open-webui
```

Dann: `http://localhost:3000`

## Stoppen

```bash
docker compose down
```

---

## Testing & Verification (2026-03-05)

**Full deployment verified with automated test suite:**

- **RLS Verification**: Full test suite at [tests/test_rls_deployment.py](../../tests/test_rls_deployment.py)
  - All RLS policies working: Alice ↔ Bob ↔ Charlie isolation ✅
  - Admin visibility across all users ✅
  - Database-level enforcement confirmed ✅

- **Service Health Checks**: All 6 services healthy
  - Open WebUI ✅ (http://localhost:3000)
  - LiteLLM ✅ (http://localhost:4000)
  - llama-box ✅ (http://localhost:8080)
  - PostgreSQL+pgvector ✅ (localhost:5432)
  - MCP Open Brain ✅ (cluster MCP)
  - Docling ✅ (cluster service)

- **Deployment Documentation**:
  - Full status: [DEPLOYMENT_STATUS_LOCAL_COMPOSE.md](../../DEPLOYMENT_STATUS_LOCAL_COMPOSE.md)
  - Summary: [DEPLOYMENT_SUMMARY_2026_03_05.md](../../DEPLOYMENT_SUMMARY_2026_03_05.md)
  - Architecture: [ARCHITECTURE.md](../../ARCHITECTURE.md)

---

---

## Modus B: Cluster (später)

Ziel: volle Fluxibri-Funktionalität.

### Zusätzlich im Cluster

- Multi-Tier Inference (`eco`, `perf`, `heavy/distributed`)
- MCP-Server (Memory/Search/Git/Fetch)
- Observability (Prometheus/Grafana/Kepler)
- Auto-Scaling (KEDA)

### Einstieg

- `DEVELOPER_QUICKSTART.md`
- `docs/3_reference/Supported_Runtimes.md`
