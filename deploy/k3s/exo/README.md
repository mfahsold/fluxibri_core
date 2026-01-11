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

- `exo-noshard` is still the only stable pod (`1/1 Running` on `codeai-fluxibriserver`) and serves inference while the distributed shards remain offline.
- Each `exo-node-*` pod hits `ImagePullBackOff`: kubelet reports `http: server gave HTTP response to HTTPS client` for `192.168.1.12:5000/exo:latest` despite relying on `deploy/k3s/registry-tls-secure/setup-registry-tls.sh` to emit a CA, populate `/etc/rancher/k3s/registries.yaml`, and install the NAT rules that rewrite `tcp/5000` → registry ClusterIP. The helper restarts the k3s services, but the nftables backend removes the NAT jump so the TLS handshake never completes and the NodePort stays unreachable.
- `exo-vllm-0` continues to crash with `RuntimeError: Engine process failed to start` and `zmq.error.ZMQError('Operation not supported')`, so the runtime never opens port `8000` and readiness fails even if image pulls eventually succeed.
- Pod security / host networking constraints still apply, but the two blockers above must be resolved before we revisit them.

Until those blockers are cleared, keep routing inference traffic through `exo-noshard` and follow the short-term actions in [docs/3_reference/status/DISTRIBUTED_INFERENCE_STATUS_2026-01-17.md](../../docs/3_reference/status/DISTRIBUTED_INFERENCE_STATUS_2026-01-17.md) for next checkpoints.

### Immediate remediation actions
1. Modify `setup-registry-tls.sh` (or add a companion script) so it configures the NAT with native `nft` syntax or `ip route add local` instead of relying on legacy `iptables -t nat` commands, rerun the helper, and re-test `curl -vk https://192.168.1.12:30500/v2/_catalog` from every worker until TLS handshakes succeed without HTTP→HTTPS downgrade logs.
2. When the secure registry is reachable, redeploy the `exo-node` DaemonSet and `exo-vllm` StatefulSet so kubelet can pull `192.168.1.12:5000/exo:latest`; verify the pods progress beyond `ImagePullBackOff`.
3. Capture the `exo-vllm-0` logs, inspect the `pyzmq`/`uvloop` versions via `kubectl run --rm -i --namespace=kubeai-system python -- py -m pip show pyzmq uvloop`, and apply any dependency patch or configuration tweak that eliminates `zmq.error.ZMQError('Operation not supported')`.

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
