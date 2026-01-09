---
title: "ComfyUI Automatic Model Download - Implementation Guide"
updated: 2026-01-09
---

# ComfyUI Automatic Model Download - Implementation Guide

## Übersicht

Dieses System ermöglicht automatisches Herunterladen fehlender Modelle, wenn ein User ein Template in ComfyUI öffnet und ausführt.

## ✅ Implementierte Lösung

### Architektur

```
User → ComfyUI Web UI → Load Template (JSON)
                              ↓
                        Click "Queue Prompt"
                              ↓
                  POST /prompt (mit Workflow JSON)
                              ↓
        ┌────────────────────────────────────────┐
        │   ComfyUI Webhook Middleware           │
        │  (Intercepts POST /prompt)             │
        │                                        │
        │  1. Extract model references           │
        │  2. Check with Model Manager           │
        │  3. Auto-download missing models       │
        │  4. Forward to ComfyUI                 │
        └────────────┬───────────────────────────┘
                     ↓
            ┌────────────────┐
            │    ComfyUI     │
            │   validate &   │
            │    execute     │
            └────────────────┘
```

## Workflow: Was passiert beim Template öffnen

### 1. User öffnet Template
```json
{
  "3": {
    "class_type": "CheckpointLoaderSimple",
    "inputs": {
      "ckpt_name": "sd_xl_base_1.0.safetensors"
    }
  },
  "5": {
    "class_type": "LoraLoader",
    "inputs": {
      "lora_name": "awesome_lora_v1.safetensors"
    }
  }
}
```

### 2. User klickt "Queue Prompt"
- Frontend sendet `POST /prompt` an Webhook

### 3. Webhook Processing
```python
# 1. Extract models from workflow
models = [
    ("checkpoints", "sd_xl_base_1.0.safetensors"),
    ("loras", "awesome_lora_v1.safetensors")
]

# 2. Check each model with Model Manager
for model_type, model_name in models:
    exists = check_model_exists(model_type, model_name)

    if not exists:
        # 3. Download missing model
        download_model(model_type, model_name)

# 4. Forward to ComfyUI
proxy_to_comfyui(workflow)
```

### 4. ComfyUI Validation
- ComfyUI validiert Workflow
- Alle Modelle sind jetzt vorhanden
- ✅ Validation erfolgreich
- Workflow wird ausgeführt

## Deployment

### Option 1: Webhook Middleware (Empfohlen)

**Vorteile:**
- ✅ Transparent für User
- ✅ Funktioniert mit allen Workflows
- ✅ Keine Änderungen am ComfyUI-Code
- ✅ Zentrale Kontrolle über Auto-Download

**Deployment:**
```bash
# 1. Deploy Webhook
kubectl apply -f comfyui-model-webhook.yaml

# 2. Update Ingress to route through Webhook
kubectl patch ingress comfyui-ingress -n kubeai-system \
  --type='json' \
  -p='[{"op": "replace", "path": "/spec/rules/0/http/paths/0/backend/service/name", "value": "comfyui-webhook"}]'
```

**Routing:**
```
User → comfyui.fluxibri.lan
         ↓ (Ingress)
     comfyui-webhook:80
         ↓ (checks & downloads models)
     comfyui:8188
```

### Option 2: Custom ComfyUI Node

**Vorteile:**
- ✅ User kann Auto-Download pro Workflow steuern
- ✅ Sichtbar im Workflow-Graph

**Nachteile:**
- ❌ User muss Node zu Workflow hinzufügen
- ❌ Nicht automatisch

**Deployment:**
```bash
# Mount custom node into ComfyUI
kubectl create configmap comfyui-custom-nodes \
  -n kubeai-system \
  --from-file=comfyui-model-autodownload.yaml

# Update ComfyUI deployment to mount custom nodes
kubectl patch deployment comfyui -n kubeai-system ...
```

## Konfiguration

### Environment Variables

**Webhook Configuration:**
```yaml
env:
- name: COMFYUI_BACKEND
  value: "http://comfyui:8188"      # ComfyUI Backend URL
- name: MODEL_MANAGER_URL
  value: "http://model-manager"      # Model Manager API
- name: AUTO_DOWNLOAD
  value: "true"                      # Enable/disable auto-download
```

### Supported Model Types

| Node Type | Input Name | Model Folder |
|-----------|------------|--------------|
| CheckpointLoaderSimple | ckpt_name | checkpoints |
| LoraLoader | lora_name | loras |
| VAELoader | vae_name | vae |
| ControlNetLoader | control_net_name | controlnet |
| UpscaleModelLoader | model_name | upscale_models |
| CLIPLoader | clip_name | clip |
| StyleModelLoader | style_model_name | style_models |

## Model Manager Integration

### API Endpoints Used

**1. Check Model Exists:**
```bash
POST /api/models/check
{
  "model_name": "sd_xl_base_1.0.safetensors"
}

Response:
{
  "exists": true,
  "metadata": {
    "path": "/models/comfyui/checkpoints/sd_xl_base_1.0.safetensors",
    "size_gb": 6.94,
    "recommended_backend": "amd-gpu"
  }
}
```

