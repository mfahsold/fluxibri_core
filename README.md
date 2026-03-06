---
title: "Fluxibri Core"
updated: 2026-03-06
---

## Fluxibri Core

### Sovereign, Sustainable, Distributed AI Infrastructure

Fluxibri is a sustainable, local-first AI inference cluster with **bulletproof multi-tenant RAG** (Row-Level Security via server-side context injection) and energy-aware scheduling. Optimized for ARM64, AMD64, and heterogeneous edge hardware.

## 🚀 The Red Thread (How to use this Repo)

To maintain a **Single Source of Truth (DRY)** and follow the project's "red thread," follow these steps:

1. **[SYSTEM_OVERVIEW.md](SYSTEM_OVERVIEW.md)**: **Start here.** Abstracted overview of both deployment modes (Local Docker vs. Cluster).
2. **[ARCHITECTURE_STATUS_2026_03_05.md](ARCHITECTURE_STATUS_2026_03_05.md)**: **Current status report** — Local Docker Compose stack fully deployed with RLS verification + Option 3 Auto-Ingestion. All tests passing.
3. **[deploy/compose/README.md](deploy/compose/README.md)**: Quick start for local development (no Kubernetes needed).
4. **[DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md)**: Full cluster deployment (K3s, 8 nodes).
5. **[AGENTS.md](AGENTS.md)**: Canonical reference for architecture, workflows, and technical deep-dive.
6. **[CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md)**: Live node status and endpoints (K3s cluster mode).

**🆕 NEW (2026-03-06):** Option 3 Auto-Ingestion ist betrieblich validiert: OpenWebUI Uploads werden automatisch in Open Brain verarbeitet, Enduser sehen den Fortschritt über die Ingest-Status-API (`http://localhost:8090/api/ingest/status`). Details: [docs/2_how-to/ARCHITECTURE_DECISION_RAG_AND_DOCUMENTS.md](docs/2_how-to/ARCHITECTURE_DECISION_RAG_AND_DOCUMENTS.md) und [docs/2_how-to/guides/OPENWEBUI_USER_GUIDE.md](docs/2_how-to/guides/OPENWEBUI_USER_GUIDE.md).

## 🌍 Vision

- **Sovereign AI**: Completely self-hosted, GDPR compliant.
- **Bulletproof Multi-Tenancy**: Row-Level Security via server-side context injection (not prompt-injection-prone).
- **Eternal Memory (Open Brain)**: Built-in multi-tenant RAG via PostgreSQL/pgvector and Python FastMCP with cryptographic RLS.
- **Sustainable**: Carbon-aware scheduling with renewable energy tracking (Kepler).
- **Efficient**: Distributed inference using `llama.cpp` (RPC) on heterogeneous hardware.
- **Unified Intelligence**: Seamlessly switch between local models and high-reasoning cloud models (Together AI) via LiteLLM and Open WebUI.

## 🚀 Quick Start

**Two deployment modes — pick your level:**

### Option 1: Local Development (Minimal - Docker, No Kubernetes)

```bash
# 1. Start local stack (already has services healthy as of 2026-03-05)
cd deploy/compose
docker compose --profile ui --profile open-brain up -d

# 2. Verify health
docker compose ps   # All services should show "Healthy" or "Up"

# 3. Run RLS tests
python3 ../tests/test_rls_deployment.py

# 4. Access services
Open WebUI:  http://localhost:3000
LiteLLM:     http://localhost:4000
Inference:   http://localhost:8080
Database:    localhost:5432
```

**✅ Current Status (2026-03-06):**

- ✅ Core Compose-Services healthy (inkl. `embedding-server`, `ingest-status-api`, `ingest-watcher`)
- ✅ Option 3 Auto-Ingestion aktiv: OpenWebUI Uploads → Open Brain
- ✅ Enduser-Status sichtbar via `:8090/api/ingest/status`
- ✅ Cleanup durchgeführt: rekursive Status-Artefakte aus Runtime + DB entfernt
- ⏸️ SearXNG weiterhin optional/nicht-blockierend

📚 **See:** [docs/2_how-to/ARCHITECTURE_DECISION_RAG_AND_DOCUMENTS.md](docs/2_how-to/ARCHITECTURE_DECISION_RAG_AND_DOCUMENTS.md), [docs/2_how-to/guides/OPENWEBUI_USER_GUIDE.md](docs/2_how-to/guides/OPENWEBUI_USER_GUIDE.md), [deploy/compose/README.md](deploy/compose/README.md)

### Option 2: Cluster Deployment (Full Features - K3s, 8 Nodes)

```bash
# Setup kubeconfig (one-time)
ssh user@control-plane 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/<control-plane-ip>/g' > ~/.kube/config

# Deploy core stack
make -C deploy/k3s deploy-core
```

📚 **See:** [DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md) for cluster setup

**For agent setup** (GitHub Copilot, Claude CLI, Cline), see [AGENTS.md](AGENTS.md) and [.github/copilot-instructions.md](.github/copilot-instructions.md).

### 👥 User Roles
Fluxibri distinguishes three main personas:
- **Admins:** Infrastructure, operations, resources.
- **Devs:** Feature development, MCP integrations.
- **Endusers:** Subject matter experts using the UI / Chat for RAG without technical overhead.
[See User Roles Details](docs/4_explanation/USER_ROLES.md)
