---
title: "SearXNG MCP integration: historical guide"
summary: "Non-operational bridge to the current Cluster-owned web-search acceptance path"
updated: 2026-08-30
---

# SearXNG MCP integration: historical guide

> **Historical and non-operational.** The earlier guide described a local
> Compose web-search service as healthy, deployed, and automatically available
> to Open WebUI users. Those statements are retired and this page is not a
> deployment or client-configuration runbook.

## Current boundary

The local Compose `ui` profile provides Open WebUI and built-in document RAG
through `embedding-server`. It does not provide end-user web search. The local
`cognee` profile retains search-related backend components only and does not
register them as Open WebUI tools.

End-user web search, together with GraphRAG, persistent memory, and multi-user
isolation, is Cluster-owned. It remains unaccepted until explicit current
end-to-end acceptance exists for the configured Cluster path. Service startup,
a backend response, or a historical search result is not acceptance evidence.

## Historical material

The previous endpoint lists, engine weights, client snippets, latency figures,
and troubleshooting steps were time-bound observations. They must not be used
to infer current service health, privacy behavior, or availability.

## Canonical paths

- [Open WebUI deployment](../deploy/Open_WebUI_Deployment.md)
- [Supported runtimes](../../3_reference/Supported_Runtimes.md)
- [End-user capability boundary](../../3_reference/ENDUSER_FEATURE_BLOCKERS.md)
- [Dynamic Cluster state](../../../deploy/k3s/CLUSTER_STATE.md)
