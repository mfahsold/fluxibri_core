---
title: "Exo Quick Reference"
summary: "Deploy and operate Exo as Fluxibri's primary distributed inference engine on K3s."
updated: 2026-01-08
---

# Exo Quick Reference

> **📖 For comprehensive vLLM vs. Exo comparison and decision guidance, see [LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md).**  
> This guide focuses on Exo operational commands.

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
- `TMPDIR=/models/exo/tmp` (persist Exo temp cache between restarts)

## GPU Readiness (TinyGrad)

- The image includes the ROCm OpenCL runtime on amd64 and keeps `/dev/dri`, `/dev/kfd`, and `/lib/firmware` mounted so AMD GPUs expose an OpenCL platform by default.
- TinyGrad auto-selects the first available device in order `METAL, AMD, NV, CUDA, GPU, CLANG…` and will fall back to CPU when GPUs are unavailable.
- Check device detection per pod:
```bash
scripts/ops/exo_gpu_probe.sh          # DaemonSet (distributed)
scripts/ops/exo_gpu_probe.sh --noshard # Single-node deployment
```
- Jetson/NVIDIA: Pods mount `/usr/local/cuda` and `/usr/lib/aarch64-linux-gnu/tegra`
  read-only; ensure these paths exist on the Jetson node (NVIDIA runtime enabled)
  and re-run the probe to see `CUDA/GPU` as default.

## Shardability Preflight

Check whether a model can shard (has `model.safetensors.index.json`) before triggering downloads:

```bash
scripts/ops/exo_model_preflight.sh llama-3.2-1b llama-3.2-3b
```

## Non-Shardable Models (Single Node)

For models without an index file, use the single-node deployment to avoid full
model copies on every node:

```bash
kubectl apply -f deploy/k3s/exo/exo-noshard.yaml
```

Endpoint:

- **Cluster DNS**: `http://exo-noshard-api.kubeai-system.svc.cluster.local:80/v1`
- **Cache Path**: `/models/exo-noshard` on the selected node

## Cache Management

Use the cache utility to inspect and clean local caches:

```bash
scripts/ops/exo_cache_manage.sh progress
scripts/ops/exo_cache_manage.sh list
scripts/ops/exo_cache_manage.sh delete llama-3.2-1b
scripts/ops/exo_cache_manage.sh prune-partials --days 3
```

## Discovery Notes

Exo defaults to UDP discovery. In multi-node K3s networks, UDP broadcast may be
restricted. When discovery stalls, switch to a mesh-based discovery path (e.g.,
Netbird) or use manual discovery in a patched manifest.

## Storage + Arch Notes

- The DaemonSet uses a hostPath cache so each node owns its local shard store.
- The image is multi-arch; AMD64 nodes bake ROCm OpenCL, ARM64/Jetson nodes rely on the host CUDA/OpenCL runtime to be mounted by the container runtime.
- Tinygrad-backed chat completions require `clang` + a compatible `llvmlite` inside the Exo image, plus shims/fallbacks for deprecated `initialize()` and pass-manager APIs (see `deploy/k3s/exo/Dockerfile`).
- Increase memory limits if pods OOM during model load (12Gi recommended for 1B Tinygrad runs).
