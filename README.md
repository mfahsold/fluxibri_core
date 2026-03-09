---
title: "Fluxibri Core"
updated: 2026-03-07
---

## Fluxibri Core

### Sovereign, Sustainable, Distributed AI Infrastructure

Fluxibri is a sustainable, local-first AI platform that centers around **Open WebUI** as the primary end-user interface and **Cognee GraphRAG** as the bulletproof, multi-tenant memory engine. Optimized for ARM64, AMD64, and heterogeneous edge hardware.

## 🚀 The Red Thread (How to use this Repo)

To maintain a **Single Source of Truth (DRY)** and follow the project's "red thread," follow these steps:

1. **[SYSTEM_OVERVIEW.md](SYSTEM_OVERVIEW.md)**: **Start here.** Abstracted overview of both deployment modes (Local Docker vs. Cluster).
2. **[COGNEE_IMPLEMENTATION_STATUS.md](COGNEE_IMPLEMENTATION_STATUS.md)**: **Current deployment status** — Cognee GraphRAG fully deployed with multi-user isolation.
3. **[deploy/compose/README.md](deploy/compose/README.md)**: Quick start for local development (no Kubernetes needed).
4. **[DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md)**: Full cluster deployment (K3s, 8 nodes).
5. **[AGENTS.md](AGENTS.md)**: Canonical reference for architecture, workflows, and technical deep-dive.
6. **[CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md)**: Live node status and endpoints (K3s cluster mode).

**🆕 NEW (2026-03-06):** Cognee GraphRAG deployed with multi-user isolation and interactive graph visualization. See: [Cognee Persona Validation Guide](docs/2_how-to/integrate/Cognee_Persona_Validation.md).

## 🌍 Vision

- **Unified End-User Experience**: **Open WebUI** serves as the single, polished entry point for all users.
- **Eternal Memory & Sovereign AI**: **Cognee GraphRAG** combines vector search + knowledge graphs with dataset-level access control, ensuring GDPR compliance and complete multi-tenant isolation.
- **Sustainable & Efficient**: Carbon-aware scheduling (Kepler) and distributed inference (`llama.cpp` RPC) maximize hardware utilization.
- **Hybrid Intelligence**: Seamlessly switch between local models and high-reasoning cloud models via LiteLLM directly in Open WebUI.

## 🚀 Quick Start

**Two deployment modes — pick your level:**

### Option 1: Local Development (Minimal - Docker, No Kubernetes)

```bash
cd deploy/compose
docker compose --profile ui --profile cognee up -d

# Verify health
docker compose ps
curl http://localhost:8000/health  # Cognee MCP

# Access services
Open WebUI:       http://localhost:3000
Graph Visualizer: http://localhost:8001
```

**Status:** ✅ Cognee integrated with multi-user mode, graph visualization, and persistent memory.

**Docs:** [Cognee Persona Validation](docs/2_how-to/integrate/Cognee_Persona_Validation.md) | [MCP Integration](docs/2_how-to/integrate/MCP_User_Context_Integration.md) | [Ingest Pipeline Monitoring](docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md) | [Local Setup](deploy/compose/README.md)

### Option 2: Cluster Deployment (Full Features - K3s, 7 Nodes)

```bash
# Setup kubeconfig (one-time, use the current control-plane mapping from
# deploy/k3s/config-global.yaml / deploy/k3s/CLUSTER_STATE.md)
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

# Verify and reconcile the canonical cluster baseline first
make -C deploy/k3s reconcile-config

# Deploy core stack
make -C deploy/k3s deploy-core
```

📚 **See:** [DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md) for cluster setup and [deploy/k3s/CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md) for the live node map

**For agent setup** (GitHub Copilot, Claude CLI, Cline), see [AGENTS.md](AGENTS.md) and [.github/copilot-instructions.md](.github/copilot-instructions.md).

### 👨‍💻 Quick-Start by Persona

| Persona | Entry Point | Key Feature |
| :--- | :--- | :--- |
| **Admin** | [README.md](README.md) | Cluster Topology & Fleet status |
| **Dev** | [DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md) | [Ingestion CLI](docs/2_how-to/ingestion/DEVELOPER_INGESTION.md) & API |
| **Enduser** | [UI Feature Guide](docs/1_tutorials/UI_Feature_Guide.md) | Document Analysis & Web Search |

---

## 🏗️ Technical Highlights (January 2026)
- **UI Persistence**: Shadow Asset Pattern ensures UX customizations survive container restarts.
- **Inference**: Multi-tier `llama.cpp` fleet (Eco, Performance, Distributed).
- **Ingestion**: Unified Docling + Cognee GraphRAG pipeline with real-time feedback.
