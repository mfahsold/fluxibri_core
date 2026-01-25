---
title: "Environment Setup"
summary: "Setting up your workstation for Fluxibri development"
updated: 2026-01-23
---

## Fluxibri Environment Setup

> [!IMPORTANT]
> This document has been **consolidated** into the main [DEVELOPER_QUICKSTART.md](../../../DEVELOPER_QUICKSTART.md).
> Please use the Quickstart guide as the single source of truth for workstation setup and prerequisites.

## Moved Content

The following sections are now in [DEVELOPER_QUICKSTART.md](../../../DEVELOPER_QUICKSTART.md):

- **Prerequisites & Tool Installation**
- **Kubeconfig Retrieval**
- **Registry Trust & buildkitd configuration**
- **Multi-Arch Builder Setup (`fluxibri`)**

---
Updated: 2026-01-23

## 3.5) Cluster Harmonization (Automated)

**Status:** ✅ Complete - All 8 nodes fully harmonized

The cluster maintains consistent configuration across all nodes through automated harmonization:

- **Passwordless SSH:** Shared SSH keys distributed to all nodes
- **Passwordless Sudo:** NOPASSWD sudo for all users (automation-friendly)
- **Baseline Packages:** Identical system packages on all nodes (curl, git, htop, jq, etc.)
- **Automated Updates:** Daily CronJob handles system updates and health checks

**For cluster administrators:** See [CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md) for complete harmonization details.

---

## 4) Summary of Endpoints

| Resource | Endpoints | Access |
| :--- | :--- | :--- |
| **Registry** | `http://registry.registry.svc.cluster.local:5000` | Dev machine builds/pushes |
| **K3s API** | `https://<CONTROL_PLANE_IP>:6443` | kubectl access |
| **LLM API** | `http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/v1` | OpenAI-compatible inference |

---

## 5) Distributed Multi-Arch Builds

Fluxibri uses distributed BuildKit nodes to build `amd64` and `arm64` images natively.

* **AMD64 nodes** build `linux/amd64` natively (fast)
* **ARM64 nodes** build `linux/arm64` natively (fast)
* **Both architectures** in parallel (~5 min total)
* **Cache shared** across cluster nodes via local registry

---

## 6) Next Steps

Once your environment is ready, head over to the [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md) to deploy your first service.

* Install GitHub Copilot and configure MCP servers as in `AGENTS.md`.
* Get started with [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md).
