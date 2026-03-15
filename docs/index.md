---
title: "Fluxibri Documentation Hub"
summary: "Official documentation - DRY/KISS principles"
updated: 2026-03-15
---

# Fluxibri Documentation Hub

Welcome to **Fluxibri** - the distributed, energy-aware AI platform.

## Quick Start

| Goal | Guide |
|------|-------|
| **New Developer** | [Developer Quickstart](../DEVELOPER_QUICKSTART.md) (5 min) |
| **Deploying Apps** | [Canonical Deployment Guide](2_how-to/deploy/CANONICAL_DEPLOYMENT.md) |
| **Hardware Integration** | [Hardware Setup](2_how-to/deploy/hardware/README.md) |
| **CLI Reference** | [CLI Reference](3_reference/Commands.md) |
| **Hybrid Laptop** | [Hybrid Laptop Workflow](2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md) |
| **AI Agents** | [AGENTS.md](../AGENTS.md) |
| **Operations** | [Cluster State](../deploy/k3s/CLUSTER_STATE.md) |

## Essential Commands

```bash
fluxibri deployment deploy <service>  # Build and deploy
fluxibri cluster services  # List external URLs
fluxibri cluster status    # Health summary
fluxibri energy set eco    # Power saving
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
- [Multi-Arch Build](3_reference/Cross_Platform_Build_Guide.md)

### Operators

- [Operations Master Index](2_how-to/ops/README.md)
- [Cluster State](../deploy/k3s/CLUSTER_STATE.md)
- [K3s Hardening Guide](3_reference/K3S_HARDENING_GUIDE.md)
- [P0 Infrastructure Hardening](5_development/roadmap/P0_Infrastructure_Hardening.md)
- [Project Definition of Done](5_development/Project_Definition_of_Done.md)

### Services

- [Service Quickstarts](2_how-to/deploy/SERVICE_QUICKSTARTS.md) (SearXNG, Open WebUI, ComfyUI)

### AI Agents

- [AGENTS.md](../AGENTS.md) - Complete architecture & workflows

## Need Help?

- Run `make help` for all available commands
- Run `make cluster-doctor` for health diagnostics
- Historical docs are available in [docs/7_archive/](7_archive/).
