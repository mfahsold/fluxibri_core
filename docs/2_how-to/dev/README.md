---
title: "Developer Workflow Hub"
summary: "Entry point for all development documentation - fast access to setup, patterns, workflows"
updated: 2026-01-08
---

# Developer Workflow Hub

**Purpose:** Single entry point for all developer documentation in Fluxibri.

---

## 🎯 What Do You Need?

**Choose your path:**

| Scenario | Next Step |
| --- | --- |
| **First time setting up?** | → [Developer Onboarding](Developer_Onboarding.md) (30 min) |
| **Local dev (K3s + Registry)?** | → [Local Development Cheat Sheet](Local_Development_Cheat_Sheet.md) (1 page, copy-paste) |
| **Need quick commands?** | → [DX Quick Reference](DX_Quick_Reference.md) (copy-paste ready) |
| **Using LLM inference?** | → [LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md) (llama.cpp/llama-box, OpenAI-compatible API) |
| **Working on laptop with full cluster?** | → [Hybrid Laptop Workflow](HYBRID_LAPTOP_WORKFLOW.md) |
| **Understanding architecture?** | → [AGENTS.md](../../../AGENTS.md) (cluster state) |
| **Building & deploying?** | → [Build & Deploy Guide](../build/README.md) |

---

## 📚 Documentation Structure

### 🚀 Quick Start (First Time)

1. **[Developer Onboarding](Developer_Onboarding.md)** — End-to-end setup guide
   - Cluster access (kubeconfig)
   - Registry trust (TLS CA)
   - Distributed BuildKit
   - First deployment

2. **[Local Development Cheat Sheet](Local_Development_Cheat_Sheet.md)** — 1-page reference for local dev
   - K3s + local registry setup (copy-paste)
   - Build → push → deploy workflow
   - Health checks & troubleshooting
   - Pre-commit checklist

3. **[DX Quick Reference](DX_Quick_Reference.md)** — Fast command patterns
   - Kubectl access (one-liner)
   - Deploy to cluster (declarative)
   - Build multi-arch images
   - Monitor & debug

### 🔧 Development Patterns

3. **[Hybrid Laptop Workflow](HYBRID_LAPTOP_WORKFLOW.md)** — Local + cluster development
   - VS Code Remote-SSH patterns
   - GitHub Copilot integration
   - Local testing with kubectl
   - Multi-node debugging

### 🏗️ Architecture & Best Practices

4. **[AGENTS.md](../../../AGENTS.md)** — Canonical architecture reference
   - Cluster topology (8 nodes)
   - Service endpoints
   - DRY/KISS/SOTA principles
   - MCP server integration

5. **[Build & Deploy Guide](../build/README.md)** — Multi-arch builds
   - Distributed BuildKit setup
   - Registry configuration
   - Troubleshooting

---

## 🎓 Learning Path (Recommended Order)

### For New Developers

1. **Read:** [Developer Onboarding](Developer_Onboarding.md) (30 min)
2. **Quick Setup:** [Local Development Cheat Sheet](Local_Development_Cheat_Sheet.md) (5 min, copy-paste)
3. **Try:** [DX Quick Reference](DX_Quick_Reference.md) one-liners (10 min)
4. **Build:** Follow [Build & Deploy Guide](../build/README.md) (15 min)
5. **Deploy:** Test your first deployment (10 min)
6. **Explore:** [AGENTS.md](../../../AGENTS.md) for architecture (optional)

### For Experienced Developers

1. **Scan:** [DX Quick Reference](DX_Quick_Reference.md) (5 min)
2. **Check:** [Developer Onboarding](Developer_Onboarding.md) for cluster specifics (10 min)
3. **Adapt:** [Hybrid Laptop Workflow](HYBRID_LAPTOP_WORKFLOW.md) for your setup (10 min)

---

## 🔗 Related Documentation

### Setup Guides

- [Registry TLS Setup](../setup/Registry_TLS_Complete_Setup.md)
- [MCP Servers Deployment](../setup/MCP_SOTA_Open_Source_Deployment.md)
- [VS Code Settings Sync](../setup/VSCode_GitHub_SettingsSync_Guide.md)

### Reference

- [Config Global](../../../deploy/k3s/config-global.yaml) — Cluster configuration
- [Cluster State](../../../deploy/k3s/CLUSTER_STATE.md) — Node IPs, services
- [Makefile](../../../deploy/k3s/Makefile) — Deployment automation

### Troubleshooting

- [Build & Deploy Guide Troubleshooting](../build/Distributed_Build_Deploy_Guide.md#troubleshooting)
- [DX Quick Reference Common Issues](DX_Quick_Reference.md#common-tasks-cheat-sheet)

---

## 🤖 For AI Agents

This README is the **single entry point** for developer workflows. Key points:

- **DRY Principle:** All docs link to canonical sources (DX_Quick_Reference, AGENTS.md)
- **Fast Access:** Decision trees guide users to correct doc in <30s
- **Onboarding:** Developer_Onboarding.md is the only step-by-step guide
- **Commands:** DX_Quick_Reference.md has all copy-paste patterns
- **Architecture:** AGENTS.md is the single source of truth

---

## 📝 Feedback & Updates

- **Documentation Issues:** Link to GitHub issues in commits/PRs
- **DX Improvements:** Propose changes to this hub via pull request
- **Missing Content:** Check [AGENTS.md](../../../AGENTS.md) first, then ask

---

**Last Updated:** 2026-01-20 (Added Local Development Cheat Sheet)
**Maintainer:** Fluxibri Core Team
**Status:** ✅ Production-ready
