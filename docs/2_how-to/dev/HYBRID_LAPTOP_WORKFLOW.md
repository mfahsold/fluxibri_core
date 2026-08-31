---
title: "Hybrid Laptop Workflow"
summary: "Choose and operate the native workstation, local application, or K3s profile without mixing ownership"
updated: 2026-08-30
---

# Hybrid Laptop Workflow

Choose the smallest profile that owns the job.

| Goal | Profile | Start here |
|---|---|---|
| Coding agent on this workstation | `native-workstation` | [Local Workstation Inference](../../3_reference/Local_Workstation_Inference.md) |
| Local UI/application integration | `compose-apps` | [Compose README](../../../deploy/compose/README.md) |
| Shared services or fleet operations | `cluster-k3s` | [Cluster state](../../../deploy/k3s/CLUSTER_STATE.md) |

## Native workstation path

The target lifecycle is:

```text
preflight -> resolve-lock -> install-deps -> build-llama -> download-model
          -> install -> start -> test
```

Use `scripts/ops/local-pi.sh` for every stage. At the current checkpoint contracts, assets, legacy inventory/consolidation, the operator foundation, the static catalog, and router/launcher source artifacts are implemented. The source artifacts are not installed and do not prove a runnable router; do not attempt the pending service, build, model, or runtime stages as if they were complete.

After service/runtime acceptance, `pi-local` will be the trusted host-tool path and `pi-safe` the receipt-gated isolated path. Both use only the loopback model server. Use `rollback --dry-run` before an actual rollback.

## Local application path

```bash
cd deploy/compose
docker compose config --quiet
docker compose up -d litellm llama-box
docker compose --profile ui up -d open-webui
```

The `ui` profile includes built-in document RAG through the health-gated default embedding server. `--profile cognee` starts backend components only; it does not register web search or persistent Cognee memory in the UI. Use the accepted Cluster path for those end-user capabilities. Compose services do not install or manage Pi, its sessions, or the native user unit.

## Cluster path

Read the [dynamic cluster state](../../../deploy/k3s/CLUSTER_STATE.md), inspect the context, and run validation and diff before the apply gate:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is mutating: it applies the cluster baseline after review. Use only K3s Make targets for broader deployment. `claude-local` is the Cluster LiteLLM alias; it is distinct from `pi-local`.

## Troubleshooting boundary

- `127.0.0.1:8080` problems belong to the native workstation path.
- Compose service and profile problems belong to `deploy/compose/README.md`.
- Pod, Service, node, or fleet problems belong to K3s and its dynamic state document.
- Never fix one profile by silently changing another profile's ports, model IDs, or state directories.
