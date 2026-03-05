---
title: "Documentation Sources of Truth"
summary: "Canonical map of documentation for the Fluxibri project."
updated: 2026-03-05
---

## 🗺️ Project Navigation

| Topic | Canonical File |
| :------- | :------- |
| **Agent Guidelines** | [AGENTS.md](../../AGENTS.md) |
| **Architecture** | [ARCHITECTURE.md](../../ARCHITECTURE.md) |
| **Developer Onboarding** | [DEVELOPER_QUICKSTART.md](../../DEVELOPER_QUICKSTART.md) |
| **Runtime Support** | [docs/3_reference/Supported_Runtimes.md](../3_reference/Supported_Runtimes.md) |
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

## 📦 Archival Policy

- Files older than 6 months that are superseded by new architecture must be moved to [docs/7_archive/](../7_archive/).
- Prefix archived files with the date of archival: `docs/7_archive/YYYY-MM-DD-filename.md`.
- Remove all references to archived files in active documentation.
