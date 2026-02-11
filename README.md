---
title: "Fluxibri Core"
updated: 2026-02-11
---

# Fluxibri Core

**Sovereign, Sustainable, Distributed AI Infrastructure**

Fluxibri is a sustainable, local-first AI inference cluster optimized for multi-architecture environments (ARM64, AMD64).

## 🚀 The Red Thread (How to use this Repo)

To maintain a **Single Source of Truth (DRY)** and follow the project's "red thread," follow these steps:

1. **[AGENTS.md](AGENTS.md)**: **Read this first.** Canonical reference for architecture, workflows, and Claude CLI switching logic.
2. **[DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md)**: Your primary entry point for the "Hands-on" experience.
3. **[CANONICAL_DEPLOYMENT.md](docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md)**: Standard for deploying services.
4. **[CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md)**: Live node status and endpoints.

## 🌍 Vision

- **Sovereign AI**: Completely self-hosted, GDPR compliant.
- **Sustainable**: Carbon-aware scheduling with renewable energy tracking (Kepler).
- **Efficient**: Distributed inference using `llama.cpp` (RPC).
- **Unified Intelligence**: Seamlessly switch between local models and high-reasoning cloud models (Together AI) via the Claude CLI.

## 🚀 Quick Start

```bash
# Automated onboarding (Setup local environment & fluxibri CLI)
bash scripts/bootstrap/quickstart.sh

# Deploy core stack (Networking, Storage, Monitoring)
make -C deploy/k3s deploy-core
```

For detailed agent setup (Copilot, Claude, Cursor), see the specific instructions in [AGENTS.md](AGENTS.md).
