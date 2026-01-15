---
title: "Fluxibri Centralized Model Management System"
updated: 2026-01-09
---

# Fluxibri Centralized Model Management System

## Overview

This system provides intelligent, centralized model management for all AI services in the Fluxibri cluster:
- **ComfyUI** (Stable Diffusion workflows)
- **OpenWebUI** (LLM interface)
- **n8n** (AI automation workflows)

## Architecture

```
┌─────────────────────────────────────────────────────┐
│         NFS Shared Storage (500Gi)                  │
│  <NFS_SERVER_IP>:/mnt/nfs-models                       │
│  ├── comfyui/     (SD models)                       │
│  ├── openwebui/   (LLM models)                      │
│  ├── n8n/         (AI node models)                  │
│  ├── shared/      (Common models)                   │
│  └── metadata/    (Model database)                  │
└─────────────────────────────────────────────────────┘
           ↓ Mounted by all services ↓
┌─────────────┬─────────────┬─────────────┬──────────┐
│  ComfyUI    │  OpenWebUI  │    n8n      │  Model   │
│  Router     │             │             │  Manager │
│     ↓       │             │             │   (API)  │
│ ┌────┬────┐│             │             │          │
│ │Jet │AMD ││             │             │          │
│ │son │GPU ││             │             │          │
└─┴────┴────┴┴─────────────┴─────────────┴──────────┘
```

## Components

### 1. Model Storage Setup Job
- Creates directory structure on NFS
- Initializes metadata directories
- Sets up paths for all services

### 2. Model Manager Service
**Endpoints:**
- `GET /health` - Health check
- `GET /api/models` - List all models
- `POST /api/models/check` - Check if model exists
- `POST /api/download/url` - Download from URL
- `POST /api/download/civitai` - Download from Civitai
- `POST /api/download/huggingface` - Download from HuggingFace
- `POST /api/backend/recommend` - Get backend recommendation

**Features:**
- Automatic model download from Civitai, HuggingFace
- Model size tracking and metadata management
- Backend recommendation based on model size
- SHA256 hash verification

### 3. ComfyUI Smart Router
**Features:**
- Analyzes workflow JSON to detect models
- Calculates total model size
- Routes to appropriate backend:
  - **Jetson GPU** (< 6GB): Fast, efficient for most SD models
  - **AMD GPU** (6-18GB): Large models, SDXL, video models
  - **CPU** (> 18GB): Fallback for very large models
- Seamless proxy to selected backend

**Backend Routing Rules:**
- Models < 6GB → Jetson NVIDIA GPU (7.6GB VRAM)
- Models 6-18GB → AMD GPU (20GB VRAM)
- Models > 18GB → CPU Fallback

## Deployment

### Step 1: Initialize Storage Structure
```bash
kubectl apply -f model-storage-setup.yaml
kubectl wait --for=condition=complete job/model-storage-init -n kubeai-system --timeout=60s
```

### Step 2: Deploy Model Manager
```bash
kubectl apply -f model-manager.yaml
kubectl wait --for=condition=available deployment/model-manager -n kubeai-system --timeout=120s
```

### Step 3: Deploy Smart Router
```bash
kubectl apply -f comfyui-smart-router.yaml
kubectl wait --for=condition=available deployment/comfyui-router -n kubeai-system --timeout=60s
```

### Step 4: Deploy Multi-Backend ComfyUI
```bash
kubectl apply -f ../comfyui/comfyui-multi-backend.yaml
```

### Step 5: Update Ingress (Optional)
To route through Smart Router instead of direct to ComfyUI:
```bash
# Edit comfyui-ingress to point to comfyui-router service
kubectl patch ingress comfyui-ingress -n kubeai-system \
  --type='json' -p='[{"op": "replace", "path": "/spec/rules/0/http/paths/0/backend/service/name", "value": "comfyui-router"}]'
```

## Usage Examples

### 1. Check if a model exists
```bash
curl -X POST https://models.fluxibri.lan/api/models/check \
  -H "Content-Type: application/json" \
  -d '{"model_name": "sd_xl_base_1.0.safetensors"}'
```

