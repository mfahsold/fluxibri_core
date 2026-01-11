---
title: "Exo Distributed Inference"
summary: "Deploy and operate Exo in the Fluxibri K3s cluster."
updated: 2026-01-17
---

# Exo Distributed Inference (Deployment Status)

**⚠️ CANONICAL SOURCES:**
- **GPU Deployment Guide**: [README_GPU_DEPLOYMENT.md](README_GPU_DEPLOYMENT.md)
- **Full GPU Deployment**: [../../docs/2_how-to/deploy/GPU_INFERENCE_DEPLOYMENT.md](../../../docs/2_how-to/deploy/GPU_INFERENCE_DEPLOYMENT.md)
- **Hardware Optimization**: [HARDWARE_OPTIMIZATION_GUIDE.md](HARDWARE_OPTIMIZATION_GUIDE.md)
- **For current cluster state**: See [AGENTS.md](../../AGENTS.md#-operational-baseline-january-2026---actual-state)
- **Operational snapshot**: [docs/3_reference/status/DISTRIBUTED_INFERENCE_STATUS_2026-01-17.md](../../docs/3_reference/status/DISTRIBUTED_INFERENCE_STATUS_2026-01-17.md)

Exo provides distributed inference across multiple Kubernetes nodes using automatic device discovery and model sharding.

## Deployment Status (current observation)

- `exo-noshard` is still the only stable pod (`1/1 Running` on `codeai-fluxibriserver`) and continues to serve inference while every distributed node remains offline.
- `exo-node-*` pods remain in `ImagePullBackOff` because the secure registry never responds on the NodePort or ClusterIP: `curl -vk https://192.168.1.12:30500/v2/_catalog` now simply times out, `curl -vk https://10.43.105.169:5000/v2/_catalog` from inside the cluster immediately returns `Connection refused`, and a `kubectl run --rm -it curl-test ... curl https://192.168.1.12:30500/v2/_catalog` pod sees the same refusal before TLS negotiates. `deploy/k3s/registry-tls-secure/setup-registry-tls.sh` was rerun, but Phase 4 still emits the jsonpath warning, the injected `registry-test` pod cannot connect, and the newly created registry pod keeps failing the HTTPS readiness/liveness probes (`dial tcp <pod-ip>:5000: connect: connection refused`), so the service IP never becomes reachable.
- `exo-vllm-0` continues to CrashLoop because vLLM still logs `hf_overrides=None` while trying to calculate cache dimensions (`TypeError: unsupported operand type(s) for *: 'NoneType' and 'int'` inside `CPUCacheEngine`), and the downstream `ZMQError('Operation not supported')` flood persists. The manifest now injects the HuggingFace overrides JSON, but the CLI is still ignoring the flag so the cache macros never resolve.
- Pod security / host networking constraints still apply, but the three blockers above must be resolved before we revisit them.

Until those blockers are cleared, keep routing inference traffic through `exo-noshard` and follow the short-term actions in [docs/3_reference/status/DISTRIBUTED_INFERENCE_STATUS_2026-02-01.md](../../docs/3_reference/status/DISTRIBUTED_INFERENCE_STATUS_2026-02-01.md) for next checkpoints.

### Immediate remediation actions
1. Rerun `deploy/k3s/registry-tls-secure/setup-registry-tls.sh` now that it rebuilds the nft PREROUTING/OUTPUT DNAT rules, enforces `net.ipv4.ip_forward=1`, and inserts an INPUT filter accept for `tcp/30500`; re-test `curl -vk https://192.168.1.12:30500/v2/_catalog` locally and from a `kubectl run ... curl` pod until the NodePort stops refusing TCP connections.
2. When the secure registry responds, rebuild/push the Exo image (`make -C deploy/k3s build-exo`) and reapply the stack (`kubectl apply -k deploy/k3s/exo/` or `make -C deploy/k3s deploy-exo`) so the `exo-node-*` DaemonSet pods can pull `192.168.1.12:5000/exo:latest`; verify the pods transition out of `ImagePullBackOff`.
3. After the StatefulSet restarts, confirm the `--hf-overrides` JSON lets `exo-vllm-0` compute its cache dimensions by tailing `kubectl logs -n exo-system exo-vllm-0 --tail=200` and verifying port 8000 stays ready instead of crashing with `ZMQError('Operation not supported')`.

### Current blockers
1. Registry pod readiness never becomes `True` because HTTPS probes to `:5000` are rejected, so NodePort and ClusterIP stays unreachable.
2. `exo-node-*` cannot pull the multi-arch Exo image until the TLS registry opens on both `192.168.1.12:30500` and the ClusterIP.
3. `exo-vllm-0` still ignores the `--hf-overrides` flag/JSON, so the cache layer aborts with `TypeError` → `ZMQError` on every startup.

## Architecture

- **DaemonSet**: Runs on all K3s nodes for distributed compute
- **UDP Discovery**: Port 5678 for automatic peer discovery
- **ChatGPT-compatible API**: Port 52415 (OpenAI-compatible)
- **Automatic Sharding**: Models are automatically sharded across available nodes
- **Inference Engine**: TinyGrad (CPU/GPU support)

## Current Version

- **Exo Commit**: `5f18faec1758ffa79d6db1d463b4b8bca211a0a8` (stable, multi-arch)
- **Container Tag**: `192.168.1.12:5000/exo:latest` (ROCm OpenCL baked for amd64)
- **Base Image**:
  - AMD64: `python:3.12-slim-bookworm` + `rocm-opencl-runtime` (6.2)
  - ARM64: `python:3.11-slim-bookworm`
- **Note:** Upstream `4da00432` (Dec 18 2025) requires Python 3.13+ and rust-backed `exo-pyo3-bindings`; we are pinned to the last stable commit while upstream publishes multi-arch binaries.

## Deployment

### Full Production Deployment
```bash
kubectl apply -k deploy/k3s/exo/
```

### Build (Multi-Arch)
```bash
docker buildx build --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/exo:latest \
  -f deploy/k3s/exo/Dockerfile .
docker push 192.168.1.12:5000/exo:latest
```
If the build fails on ARM64 for `pyamdgpuinfo`, ensure the base stage includes `libdrm-dev` and `pkg-config` (added in the Dockerfile).

### Staging Test (Single Node)
```bash
kubectl apply -f deploy/k3s/exo/exo-test.yaml
kubectl logs -n exo-system -l app=exo-test -f
```

## API Usage

### List Models
```bash
curl http://exo-api.exo-system.svc.cluster.local:52415/v1/models
```

## Hardware Acceleration (Experimental)

TinyGrad orders devices as `METAL, AMD, NV, CUDA, GPU, CLANG…` and will pick the
first device that successfully initializes. The image now includes the ROCm
OpenCL runtime (amd64) plus `LD_LIBRARY_PATH=/opt/rocm/lib:/opt/rocm/lib64` so
AMD GPUs expose an OpenCL platform by default; other nodes fall back to CPU.

**Readiness check (per pod):**
```bash
scripts/ops/exo_gpu_probe.sh          # DaemonSet pods
scripts/ops/exo_gpu_probe.sh --noshard
```

**Mounts required (already in manifests):**
```yaml
- name: dev-dri
  hostPath:
    path: /dev/dri
- name: dev-kfd
  hostPath:
    path: /dev/kfd
- name: firmware
  hostPath:
    path: /lib/firmware
    type: Directory
- name: cuda-libs          # Jetson/NVIDIA CUDA libs
  hostPath:
    path: /usr/local/cuda
    type: DirectoryOrCreate
- name: tegra-libs         # Jetson-specific libs
  hostPath:
    path: /usr/lib/aarch64-linux-gnu/tegra
    type: DirectoryOrCreate
```

**NVIDIA Jetson / CUDA:**
- Keep the NVIDIA Container Runtime enabled so `libcuda.so.1` is mounted.
- Default pods bind-mount `/usr/local/cuda` and `/usr/lib/aarch64-linux-gnu/tegra`
  read-only. Ensure these paths exist on the Jetson node and contain CUDA libs.
- Re-run `scripts/ops/exo_gpu_probe.sh` to confirm Device=`GPU`/`CUDA`.

## Tips & Tricks (DevOps)

### Performance & Networking
- **Mac-First Optimization**: Exo is heavily optimized for Apple Silicon (MLX) and Thunderbolt networking. On Linux clusters, ensure high-bandwidth links (10GbE+) for optimal tensor parallelism.
- **Host Networking**: K3s deployments often require `hostNetwork: true` to facilitate proper peer discovery via UDP/5678 and direct hardware access.
- **Linux Limitations**: As of late 2025, Exo on Linux primarily targets CPU inference. CUDA support is experimental. For heavy GPU workloads on Linux/NVIDIA, consider keeping KubeAI/vLLM as a fallback until Exo's CUDA support matures.
- **Model Partitioning**: Exo uses "Topology-Aware Auto Parallelism". Ensure your nodes have accurate resource reporting so the scheduler can split models effectively based on VRAM and link speed.

## Shardability Preflight

Before downloading, validate if a model can shard (index file available):

```bash
scripts/ops/exo_model_preflight.sh llama-3.2-1b llama-3.2-3b
```

## Non-Shardable Models (Single Node)

If a model does not provide `model.safetensors.index.json`, use the single-node
deployment to avoid full model copies on every node:

```bash
kubectl apply -f deploy/k3s/exo/exo-noshard.yaml
```

Endpoint:

- **Cluster DNS**: `http://exo-noshard-api.exo-system.svc.cluster.local:80/v1`
- **Cache Path**: `/models/exo-noshard` on the selected node

## Cache Management

```bash
scripts/ops/exo_cache_manage.sh progress
scripts/ops/exo_cache_manage.sh list
scripts/ops/exo_cache_manage.sh delete llama-3.2-1b
scripts/ops/exo_cache_manage.sh prune-partials --days 3
```


### Chat Completion
```bash
curl -X POST http://exo-api.exo-system/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "mlx-community/gemma-2b-it-4bit",
    "messages": [
      {"role": "user", "content": "Explain quantum computing in simple terms"}
    ],
    "max_tokens": 500
  }'
```

## Troubleshooting

### Check Pod Status
```bash
kubectl get pods -n exo-system -l app=exo
```

### View Logs
```bash
kubectl logs -n exo-system -l app=exo --tail=100
```

### Test Discovery
```bash
kubectl logs -n exo-system -l app=exo | grep -i "discovered peer"
```

## Migration from KubeAI

1. Deploy Exo: `kubectl apply -k deploy/k3s/exo/`
2. Test API: Verify endpoints work
3. Update Open-WebUI: Point to `http://exo-api/v1`
4. Scale down KubeAI: `kubectl scale deployment kubeai --replicas=0`
5. Validate: Test inference via Open-WebUI
6. Cleanup: Remove KubeAI resources after validation period

## References

- **Exo GitHub**: https://github.com/exo-explore/exo
