---
title: "App Stack Profiles (Core vs. Optional)"
summary: "Keep only the needed pods: core profile (Open WebUI + n8n + Qdrant + shared storage) vs. optional workloads."
updated: 2025-12-16
---

# App Stack Profiles

Goal: run only the essential pods by default and keep everything else opt-in.

## Core Profile (deploy)
- **Open WebUI**: `deploy/k3s/apps/open-webui/` (UI + ingress)
- **n8n**: `deploy/k3s/apps/n8n/` (automation)
- **Qdrant**: `deploy/k3s/apps/qdrant/` (vector store)
- **Shared storage PVC**: `deploy/k3s/apps/shared-storage/` (models/data backing)
- **ComfyUI (optional-core)**: keep only if you actively use it; prefer `comfyui-scale-to-zero.yaml` or `comfyui-keda-deployment.yaml` to avoid idle GPU burn.

Apply (core):
```bash
kubectl apply -f deploy/k3s/apps/shared-storage/
kubectl apply -f deploy/k3s/apps/qdrant/
kubectl apply -f deploy/k3s/apps/n8n/
kubectl apply -f deploy/k3s/apps/open-webui/
# ComfyUI (optional-core)
kubectl apply -f deploy/k3s/apps/comfyui/comfyui-scale-to-zero.yaml
kubectl apply -f deploy/k3s/apps/comfyui/comfyui-ingress.yaml
```

## Optional Workloads (leave undeployed unless needed)
- **SearXNG**: `deploy/k3s/apps/searxng/`
- **Depth-Anything demo**: `deploy/k3s/apps/depth-anything/`
- **Immich**: `deploy/k3s/apps/immich/`
- **Portainer**: `deploy/k3s/apps/portainer/`
- **MinIO (standalone)**: `deploy/k3s/apps/minio/` (use only if you need S3 locally)
- **Voice service**: `deploy/k3s/apps/voice/`
- **Dashboard splash**: `deploy/k3s/apps/dashboard/` (optional landing page)

Remove optional pods if already running:
```bash
kubectl delete -f deploy/k3s/apps/searxng/ --ignore-not-found
kubectl delete -f deploy/k3s/apps/depth-anything/ --ignore-not-found
kubectl delete -f deploy/k3s/apps/immich/ --ignore-not-found
kubectl delete -f deploy/k3s/apps/portainer/ --ignore-not-found
kubectl delete -f deploy/k3s/apps/minio/ --ignore-not-found
kubectl delete -f deploy/k3s/apps/voice/ --ignore-not-found
kubectl delete -f deploy/k3s/apps/dashboard/ --ignore-not-found

# or run the helper script
./scripts/ops/prune_optional_apps.sh
```

## Notes
- Profiles are documentation-only; no default kustomization deploys everything. Apply only what you need.
- For ComfyUI, prefer KEDA/scale-to-zero manifests to keep idle GPU/CPU costs low.
- If you enable optional apps, keep their ingress/routes namespaced to avoid DNS conflicts.
