---
title: "End-user capability boundary"
summary: "Current local Compose capabilities and the historical end-user blocker record"
updated: 2026-08-30
---

# End-user capability boundary

> **Historical bridge.** This URL previously contained a March 2026 local
> Compose implementation checklist. It is not an operational runbook. The
> former changes would have exposed unaccepted backend tools in local Open
> WebUI and must not be revived.

## Current local Compose contract

The local `ui` profile provides Open WebUI, chat/model discovery, file upload,
and built-in document RAG through its health-gated `embedding-server`
dependency. This is the complete local end-user knowledge contract.

The local `cognee` profile starts backend components for operator work only. It
does not make web search, GraphRAG, persistent memory, or user-isolation tools
available in Open WebUI. A healthy container or backend endpoint is not
end-user acceptance evidence.

## Capability ownership

| Capability | Local Compose | Cluster acceptance track |
|---|---|---|
| File upload and built-in document RAG | Available through `ui` and `embedding-server` | Separately operated |
| Web search | Not a local end-user capability | Cluster-owned; unaccepted until current end-to-end evidence exists |
| GraphRAG ingestion and retrieval | Not a local end-user capability | Cluster-owned; unaccepted until current end-to-end evidence exists |
| Persistent cross-chat memory | Not a local end-user capability | Cluster-owned; unaccepted until current end-to-end evidence exists |
| Multi-user isolation | Not a local end-user capability | Cluster-owned; unaccepted until identity and negative-isolation tests pass |

Do not advertise or enable a Cluster-owned capability for end users until its
current acceptance record covers the complete UI, identity, backend, and
failure path.

## Historical scope

The removed checklist recorded time-bound incidents, service observations,
configuration proposals, implementation estimates, and remediation sequences.
It no longer describes current workload health, topology, model inventory, or
deployment state. Dynamic Cluster state belongs only in
[`CLUSTER_STATE.md`](../../deploy/k3s/CLUSTER_STATE.md).

## Canonical paths

- [Open WebUI deployment](../2_how-to/deploy/Open_WebUI_Deployment.md)
- [Supported runtimes](Supported_Runtimes.md)
- [Compose application profile](../../deploy/compose/README.md)
- [Architecture boundary](../../ARCHITECTURE.md)
- [Dynamic Cluster state](../../deploy/k3s/CLUSTER_STATE.md)
