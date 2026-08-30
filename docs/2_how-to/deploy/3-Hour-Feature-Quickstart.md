---
title: "Retired 3-Hour Feature Quickstart"
summary: "Historical, non-operational guide replaced by the current Compose and Cluster capability boundary"
updated: 2026-08-30
---

# Retired 3-Hour Feature Quickstart

> **Historical and non-operational.** The previous revision proposed a
> three-hour local Compose change to expose web search, Cognee memory, and
> GraphRAG tools in Open WebUI. That was never an accepted local end-user
> contract and this page must not be used to configure a deployment.

## Current capability boundary

Local Compose has one end-user knowledge path: the `ui` profile provides Open
WebUI with file upload and built-in document RAG through `embedding-server`.
The `cognee` profile is backend-only and does not register its tools in Open
WebUI.

Web search, GraphRAG, persistent cross-chat memory, and multi-user isolation
are Cluster-owned capabilities. They remain unaccepted for end users until
explicit current acceptance covers the configured Cluster UI, identity,
backend, and failure paths. Neither starting local backend containers nor
observing a healthy Open WebUI instance changes that status.

## Use the current guides instead

- [Open WebUI deployment](Open_WebUI_Deployment.md) owns the supported local
  Compose and Cluster workflows.
- [Compose application profile](../../../deploy/compose/README.md) owns local
  profile selection and configuration rendering.
- [Supported runtimes](../../3_reference/Supported_Runtimes.md) owns runtime
  and capability ownership.
- [End-user capability boundary](../../3_reference/ENDUSER_FEATURE_BLOCKERS.md)
  records the distinction between local RAG and Cluster acceptance work.

No previous timing estimate, service-health statement, or configuration snippet
on this URL is current operational evidence.
