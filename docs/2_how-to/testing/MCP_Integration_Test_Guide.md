---
title: "MCP Integration Test Guide"
summary: "Current boundary checks for local Compose and the Cluster-owned end-user MCP path"
updated: 2026-08-30
est_time: "10 minutes"
---

# MCP Integration Test Guide

## Scope and current contract

This guide deliberately does **not** certify an end-user MCP integration on a
local Compose host. The local `ui` profile provides Open WebUI and built-in
document RAG through `embedding-server`; it does not register `MCP_SERVERS`,
SearXNG, Cognee, web search, or persistent memory in Open WebUI. The local
`cognee` profile retains backend components for operator work only.

Web search, GraphRAG, and persistent-memory tools are Cluster-owned end-user
capabilities. Treat their availability as unverified until the configured
Cluster has an explicit, current acceptance record. Read
[the deployment guide](../deploy/Open_WebUI_Deployment.md) and
[`deploy/k3s/CLUSTER_STATE.md`](../../../deploy/k3s/CLUSTER_STATE.md) before
making a user-facing claim.

## Verify the local UI boundary

From the repository root, render the configuration first:

```bash
docker compose -f deploy/compose/docker-compose.yml config --quiet
docker compose -f deploy/compose/docker-compose.yml --profile ui config --format json \
  | jq -e '.services["open-webui"].depends_on["embedding-server"].condition == "service_healthy"'
docker compose -f deploy/compose/docker-compose.yml --dry-run --profile ui up -d open-webui
```

The dry-run plan must include `embedding-server`. It must not start
`cognee-mcp-user-proxy`, `mcp-searxng`, or `cognee-mcp` for the `ui` target.
This is a configuration check only; it does not prove that a model backend,
document upload, or container health is ready.

To inspect the explicit Cognee backend profile without claiming a UI tool
connection:

```bash
docker compose -f deploy/compose/docker-compose.yml --profile cognee config --services
```

## Cluster acceptance checklist

Run this only against the intended Cluster context and only after the local
configuration boundary above is understood:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
```

Any subsequent `reconcile-config` is mutating and requires the documented
operator approval. A Cluster MCP acceptance must record, at minimum:

1. the exact Cluster context and manifest revision;
2. selected user identity and isolation evidence;
3. a web-search tool result and a negative test without its backend;
4. persistent-memory behavior across a new chat, including its retention
   boundary; and
5. rollback evidence for the affected services.

Until that record exists, report the tool path as unaccepted rather than
"deployed", "healthy", or "available".

## Troubleshooting

| Observation | Correct next check |
|---|---|
| Local UI has no web-search toggle or persistent memory | Expected. Do not add removed Compose environment variables; use the accepted Cluster path. |
| Local document RAG fails | Inspect the `embedding-server` dependency, `ENABLE_RAG`, and the direct embedding endpoint. |
| A Cluster tool fails | Check the current Cluster state, its service health, identity/isolation evidence, and the deployment revision. |
| Old instructions mention `MCP_SERVERS` or `ENABLE_RAG_WEB_SEARCH` in Compose Open WebUI | Treat them as historical and route to this guide and the canonical deployment guide. |

## Related documentation

- [Open WebUI deployment](../deploy/Open_WebUI_Deployment.md)
- [Local application/Compose contract](../../../deploy/compose/README.md)
- [Supported runtimes](../../3_reference/Supported_Runtimes.md)
- [Cluster state](../../../deploy/k3s/CLUSTER_STATE.md)
