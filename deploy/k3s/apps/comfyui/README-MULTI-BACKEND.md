---
title: "ComfyUI Multi-Backend Setup"
updated: 2026-01-09
---

# ComfyUI Multi-Backend Setup

This configuration allows ComfyUI to run on different hardware backends:
- **Jetson NVIDIA GPU** (codeaijetson-desktop)
- **AMD RX 7900 XTX GPU** (codeai-fluxibriserver)
- **CPU Fallback** (any high-performance node)

## Architecture

```
┌─────────────────────────────────────────┐
│         comfyui Service                 │
│      (Load Balancer + Routing)          │
└─────────────────┬───────────────────────┘
                  │
         ┌────────┼────────┐
         │        │        │
    ┌────▼───┐ ┌─▼─────┐ ┌▼─────┐
    │Jetson  │ │  AMD  │ │ CPU  │
    │NVIDIA  │ │ ROCm  │ │      │
    └────────┘ └───────┘ └──────┘
```

## Current Status

### Problems with Existing Deployment

1. **Jetson GPU not accessible:**
   - Error: `RuntimeError: Found no NVIDIA driver on your system`
   - Fix: Added `/dev/dri` volume mount
   - Fix: Updated resource limits and environment variables

2. **No CPU fallback:**
   - Previous setup required GPU
   - New setup has CPU-only deployment

3. **No AMD GPU support:**
   - Previous setup only targeted Jetson
   - New setup includes AMD ROCm backend

## Deployment Strategy

### 1. **Build Images**

```bash
cd /home/matthias/fluxibri_core/deploy/k3s/apps/comfyui

# Build CPU image
docker build -f Dockerfile.cpu -t registry.registry.svc.cluster.local:5000/fluxibri/comfyui:cpu .
docker push registry.registry.svc.cluster.local:5000/fluxibri/comfyui:cpu

# Build AMD image
docker build -f Dockerfile.amd -t registry.registry.svc.cluster.local:5000/fluxibri/comfyui:amd .
docker push registry.registry.svc.cluster.local:5000/fluxibri/comfyui:amd

# Jetson image already exists:
# registry.registry.svc.cluster.local:5000/fluxibri/comfyui:v1
```

### 2. **Delete Old Deployment**

```bash
kubectl delete deployment comfyui -n kubeai-system
# Keep the service if it exists
```

### 3. **Deploy Multi-Backend**

```bash
kubectl apply -f comfyui-multi-backend.yaml
```

### 4. **Verify Deployment**

```bash
# Check all backends
kubectl get pods -n kubeai-system -l app=comfyui

# Expected output:
# comfyui-jetson-xxx   1/1  Running
# comfyui-amd-xxx      1/1  Running
# comfyui-cpu-xxx      0/1  Pending  (scaled to 0)

# Check service
kubectl get svc -n kubeai-system comfyui

# Test access
curl http://comfyui.fluxibri.lan
```

## Load Balancing

The service uses **SessionAffinity: ClientIP** to ensure:
- Same client gets routed to same backend
- Workflows are completed on the same backend
- 1-hour session timeout

## Scaling

### Manual Scaling

```bash
# Scale Jetson backend
kubectl scale deployment comfyui-jetson -n kubeai-system --replicas=2

# Scale AMD backend
kubectl scale deployment comfyui-amd -n kubeai-system --replicas=1

# Scale CPU backend (for overflow)
kubectl scale deployment comfyui-cpu -n kubeai-system --replicas=1
```

### Auto-Scaling with KEDA

The existing KEDA scalers can be adapted:
- `keda-comfyui-scaler.yaml` - For GPU backends
- `keda-comfyui-cpu-scaler.yaml` - For CPU backend

## Resource Requirements

| Backend | CPU | Memory | GPU | Storage |
|---------|-----|--------|-----|---------|
| Jetson  | 2   | 4-6 GB | 1 NVIDIA | Shared 50GB |
| AMD GPU | 4   | 8-16 GB | 1 AMD | Shared 50GB |
| CPU     | 2-4 | 4-8 GB | 0 | Shared 50GB |

## Troubleshooting

### Jetson GPU Not Found

```bash
# Check GPU device plugin
kubectl get pods -n kube-system | grep nvidia

# Check pod events
kubectl describe pod -n kubeai-system comfyui-jetson-xxx

# Check logs
kubectl logs -n kubeai-system comfyui-jetson-xxx

# Verify GPU allocation
kubectl describe node codeaijetson-desktop | grep nvidia.com/gpu
```

### AMD GPU Not Found

```bash
# Check GPU device plugin
kubectl get pods -n kube-system | grep amd-gpu

# Check ROCm
kubectl logs -n kubeai-system comfyui-amd-xxx | grep -i rocm

# Verify GPU allocation
kubectl describe node codeai-fluxibriserver | grep amd.com/gpu
```

### Performance Issues

```bash
# Check resource usage
kubectl top pods -n kubeai-system -l app=comfyui

# Check which backend is handling requests
kubectl logs -n kubeai-system -l app=comfyui --tail=20
```

## Model Management

All backends share the same models via PVC:
- Location: `/app/models`
- Shared across all replicas
- Download models once, use everywhere

```bash
# List models
kubectl exec -n kubeai-system comfyui-jetson-xxx -- ls -lh /app/models

# Download models (example)
kubectl exec -n kubeai-system comfyui-jetson-xxx -- wget -P /app/models/checkpoints https://...
```

## Network Access

- **Internal:** `http://comfyui.kubeai-system.svc.cluster.local`
- **Ingress:** `http://comfyui.fluxibri.lan`

## Performance Comparison

| Backend | Speed | Quality | Best For |
|---------|-------|---------|----------|
| Jetson NVIDIA | Fast | High | General use |
| AMD RX 7900 XTX | Very Fast | High | Heavy workloads |
| CPU | Slow | High | Fallback only |

## Next Steps

1. Build and push container images
2. Delete old deployment
3. Apply new multi-backend configuration
4. Test each backend individually
5. Verify load balancing
6. Configure KEDA auto-scaling (optional)
7. Monitor performance

## Migration Path

### Option 1: Clean Migration (Recommended)

```bash
# 1. Backup existing data
kubectl exec -n kubeai-system comfyui-xxx -- tar -czf /tmp/comfyui-backup.tar.gz /app/output /app/models

# 2. Delete old deployment
kubectl delete deployment comfyui -n kubeai-system

# 3. Apply new configuration
kubectl apply -f comfyui-multi-backend.yaml

# 4. Restore data if needed
```

### Option 2: Gradual Migration

```bash
# 1. Deploy new backends with different service name
# 2. Test thoroughly
# 3. Switch DNS/Ingress to new service
# 4. Delete old deployment
```

## Monitoring

Add Prometheus ServiceMonitors:

```yaml
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: comfyui
  namespace: kubeai-system
spec:
  selector:
    matchLabels:
      app: comfyui
  endpoints:
  - port: http
    path: /metrics
```

## Support

- Jetson Image: Based on `dustynv/l4t-pytorch:r36.2.0`
- AMD Image: Based on `rocm/pytorch:rocm6.2`
- CPU Image: Based on `python:3.10-slim`

For issues, check:
1. Pod logs: `kubectl logs -n kubeai-system <pod-name>`
2. Pod events: `kubectl describe pod -n kubeai-system <pod-name>`
3. GPU availability: `kubectl describe node <node-name>`
