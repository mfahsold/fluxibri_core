---
title: "Historical User-Flow Optimization Notes"
summary: "Historical UX exploration; not a current feature inventory or implementation guide."
updated: 2026-08-30
status: historical
---

# Historical User-Flow Optimization Notes

This page is a bridge for a retired UX exploration. Earlier examples proposed
upload, knowledge, and tool interactions that were never an authoritative
runtime contract. They must not be read as proof that a feature is implemented,
enabled, healthy, or ready for end users.

## Current boundary

The local Compose UI supports chat, file upload, and built-in document RAG
through its embedding dependency. It does not provide end-user web search,
persistent memory, GraphRAG, or local user-facing Cognee tools. Those
capabilities belong to an explicitly accepted Cluster integration.

## Current sources of truth

- [Local Workstation Inference](../3_reference/Local_Workstation_Inference.md)
- [Supported Runtimes](../3_reference/Supported_Runtimes.md)
- [Open WebUI Deployment](../2_how-to/deploy/Open_WebUI_Deployment.md)
- [MCP Integration Test Guide](../2_how-to/testing/MCP_Integration_Test_Guide.md)
- [Conceptual Architecture](architecture/ARCHITECTURE_CONCEPTUAL.md)

Use the deployment guide and current acceptance evidence before presenting a
capability to users or modifying a runtime.
