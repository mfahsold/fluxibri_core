---
title: "Archived ComfyUI Deployment Variants"
summary: "Legacy experimental deployments - replaced by comfyui.yaml + comfyui-multi-backend.yaml"
updated: 2026-01-06
---

# Archived ComfyUI Deployments

## Reason for Archival

These files violated DRY principles by duplicating the same ComfyUI configuration with minor variations. They have been replaced by:

- **Primary:** `deploy/k3s/apps/comfyui/comfyui.yaml` - Standard deployment
- **Multi-backend:** `deploy/k3s/apps/comfyui/comfyui-multi-backend.yaml` - GPU/CPU variants with Kustomize overlays

## Archived Files

1. **comfyui-jetson-fixed.yaml** - CPU-only Jetson deployment
2. **comfyui-jetson-gpu-privileged.yaml** - Privileged mode GPU access (security risk)
3. **comfyui-jetson-gpu-runtimeclass.yaml** - RuntimeClass approach (same as #2)
4. **comfyui-keda-deployment.yaml** - KEDA autoscaling (use keda-comfyui-scaler.yaml instead)
5. **comfyui-scale-to-zero.yaml** - Scale-to-zero experiment (incomplete)
6. **comfyui-scale-to-zero-hybrid.yaml** - Hybrid scaling experiment (incomplete)

## Migration Path

**Old pattern (violates DRY):**
```bash
# 3 different Jetson files with hardcoded differences
kubectl apply -f comfyui-jetson-fixed.yaml       # CPU mode
kubectl apply -f comfyui-jetson-gpu-privileged.yaml  # GPU privileged
kubectl apply -f comfyui-jetson-gpu-runtimeclass.yaml  # GPU runtime
```

**New pattern (DRY with Kustomize):**
```bash
# Single base + overlays
cd deploy/k3s/apps/comfyui
kubectl apply -k overlays/jetson-cpu/
kubectl apply -k overlays/jetson-gpu/
```

## Lessons Learned

- **Don't duplicate full deployments** - Use Kustomize patches
- **Don't hardcode node names** - Use nodeSelector labels
- **Don't hardcode images** - Reference config-global.yaml
- **Don't experiment in production manifests** - Use separate experiment directory

## Date Archived

2026-01-06
