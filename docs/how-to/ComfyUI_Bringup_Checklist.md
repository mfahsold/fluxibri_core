---
title: "ComfyUI Bring-up Checklist"
summary: "Step-by-step activation guide for the ComfyUI deployment used alongside KubeAI, Open WebUI, and n8n."
updated: 2025-11-17
---

## Overview
This checklist converts the declarative ComfyUI manifests under `deploy/k3s/bases/comfyui/` into a running, GPU-backed service that shares the unified session contract and the canonical `https://kubeai.fluxibri.lan` ingress surface.

## Prerequisites

- At least one AMD RDNA3 GPU node (labels `gpu-type=amd-rdna3`, `kubeai.org/device=amd-gpu`).
- NGINX Ingress Controller installed (Traefik alone cannot route the ExternalName service used by the KEDA interceptor).
- Model storage PVCs (`comfyui-models`, `comfyui-output`, `comfyui-custom-nodes`) created via `kubectl apply -f deploy/storage` bundles or `kubectl create pvc ...` commands.
- KubeAI gateway reachable at `https://kubeai.fluxibri.lan/openai/v1`.

## Activation Steps

1. **Sync SDXL/Lightning models into the PVC**
   - Mount the PVC on a helper pod or SCP the checkpoints into `/workspace/ComfyUI/models/`.
   - Minimum set: `sdxl_lightning_4step_lora.safetensors`, `sdxl_base_1.0.safetensors`, `sdxl_refiner_1.0.safetensors`.

1. **Enable GPU scheduling**
   - Verify node labels: `kubectl get nodes -L gpu-type,kubeai\.org/device`.
   - Confirm ROCm device files are exposed (`/dev/dri`, `/dev/kfd`).

1. **Apply the base deployment**

```bash
kubectl apply -k deploy/k3s/bases/comfyui
```

- Deployment starts scaled to zero; KEDA handles scale-out on demand.

1. **Wire ingress + DNS**
   - Ensure `comfyui.fluxibri.lan` resolves to the NGINX ingress IP.
   - Confirm TLS secret `comfyui-nginx-tls` exists (cert-manager or manual secret).

1. **Expose to Open WebUI**
   - In Open WebUI, navigate to **Settings → Images** and set `ComfyUI Base URL` to `https://comfyui.fluxibri.lan`.
   - Save and test using the built-in SDXL workflow.

## Verification

1. Trigger a render:

```bash
curl -X POST https://comfyui.fluxibri.lan/prompt \
  -H 'Content-Type: application/json' \
  -d '{"prompt":{"3":{"inputs":{"text":"fluxibri test render","seed":42}}}}'
```

1. Watch the autoscaler:

```bash
watch kubectl get deploy,pod -n kubeai-system -l app=comfyui
```

1. Confirm session tagging:
   - Open WebUI image responses now embed `extra_pnginfo.session_id` matching the ULID logged by the KubeAI gateway.

## Rollback

```bash
kubectl delete -k deploy/k3s/bases/comfyui
kubectl delete pvc comfyui-models comfyui-output comfyui-custom-nodes -n kubeai-system
```
