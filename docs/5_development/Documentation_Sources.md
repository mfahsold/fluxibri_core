---
title: "Documentation Sources of Truth"
summary: "Canonical map of documentation for the Fluxibri project."
updated: 2026-03-09
---

## 🗺️ Project Navigation

| Topic | Canonical File |
| :------- | :------- |
| **Agent Guidelines** | [AGENTS.md](../../AGENTS.md) |
| **Architecture** | [ARCHITECTURE.md](../../ARCHITECTURE.md) |
| **Developer Onboarding** | [DEVELOPER_QUICKSTART.md](../../DEVELOPER_QUICKSTART.md) |
| **Runtime Support** | [docs/3_reference/Supported_Runtimes.md](../3_reference/Supported_Runtimes.md) |
| **Runtime Narrative Owner** | [docs/3_reference/Supported_Runtimes.md](../3_reference/Supported_Runtimes.md) |
| **Cluster State (IPs, Nodes)** | [deploy/k3s/CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md) |
| **Global Config (Registry, Tiers)** | [deploy/k3s/config-global.yaml](../../deploy/k3s/config-global.yaml) |
| **Service Endpoints** | [docs/3_reference/Service_Endpoints.md](../3_reference/Service_Endpoints.md) |

## 🏗️ Infrastructure & Deployment

| Component | Canonical Location |
| :------- | :------- |
| **Deployment Guide** | [docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md](../2_how-to/deploy/CANONICAL_DEPLOYMENT.md) |
| **Resource Management** | [docs/4_explanation/architecture/RESOURCE_MANAGEMENT.md](../4_explanation/architecture/RESOURCE_MANAGEMENT.md) |
| **LLM Stack (llama-box)** | [deploy/k3s/llama-box/MIGRATION.md](../../deploy/k3s/llama-box/MIGRATION.md) |
| **Claude Local Integration** | [CLAUDE.md](../../CLAUDE.md) |
| **MCP Servers** | [AGENTS.md](../../AGENTS.md#mcp-servers---official-anthropic-open-source-updated-2026-01-06) |
| **GPU Setup** | [deploy/k3s/README.md](../../deploy/k3s/README.md#gpu-support) |

## 🧪 Development & Operations

| Task | Canonical Location |
| :------- | :------- |
| **LLM API Usage** | [docs/2_how-to/dev/LLM_API_USAGE.md](../2_how-to/dev/LLM_API_USAGE.md) |
| **Bare Metal Tuning** | [docs/2_how-to/ops/Bare_Metal_Optimization_Quick_Start.md](../2_how-to/ops/Bare_Metal_Optimization_Quick_Start.md) |
| **Hybrid Workflow** | [docs/2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md](../2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md) |
| **Validation Path (Local + Cluster)** | [DEVELOPER_QUICKSTART.md](../../DEVELOPER_QUICKSTART.md) |

## 📦 Archival Policy

**Archival Rules (DRY/KISS):**
- Files older than 6 months that are superseded by new architecture must be moved to [docs/7_archive/](../7_archive/).
- Prefix archived files with the date of archival: `docs/7_archive/YYYY-MM-DD-filename.md`.
- **CRITICAL:** Remove **ALL** references to archived files in active documentation paths (docs/2_how-to, docs/3_reference, docs/4_explanation).
- Active documentation must not require GitHub Actions workflows; GitHub-hosted CI is not part of the supported Fluxibri path. Prefer local-first validation and optional cluster-native automation references instead.

**Ownership & Maintenance (Canonical Paths):**
- **Runtime Narrative:** Owned by `Supported_Runtimes.md` + `ARCHITECTURE.md`. Single version across all deployment guides.
- **LLM Stack:** Owned by `LLM_Inference_Stack_Guide.md`. Architectural changes require updates in this file + AGENTS.md.
- **Deployment Commands:** Owned by `CANONICAL_DEPLOYMENT.md` + `Commands.md`. CLI syntax changes in both files.
- **No Duplication:** Use cross-references, not copies. Do not cite archive documents from active paths—point to active canonical instead.