**2. Download Model:**
```bash
POST /api/download/civitai
{
  "model_id": "101055",
  "type": "checkpoint"
}

# OR

POST /api/download/url
{
  "url": "https://huggingface.co/.../model.safetensors",
  "dest_path": "/models/comfyui/checkpoints/model.safetensors",
  "type": "checkpoint"
}
```

## Monitoring & Debugging

### Check Webhook Logs
```bash
kubectl logs -f -n kubeai-system deployment/comfyui-webhook
```

**Expected Output:**
```
INFO: Workflow requires 3 models
INFO: Model missing: checkpoints/sd_xl_base_1.0.safetensors
INFO: Triggering download for checkpoints/sd_xl_base_1.0.safetensors
INFO: Downloaded 1 models: ['checkpoints/sd_xl_base_1.0.safetensors']
INFO: Forwarding workflow to ComfyUI
```

### Check Model Manager
```bash
kubectl logs -f -n kubeai-system deployment/model-manager
```

### Test Workflow
```bash
# Submit test workflow
curl -X POST https://comfyui.fluxibri.lan/prompt \
  -H "Content-Type: application/json" \
  -d @test_workflow.json
```

## Future Enhancements

### 1. Smart Model Resolution
Currently, the webhook detects missing models but doesn't automatically resolve download URLs.

**Future Implementation:**
```python
def resolve_model_url(model_name: str) -> str:
    """
    Automatically find model download URL:
    1. Check Civitai by name/hash
    2. Check HuggingFace by repo/filename
    3. Check custom model registry
    """
    # Query Civitai API
    civitai_url = query_civitai(model_name)
    if civitai_url:
        return civitai_url

    # Query HuggingFace
    hf_url = query_huggingface(model_name)
    if hf_url:
        return hf_url

    raise ModelNotFoundException(model_name)
```

### 2. Model Metadata Database
Build a database mapping model names to download sources:
```json
{
  "sd_xl_base_1.0.safetensors": {
    "source": "huggingface",
    "repo": "stabilityai/stable-diffusion-xl-base-1.0",
    "filename": "sd_xl_base_1.0.safetensors",
    "size_gb": 6.94,
    "hash": "31e35c80fc4829d14f90153f4c74cd59c90b779f6afe05a74cd6120b893f7e5b"
  }
}
```

### 3. Progress Tracking
Show download progress in ComfyUI UI:
```javascript
// WebSocket message from webhook
{
  "type": "model_download",
  "model": "sd_xl_base_1.0.safetensors",
  "progress": 45.2,
  "speed": "12.5 MB/s",
  "eta": "2m 15s"
}
```

### 4. Caching Strategy
- Keep frequently used models in fast storage
- Offload rarely used models to slower storage
- Auto-cleanup old models based on usage

### 5. Multi-Source Support
- Primary: Civitai
- Secondary: HuggingFace
- Tertiary: Custom model registry
- Fallback: Manual upload prompt

## Troubleshooting

### Issue: Models not auto-downloading

**Check:**
1. Is AUTO_DOWNLOAD enabled?
   ```bash
   kubectl get configmap -n kubeai-system comfyui-webhook-config -o yaml | grep AUTO_DOWNLOAD
   ```

2. Are webhook logs showing model detection?
   ```bash
   kubectl logs -n kubeai-system deployment/comfyui-webhook | grep "Model missing"
   ```

3. Is Model Manager accessible?
   ```bash
   kubectl exec -n kubeai-system deployment/comfyui-webhook -- curl http://model-manager/health
   ```

### Issue: Webhook not receiving requests

**Check:**
1. Is Ingress routing to webhook?
   ```bash
   kubectl get ingress comfyui-ingress -n kubeai-system -o yaml | grep "serviceName\|service:"
   ```

2. Is webhook service running?
   ```bash
   kubectl get svc comfyui-webhook -n kubeai-system
   kubectl get pods -n kubeai-system -l app=comfyui-webhook
   ```

### Issue: Download fails

**Check:**
1. Model Manager logs
2. Network connectivity to download sources
3. Storage space availability
4. Permissions on model directories

## Performance Considerations

### Download Time
- First workflow with new model: Delayed by download time
- Subsequent workflows: Instant (model cached)

### Optimization:
1. **Pre-download popular models** on system startup
2. **Parallel downloads** for multiple missing models
3. **Resume failed downloads** instead of restarting
4. **CDN/Mirror support** for faster downloads

### Storage Management
- **500Gi NFS** shared storage
- Monitor usage: `kubectl exec -n kubeai-system deployment/model-manager -- df -h /models`
- Set up alerts for low storage

## Security Considerations

1. **Validate model sources** - Only download from trusted sources
2. **Hash verification** - Verify downloaded files match expected hashes
3. **Malware scanning** - Optional: Scan downloaded models
4. **Access control** - Restrict who can trigger downloads
5. **Rate limiting** - Prevent abuse of download API

## Summary

✅ **Implemented:**
- Webhook middleware for auto-download
- Model Manager API integration
- Smart Router for backend selection
- Centralized model storage (NFS)

🔄 **In Progress:**
- Automatic model URL resolution
- Download progress tracking

📋 **TODO:**
- Model metadata database
- Web UI for model management
- Advanced caching strategies
- Multi-source failover
