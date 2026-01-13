---
title: "Fluxibri Documentation Hub"
summary: "Official documentation following DRY/KISS/SOTA principles (Diátaxis framework)"
updated: 2026-01-09
---

# Fluxibri Documentation Hub

Welcome to **Fluxibri** - the distributed, energy-aware AI platform.

## 🎯 Canonical Sources (Single Source of Truth)

| Purpose | Document | Status |
|---------|----------|--------|
| **🤖 Agent Guidelines** | [AGENTS.md](../AGENTS.md) | ✅ Complete |
| **⚡ Developer Quick Ref** | [DX_Quick_Reference.md](2_how-to/dev/DX_Quick_Reference.md) | ✅ Complete |
| **🏗️ Build & Deploy** | [BUILD_AND_DEPLOY.md](2_how-to/BUILD_AND_DEPLOY.md) | ✅ NEW (2026-01-09) |
| **� Cluster Operations** | [Cluster_Operations_Runbook.md](2_how-to/Cluster_Operations_Runbook.md) | ✅ NEW (2026-01-09) |
| **�👤 Developer Onboarding** | [Developer_Onboarding.md](2_how-to/dev/Developer_Onboarding.md) | ✅ Updated |
| **🚀 Quick Wins Roadmap** | [Low_Hanging_Fruits_Analysis_2026.md](3_reference/Low_Hanging_Fruits_Analysis_2026.md) | ✅ Updated |
| **📡 MCP Deployment** | [MCP_SOTA_Open_Source_Deployment.md](2_how-to/setup/MCP_SOTA_Open_Source_Deployment.md) | ✅ Complete |
| **🗄️ MCP Postgres** | [MCP_POSTGRES_SERVER_DEPLOYMENT.md](3_reference/MCP_POSTGRES_SERVER_DEPLOYMENT.md) | ✅ NEW (2026-01-09) |

> **For AI Agents (Copilot, Claude, Cursor):** Start with [AGENTS.md](../AGENTS.md) for complete architecture and workflows — for immediate agent setup see `COPILOT_INSTRUCTIONS.md` and `CLAUDE_INSTRUCTIONS.md` (root quickrefs).

> **For New Developers:** Start with [Developer_Onboarding.md](2_how-to/dev/Developer_Onboarding.md) (15-minute setup)

## 🚀 Getting Started

### Quick Start (Copy-Paste)

```bash
# 1. Configure kubectl (one-time)
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

# 2. Verify cluster access
kubectl get nodes  # 8 nodes Ready

# 3. Deploy services
kubectl apply -k deploy/k3s/core/
```

**Next:** See [BUILD_AND_DEPLOY.md](2_how-to/BUILD_AND_DEPLOY.md) for complete workflows.

## 🚀 Common Tasks

### Automated onboarding + setup

```bash
bash scripts/dev-quickstart.sh
```

### Deploy to cluster

```bash
make -C deploy/k3s dev-deploy
```

### Full Learning Path (Diátaxis Framework)

1. **[Tutorials](1_tutorials/)** - Learn by doing (step-by-step lessons for beginners)
2. **[How-To Guides](2_how-to/)** - Solve problems (recipes for specific tasks)
3. **[Reference](3_reference/)** - Look it up (APIs, CLI commands, config specs)
4. **[Explanation](4_explanation/)** - Understand why (architecture, design choices)

### Essential Guides for Your Role

**🤖 AI Agent / LLM:**
- Start with: [AGENTS.md](../AGENTS.md) (canonical architecture)
- Copy-paste commands: [DX_Quick_Reference.md](2_how-to/dev/DX_Quick_Reference.md)
- GPU deployment: [GPU_INFERENCE_DEPLOYMENT.md](2_how-to/deploy/GPU_INFERENCE_DEPLOYMENT.md)

**👨‍💻 Human Developer:**
- Onboarding: [Developer Onboarding](2_how-to/dev/Developer_Onboarding.md)
- Build multi-arch: [Registry TLS & Distributed Build Guide](2_how-to/deploy/Registry_TLS_Distributed_Build_Guide.md)
- Deploy Exo: [Exo Deployment Guide](2_how-to/deploy/Exo_Deployment_Guide.md)

**🧑‍💼 Operator:**
- Security: [Security Hardening Guide](5_development/SECURITY_HARDENING_GUIDE.md)
- Production ready?: [Production Readiness Audit](5_development/PRODUCTION_READINESS_AUDIT.md)
- Resource tuning: [Resource Management Audit](5_development/RESOURCE_MANAGEMENT_AUDIT.md)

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
