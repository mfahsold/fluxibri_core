---
title: "Historical Open Brain Concept"
summary: "Historical research and design bridge; not a current implementation or operating plan."
updated: 2026-08-30
status: historical
---

# Historical Open Brain Concept

This page preserves the location of an earlier Open Brain design exploration.
It is not a project commitment, a deployment plan, an acceptance record, or a
statement that a local memory/RAG system is installed, healthy, or available.

Earlier material combined possible storage engines, document processing,
GraphRAG, and tool connections. Those possibilities must not be interpreted as
the current Local or Cluster configuration.

## Current boundary

Local Compose provides built-in document RAG only through its declared
embedding dependency. Its Cognee backend components do not expose user-facing
tools in the UI. GraphRAG, persistent memory, web search, and user isolation
are Cluster-owned capabilities that require explicit acceptance evidence.

## Current sources of truth

- [Local Workstation Inference](../../3_reference/Local_Workstation_Inference.md)
- [Supported Runtimes](../../3_reference/Supported_Runtimes.md)
- [Open WebUI Deployment](../../2_how-to/deploy/Open_WebUI_Deployment.md)
- [MCP Integration Test Guide](../../2_how-to/testing/MCP_Integration_Test_Guide.md)
- [Conceptual Architecture](ARCHITECTURE_CONCEPTUAL.md)

Re-evaluate any future knowledge-system proposal against these contracts and
the current Cluster state before design or implementation work begins.
