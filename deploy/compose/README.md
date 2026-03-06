---
title: "Fluxibri Runtime Modes (Minimal)"
summary: "Local-first Start mit Docker Compose und klarer Übergang in den Cluster-Modus"
updated: 2026-03-05
---

## Fluxibri - 2 Betriebsmodi (abstrahiert)

Fluxibri hat bewusst nur zwei Modi:

1. **Local-first (Docker Compose, minimal)** ✅ **ACTIVE & TESTED (2026-03-05)**
2. **Cluster (K3s, volle Features)**

> **See Also**: [ARCHITECTURE_STATUS_2026_03_05.md](../../ARCHITECTURE_STATUS_2026_03_05.md) for complete status including Option 3 Auto-Ingestion. Supersedes previous DEPLOYMENT_STATUS and DEPLOYMENT_SUMMARY documents.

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

## Testing & Verification (2026-03-06)

**Full deployment verified with automated test suite:**

- **Multi-User Isolation**: Cognee GraphRAG test suite at [tests/cognee/test_multi_user_isolation.py](../../tests/cognee/test_multi_user_isolation.py)
  - Dataset-level isolation working: Alice ↔ Bob data separation ✅
  - Server-side context injection via `cognee-mcp-user-proxy` ✅
  - Multi-user mode enforcement confirmed ✅

- **Service Health Checks**: All 8 services healthy
  - Open WebUI ✅ (http://localhost:3000)
  - LiteLLM ✅ (http://localhost:4000)
  - llama-box ✅ (http://localhost:8080)
  - Cognee MCP ✅ (http://localhost:8000)
  - Cognee User Proxy ✅ (http://localhost:8010)
  - Cognee Graph Visualizer ✅ (http://localhost:8001)
  - SearXNG Web Search ✅ (http://localhost:8888, MCP on port 8082)
  - Docling ✅ (cluster service)

- **Deployment Documentation**:
  - Implementation status: [COGNEE_IMPLEMENTATION_STATUS.md](../../COGNEE_IMPLEMENTATION_STATUS.md)
  - Architecture overview: [SYSTEM_OVERVIEW.md](../../SYSTEM_OVERVIEW.md)
  - MCP integration: [MCP_User_Context_Integration.md](../../docs/2_how-to/integrate/MCP_User_Context_Integration.md)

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
