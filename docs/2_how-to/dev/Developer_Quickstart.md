---
title: "Developer Quickstart"
summary: "Quick reference pointing to canonical quickstart guides"
updated: 2026-01-20
redirect: ../../DEVELOPER_QUICKSTART.md
---

# Developer Quickstart

**Canonical Guide:** See [DEVELOPER_QUICKSTART.md](../../DEVELOPER_QUICKSTART.md) for the comprehensive quickstart.

---

## Quick Reference Hub

| Guide | Purpose |
|-------|---------|
| [DEVELOPER_QUICKSTART.md](../../DEVELOPER_QUICKSTART.md) | **Canonical** - Full setup + unified deploy |
| [CLI Quickstart](../guides/CLI_Quickstart.md) | `fluxibri` CLI commands |
| [Day-1 Deployment SOP](../../1_tutorials/Day1_Deployment_SOP.md) | Fresh cluster setup checklist |
| [Distributed Cluster Quickstart](../guides/Distributed_Cluster_Quickstart.md) | Multi-node setup |

---

## TL;DR - Deploy Any Service

```bash
# The canonical way (auto-detects registry)
./scripts/deploy.sh <service> [variant]

# Examples:
./scripts/deploy.sh birefnet cpu      # Build + push BiRefNet
./scripts/deploy.sh llama-cpp         # Build + push llama.cpp
./scripts/deploy.sh montage-ai        # Build + push + deploy
```

---

## Environment Setup

```bash
# Check build environment
make dev-check

# Setup if needed
make dev-setup
```

---

## Further Reading

- [Developer Onboarding](Developer_Onboarding.md) - Complete setup guide
- [DX Quick Reference](DX_Quick_Reference.md) - All make commands
- [Service Endpoints](../../3_reference/Service_Endpoints.md) - Registry, API endpoints
