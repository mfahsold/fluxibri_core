---
title: "Cognee and GraphRAG research note"
summary: "Historical, non-operational research context and the current capability boundary"
updated: 2026-08-30
---

# Cognee and GraphRAG research note

> **Historical and non-operational.** This page preserves research context for
> a possible GraphRAG direction. It does not approve a deployment, establish
> current service health, or make a user-facing capability available.

## Current runtime boundary

The local Compose `ui` profile provides Open WebUI with built-in document RAG
through its health-gated `embedding-server` dependency. The local `cognee`
profile is backend-only; it does not register Cognee tools in Open WebUI.

GraphRAG, end-user web search, persistent memory, and multi-user isolation are
Cluster-owned capabilities. They remain unaccepted until explicit, current
end-to-end evidence validates the configured Cluster path. In particular, a
backend deployment, ingestion result, or research benchmark cannot establish an
end-user security or availability claim.

## Historical research context

The following sources informed an earlier exploration. They are background
material only: their claims, versions, benchmarks, and operational assumptions
must be independently revalidated before they influence an implementation.

- [Cognee research paper (arXiv:2505.24478)](https://arxiv.org/abs/2505.24478)
- [Microsoft GraphRAG paper (arXiv:2404.16130)](https://arxiv.org/abs/2404.16130)
- [Cognee documentation](https://docs.cognee.ai/)
- [Model Context Protocol specification](https://spec.modelcontextprotocol.io/)

This historical research does not imply that a particular graph store, vector
store, model, chunking configuration, or performance result is current or
accepted for Fluxibri.

## Future acceptance requirements

Before a Cluster GraphRAG capability can be presented to end users, acceptance
must cover:

1. an authenticated identity and data-authorization boundary;
2. negative isolation tests across users and datasets;
3. end-to-end Open WebUI workflows, including expected failure behavior;
4. measured ingest, retrieval, resource, and recovery behavior; and
5. rollback, observability, and current operational evidence.

## Canonical paths

- [Architecture boundary](../../ARCHITECTURE.md)
- [Supported runtimes](../3_reference/Supported_Runtimes.md)
- [Open WebUI deployment](../2_how-to/deploy/Open_WebUI_Deployment.md)
- [End-user capability boundary](../3_reference/ENDUSER_FEATURE_BLOCKERS.md)
- [Dynamic Cluster state](../../deploy/k3s/CLUSTER_STATE.md)
