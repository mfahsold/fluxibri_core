---
title: "Enduser Feature Map"
summary: "Capability boundaries for Open WebUI, local Compose, and the Cluster path"
updated: 2026-08-30
---

# Enduser Feature Map

This page is a capability map, not a live-status dashboard. Current Cluster
availability belongs in [`deploy/k3s/CLUSTER_STATE.md`](../../deploy/k3s/CLUSTER_STATE.md);
container health and model readiness must be checked at the time of use.

## What the local Compose UI provides

| Feature | Local `ui` profile | Important boundary |
|---|---|---|
| Open WebUI chat surface | Available after the declared Compose services are healthy | Model discovery and completions still depend on LiteLLM and its selected backend. |
| File upload and built-in document RAG | Available through the health-gated `embedding-server` dependency | Verify a real upload/retrieval before relying on it for a workflow. |
| Workspace Knowledge Collections | Open WebUI-local capability | This is separate from any Cluster knowledge or graph store. |
| Web search | Not part of the local UI profile | Do not add historical Compose MCP or SearXNG environment variables. |
| Persistent cross-chat memory | Not part of the local UI profile | The local `cognee` profile does not register a memory tool in Open WebUI. |
| GraphRAG ingestion and graph visualisation | Not an accepted local UI capability | Use only a separately accepted Cluster service path. |

## Cluster-owned capabilities

Web search, GraphRAG, persistent memory, and multi-user isolation are
Cluster-owned end-user capabilities. They are not implied by an Open WebUI
container, `--profile cognee`, or a historical screenshot. An operator must
consult the current Cluster state and the relevant acceptance evidence before
representing any of them as available.

## User guidance

1. Use ordinary chat for conversational tasks after model discovery succeeds.
2. For local document work, upload a small non-sensitive test document and
   confirm retrieval before processing important material.
3. Do not expect a local UI chat to search the web or remember a previous chat.
4. Escalate a request for shared knowledge, graph features, or persistent
   memory to the Cluster operator rather than modifying local Compose settings.

## Historical material

Earlier project documents describe a 2026-03 local Cognee/MCP configuration.
That configuration is not the current local UI contract. Historical statements
about deployed tools, healthy ingest services, model tiers, or visualisers must
not be used as present-tense availability evidence.

## Related documentation

- [Open WebUI deployment](../2_how-to/deploy/Open_WebUI_Deployment.md)
- [MCP integration test guide](../2_how-to/testing/MCP_Integration_Test_Guide.md)
- [Supported runtimes](../3_reference/Supported_Runtimes.md)
- [Cluster state](../../deploy/k3s/CLUSTER_STATE.md)
