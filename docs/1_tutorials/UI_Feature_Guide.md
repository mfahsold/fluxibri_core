---
title: "Fluxibri UI Feature Guide"
summary: "Safe end-user use of the local Open WebUI document workflow"
updated: 2026-08-30
---

# Fluxibri UI Feature Guide

This guide describes the local Compose `ui` profile after its declared services
are healthy. It is not a claim that every project component is running now.
For the current Cluster inventory, use
[`deploy/k3s/CLUSTER_STATE.md`](../../deploy/k3s/CLUSTER_STATE.md).

## What you can expect locally

The local UI supports ordinary chat, model discovery through the configured
LiteLLM path, file upload, and built-in document RAG. The document workflow
uses Open WebUI's RAG path and its health-gated `embedding-server` dependency.

Before relying on it for important material, complete a small acceptance:

1. Confirm that the UI is reachable and model discovery succeeds.
2. Upload a non-sensitive text or PDF fixture.
3. Ask a question whose answer is present only in that file.
4. Confirm that the retrieved answer is grounded in the uploaded content.

Treat any failed step as a local document-RAG problem rather than as a reason
to enable unrelated services or environment variables.

## Features outside the local UI contract

Local Compose Open WebUI does not provide web search, persistent cross-chat
memory, GraphRAG ingestion, or a Cognee graph visualiser. The optional local
`cognee` profile starts backend components only; it does not add user-facing
tools to Open WebUI.

These features are Cluster-owned and need separate, current acceptance
evidence. Do not rely on historical instructions that set `MCP_SERVERS`,
`ENABLE_RAG_WEB_SEARCH`, or SearXNG URLs on the local Open WebUI service.

## Privacy and content handling

- Do not upload credentials, private keys, or material outside the approved
  local-data policy.
- A local browser endpoint does not by itself prove that every backend is
  private; observe the configured host and network policy.
- Do not infer cross-chat retention from a single successful answer. Persistent
  memory is not a local UI capability.

## When to ask an operator

Ask an operator for the accepted Cluster path when you need web search, shared
knowledge, graph features, cross-session memory, or multi-user isolation.
Include the intended data class and desired retention boundary in that request.

## Related documentation

- [Enduser Feature Map](Enduser_Feature_Map.md)
- [Open WebUI deployment](../2_how-to/deploy/Open_WebUI_Deployment.md)
- [MCP integration test guide](../2_how-to/testing/MCP_Integration_Test_Guide.md)
- [Local application/Compose contract](../../deploy/compose/README.md)
