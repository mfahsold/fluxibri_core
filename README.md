---
title: "Fluxibri Core"
updated: 2026-09-01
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
# Small trusted local standard path (SOTA, ~60-90s, offline, fail-fast)
timeout 300 make verify-local
# Read-only native-contract primitives
bash scripts/checks/check-local-pi-assets.sh docs
bash scripts/ops/local-pi.sh preflight
make local-pi-check  # ~60s, 70+ CASE, offline fakes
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

## Developer workflow

The small trusted local standard path is `make verify-local` (no network, no `docker up`, fail-fast). On the T14s Gen 6 it is ~60-90s: `test-unit` (CGO_ENABLED=0) ~20s, `test-contract-native` (offline, 20-30s, batch 512, warm_runtime rate, offline slash/space) ~20-30s, `check-compose`/`check-k8s-offline`/`check-docs`/`check-hygiene` ~10s. Use `timeout 300 make verify-local` or `make verify-local --output-sync` for progress — `make verify-local 2>&1 | tail -20` will appear to hang until EOF. For fast feedback use `make test-unit` (deterministic Go) or `make test-dev-changed` (stamp-based changed packages); `make local-pi-check` (~60s, 70+ CASE) is the read-only native-contract aggregate.

For the T14s runtime contract (stable 16K, batch 512/ubatch 512, zram 4G, swappiness 10 via `99-z-fluxibri.conf`, F16 K/V cache, device `none`) see [Local Workstation Inference](docs/3_reference/Local_Workstation_Inference.md). For the 21N1 vendor BIOS 2.28 (N42ET98W) USB capsule (LVFS has no `21N1` cab, `fwupdmgr` `MSCF` mismatch) see [ThinkPad T14s Gen 6 21N1 BIOS Update](docs/2_how-to/setup/ThinkPad_T14s_Gen6_BIOS_Update_21N1.md).

## Documentation

- [Architecture](ARCHITECTURE.md)
- [Developer Quickstart](DEVELOPER_QUICKSTART.md)
- [Supported Runtimes](docs/3_reference/Supported_Runtimes.md)
- [LLM Inference Map](docs/3_reference/LLM_Inference_Stack_Guide.md)
- [Agent Guidelines](AGENTS.md)
- [Curated agent map](llms.txt)
