---
title: "DX Quick Reference"
summary: "Daily commands for Fluxibri's native workstation, Compose application, and K3s profiles"
updated: 2026-08-30
---

# DX Quick Reference

## Native workstation

Current checkpoint (read-only verification; runtime is not yet complete):

```bash
bash scripts/checks/check-local-pi-assets.sh docs
bash tests/ops/test-local-pi-assets.sh
bash tests/ops/test-local-pi.sh
bash scripts/ops/local-pi.sh preflight
```

The target agent is `pi-local`; `pi-safe` is the future receipt-gated path. See [Local Workstation Inference](../../3_reference/Local_Workstation_Inference.md) before using any mutating operator command.

## Local applications

```bash
cd deploy/compose
docker compose config --quiet
docker compose up -d litellm llama-box
docker compose --profile ui up -d open-webui
```

The `ui` profile includes built-in document RAG through its health-gated embedding dependency. `--profile cognee` starts backend components only; use the accepted Cluster path for end-user web search and persistent Cognee memory.

## Cluster

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

Read [CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md) for current topology and endpoints. `reconcile-config` is the mutating baseline apply step after validation/diff. `claude-local` belongs to this Cluster path.

## Code

```bash
make test-quick
make test
make precommit
```

See [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md) for setup and ownership boundaries.
