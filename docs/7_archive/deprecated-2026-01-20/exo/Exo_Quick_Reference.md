---
title: "Exo Quick Reference"
summary: "Deploy and operate Exo as Fluxibri's primary distributed inference engine on K3s."
updated: 2026-01-16
---

# Exo Quick Reference

> **📖 For comprehensive vLLM vs. Exo comparison and decision guidance, see [LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md).**
> This guide focuses on Exo operational commands.

Exo is Fluxibri's primary inference engine (per PRD). This guide covers the
K3s deployment and operational checks for the cluster-wide Exo DaemonSet.

## Deploy

```bash
# Recommended: via Makefile
cd deploy/k3s && make deploy-exo

# Or with kustomize
kubectl apply -k deploy/k3s/exo/
```

## Verify

```bash
# Check pods (should be 7-8 running on worker nodes)
kubectl -n exo-system get pods -l app.kubernetes.io/name=exo -o wide

# Check filtered API (4 curated models)
curl -s http://localhost:30416/v1/models | jq '.data[].id'
```

## Endpoints

### Filtered API (Recommended for Applications)

4 curated models: `llama-3.2-1b`, `llama-3.2-3b`, `llava-1.5-7b-hf`, `llama-3.1-8b`

| Type | URL |
|------|-----|
| NodePort | `http://<any-node>:30416/v1` |
| Cluster DNS | `http://exo-filtered.exo-system.svc.cluster.local:8080/v1` |

### Raw EXO API (Debugging)

| Type | URL |
|------|-----|
| NodePort | `http://<any-node>:30415/v1` |
| Cluster DNS | `http://exo-api.exo-system.svc.cluster.local:52415/v1` |
| Ingress | `https://exo.fluxibri.lan/v1` |

## Quick Usage Examples

```bash
# List available models
curl -s http://localhost:30416/v1/models | jq '.data[].id'

# Simple chat (fastest model)
curl -s http://localhost:30416/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-1b", "messages": [{"role": "user", "content": "Hello!"}]}'

# General task
curl -s http://localhost:30416/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-3b", "messages": [{"role": "user", "content": "Explain Docker"}]}'
```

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

### AMD RDNA 3 (RX 7900 XT/XTX) Status

**Current Status** (as of 2026-01-16): Partially working, inference very slow

- ✅ Device detected: `gfx1100` (RDNA 3)
- ✅ Model loads successfully (llama-3.2-1b, 2.4GB)
- ✅ JIT kernels execute ("jit execs 289 kernels")
- ⚠️ **Inference extremely slow** (5+ minutes for single response)

**Known Issues**:
- Tinygrad's OpenCL backend is not optimized for RDNA 3
- Tinygrad is developing a [native RDNA3 assembler](https://github.com/tinygrad/7900xtx) to bypass OpenCL
- See [Phoronix: Tinygrad Sovereign Stack](https://www.phoronix.com/news/Tiny-Sovereign-Stack-AMD-Close)

**Tested Optimizations (All Failed - Jan 2026)**:
- Enable Tensor Cores: `TC=1` -> No improvement on OpenCL.
- Use float16 weights: `DEFAULT_FLOAT=FLOAT16` -> No improvement or hangs.
- Try experimental AMD backend: `AMD=1` -> Crashes due to missing python modules (`tinygrad.runtime.autogen.am`).

**Conclusion**: Do not use Exo for production on RDNA 3 yet. Use vLLM or wait for bundled Tinygrad updates.

**Requirements for RDNA 3 (when support arrives)**:
- Linux kernel 6.10+ (6.14.0 recommended, critical RDNA3 fixes)
- ROCm 6.1+ (older versions may cause hangs)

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

- **Cluster DNS**: `http://exo-noshard-api.exo-system.svc.cluster.local:80/v1`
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
