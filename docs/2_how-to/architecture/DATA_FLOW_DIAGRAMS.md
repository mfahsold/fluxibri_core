---
title: "Historical Data-Flow Diagrams"
summary: "Historical bridge for retired data-flow sketches; not a live topology or integration contract."
updated: 2026-08-30
status: historical
---

# Historical Data-Flow Diagrams

This page formerly contained illustrative Open WebUI, RAG, Open Brain, and
database diagrams. They described an exploratory design, not a verified
deployment. The diagrams and example paths are retired to prevent them being
read as evidence that services, identities, storage, or tools are currently
connected.

Do not infer a running service, data lineage, user isolation boundary, tool
availability, or port assignment from older versions of this page.

## Current boundary

The local UI has built-in document RAG through its embedding dependency. Local
Cognee services remain backend-only. End-user web search, GraphRAG, persistent
memory, and multi-user isolation are Cluster capabilities that need explicit,
current acceptance evidence.

## Current sources of truth

- [Local Workstation Inference](../../3_reference/Local_Workstation_Inference.md)
- [Supported Runtimes](../../3_reference/Supported_Runtimes.md)
- [Open WebUI Deployment](../deploy/Open_WebUI_Deployment.md)
- [MCP Integration Test Guide](../testing/MCP_Integration_Test_Guide.md)
- [Conceptual Architecture](../../4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md)

Use the deployment and test guides for executable checks; use Cluster state
records for live facts rather than this historical sketch.
