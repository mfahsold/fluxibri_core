---
title: "Fluxibri Core"
updated: 2026-08-30
---

# Fluxibri Core

Fluxibri is a sovereign inference and application stack for one workstation or a heterogeneous K3s fleet. It separates the trusted developer-agent loop from end-user applications while sharing strict local-first, reproducible, and rollback-aware operating principles.

## Choose an entry path

| Outcome | Runtime profile | Entry point | Current status |
|---|---|---|---|
| Private coding agent on one workstation | `native-workstation` | [Local Workstation Inference](docs/3_reference/Local_Workstation_Inference.md) | contracts, pins, operator foundation, consolidation, and source launchers implemented; runtime pending |
| Local UI and application integration | `compose-apps` | [Compose README](deploy/compose/README.md) | lean core; optional profiles explicit |
| Shared inference, applications, and operations | `cluster-k3s` | [Cluster state](deploy/k3s/CLUSTER_STATE.md) | active; live state is dynamic |

### Native local

```bash
# Read-only contract and operator checks available at this checkpoint
bash scripts/checks/check-local-pi-assets.sh docs
bash scripts/ops/local-pi.sh preflight
```

The target path is `pi-local`/`pi-safe` to a loopback llama.cpp router and a pinned Qwen3.8 model. Router/launcher source artifacts are implemented, but systemd installation, dependency/build/model materialization, runtime acceptance, extensions, and safe activation are still pending. Do not treat the design or operator command surface as a completed installation.

### Local applications

```bash
cd deploy/compose
docker compose config --quiet
docker compose up -d litellm llama-box
docker compose --profile ui up -d open-webui
```

The `ui` profile adds Open WebUI and built-in document RAG through the health-gated default embedding server. The `cognee` profile retains backend components, but it does not register web search or persistent-memory tools in Open WebUI. Those end-user capabilities are accepted only on the configured Cluster path. Compose does not manage native Pi state.

### Cluster

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

Read [CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md) before any deployment. `reconcile-config` is the mutating baseline apply step and follows context, validation, and diff review. Node count, IPs, endpoints, models, and workload health are intentionally not duplicated here.

## Architecture in one view

```text
Developer -> pi-local / pi-safe -> 127.0.0.1 llama.cpp -> workstation model

End user -> Open WebUI -> Compose adapter or Cluster LiteLLM -> app/RAG fleet
```

`claude-local` is the Cluster LiteLLM integration. `pi-local` is the native workstation integration. They are deliberately different contracts.

## Principles

- Local data and inference by default; egress only through explicit, documented actions.
- One source of truth for changing facts and no copied cluster topology.
- Pinned artifacts, idempotent operators, fail-closed trust boundaries, and evidence-based status.
- Measure correctness and resource safety before optimizing tokens per second.
- Prefer subtraction and consolidation over parallel legacy paths.

## Documentation

- [Architecture](ARCHITECTURE.md)
- [Developer Quickstart](DEVELOPER_QUICKSTART.md)
- [Supported Runtimes](docs/3_reference/Supported_Runtimes.md)
- [LLM Inference Map](docs/3_reference/LLM_Inference_Stack_Guide.md)
- [Agent Guidelines](AGENTS.md)
- [Curated agent map](llms.txt)
