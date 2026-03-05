---
title: "Fluxibri Core"
updated: 2026-02-11
---

# Fluxibri Core

**Sovereign, Sustainable, Distributed AI Infrastructure**

Fluxibri is a sustainable, local-first AI inference cluster optimized for multi-architecture environments (ARM64, AMD64).

## 🚀 The Red Thread (How to use this Repo)

To maintain a **Single Source of Truth (DRY)** and follow the project's "red thread," follow these steps:

1. **[SYSTEM_OVERVIEW.md](SYSTEM_OVERVIEW.md)**: **Start here.** Abstracted overview of both deployment modes (Local Docker vs. Cluster).
2. **[deploy/compose/README.md](deploy/compose/README.md)**: Quick start for local development (no Kubernetes needed).
3. **[DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md)**: Full cluster deployment (K3s, 8 nodes).
4. **[AGENTS.md](AGENTS.md)**: Canonical reference for architecture, workflows, and technical deep-dive.
5. **[CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md)**: Live node status and endpoints.

## 🌍 Vision

- **Sovereign AI**: Completely self-hosted, GDPR compliant.
- **Eternal Memory (Open Brain)**: Built-in multi-tenant RAG via PostgreSQL/pgvector and Python FastMCP.
- **Sustainable**: Carbon-aware scheduling with renewable energy tracking (Kepler).
- **Efficient**: Distributed inference using `llama.cpp` (RPC).
- **Unified Intelligence**: Seamlessly switch between local models and high-reasoning cloud models (Together AI) via LiteLLM and Open WebUI.

## 🚀 Quick Start

**Two deployment modes:**

### Local Development (Minimal - No Kubernetes)

```bash
# 1. Download model (550MB)
cd deploy/compose
mkdir -p models && cd models
wget https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/main/qwen2.5-0.5b-instruct-q8_0.gguf
cd ..

# 2. Start minimal stack (LiteLLM + llama.cpp)
docker compose up -d

# 3. Test
curl http://localhost:4000/health
```

📚 **See:** [deploy/compose/README.md](deploy/compose/README.md) for full local setup

### Cluster Deployment (Full Features - K3s)

```bash
# Setup kubeconfig (one-time)
ssh user@control-plane 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/<control-plane-ip>/g' > ~/.kube/config

# Deploy core stack
make -C deploy/k3s deploy-core
```

📚 **See:** [DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md) for cluster setup

For detailed agent setup (Copilot, Claude, Cursor), see [AGENTS.md](AGENTS.md).