### 2. Download model from Civitai
```bash
curl -X POST https://models.fluxibri.lan/api/download/civitai \
  -H "Content-Type: application/json" \
  -d '{
    "model_id": "101055",
    "type": "checkpoint"
  }'
```

### 3. Download model from HuggingFace
```bash
curl -X POST https://models.fluxibri.lan/api/download/huggingface \
  -H "Content-Type: application/json" \
  -d '{
    "repo_id": "stabilityai/stable-diffusion-xl-base-1.0",
    "filename": "sd_xl_base_1.0.safetensors",
    "dest_type": "comfyui"
  }'
```

### 4. Get backend recommendation
```bash
curl -X POST https://models.fluxibri.lan/api/backend/recommend \
  -H "Content-Type: application/json" \
  -d '{"size_gb": 12.5}'
```

### 5. Analyze workflow routing
```bash
curl -X POST http://comfyui-router/api/route/analyze \
  -H "Content-Type: application/json" \
  -d @workflow.json
```

## Integration with Services

### ComfyUI
ComfyUI workflows automatically route through the Smart Router:
1. User submits workflow to `comfyui.fluxibri.lan`
2. Router analyzes required models
3. Routes to Jetson or AMD backend
4. If model missing, Model Manager auto-downloads

### OpenWebUI
Update OpenWebUI to use shared storage:
```yaml
volumeMounts:
- name: shared-models
  mountPath: /app/backend/data/models
  subPath: openwebui/models
```

### n8n
Update n8n AI nodes to use shared storage:
```yaml
volumeMounts:
- name: shared-models
  mountPath: /home/node/.n8n/models
  subPath: n8n/models
```

## Monitoring

### Check Model Manager logs
```bash
kubectl logs -f -n kubeai-system deployment/model-manager
```

### Check Router logs
```bash
kubectl logs -f -n kubeai-system deployment/comfyui-router
```

### List downloaded models
```bash
kubectl exec -n kubeai-system deployment/model-manager -- ls -lh /models/comfyui/checkpoints/
```

## Model Directory Structure

```
/mnt/nfs-models/
├── comfyui/
│   ├── checkpoints/         # Stable Diffusion checkpoints
│   ├── loras/               # LoRA models
│   ├── vae/                 # VAE models
│   ├── embeddings/          # Textual Inversion embeddings
│   ├── controlnet/          # ControlNet models
│   ├── upscale_models/      # Upscaler models
│   └── ...
├── openwebui/
│   └── models/              # LLM models (GGUF, etc.)
├── n8n/
│   └── models/              # AI node models
├── shared/
│   ├── llm/                 # Shared language models
│   ├── embeddings/          # Shared embedding models
│   └── vision/              # Shared vision models
└── metadata/
    └── models.json          # Model metadata database
```

## Troubleshooting

### Model Manager not responding
```bash
kubectl get pods -n kubeai-system -l app=model-manager
kubectl describe pod -n kubeai-system -l app=model-manager
```

### Router not routing correctly
```bash
# Check backend connectivity
kubectl exec -n kubeai-system deployment/comfyui-router -- curl http://comfyui-jetson:8188/
```

### Storage issues
```bash
# Check NFS mount
kubectl exec -n kubeai-system deployment/model-manager -- df -h /models
kubectl exec -n kubeai-system deployment/model-manager -- ls -la /models/
```

## Future Enhancements

1. **Automatic Model Discovery**: Scan workflows on submission to pre-download models
2. **Model Caching Strategy**: Keep frequently used models in memory
3. **Load Balancing**: Multiple instances of each backend type
4. **Model Versioning**: Track and manage different versions of models
5. **Web UI**: Dashboard for model management
6. **Webhook Integration**: Notify on model download completion
7. **Model Pruning**: Auto-remove unused models to save space

## Contributing

To add new model sources:
1. Edit `model_manager.py` in the ConfigMap
2. Add new download method
3. Update API routes
4. Restart Model Manager deployment
