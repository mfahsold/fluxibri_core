---
title: "ComfyUI Infrastructure-as-Code Guide"
summary: "Roll out ComfyUI with KEDA HTTP autoscaling and PVC-backed models using reproducible manifests across Compose and K3s."
updated: 2025-11-18
---

# ComfyUI Infrastructure-as-Code Guide

This guide mirrors the n8n IaC workflow for ComfyUI so GPU image generation can be rebuilt from git without manual clicks. It covers both K3s (production) and the optional Docker Compose automation profile so operators can test flows locally before promoting changes.

## 🗺️ Topology Overview

```
Clients → (Traefik passthrough) → NGINX Ingress (comfyui) → KEDA HTTP Interceptor
        → comfyui Service → comfyui Deployment (ROCm container on GPU node)
                ↘ PVCs: comfyui-models, comfyui-output, comfyui-custom-nodes
```

Key components defined as code:

- `deploy/k3s/comfyui-keda-deployment.yaml` – Service, Deployment, HTTPScaledObject, ingress.
- `deploy/k3s/keda-comfyui-scaler.yaml` & `deploy/k3s/keda-comfyui-cpu-scaler.yaml` – Prometheus/CPU autoscaling.
- `deploy/k3s/jobs/sdxl-models-downloader.yaml` – Optional model sync job into the `comfyui-models` PVC.
- `scripts/cluster/comfyui_start.sh` / `scripts/test_comfyui_quick.sh` – Operational helpers (documented so they remain part of the IaC workflow).

## ⚙️ Environment Variable Reference

| Variable | Default (K3s) | Purpose | Notes |
|----------|---------------|---------|-------|
| `HSA_OVERRIDE_GFX_VERSION` | `11.0.0` | Forces RDNA3 profile for ROCm | Update if GPU architecture changes (e.g., `10.3.0` for RDNA2). |
| `ROCR_VISIBLE_DEVICES`, `HIP_VISIBLE_DEVICES`, `GPU_DEVICE_ORDINAL` | `0` | Pins container to GPU 0 | Keep aligned with node-level GPU partitioning. |
| `CLI_ARGS` | `--listen 0.0.0.0 --port 8188` | Exposes UI to cluster ingress | Add `--preview-method auto` etc. as needed. |
| `COMFYUI_MODEL_PATH` | `/workspace/ComfyUI/models` (implicit) | Root for checkpoints | Use PVC mounts instead of baking models into the image. |
| `COMFYUI_CUSTOM_NODE_PATH` | `/workspace/ComfyUI/custom_nodes` | Custom nodes | Backed by PVC so git-based updates are tracked. |
| `KEDA_HOSTS` | `comfyui.fluxibri.lan` (HTTPScaledObject) | Hosts served by HTTP interceptor | Extend when staging domains are introduced. |

All runtime knobs belong in manifests or `.env.local`. Avoid mutating the container via `kubectl exec` because those changes are not reproducible.

## 📦 PVC & Model Lifecycle

| PVC | Size | Mount | Source of Truth |
|-----|------|-------|-----------------|
| `comfyui-models` | 200Gi | `/workspace/ComfyUI/models` | Managed via downloader job or `rsync` from `/models/axera`. |
| `comfyui-output` | 50Gi | `/workspace/ComfyUI/output` | Backed up nightly with `restic`. |
| `comfyui-custom-nodes` | 10Gi | `/workspace/ComfyUI/custom_nodes` | Contains git submodules or tarballs tracked in `infra/comfyui/custom_nodes/`. |

**IaC workflow**:

1. Stage new models in `/models/axera` (see `scripts/models/sync_axera_models.sh`).
2. Update downloader job manifest when adding large checkpoints so clusters bootstrap automatically.
3. Commit PVC size changes to the deployment manifest and include reasoning in `CHANGELOG.md`.

## 🚀 Deployment Steps (K3s)

