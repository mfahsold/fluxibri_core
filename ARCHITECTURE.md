---
title: "Fluxibri Architecture"
updated: 2026-08-30
---

# Fluxibri Architecture

Fluxibri owns two runtime families—Local and Cluster—and three supported profiles. The split prevents a laptop agent, local application stack, and shared fleet from silently sharing process ownership or mutable state.

## Interaction architecture

```text
                                  LOCAL FAMILY

Developer -> pi-local ----------> loopback llama.cpp router -> pinned GGUF
             host tools                     |
Developer -> pi-safe  -> Gondolin guest -----+

End user -> Open WebUI -> Compose LiteLLM/llama-box -> optional cognee apps

                                 CLUSTER FAMILY

End user / app -> Open WebUI or API -> Cluster LiteLLM -> inference/RAG fleet
Operator ---------------------------> K3s control and observability
```

The native workstation path and Compose application path are independent profiles within Local. The Cluster family owns distributed services. Current topology and service health live only in [CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md).

## Runtime responsibilities

| Profile | Owns | Does not own |
|---|---|---|
| `native-workstation` | Pi, private XDG state, loopback router, one pinned workstation model, future user unit | LiteLLM, Open WebUI, cluster tiers |
| `compose-apps` | local application adapters, lean backend, optional `ui`/`cognee` profiles | Pi launchers, Pi sessions, native user unit |
| `cluster-k3s` | shared inference, LiteLLM, applications, storage, networking, scheduling, observability | native workstation state |

## Native workstation trust model

`pi-local` runs Pi tools on the host and is limited to trusted repositories. `pi-safe` is designed for untrusted workspaces and remains fail-closed until an independently verified Gondolin release has a private external activation receipt. llama.cpp binds only to `127.0.0.1`, admits one model, and runs offline after explicit artifact installation.

At this checkpoint contracts, pins, operator foundations, legacy consolidation, the static local catalog, and deterministic router/launcher source artifacts are implemented. The source artifacts are not installed and do not prove a runnable router; user service, host runtime, model materialization, benchmarks, and safe activation remain pending.

## Application and knowledge path

Open WebUI is the end-user surface. The Compose `ui` profile provides built-in document RAG through its health-gated embedding-server dependency. The Compose `cognee` profile retains backend components but does not automatically register an end-user UI integration. Web search, GraphRAG, and persistent Cognee memory are accepted only on the configured Cluster application path. Cognee, Docling, storage, and model routing retain their own component contracts.

## Cluster architecture

K3s uses declarative manifests, centralized configuration, service discovery, and profile-specific placement. `deploy/k3s/config-global.yaml` owns stable cluster configuration. `deploy/k3s/CLUSTER_STATE.md` owns all dynamic node, IP, endpoint, model, and health facts. Validate and diff through `make -C deploy/k3s`.

## Cross-cutting rules

- Configuration and artifact identities are versioned; credentials and generated host state are not.
- Network boundaries, optional egress, and authentication are explicit.
- Runtime status comes from tests and observed state, never roadmap prose.
- Rollback restores only recorded owned changes and preserves foreign or concurrent state.
- Benchmarks are hardware/profile-specific and include correctness and memory bounds.

## References

- [Supported Runtimes](docs/3_reference/Supported_Runtimes.md)
- [Local Workstation Inference](docs/3_reference/Local_Workstation_Inference.md)
- [Compose Applications](deploy/compose/README.md)
- [Cluster llama-box architecture](deploy/k3s/llama-box/MIGRATION.md)
- [Documentation ownership](docs/5_development/Documentation_Sources.md)
