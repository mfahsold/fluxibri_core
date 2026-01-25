---
title: "Fluxibri Documentation Hub (Redirect)"
summary: "Redirect to canonical Docs Hub at docs/index.md"
updated: 2026-01-09
redirect: index.md
---

## Fluxibri Documentation Hub

This page has moved to the canonical documentation hub: [Docs Hub](index.md).

The navigation and full content live in `docs/index.md`. Historical versions were archived during the consolidation and are available via the [Archive Index](7_archive/README.md). If you rely on a particular link that no longer exists here, open an issue so we can restore or provide a targeted redirect.

## ⚡ Quick Navigation by Use Case

### "I'm Starting Fresh"

- **[Quickstart (5 min)](1_tutorials/quickstart_tldr.md)** - Get cluster running today
- **[Environment Setup](2_how-to/dev/Environment_Setup.md)** - Step-by-step deployment
- **[DX Quick Reference](2_how-to/dev/DX_Quick_Reference.md)** - Developer workflow patterns

### "Something's Broken"

- **[Operations Master Index](2_how-to/ops/README.md)** - Find your error (cluster, DNS, SSH, services)
- [SSH Quick Reference](2_how-to/ops/SSH_Troubleshooting_Quick_Reference.md) - Node access & debugging
- [Cluster Health Check Guide](2_how-to/ops/HEALTH_CHECK_GUIDE.md) - Verify cluster state

### "I Need to Deploy Something"

- **[Canonical Deployment Guide](2_how-to/deploy/CANONICAL_DEPLOYMENT.md)** - Build, Push, Deploy (One script)
- **Montage-AI clean deploy:** `deploy/k3s/build-and-push.sh` → `deploy/k3s/deploy.sh dev`
- **[Montage-AI DEV Slim Runbook](2_how-to/deploy/dev-slim.md)** - Minimal DEV overlay
- **[Montage-AI Preview SLO Runbook](2_how-to/deploy/montage-preview-slo.md)** - Verification steps
- **[Traefik Ingress Quick Start](2_how-to/networking/Traefik_Ingress_Quick_Start.md)** - Expose services (30-second fix)
- **[Container Registry Guide](2_how-to/setup/Private_Registry_Configuration.md)** - Push/pull images

### "I Need Energy Monitoring"

- **[PV Energy Integration](2_how-to/ops/PV_Energy_Integration_Rollout.md)** - Solar power + battery tracking
- **[Kepler Setup](2_how-to/ops/Kepler_Energy_Monitoring_Guide.md)** - Per-pod power metrics
- **[Energy Reports](2_how-to/ops/Energy_Reports_and_Dashboards.md)** - Build power dashboards

### "I'm Investigating Performance"

- **[Metrics & Monitoring](2_how-to/ops/Metrics_Monitoring_Quick_Start.md)** - Prometheus/Grafana setup
- **[Resource Limits](2_how-to/ops/Resource_Limits_and_Quotas.md)** - CPU/memory allocation
- **[Performance Baseline](3_reference/PERFORMANCE_BASELINE.md)** - Expected metrics

---

## 📚 Diátaxis Documentation Structure

We organize docs into **6 types** for clarity:

### 1️⃣ Tutorials

**Learning-oriented** – Get started with step-by-step guides.

- [Quickstart (TL;DR)](1_tutorials/quickstart_tldr.md)
- [Complete First-Time Setup](1_tutorials/Complete_Setup_Guide.md) → [Environment Setup](2_how-to/dev/Environment_Setup.md)
- [Multi-Node Cluster Setup](1_tutorials/Multi_Node_Setup.md)

### 2️⃣ How-To Guides

**Problem-oriented** – Solve specific tasks. Organized by topic:

#### Networking & Ingress

- [Traefik Ingress Quick Start](2_how-to/networking/Traefik_Ingress_Quick_Start.md) ⭐ Copy-paste templates

#### Deployment & Build (Canonical)

- [Canonical Deployment Guide](2_how-to/deploy/CANONICAL_DEPLOYMENT.md) ⭐ Unified build/deploy script
- [Montage-AI DEV Slim Runbook](2_how-to/deploy/dev-slim.md)
- [Montage-AI Preview SLO Runbook](2_how-to/deploy/montage-preview-slo.md)
- [Service Quickstarts](2_how-to/deploy/SERVICE_QUICKSTARTS.md) (SearXNG, Open WebUI, ComfyUI, etc.)

#### Setup & Configuration

- [Private Registry Authentication](2_how-to/setup/Private_Registry_Configuration.md) ⭐ Push/pull guide
- [DNS Configuration Guide](2_how-to/setup/DNS_Configuration_Guide.md)
- [TLS Certificate Management](2_how-to/setup/TLS_Certificate_Management.md)

#### Operations & Troubleshooting

- **[🔴 MASTER: Operations Master Index](2_how-to/ops/README.md)** ← Start here for ops questions
- [SSH Access Troubleshooting](2_how-to/ops/SSH_Troubleshooting_Quick_Reference.md) ⭐ Quick fixes
- [Cluster Health Check Guide](2_how-to/ops/HEALTH_CHECK_GUIDE.md)
- [PV Energy Rollout](2_how-to/ops/PV_Energy_Integration_Rollout.md) ⭐ Solar integration
- [Kepler Monitoring](2_how-to/ops/Kepler_Energy_Monitoring_Guide.md)
- [Metrics & Alerts](2_how-to/ops/Metrics_Monitoring_Quick_Start.md)

