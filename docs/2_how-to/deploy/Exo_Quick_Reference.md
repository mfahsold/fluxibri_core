---
title: "Exo Quick Reference"
summary: "Deploy and operate Exo as Fluxibri's primary distributed inference engine on K3s."
updated: 2025-12-17
---

# Exo Quick Reference

Exo is Fluxibri's primary inference engine (per PRD). This guide covers the
K3s deployment and operational checks for the cluster-wide Exo DaemonSet.

## Deploy

```bash
./scripts/ops/deploy_exo.sh
```

Or apply the manifest directly:

```bash
kubectl apply -f deploy/k3s/exo/exo.yaml
kubectl -n kubeai-system rollout status ds/exo-node
```

## Verify

```bash
kubectl -n kubeai-system get pods -l app=exo -o wide
curl -s http://exo-api.kubeai-system.svc.cluster.local/v1/models | jq
```

## Endpoints

- **Cluster DNS**: `http://exo-api.kubeai-system.svc.cluster.local/v1`
- **Ingress (recommended)**: `https://exo.fluxibri.lan/v1`

Keep `EXO_ENDPOINT` as the single source of truth and derive `OPENAI_API_BASE_URL`
and legacy aliases from it (`.env`/`.env.example` already do this).

## Config Defaults

Configured in `deploy/k3s/exo/exo.yaml`:

- `--chatgpt-api-port 52415`
- `--discovery-module udp` (port `5678`)
- `--inference-engine tinygrad`
- `EXO_HOME=/models/exo` (per-node cache under `/var/lib/exo-models`)
- `HF_HOME=/models/huggingface`

## Discovery Notes

Exo defaults to UDP discovery. In multi-node K3s networks, UDP broadcast may be
restricted. When discovery stalls, switch to a mesh-based discovery path (e.g.,
Netbird) or use manual discovery in a patched manifest.

## Storage + Arch Notes

- The DaemonSet uses a hostPath cache so each node owns its local shard store.
- The current manifest targets `amd64` nodes only; widen scheduling after you publish a multi-arch image.
- Tinygrad-backed chat completions require `clang` + a compatible `llvmlite` inside the Exo image, plus shims/fallbacks for deprecated `initialize()` and pass-manager APIs (see `deploy/k3s/exo/Dockerfile`).
- Increase memory limits if pods OOM during model load (12Gi recommended for 1B Tinygrad runs).
