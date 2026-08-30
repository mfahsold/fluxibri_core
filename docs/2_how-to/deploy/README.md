---
title: "Deployment Guides"
summary: "Current deployment routes for native workstation, local Compose, and K3s"
updated: 2026-08-30
---

# Deployment Guides

This hub routes to the current owner for each deployment surface. Confirm the
runtime profile and its verification boundary before starting, changing, or
claiming availability for a service.

## Select the deployment surface

| Surface | Current owner and guide |
|---|---|
| Native Pi plus loopback llama.cpp | [Local Workstation Inference](../../3_reference/Local_Workstation_Inference.md) — current status is partial; it is not yet an end-to-end installation path. |
| Local applications and Open WebUI | [Open WebUI Deployment](Open_WebUI_Deployment.md) and the [Compose README](../../../deploy/compose/README.md) |
| Shared services and fleet inference | [Canonical Deployment](CANONICAL_DEPLOYMENT.md) and dynamic [Cluster State](../../../deploy/k3s/CLUSTER_STATE.md) |
| Cluster service build/package boundary | [Advanced Build and Deployment Boundaries](../dev/Advanced_Build_Workflows.md) |
| User-facing MCP acceptance boundary | [MCP Integration Test Guide](../testing/MCP_Integration_Test_Guide.md) |

Use [Supported Runtimes](../../3_reference/Supported_Runtimes.md) if the
ownership is unclear, and [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md)
for the repository-wide setup and development loop.

## Required checks by surface

For local Compose, render the declared configuration before starting it:

```bash
docker compose -f deploy/compose/docker-compose.yml config --quiet
```

For K3s, inspect the selected context, render the repository state, and
review its diff before the explicit mutating reconciliation step:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
```

The local Compose `ui` profile provides Open WebUI and built-in document RAG.
Its `cognee` profile starts backend components only; it does not add
user-facing web-search or persistent-memory tools. Those capabilities require
the configured Cluster path and its explicit acceptance evidence.

Do not use this index as a source for fixed endpoints, node addresses, live
workload status, or retired helper scripts. Pages retained for historical or
exploratory context are not alternative deployment procedures.
