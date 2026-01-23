---
title: "Fluxibri Documentation Hub"
summary: "Official documentation - DRY/KISS principles"
updated: 2026-01-15
---

# Fluxibri Documentation Hub

Welcome to **Fluxibri** - the distributed, energy-aware AI platform.

## Quick Start

| Goal | Guide |
|------|-------|
| **New Developer** | [Developer Quickstart](../DEVELOPER_QUICKSTART.md) (5 min) |
| **Deploying Apps** | [Canonical Deployment Guide](2_how-to/deploy/CANONICAL_DEPLOYMENT.md) |
| **Full Setup** | [Environment Setup](2_how-to/dev/Environment_Setup.md) (15 min) |
| **AI Agents** | [AGENTS.md](../AGENTS.md) |
| **Operations** | [Cluster State](../deploy/k3s/CLUSTER_STATE.md) |
| **Quick Reference** | [DX Quick Reference](2_how-to/dev/DX_Quick_Reference.md) |

## Essential Commands

```bash
cd deploy/k3s
make validate        # Validate manifests
make health          # Comprehensive health check
make help            # All commands
```

## Documentation Structure

| Section | Purpose |
|---------|---------|
| **[Tutorials](1_tutorials/)** | Learn by doing - step-by-step lessons |
| **[How-To Guides](2_how-to/)** | Solve problems - task recipes |
| **[Reference](3_reference/)** | Look it up - APIs, CLI, config |
| **[Explanation](4_explanation/)** | Understand why - architecture, concepts |
| **[Development](5_development/)** | Contributing - testing, code standards |
| **[Business](6_business/)** | Strategy - PRD, use cases |

## Key Guides by Role

### Developers

- [Developer Quickstart](../DEVELOPER_QUICKSTART.md)
- [Build & Deploy](2_how-to/deploy/CANONICAL_DEPLOYMENT.md)
- [Multi-Arch Build](3_reference/Multi_Arch_Build_Complete_Reference.md)

### Operators

- [Operations Master Index](2_how-to/ops/README.md)
- [Cluster State](../deploy/k3s/CLUSTER_STATE.md)
- [Security Hardening](5_development/SECURITY_HARDENING_GUIDE.md)
- [Production Readiness](5_development/PRODUCTION_READINESS_AUDIT.md)

### Services

- [Service Quickstarts](2_how-to/deploy/SERVICE_QUICKSTARTS.md) (SearXNG, Open WebUI, ComfyUI)

### AI Agents

- [AGENTS.md](../AGENTS.md) - Complete architecture & workflows
- [DX Quick Reference](2_how-to/dev/DX_Quick_Reference.md) - Copy-paste commands

## Need Help?

- Run `make help` for all available commands
- Run `make cluster-doctor` for health diagnostics
- Historical docs archived on branch: `archive/docs-7_archive-2026-01`
