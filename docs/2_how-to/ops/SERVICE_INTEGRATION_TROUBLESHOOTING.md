---
title: "Historical Service Integration Troubleshooting Record"
summary: "Retired troubleshooting examples retained for provenance, not operation"
updated: 2026-08-30
---

# Historical Service Integration Troubleshooting Record

> **Historical / non-operational.** This page previously mixed retired
> Compose services, speculative Cluster URLs, and unverified commands. It is
> retained for provenance only. Do not use its earlier examples to configure,
> deploy, or diagnose the current stack.

In particular, there is no supported local SearXNG/MCP activation path and no
current Open WebUI environment-variable contract for web search. Do not create
an ingress or add configuration based on former `searxng`, `mcp-searxng`, or
web-search examples. Web search, GraphRAG, persistent memory, and multi-user
isolation remain Cluster-owned capabilities pending explicit acceptance.

## Choose the runtime before troubleshooting

| Runtime | Current first evidence |
|---|---|
| Native workstation | Follow [Local workstation inference](../../3_reference/Local_Workstation_Inference.md); its process is loopback-only. |
| Local Compose UI | Validate the checked-in contract with `docker compose -f deploy/compose/docker-compose.yml config --quiet` and `bash scripts/checks/check-local-pi-assets.sh docs`. Built-in document RAG uses `embedding-server`; no user-facing Cognee or MCP tools are registered locally. |
| K3s Cluster | Read [`deploy/k3s/CLUSTER_STATE.md`](../../../deploy/k3s/CLUSTER_STATE.md), validate with `make -C deploy/k3s validate`, inspect the intended context and `make -C deploy/k3s diff` before any approved reconciliation. |

## Escalating a missing capability

Record the intended runtime, owner, security boundary, current manifest or
Compose evidence, and an end-to-end acceptance plan. Do not infer availability
from an old service name, container image, or documentation snapshot.

The current contracts are documented in
[Supported runtimes](../../3_reference/Supported_Runtimes.md),
[Open WebUI deployment](../deploy/Open_WebUI_Deployment.md), and the
[MCP integration boundary](../testing/MCP_Integration_Test_Guide.md).
