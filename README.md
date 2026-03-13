---
title: "Fluxibri Core"
updated: 2026-03-12
---

## Fluxibri Core

### Sovereign, Sustainable, Distributed AI Infrastructure

Fluxibri is a sustainable, local-first AI platform. **Open WebUI** is the primary end-user interface; **Cognee GraphRAG** provides bulletproof, multi-tenant memory. Optimized for ARM64, AMD64, and heterogeneous edge hardware.

## 🚀 The Red Thread (How to use this Repo)

| Step | What | Why |
| :--- | :--- | :--- |
| 1 | **[AGENTS.md](AGENTS.md)** | Architecture, philosophy, DRY/KISS/SOTA rules |
| 2 | **[DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md)** | Build, deploy, debug |
| 3 | **[deploy/k3s/CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md)** | Live node map and service endpoints |
| 4 | **[deploy/compose/README.md](deploy/compose/README.md)** | Local Docker development (no Kubernetes) |

## 🌍 Vision

- **Unified UX**: Open WebUI as the single, polished entry point.
- **Eternal Memory**: Cognee GraphRAG — vector + knowledge graph with multi-tenant dataset isolation (GDPR).
- **Sustainable**: Carbon-aware scheduling (Kepler) + distributed inference (`llama.cpp` RPC).
- **Hybrid Intelligence**: Switch between local models and cloud-hosted reasoning via LiteLLM.

## 🚀 Quick Start

### Option 1: Local Development (Docker Compose)

```bash
cd deploy/compose
docker compose --profile ui --profile cognee up -d

# Verify
docker compose ps
curl http://localhost:8000/health  # Cognee MCP

# Access
# Open WebUI: http://localhost:3000
```

### Option 2: Cluster Deployment (K3s, 7 Nodes)

```bash
# Setup kubeconfig (once — resolve IP from deploy/k3s/CLUSTER_STATE.md)
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

# Reconcile baseline then deploy
make -C deploy/k3s reconcile-config
make -C deploy/k3s deploy-core
make -C deploy/k3s deploy-cognee    # Cognee GraphRAG + ingest pipeline
```

📚 See [DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md) for full cluster setup.

**For AI agent setup** (GitHub Copilot, Claude CLI, Cline): [AGENTS.md](AGENTS.md) and [.github/copilot-instructions.md](.github/copilot-instructions.md).

### 👨‍💻 Quick-Start by Persona

| Persona | Entry Point | Key Feature |
| :--- | :--- | :--- |
| **Admin** | [CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md) | Node topology, fleet status |
| **Dev** | [DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md) | Build, deploy, debug |
| **Enduser** | [UI Feature Guide](docs/1_tutorials/UI_Feature_Guide.md) | Chat, memory, search |

---

## 🏗️ Technical Highlights (March 2026)

- **Memory**: Cognee GraphRAG with multi-user isolation deployed and running.
- **Inference**: Multi-tier `llama.cpp` fleet — Eco (0.5B), Performance (2B-VL), Distributed (32B).
- **UI**: Open WebUI v0.8.10 with shadow-mounted custom JS/CSS and a live status dock for ingest + connectivity cues.
- **Search**: SearXNG (privacy-preserving) integrated via MCP.
- **Agents**: OpenManus agent on cluster; MCP servers for filesystem, search, fetch, SQLite.
- **Connectivity**: `perf` tier currently relies on a warm-pod policy because the legacy KEDA trigger metrics are absent in the live LiteLLM-first path.
