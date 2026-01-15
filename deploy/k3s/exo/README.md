# Exo Distributed Inference Deployment

Deploy Exo as a DaemonSet for distributed P2P inference across all cluster nodes.

## Quick Start

```bash
# From deploy/k3s directory
make deploy-exo

# Or directly with kustomize
kubectl apply -k exo/
```

## Prerequisites

1. **EXO Docker Image** - Build and push to your registry:
   ```bash
   # From repository root
   make build-exo
   ```

2. **kubeai-system namespace** - Create if it doesn't exist:
   ```bash
   kubectl create namespace kubeai-system --dry-run=client -o yaml | kubectl apply -f -
   ```

3. **Model Storage** - Each node needs `/var/lib/exo-models` directory:
   ```bash
   # On each node (or via DaemonSet init)
   sudo mkdir -p /var/lib/exo-models
   sudo chmod 777 /var/lib/exo-models
   ```

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│                    Exo DaemonSet                        │
│  (runs on all nodes, P2P discovery via UDP port 5678)   │
├─────────────────────────────────────────────────────────┤
│  Node 1 (ARM64)  │  Node 2 (AMD64)  │  Node 3 (Jetson)  │
│  ├─ exo-node     │  ├─ exo-node     │  ├─ exo-node      │
│  └─ GPU: none    │  └─ GPU: ROCm    │  └─ GPU: CUDA     │
└─────────────────────────────────────────────────────────┘
                           │
                           ▼
                    exo-api Service
                   (ClusterIP:52415)
                           │
                           ▼
                    Ingress (Traefik)
                  https://exo.<domain>/v1
```

## Endpoints

| Type | URL |
|------|-----|
| Cluster DNS | `http://exo-api.kubeai-system.svc.cluster.local:52415/v1` |
| Ingress | `https://exo.<your-domain>/v1` |

## Verify Deployment

```bash
# Check pods
kubectl -n kubeai-system get pods -l app=exo -o wide

# Check logs
kubectl -n kubeai-system logs -l app=exo --tail=50

# Test API
kubectl -n kubeai-system run curl --rm -it --image=curlimages/curl -- \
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
| `HSA_OVERRIDE_GFX_VERSION` | `11.0.0` | AMD GPU version override |

### GPU Support

The DaemonSet includes patches for:
- **AMD ROCm** - Automatic via `/dev/dri` and `/dev/kfd` mounts
- **NVIDIA CUDA** - Via `cuda-libs` and `tegra-libs` mounts (Jetson)
- **CPU Fallback** - TinyGrad CLANG backend for nodes without GPU

## Troubleshooting

### Pods not starting
```bash
kubectl -n kubeai-system describe pod -l app=exo
kubectl -n kubeai-system logs -l app=exo --previous
```

### Discovery issues
Exo uses UDP broadcast on port 5678. If nodes can't discover each other:
1. Check network policies allow UDP 5678
2. Verify `hostNetwork: true` in DaemonSet
3. Consider mesh VPN (Netbird) for cross-subnet discovery

### Model download stuck
```bash
# Check download progress
kubectl -n kubeai-system exec -it <pod> -- ls -la /models/exo/
```

## Files

| File | Description |
|------|-------------|
| `exo.yaml` | DaemonSet + Services |
| `ingress-exo.yaml` | Traefik Ingress + Middlewares |
| `exo-noshard.yaml` | Single-node deployment (non-shardable models) |
| `kustomization.yaml` | Kustomize configuration |
| `patches/*.yaml` | Hardware-specific optimizations |
