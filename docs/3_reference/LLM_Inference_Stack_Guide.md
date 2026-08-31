---
title: "LLM Inference Stack Guide"
summary: "Routing map to the canonical native, Compose, and K3s inference documentation"
updated: 2026-08-30
---

# LLM Inference Stack Guide

Fluxibri has one inference documentation map and three profiles inside two runtime families. This page routes readers to the owner of each contract; it does not duplicate live configuration or topology.

| Path | Contract owner | Current role |
|---|---|---|
| Native Local | [Local_Workstation_Inference.md](Local_Workstation_Inference.md) | Pi plus loopback llama.cpp; partial implementation |
| Compose Apps | [deploy/compose/README.md](../../deploy/compose/README.md) | lean local application and integration surface |
| Cluster | [deploy/k3s/llama-box/MIGRATION.md](../../deploy/k3s/llama-box/MIGRATION.md) | K3s inference architecture and operations |
| Cluster live state | [deploy/k3s/CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md) | dynamic topology, endpoints, and workload status |

## Interaction paths

```text
Developer -> pi-local / pi-safe -> 127.0.0.1 llama.cpp -> pinned workstation model

End user -> Open WebUI -> Compose adapter or Cluster LiteLLM -> application/RAG fleet
```

The native path is not LiteLLM and does not expose the model to the LAN. The Compose path is not the host-native Pi runtime. The Cluster path is the only owner of current fleet tiering and live topology.

## Status discipline

- Native contracts, operator foundations, the static catalog, and deterministic router/launcher source artifacts exist, but source installation, systemd runtime, host build/download, benchmarks, and extensions are pending.
- Compose supports only the profiles declared in its README; `ui` includes built-in document RAG through its health-gated `embedding-server` dependency. The local `cognee` profile is backend-only; web search and persistent Cognee memory remain accepted Cluster capabilities until a dedicated end-to-end UI acceptance exists.
- Cluster status must be read from `CLUSTER_STATE.md`, never copied into this page.
- Model identities and performance values are queried or read from each runtime's canonical configuration; they are not transferred between runtimes without measurement.

## API and tuning references

- [LLM API Usage](../2_how-to/dev/LLM_API_USAGE.md)
- [LLM Performance Tuning](LLM_Performance_Tuning.md)
- [RPC testing](../../deploy/k3s/llama-box/RPC-TESTING.md)
- [Container build infrastructure](../../images/llama-cpp/README.md)

Historical EXO and superseded runtime experiments remain in `docs/7_archive/` and are not active instructions.
