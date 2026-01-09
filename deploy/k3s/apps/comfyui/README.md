---
title: "ComfyUI Deployment (SOTA Scale-to-Zero)"
updated: 2026-01-09
---

# ComfyUI Deployment (SOTA Scale-to-Zero)

This directory contains the manifests for deploying ComfyUI with advanced **Scale-to-Zero** capabilities using KEDA (Kubernetes Event-driven Autoscaling).

## Architecture

The deployment uses a **Hybrid Scaling Strategy**:
1.  **Scale-to-Zero**: The GPU pod is terminated when idle to save energy and free up the GPU for LLM inference.
2.  **HTTP Interceptor**: KEDA intercepts incoming HTTP requests and holds them while the pod spins up.
3.  **Priority Preemption**: ComfyUI runs at `gpu-low-priority`, allowing critical LLM workloads to preempt it if necessary.

## Files

- **`comfyui-keda-deployment.yaml`**: The main deployment manifest. Includes:
    - `Deployment`: The ComfyUI pod spec (ROCm image, GPU resources).
    - `Service`: ClusterIP service.
    - `HTTPScaledObject`: KEDA configuration for HTTP traffic monitoring.
    - `Ingress`: Routing configuration via NGINX (required for KEDA interceptor compatibility).
- **`comfyui-scale-to-zero.yaml`**: (Legacy) CPU-based HPA approach.
- **`comfyui-scale-to-zero-hybrid.yaml`**: (Legacy) Manual/Time-based hybrid approach.
- **`keda-comfyui-scaler.yaml`**: KEDA ScaledObject for queue-based scaling (if used).

## Usage

To deploy the full stack:
```bash
kubectl apply -f deploy/k3s/apps/comfyui/comfyui-keda-deployment.yaml
```

## Requirements

- **KEDA**: Must be installed in the cluster (`keda` namespace).
- **KEDA HTTP Add-on**: Required for HTTP interception.
- **NGINX Ingress**: Required for `ExternalName` service routing (Traefik has limitations here).
- **AMD GPU Node**: Labeled with `gpu-type: amd-rdna3`.
