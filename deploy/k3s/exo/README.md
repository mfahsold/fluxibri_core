---
title: "Exo Distributed Inference"
summary: "Deploy and operate Exo in the Fluxibri K3s cluster."
updated: 2025-12-20
---

# Exo Distributed Inference

Exo provides distributed inference across multiple Kubernetes nodes using automatic device discovery and model sharding.

## Architecture

- **DaemonSet**: Runs on all K3s nodes for distributed compute
- **UDP Discovery**: Port 5678 for automatic peer discovery
- **ChatGPT-compatible API**: Port 52415 (OpenAI-compatible)
- **Automatic Sharding**: Models are automatically sharded across available nodes
- **Inference Engine**: TinyGrad (CPU/GPU support)

## Current Version

- **Exo Commit**: `5f18faec1758ffa79d6db1d463b4b8bca211a0a8` (stable, multi-arch)
- **Container Tag**: `192.168.1.12:5000/exo:stable-5f18fae-torch2`
- **Base Image**:
  - AMD64: `python:3.12-slim-bookworm`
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
  -t 192.168.1.12:5000/exo:stable-5f18fae-torch2 \
  -f deploy/k3s/exo/Dockerfile .
docker push 192.168.1.12:5000/exo:stable-5f18fae-torch2
```
If the build fails on ARM64 for `pyamdgpuinfo`, ensure the base stage includes `libdrm-dev` and `pkg-config` (added in the Dockerfile).

### Staging Test (Single Node)
```bash
kubectl apply -f deploy/k3s/exo/exo-test.yaml
kubectl logs -n kubeai-system -l app=exo-test -f
```

## API Usage

### List Models
```bash
curl http://exo-api.kubeai-system/v1/models
```

## Hardware Acceleration (Experimental)

To enable GPU support on non-Apple hardware, the container includes OpenCL and is compatible with host-mounted drivers.

**NVIDIA Jetson (CUDA):**
Ensure the NVIDIA Container Runtime is configured. TinyGrad will auto-detect CUDA if `libcuda.so.1` is available.
```yaml
resources:
  limits:
    nvidia.com/gpu: 1
```

**AMD GPU (OpenCL/HIP):**
Mount the DRI devices and ROCm paths.
```yaml
securityContext:
  privileged: true # Simplest way to access /dev/kfd
volumeMounts:
  - mountPath: /dev/dri
    name: dev-dri
  - mountPath: /dev/kfd
    name: dev-kfd
```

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

- **Cluster DNS**: `http://exo-noshard-api.kubeai-system.svc.cluster.local:80/v1`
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
curl -X POST http://exo-api.kubeai-system/v1/chat/completions \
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
kubectl get pods -n kubeai-system -l app=exo
```

### View Logs
```bash
kubectl logs -n kubeai-system -l app=exo --tail=100
```

### Test Discovery
```bash
kubectl logs -n kubeai-system -l app=exo | grep -i "discovered peer"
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
