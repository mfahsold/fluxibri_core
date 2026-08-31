---
title: "Supported Runtimes"
summary: "Canonical Local and Cluster runtime families, profiles, ownership, and status"
updated: 2026-08-30
---

# Supported Runtimes

Fluxibri has exactly two runtime families: **Local** and **Cluster**. Profiles inside a family solve different jobs; they are not competing copies of the whole platform.

| Family | Profile | Primary user | Status | Canonical owner |
|---|---|---|---|---|
| Local | `native-workstation` | developer/agent | partial implementation | [Local Workstation Inference](Local_Workstation_Inference.md) |
| Local | `compose-apps` | application developer/end user | lean active baseline | [Compose README](../../deploy/compose/README.md) |
| Cluster | `cluster-k3s` | operator/team | active; status is dynamic | [CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md) |

## Runtime family: Local

Local means one machine and no dependency on a reachable Kubernetes control plane. The native endpoint is loopback-only. Compose publishes the host ports declared in `docker-compose.yml`; access control therefore belongs to the Compose environment, host firewall, and operator-selected network boundary rather than an assumed private default.

### Profile: native-workstation

Host-native Pi plus a loopback-only llama.cpp router. It prioritizes a current quality model on workstation RAM and permits measured CPU/Vulkan partial offload. The contracts, pins, operator foundation, rollback inventory, static local catalog, and deterministic router/launcher source artifacts exist; source installation, user service, host installation, model materialization, benchmarks, and extensions are still pending.

Use this profile for trusted coding-agent work once its end-to-end acceptance is complete. `pi-local` is the trusted host path; `pi-safe` is the separately activated isolated path. See [Local Workstation Inference](Local_Workstation_Inference.md) for the exact status and safety contract.

### Profile: compose-apps

Docker Compose is the application/integration surface. Its default services include LiteLLM, one temporary llama-box compatibility backend, and the embedding server. The `ui` profile adds Open WebUI with built-in document RAG and starts the embedding server as a health-gated dependency. The `cognee` profile retains SearXNG and Cognee backend components, but it does not register their tools in Open WebUI. Compose does not own the native Pi process, user service, workstation model lock, or Pi sessions.

```bash
cd deploy/compose
docker compose config --quiet
docker compose up -d litellm llama-box
docker compose --profile ui up -d open-webui
docker compose --profile cognee up -d
```

The `ui` profile supports immediate file upload and built-in document RAG through `embedding-server`. Do not infer web search or persistent cross-chat memory from either local Compose profile: the `cognee` profile is backend-only until an end-to-end UI acceptance exists. Those end-user capabilities belong to the Cluster family.

## Runtime family: Cluster

### Profile: cluster-k3s

K3s owns multi-node inference, shared application services, observability, scheduling, and cluster-facing integrations. Topology, nodes, IPs, endpoints, and live workload state change over time and are documented only in [deploy/k3s/CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md).

Run cluster operations from the repository root through the K3s Makefile:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is a mutating apply step (`reconcile_cluster_baseline.sh --apply`), not validation. Run it only after context, current-state, validation, and diff review. Other mutating deployment targets, including `deploy-core`, also live under `make -C deploy/k3s ...`.

`claude-local` names the Cluster LiteLLM integration. It is not an alias for the native `pi-local` workstation path.

## Selection guide

| Need | Choose |
|---|---|
| Private coding-agent loop on one approved workstation | `native-workstation` after runtime acceptance |
| Local UI or integration development | `compose-apps` with only the required profiles |
| Shared services, fleet inference, GraphRAG, observability, or scheduling | `cluster-k3s` |

Switching profiles is an explicit operator decision. Stop or verify conflicting listeners first; never assume similarly named model aliases or ports mean equivalent behavior.

## Unsupported families

Docker Swarm, upstream Kubernetes variants, and ad-hoc native daemons are not additional supported families. The managed native user service belongs to `native-workstation`; arbitrary systemd installations do not.

## Related documentation

- [LLM inference map](LLM_Inference_Stack_Guide.md)
- [Hybrid laptop workflow](../2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md)
- [LLM API usage](../2_how-to/dev/LLM_API_USAGE.md)
- [Documentation ownership](../5_development/Documentation_Sources.md)