1. **Edit manifests** – Update `deploy/k3s/comfyui-keda-deployment.yaml` or the scaler files with desired changes (environment variables, resources, ingress hostnames, etc.).
2. **Validate locally** – Run `./scripts/test_comfyui_quick.sh` against a dev cluster; it surfaces pending pods, PVC issues, and ingress reachability.
3. **Apply** –
   ```bash
   kubectl apply -f deploy/k3s/comfyui-keda-deployment.yaml
   kubectl apply -f deploy/k3s/keda-comfyui-scaler.yaml
   ```
4. **Observe** – `kubectl get pods -n kubeai-system -w | grep comfyui` ensures KEDA scales from 0→1 on demand.
5. **Ingress test** – `curl -vk https://comfyui.fluxibri.lan/` should return the HTML shell even when pods are scaled down (KEDA intercepts and spins a pod up).

## 🐳 Optional Compose Automation Profile

While ComfyUI primarily runs on the GPU worker inside K3s, you can reuse the same env vars inside a Compose profile for laptop demos:

```yaml
depends_on:
  - redis
services:
  comfyui:
    image: corundex/comfyui-rocm:latest
    env_file:
      - ../../.env
      - ../../.env.local
    environment:
      CLI_ARGS: "--listen 0.0.0.0 --port 8188"
      HSA_OVERRIDE_GFX_VERSION: "11.0.0"
    ports:
      - "8188:8188"
    volumes:
      - ../../models/comfyui:/workspace/ComfyUI/models
```

Keep this snippet in sync with the K3s manifest so feature flags behave identically. If GPU passthrough is unavailable, run the container on CPU for UI regression checks only.

## 📊 Autoscaling & Priority Classes

- **HTTPScaledObject** (`comfyui-keda-deployment.yaml`) ensures cold-start scaling via the KEDA HTTP add-on.
- **Prometheus ScaledObject** (`keda-comfyui-scaler.yaml`) monitors `comfyui_queue_pending` and provides scale-to-zero semantics when no jobs are queued.
- **Priority class** `gpu-low-priority` lets high-priority LLM workers preempt ComfyUI if the GPU must be reclaimed. Document every priority change inside `docs/architecture/RESOURCE_STRATEGY.md`.

## ✅ Validation Checklist

- `kubectl wait --for=condition=available deployment/comfyui -n kubeai-system --timeout=120s` after a manual scale-up.
- `curl -s https://comfyui.fluxibri.lan` returns HTTP 200 after ingress+TLS provisioning.
- `kubectl logs -n kubeai-system deployment/comfyui | grep -i rocm` shows ROCm initialization without errors.
- `redis-cli -n 0 LLEN comfyui:queue:pending` stays near zero during idle periods; spikes trigger KEDA scale-up.
- `./scripts/check-comfyui-availability.sh` reports PVCs as **Bound** and lists expected checkpoints.

## 🛠️ Troubleshooting

| Symptom | Likely Cause | Fix |
|---------|--------------|-----|
| Pod stuck in `Pending` | GPU node tainted/offline | Check `kubectl describe node` and confirm tolerations + labels. |
| KEDA never scales up | Missing `keda-interceptor-proxy` ExternalName or NGINX ingress | Re-apply `comfyui-keda-deployment.yaml` to recreate intercept chain. |
| Missing models | PVC not mounted or downloader job failed | Inspect `deploy/k3s/jobs/sdxl-models-downloader.yaml` logs and rerun job. |
| Web UI times out | Ingress hitting Traefik instead of NGINX | Ensure DNS points to NGINX ingress IP and annotation `ingressClassName: nginx` is present. |

## 📚 References

- [KEDA HTTP Add-on Migration to NGINX](../technical/guides/KEDA_HTTP_Addon_Migration_NGINX.md)
- [K3s Scale-to-Zero Comparison](../K3S_SCALE_TO_ZERO_COMPARISON_2025_11_12.md) – rationale for hybrid scaling strategy.
- [`scripts/cluster/comfyui_start.sh`](../../scripts/cluster/comfyui_start.sh) – documented operational runbook.
- [`scripts/test_comfyui_quick.sh`](../../scripts/test_comfyui_quick.sh) – quick validation harness.

Keeping ComfyUI declarative like this means we can tear down the GPU worker or promote new hardware while preserving deterministic rebuilds.
