# Exo Distributed Inference Deployment

Deploy Exo as a DaemonSet for distributed P2P inference across heterogeneous cluster nodes.

## Quick Start

```bash
# From deploy/k3s directory
make deploy-exo

# Or directly with kustomize
kubectl apply -k exo/

# Run stability tests
../../scripts/ops/exo_stability_test.sh --quick
```

## Prerequisites

1. **EXO Docker Image** - Build and push to your registry:
   ```bash
   # From repository root
   make build-exo
   ```

2. **exo-system namespace** - Created automatically by kustomize

3. **Model Storage** - Each node needs `/var/lib/exo-models` directory:
   ```bash
   # On each node (or via DaemonSet init)
   sudo mkdir -p /var/lib/exo-models
   sudo chmod 777 /var/lib/exo-models
   ```

## Architecture

```
+-------------------------------------------------------------+
|                    Exo DaemonSet                             |
|  (runs on all nodes, P2P discovery via UDP port 5678)        |
+---------+-----------------+-----------------+----------------+
| Node 1  |  Node 2         |  Node 3         |  Node 4        |
| ARM64   |  x86-64 + AMD   |  Jetson Orin    |  x86 CPU-only  |
| CPU-only|  GPU (ROCm)     |  GPU (CUDA)     |  (fallback)    |
+---------+-----------------+-----------------+----------------+
                           |
                           v
                    exo-api Service
                   (ClusterIP:52415)
                           |
            +--------------+--------------+
            |                             |
            v                             v
     Ingress (Traefik)            NodePort Service
   https://exo.<domain>/v1        <any-node>:30415/v1
```

## Endpoints

| Type | URL |
|------|-----|
| Cluster DNS | `http://exo-api.exo-system.svc.cluster.local:52415/v1` |
| Ingress | `https://exo.fluxibri.lan/v1` |
| NodePort | `http://<any-node-ip>:30415/v1` |

## Stability Features

- **Health Probes**: Startup, readiness, and liveness probes for automatic recovery
- **PodDisruptionBudget**: Ensures at least 1 pod remains available during updates
- **Generous Timeouts**: 5-minute startup allowance for model loading
- **Auto-restart**: Pods automatically restart on failure with exponential backoff

## Verify Deployment

```bash
# Quick stability check
./scripts/ops/exo_stability_test.sh --quick

# Full test suite including inference
./scripts/ops/exo_stability_test.sh --full

# Check pods manually
kubectl -n exo-system get pods -l app=exo -o wide

# Check logs
kubectl -n exo-system logs -l app=exo --tail=50

# Test API
kubectl -n exo-system run curl --rm -it --image=curlimages/curl -- \
  curl -s http://exo-api:52415/v1/models | jq
```

## Configuration

### Environment Variables

Set in `exo.yaml`:

| Variable | Default | Description |
|----------|---------|-------------|
| `EXO_HOME` | `/models/exo` | Exo cache directory |
| `HF_HOME` | `/models/huggingface` | Hugging Face cache |
| `TINYGRAD_DEBUG` | `0` | Debug output level |

### GPU Support Patches

Hardware-specific optimizations are applied via Kustomize patches:

| Patch | Backend | Env Variables |
|-------|---------|---------------|
| `amd-rocm-optimization.yaml` | AMD | `TINYGRAD_DEVICE=AMD`, `HSA_OVERRIDE_GFX_VERSION=11.0.0` |
| `nvidia-cuda-optimization.yaml` | NVIDIA | `TINYGRAD_DEVICE=CUDA`, `CUDA_VISIBLE_DEVICES=0` |
| `cpu-fallback.yaml` | CPU | `TINYGRAD_DEVICE=CLANG`, `OMP_NUM_THREADS=4` |

### Model Configuration

See `model-config.yaml` for supported models with memory requirements and shardability info.

Recommended starter models:
- **llama-3.2-1b** (4GB) - Works on any node
- **llama-3.2-3b** (8GB) - Good quality/speed balance
- **moondream2** (4GB) - Tiny vision model, ARM64 compatible

## Troubleshooting

### Pods not starting
```bash
kubectl -n exo-system describe pod -l app=exo
kubectl -n exo-system logs -l app=exo --previous
```

### Discovery issues
Exo uses UDP broadcast on port 5678. If nodes can't discover each other:
1. Check network policies allow UDP 5678
2. Verify `hostNetwork: true` in DaemonSet
3. Consider mesh VPN (Netbird) for cross-subnet discovery

### Model download stuck
```bash
# Check download progress
kubectl -n exo-system exec -it <pod> -- ls -la /models/exo/
```

### High error count in logs
```bash
# Check for errors
kubectl -n exo-system logs -l app=exo --tail=100 | grep -i error

# Run diagnostics
./scripts/ops/exo_stability_test.sh --full
```

## Files

| File | Description |
|------|-------------|
| `exo.yaml` | DaemonSet, Services, PodDisruptionBudget |
| `ingress-exo.yaml` | Traefik Ingress + Middleware + NodePort |
| `exo-noshard.yaml` | Single-node deployment (non-shardable models) |
| `model-config.yaml` | Supported models and hardware recommendations |
| `kustomization.yaml` | Kustomize configuration |
| `patches/*.yaml` | Hardware-specific GPU optimizations |
