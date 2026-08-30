---
title: "Fluxibri Conceptual Architecture"
summary: "Runtime ownership and the boundary between local workstation, Compose, and Cluster services"
updated: 2026-08-30
---

# Fluxibri Conceptual Architecture

Fluxibri is a local-first inference and application stack with two runtime
families and three profiles. This page explains their ownership boundaries; it
is not a live deployment inventory. Read
[`deploy/k3s/CLUSTER_STATE.md`](../../../deploy/k3s/CLUSTER_STATE.md) for
current Cluster facts and the runtime references for executable contracts.

```text
Developer ──> native Pi / llama.cpp ──> loopback workstation model

End user ──> Open WebUI ──> Compose adapter or Cluster LiteLLM ──> application services

Operator ──> explicit K3s context / validation / diff / approved reconciliation
```

## Runtime ownership

| Runtime profile | Owns | Does not own |
|---|---|---|
| Native workstation | The developer-facing, loopback-only Pi + llama.cpp process and its pinned model artifact | Compose containers, Cluster services, shared user data |
| Compose application profile | Local Open WebUI, LiteLLM compatibility path, and built-in document RAG through `embedding-server` | Native Pi state, Cluster topology, accepted GraphRAG or user-memory tools |
| K3s Cluster | Shared application services, scheduling, optional inference tiers, and accepted end-user integrations | The workstation's native process or its private state |

The names of models, ports, and tiers are runtime-specific. A similarly named
model alias does not make two paths interchangeable.

## Application and knowledge boundary

The local Compose `ui` profile starts Open WebUI with a health-gated embedding
dependency for built-in document RAG. It intentionally does not register
Cognee, SearXNG, web search, or persistent memory tools in the UI. The local
`cognee` profile keeps backend components separate for operator work.

Web search, GraphRAG, persistent memory, and multi-user isolation are
Cluster-owned end-user capabilities. They require their own current acceptance
evidence; they are not inferred from a container name, an old configuration,
or an historical MCP document.

## Operator discipline

K3s changes follow the safe sequence documented in the deployment guides:

1. inspect the intended context;
2. run `make -C deploy/k3s validate`;
3. review `make -C deploy/k3s diff`;
4. perform the explicitly mutating `make -C deploy/k3s reconcile-config` only
   with approval; and
5. check health and rollback evidence.

The validation command is an offline manifest gate. It does not prove live
Cluster health, model performance, user isolation, or application acceptance.

## Personas

- **End user:** uses the accepted UI capability, not Cluster internals.
- **Developer:** chooses one documented runtime contract rather than mixing
  native and Compose endpoints.
- **Operator:** reconciles the Cluster deliberately and keeps current state
  separate from conceptual documentation.

## Related documentation

- [Supported runtimes](../../3_reference/Supported_Runtimes.md)
- [Local Workstation Inference](../../3_reference/Local_Workstation_Inference.md)
- [Open WebUI deployment](../../2_how-to/deploy/Open_WebUI_Deployment.md)
- [Cluster state](../../../deploy/k3s/CLUSTER_STATE.md)
