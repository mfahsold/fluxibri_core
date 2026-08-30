---
title: "MCP user-context integration: historical design"
summary: "Non-operational design note for future Cluster-owned user-context and isolation acceptance"
updated: 2026-08-30
---

# MCP user-context integration: historical design

> **Historical and non-operational.** This page formerly described a local
> Compose proxy as a deployed multi-user integration. It is not an accepted
> end-user security or deployment contract.

## Current boundary

The local Compose `ui` profile does not register Cognee tools in Open WebUI.
The local `cognee` profile is backend-only. Consequently, local Compose has no
accepted end-to-end user-context propagation, persistent memory, GraphRAG, or
multi-user isolation path for end users.

Multi-user isolation is Cluster-owned and remains unaccepted until explicit,
current evidence validates the configured path. A running proxy, a forwarded
header, or an endpoint response is not proof of authentication, authorization,
or dataset isolation.

## Historical design note

The prior proxy/header design is retained only as a possible research input for
a future Cluster implementation. It must not be copied into local Compose,
treated as a production deployment, or used as a substitute for a security
review.

## Required acceptance evidence

Before presenting this capability to end users, the Cluster implementation must
at minimum demonstrate:

1. an authenticated and non-forgeable identity source at the Open WebUI
   boundary;
2. deliberate identity propagation to each relevant backend;
3. authorization enforcement in the data layer rather than prompt text;
4. negative cross-user and cross-dataset isolation tests; and
5. observable failure handling, rollback, and current operational evidence.

## Canonical paths

- [Open WebUI deployment](../deploy/Open_WebUI_Deployment.md)
- [Supported runtimes](../../3_reference/Supported_Runtimes.md)
- [End-user capability boundary](../../3_reference/ENDUSER_FEATURE_BLOCKERS.md)
- [Architecture boundary](../../../ARCHITECTURE.md)
