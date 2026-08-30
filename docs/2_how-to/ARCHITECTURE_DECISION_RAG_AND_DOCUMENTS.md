---
title: "Historical Architecture Decision: RAG and Documents"
summary: "Historical bridge for a retired RAG and document-ingestion proposal; not an operating contract."
updated: 2026-08-30
status: historical
---

# Historical Architecture Decision: RAG and Documents

This page preserves the location of an earlier architecture proposal. It is
not an implementation record, deployment guide, acceptance result, or claim
that a document-ingestion, memory, or tool path is running.

The former decision mixed exploratory service diagrams, upload flows, storage
details, and user-facing tool assumptions. Those details are intentionally not
maintained as current instructions. Do not use earlier copies, ports, service
names, schemas, or configuration examples from this page to operate a
workstation or Cluster.

## Current boundary

- The local Compose UI supports built-in document RAG through its declared
  embedding dependency.
- Local Cognee components are backend-only and do not make user-facing tools
  available in the UI.
- Web search, GraphRAG, persistent memory, and user-isolation claims require
  a separately accepted Cluster integration.

## Current sources of truth

- [Local Workstation Inference](../3_reference/Local_Workstation_Inference.md)
- [Supported Runtimes](../3_reference/Supported_Runtimes.md)
- [Open WebUI Deployment](deploy/Open_WebUI_Deployment.md)
- [MCP Integration Test Guide](testing/MCP_Integration_Test_Guide.md)
- [Conceptual Architecture](../4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md)

For an executable or user-facing change, start with the relevant source above
and verify the current runtime state before making an availability claim.
