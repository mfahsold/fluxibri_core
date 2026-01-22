---
title: "Fluxibri Core"
updated: 2026-01-22
---

# Fluxibri Core

**Sovereign, Sustainable, Distributed AI Infrastructure**

Fluxibri is a sustainable, local-first AI inference cluster optimized for multi-architecture environments (ARM64, AMD64).

## 🌍 Vision

- **Sovereign AI**: Completely self-hosted, GDPR compliant.
- **Sustainable**: Carbon-aware scheduling with renewable energy tracking (Kepler).
- **Efficient**: Distributed inference using \`llama.cpp\` (RPC).

## 📖 Essential Documentation

To maintain a **Single Source of Truth (DRY)**, please refer to:

- **[AGENTS.md](AGENTS.md)**: **Read this first.** Canonical reference for architecture, workflows, and SOTA patterns.
- **[Developer One-Stop Guide](docs/2_how-to/dev/Developer_One_Stop_Guide.md)**: The only guide you need for building, deploying, and debugging.
- **[CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md)**: Live node status, IPs, and endpoints.

## 🚀 Quick Start

\`\`\`bash
# Automated onboarding
bash scripts/bootstrap/quickstart.sh

# Deploy core stack
make -C deploy/k3s deploy-core
\`\`\`

For detailed agent setup (Copilot, Claude, Cursor), see the specific instructions in [AGENTS.md](AGENTS.md).
