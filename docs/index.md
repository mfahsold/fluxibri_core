---
title: "Fluxibri Documentation Hub"
summary: "Official documentation and DX flow for Fluxibri"
updated: 2026-01-07
---

# Fluxibri Documentation Hub

Welcome to the official documentation for **Fluxibri**, the distributed, energy-aware AI platform.

## 🚀 Getting Started (DX Path)

### Quick Start (2 minutes)

```bash
# Automated onboarding + setup
bash scripts/dev-quickstart.sh

# Deploy to cluster
make -C deploy/k3s dev-deploy
```

### Full Onboarding Path

For manual setup or deeper understanding, follow this sequence:

1. **Onboard:** [Developer Onboarding](2_how-to/dev/Developer_Onboarding.md)
2. **Choose a deployment mode:** [Deployment Modes](2_how-to/deploy/Deployment_Modes.md) (local Docker, local K3s, remote cluster)
3. **Build images:** [Distributed Multi-Arch Build Guide](3_reference/Multi_Arch_Build_Complete_Reference.md)
4. **Deploy Exo:** [Exo Deployment Guide](2_how-to/deploy/Exo_Deployment_Guide.md) (includes kube-context guard + smoke tests)
5. **Validate:** `make -C deploy/k3s smoke-exo` or run [scripts/exo-smoke.sh](../scripts/exo-smoke.sh) directly

### DX Quick Commands (MCP + Registry)

```bash
# Validate registry endpoints (HTTP+HTTPS) with hints
make registry-smoke && make registry-status

# Build & push multi-arch MCP images to local registry
make build-mcp-all   # uses deploy/k3s/core/mcp-servers/build.hcl

# Deploy MCP servers and run health checks
make mcp-deploy
make -C deploy/k3s mcp-health   # or: make mcp-smoke
```

## 📖 Browse by Type

| Section | Description |
| :--- | :--- |
| **[Tutorials](1_tutorials/)** | **Learn by doing**. Step-by-step lessons for beginners. |
| **[How-To Guides](2_how-to/)** | **Solve problems**. Recipes for specific tasks (Deploy, Configure, Monitor). |
| **[Reference](3_reference/)** | **Look it up**. APIs, CLI commands, and configuration specs. |
| **[Explanation](4_explanation/)** | **Understand why**. Architecture, design choices, and concepts. |

## 🎯 Popular Guides

### Developers (DX flow)
- Build + Deploy: [Distributed Multi-Arch Build Guide](3_reference/Multi_Arch_Build_Complete_Reference.md)
- Exo rollout: [Exo Deployment Guide](2_how-to/deploy/Exo_Deployment_Guide.md)
- Deployment choices: [Deployment Modes](2_how-to/deploy/Deployment_Modes.md)
- Registry trust + distributed build: [Registry TLS & Distributed Multi-Arch Build Guide](2_how-to/deploy/Registry_TLS_Distributed_Build_Guide.md)


### Operators

- Security: [Security Hardening Guide](5_development/SECURITY_HARDENING_GUIDE.md)
- Production audit: [Production Readiness Audit](5_development/PRODUCTION_READINESS_AUDIT.md)
- Resource tuning: [Resource Management Audit](5_development/RESOURCE_MANAGEMENT_AUDIT.md)

## 🤝 For Contributors & Partners

- **[Development](5_development/)**: Contributing guidelines, testing, and architecture plans.
- **[Business & Strategy](6_business/)**: PRD, use cases, and legal information.

## 📦 Archives

- **[Archive](7_archive/)**: Historical reports and deprecated docs (including status snapshots; see docs/7_archive/status/).

## 🧭 Additional Navigation

- [CHANGELOG](../CHANGELOG.md)
- [AGENTS.md](../AGENTS.md) – contributor guidelines

Need something else? Use `rg <term> docs` in the repository or open an issue. Please mention `AGENTS.md` in PRs to confirm you followed the doc guidelines.