#### Development & Contribution

- [Developer Experience (DX) Guide](2_how-to/dev/DX_Quick_Reference.md)
- [Building Multi-Arch Images](2_how-to/dev/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md)
- [Git Workflow](2_how-to/dev/Git_Workflow_Reference.md)

### 3️⃣ Reference

**Information-oriented** – Lookup technical specs.


- [CLI Commands](3_reference/cli/kubectl_Cheatsheet.md)
- [Configuration Options](3_reference/configuration/Config_Reference.md)
- [Performance Baseline](3_reference/PERFORMANCE_BASELINE.md)
- [Kubernetes Labels & Annotations](3_reference/K8s_Labels_Reference.md)
- **[LLM Inference Stack Guide](3_reference/LLM_Inference_Stack_Guide.md)** ⭐ llama.cpp distributed RPC setup

### 4️⃣ Explanation

**Understanding-oriented** – Learn concepts & architecture.

- [Architecture Overview](../ARCHITECTURE.md)
- [Energy Efficiency Strategy](4_explanation/Energy_Efficiency_Design.md)
- [Why Local-First Inference?](4_explanation/Why_Local_First.md)
- [Security & Privacy Model](4_explanation/Security_Model.md)

---

## 🛠️ Project Context

### 5️⃣ Development

**For contributors**: How we build, test, and maintain Fluxibri.

- [Documentation Sources](5_development/Documentation_Sources.md) ← Canonical sources
- [Contributing Guide](5_development/Contributing.md)
- [Testing Strategy](5_development/Testing_Strategy.md)
- [Architecture Decision Records (ADRs)](5_development/ADRs/)

### 6️⃣ Business & Strategy

**Strategic docs**: Product vision, compliance, and public documentation.

- [Product Requirements Document](6_business/Product_Requirements_Document.md)
- [Technical Specifications](6_business/PRD_Appendix_Technical_Specifications.md)
- [AGPL Compliance](6_business/compliance/AGPL_Compliance_Primer.md)

### 7️⃣ Archive

**Historical**: Dated status docs, deprecated content.

- See [Archive Index](7_archive/README.md) for what's old

---

## 🎯 Common Tasks Matrix

| Task | Where to Go |
| ---- | ----------- |
| **Expose a service** | [Traefik Quick Start](2_how-to/networking/Traefik_Ingress_Quick_Start.md) |
| **Debug SSH issues** | [SSH Troubleshooting](2_how-to/ops/SSH_Troubleshooting_Quick_Reference.md) |
| **Check cluster health** | [K3s Health Check](2_how-to/ops/HEALTH_CHECK_GUIDE.md) or [Ops Runbook](2_how-to/ops/README.md) |
| **Push container image** | [Registry Guide](2_how-to/setup/Private_Registry_Configuration.md) |
| **Monitor energy usage** | [PV Integration](2_how-to/ops/PV_Energy_Integration_Rollout.md) |
| **Build multi-arch images** | [Buildkit Guide](2_how-to/dev/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md) |
| **Understand architecture** | [Architecture](../ARCHITECTURE.md) |
| **Find command syntax** | [kubectl Cheatsheet](3_reference/cli/kubectl_Cheatsheet.md) |

---

## 📖 How to Use This Hub

1. **Lost or confused?** → Use "Quick Navigation by Use Case" (top of page)
2. **Know what you need?** → Scan "Common Tasks Matrix" or browse by Diátaxis section
3. **Looking for reference?** → Jump to Reference section
4. **Want to understand why?** → Read Explanation section
5. **Need deep setup steps?** → Follow a Tutorial

---

## 🔍 Search Tips

- **For operations issues:** Start at [Cluster Operations Runbook](2_how-to/ops/README.md)
- **For networking:** Try [Traefik Quick Start](2_how-to/networking/Traefik_Ingress_Quick_Start.md)
- **For energy:** Look in [PV Integration](2_how-to/ops/PV_Energy_Integration_Rollout.md)
- **For quick answers:** Check [Quick References](3_reference/) or [DX Guide](2_how-to/dev/DX_Quick_Reference.md)
- **For old/archived docs:** See [7_archive/](7_archive/)

---

## 📋 Documentation Maintenance

**Last updated:** 2026-01-08
**Canonical sources:** See [Documentation Sources](5_development/Documentation_Sources.md)
**Found an error?** File an issue or PR with fixes.
**Have a guide to add?** Place it in the appropriate section and link here.

---

## 🗂️ Site Map

```text
docs/
├── README.md (← YOU ARE HERE - Navigation Hub)
├── 1_tutorials/ (Getting started)
├── 2_how-to/ (Problem solving)
│   ├── networking/ (Ingress, DNS, TLS)
│   ├── setup/ (Registry, config, certs)
│   ├── ops/ (README.md ← Master index)
│   └── dev/ (Dev workflows)
├── 3_reference/ (Specs & lookup)
├── 4_explanation/ (Concepts & why)
├── 5_development/ (For contributors)
├── 6_business/ (Strategy & legal)
└── 7_archive/ (Historical docs)
```

---

**Next steps:** Bookmark this page. If you can't find something within 2 minutes, [file an issue](https://github.com/<user>/fluxibri_core/issues/new) – we'll add it!
