---
title: "ComfyUI Deployment & Integration Guide"
updated: 2026-01-09
---

# ComfyUI Deployment & Integration Guide

**Status**: 🟢 Production-Ready (GPU-required)
**Version**: 1.0 (2025-11-09)
**Audience**: DevOps, ML engineers, integration specialists
**Prerequisites**: NVIDIA GPU, 8GB+ VRAM, K3s cluster or Docker

---

## 🎯 Overview

ComfyUI is a **node-based visual interface for Stable Diffusion** image generation. This guide covers:

- ✅ Standalone Docker deployment (development)
- ✅ Kubernetes (K3s) deployment (production)
- ✅ Integration with Open WebUI (image generation)
- ✅ Integration with n8n (workflow automation)
- ✅ Model management and optimization
- ✅ GPU resource allocation

---

## 🏗️ Architecture

```
┌──────────────────────────┐
│    User Interface        │
│  Open WebUI / n8n        │
└────────────┬─────────────┘
             │ API Call
             │ POST /api/prompt
             ▼
┌──────────────────────────────┐
│     ComfyUI Server           │
│ (Node-based, REST API)       │
│                              │
├─ Queue Manager              │
├─ Execution Engine           │
├─ Model Manager              │
└─────────────┬────────────────┘
              │
              ▼
┌──────────────────────────────┐
│   NVIDIA GPU                 │
│  (Stable Diffusion)          │
│  (ControlNet, VAE, etc.)     │
└──────────────────────────────┘

API Endpoints:
  GET  /api/models             → List available models
  GET  /api/extensions         → List loaded extensions
  POST /api/prompt             → Queue inference task
  GET  /api/history/{prompt_id}→ Get result when complete
  GET  /api/system/status      → System health check
```

---

## 🚀 Docker Deployment (Development)

### Prerequisites

```bash
# Check NVIDIA GPU is available
nvidia-smi

# Required: NVIDIA Container Runtime
docker run --rm --runtime=nvidia nvidia/cuda:11.8.0-runtime-ubuntu22.04 nvidia-smi
```

### Manual Docker Run

```bash
# Download/clone ComfyUI
git clone https://github.com/comfyanonymous/ComfyUI.git
cd ComfyUI

# Install dependencies
pip install -r requirements.txt

# Run with GPU
python main.py --listen 0.0.0.0 --port 8188

# Access at: http://localhost:8188
```

### Docker Compose (Not Yet in fluxibri docker-compose.yml)

```yaml
# Add to deploy/compose/docker-compose.yml (future enhancement)
  comfyui:
    image: ghcr.io/comfyanonymous/comfyui:latest
    ports:
      - "${COMFYUI_PORT:-8188}:8188"
    environment:
      # GPU configuration
      NVIDIA_VISIBLE_DEVICES: all
      NVIDIA_DRIVER_CAPABILITIES: compute,utility
      # Model cache
      COMFYUI_MODELS_PATH: /models
    volumes:
      - ${MODEL_CACHE}/comfyui/models:/models:rw
      - ${MODEL_CACHE}/comfyui/outputs:/outputs:rw
    deploy:
      resources:
        reservations:
          devices:
            - driver: nvidia
              count: 1
              capabilities: [gpu]
    healthcheck:
      test: ["CMD-SHELL", "curl -sf http://localhost:8188/api/status || exit 1"]
      interval: 30s
      timeout: 10s
      retries: 3
```

---

## ☸️ Kubernetes (K3s) Deployment

### Manifests Already Available

```bash
# ComfyUI deployment template (K3s)
/home/codeai/fluxibri_core/deploy/k3s/comfyui-deployment.yaml
/home/codeai/fluxibri_core/deploy/k3s/comfyui-gpu.yaml
/home/codeai/fluxibri_core/deploy/k3s/comfyui-test-workflow.json
```

### Deployment Steps

**Step 1: Create ComfyUI Deployment**

```bash
# Apply the K3s manifest
kubectl apply -f deploy/k3s/comfyui-gpu.yaml

# Monitor startup (can take 2-5 minutes for model loading)
kubectl get pods -n default -l app=comfyui -w

# Check logs
kubectl logs -n default -l app=comfyui -f
```

**Step 2: Verify Deployment**

```bash
# Port-forward for testing
kubectl port-forward -n default svc/comfyui 8188:8188

# Test API
curl http://localhost:8188/api/system/status

# Expected response:
# {
#   "system": {
#     "ram_free_mb": 32000,
#     "ram_free_percent": 75,
#     "vram_free": 10000000000,
#     "vram_total": 24000000000
#   },
#   "models": {...}
# }
```

**Step 3: Configure Ingress**

```yaml
# deploy/k3s/ingress-comfyui.yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: comfyui-ingress
  namespace: default
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
spec:
  ingressClassName: traefik
  tls:
  - hosts:
    - comfyui.fluxibri.lan
    secretName: comfyui-tls
  rules:
  - host: comfyui.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: comfyui
            port:
              number: 8188
```

**Step 4: Apply Ingress**

```bash
kubectl apply -f deploy/k3s/ingress-comfyui.yaml

# Verify
kubectl get ingress -n default
```

---

## 🔧 Configuration & Model Management

### Model Directory Structure

```
$MODEL_CACHE/comfyui/
├── models/
│   ├── checkpoints/        # Stable Diffusion models (large, ~4-7GB each)
│   │   ├── sd_xl_base_1.0.safetensors
│   │   └── deliberate-v6.safetensors
│   ├── vae/                # VAE models (encoder/decoder)
│   ├── controlnet/         # ControlNet models (pose, depth, canny, etc.)
│   ├── embeddings/         # Textual inversion embeddings
│   ├── loras/              # LoRA fine-tuning models
│   ├── upscale_models/     # Upscaling models (4x, 8x)
│   └── clip/               # CLIP text encoder
└── outputs/                # Generated images
    ├── 2025-11-09/
    └── ...
```

### Download Models

```bash
# For Docker (manual)
cd ComfyUI/models/checkpoints
wget https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/resolve/main/sd_xl_base_1.0.safetensors

# For K3s (via PVC)
# Models should be pre-downloaded and mounted via PersistentVolume
# Size estimation: 50GB+ for multiple SDXL models
```

### Environment Variables

```bash
# .env or .env.local
COMFYUI_ENDPOINT=http://localhost:8188               # Docker
COMFYUI_ENDPOINT=https://comfyui.fluxibri.lan       # K3s
COMFYUI_PORT=8188
COMFYUI_MODELS_PATH=${MODEL_CACHE}/comfyui/models
COMFYUI_OUTPUT_PATH=${MODEL_CACHE}/comfyui/outputs
```

---

## 🔗 Integration: Open WebUI → ComfyUI

### Configuration

**In Open WebUI Settings**:

1. Go to: **Settings** → **Integrations** → **Image Generation**
2. Select Engine: **ComfyUI**
3. Enter URL: `https://comfyui.fluxibri.lan` (K3s) or `http://localhost:8188` (Docker)
4. Click "Connect"

**Verify Integration**:

```bash
# Open WebUI should now show image generation option in chat
# To test:
# 1. Start a chat
# 2. Try prompt: "Generate an image of a sunset over mountains"
# 3. Open WebUI should call ComfyUI API and return generated image
```

### How It Works

```
User: "Generate an image..."
  ↓
Open WebUI chat handler
  ↓
Detects image generation request
  ↓
Sends to ComfyUI API endpoint:
  POST https://comfyui.fluxibri.lan/api/prompt
  {
    "client_id": "webui-1234",
    "prompt": {
      "1": {"class_type": "CheckpointLoader", "inputs": {"ckpt_name": "sd_xl_base_1.0.safetensors"}},
      "2": {"class_type": "CLIP", "inputs": {"ckpt": [1, 0]}},
      "3": {"class_type": "VAE", "inputs": {"ckpt": [1, 0]}},
      "4": {"class_type": "CLIPTextEncode", "inputs": {"text": "sunset over mountains", "clip": [2, 0]}},
      ...
    }
  }
  ↓
ComfyUI processes workflow on GPU
  ↓
Returns: {"prompt_id": "abc-123-xyz"}
  ↓
Open WebUI polls: GET /api/history/abc-123-xyz
  ↓
When complete, returns: {"abc-123-xyz": {"outputs": [{"images": [{"filename": "image.png"}]}]}}
  ↓
Open WebUI displays image in chat
```

---

## 🔗 Integration: n8n → ComfyUI

### Setup n8n Workflow

**1. Create HTTP Node**:

- Node Type: **HTTP Request**
- URL: `https://comfyui.fluxibri.lan/api/prompt` (K3s) or `http://localhost:8188/api/prompt` (Docker)
- Method: **POST**
- Headers:
  - `Content-Type: application/json`
- Body (Example):

```json
{
  "client_id": "n8n-workflow-1",
  "prompt": {
    "1": {
      "class_type": "CheckpointLoader",
      "inputs": {"ckpt_name": "sd_xl_base_1.0.safetensors"}
    },
    "2": {
      "class_type": "CLIPTextEncode",
      "inputs": {
        "text": "{{ $node.Webhook.json.prompt }}",
        "clip": [1, 0]
      }
    },
    "3": {
      "class_type": "KSampler",
      "inputs": {
        "seed": "{{ $node.Webhook.json.seed | default(42) }}",
        "steps": "{{ $node.Webhook.json.steps | default(20) }}",
        "cfg": "{{ $node.Webhook.json.cfg | default(7.5) }}",
        "sampler_name": "euler",
        "scheduler": "normal",
        "positive": [2, 0],
        "model": [1, 0]
      }
    },
    "4": {
      "class_type": "VAEDecode",
      "inputs": {"samples": [3, 0]}
    },
    "5": {
      "class_type": "SaveImage",
      "inputs": {
        "images": [4, 0],
        "filename_prefix": "n8n"
      }
    }
  }
}
```

**2. Poll for Results**:

After submitting prompt, poll ComfyUI for completion:

```javascript
// In n8n Script node
const promptId = $input.all()[0].json.prompt_id;
const endpoint = 'https://comfyui.fluxibri.lan/api/history/' + promptId;

for (let i = 0; i < 120; i++) {
  const response = await fetch(endpoint);
  const data = await response.json();

  if (data[promptId]) {
    return data[promptId].outputs;
  }

  await new Promise(resolve => setTimeout(resolve, 1000)); // Wait 1s
}

throw new Error('ComfyUI workflow timeout');
```

---

## 🎨 Model Selection & Optimization

### Recommended Models (by use case)

| Model | Size | Quality | Speed | Use Case |
|-------|------|---------|-------|----------|
| **SDXL Base 1.0** | 6.9GB | ⭐⭐⭐⭐⭐ | Medium (3-10s) | Professional generation |
| **Deliberate v6** | 5.2GB | ⭐⭐⭐⭐ | Fast (2-5s) | General art/photos |
| **DreamShaper** | 4.3GB | ⭐⭐⭐⭐ | Fast (2-5s) | Portraits, characters |
| **Anime Models** | 3-5GB | ⭐⭐⭐ | Very Fast (1-3s) | Anime art |
| **TinySD v1.1** | 1.5GB | ⭐⭐ | Instant (<1s) | Quick previews |

### Memory Requirements

```
Minimum:
  - 8GB VRAM: Can run SDXL with memory optimization
  - Recommended optimization: --use-pytorch-cross-attention --memory-efficient-attention

Good:
  - 16GB VRAM: Smooth SDXL generation, no optimization needed

Excellent:
  - 24GB+ VRAM (RTX 4090, H100): Multiple models in memory, fast batch generation
```

### GPU Optimization Arguments

```bash
# K3s (in deployment spec)
args: [
  "--listen", "0.0.0.0",
  "--port", "8188",
  "--use-pytorch-cross-attention",  # Memory optimization
  "--memory-efficient-attention",   # Slower but uses less VRAM
  "--preview-method", "latent"       # Skip VAE decode for speed
]

# or for high-VRAM GPUs (RTX 4090)
args: [
  "--listen", "0.0.0.0",
  "--port", "8188",
  "--preview-method", "auto"         # Automatic optimal method
]
```

---

## 🚨 Troubleshooting

### Issue: "CUDA out of memory" error

**Cause**: GPU VRAM insufficient for model
**Solutions**:
1. Use smaller model (TinySD instead of SDXL)
2. Enable memory optimization: `--use-pytorch-cross-attention`
3. Reduce batch size (in workflow)
4. Allocate more GPU VRAM in K3s limits

### Issue: "Model not found" error

**Cause**: Model file not in expected directory
**Solution**:
```bash
# Check model directory exists
ls -la ${MODEL_CACHE}/comfyui/models/checkpoints/

# Verify in ComfyUI UI:
# Nodes → CheckpointLoader → (dropdown should show model name)

# If missing, download:
wget -O ${MODEL_CACHE}/comfyui/models/checkpoints/sd_xl_base_1.0.safetensors \
  https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/resolve/main/sd_xl_base_1.0.safetensors
```

### Issue: "ComfyUI server unreachable" from Open WebUI

**Cause**: Wrong endpoint or service not running
**Solutions**:
```bash
# Check service is running
kubectl get svc -n default | grep comfyui
# or for Docker: docker ps | grep comfyui

# Test endpoint
curl https://comfyui.fluxibri.lan/api/system/status  # K3s
curl http://localhost:8188/api/system/status         # Docker

# Check firewall/ingress
kubectl get ingress -n default
kubectl logs -n kube-system -l app=traefik | grep comfyui

# Update Open WebUI configuration with correct endpoint
```

### Issue: Slow image generation (>30s for SDXL)

**Cause**: CPU bottleneck or memory thrashing
**Solutions**:
1. Check GPU utilization: `nvidia-smi` (should be >90%)
2. Reduce context window: Use inference without VAE upscaling
3. Enable batch processing: Queue multiple prompts
4. Check K3s node CPU/memory pressure: `kubectl top nodes`

---

## 📊 Performance Benchmarks

### Typical Generation Times (SDXL)

| Hardware | Model | Steps | Time | Quality |
|----------|-------|-------|------|---------|
| RTX 3090 | SDXL Base | 20 | 4-6s | Excellent |
| RTX 4090 | SDXL Base | 20 | 2-3s | Excellent |
| RTX 4080 | SDXL Base | 20 | 3-5s | Excellent |
| A100 GPU | SDXL Base | 20 | 1-2s | Excellent |
| RTX 3060 | DreamShaper | 15 | 6-8s | Good |

---

## ✅ Deployment Checklist

- [ ] NVIDIA GPU available (nvidia-smi shows device)
- [ ] NVIDIA Container Runtime installed (for Docker)
- [ ] Model files downloaded (50GB+ space required)
- [ ] ComfyUI service deployed (kubectl get pods shows running)
- [ ] Ingress configured (if K3s)
- [ ] Open WebUI integration tested (can generate image)
- [ ] n8n workflows created (if using automation)
- [ ] Resource limits set (K3s deployment specifies GPU)
- [ ] Monitoring enabled (check Prometheus for GPU metrics)
- [ ] Backup strategy for generated images

---

## 📚 Related Documentation

- `UNIFIED_SERVICE_ENDPOINTS_GUIDE.md` - All service URLs
- `INFRASTRUCTURE_INDEX.md` - Complete infrastructure map
- `Prometheus_Stack_Deployment.md` - Monitoring setup
- ComfyUI GitHub: https://github.com/comfyanonymous/ComfyUI
- Stable Diffusion Models: https://huggingface.co/runwayml/stable-diffusion-v1-5

---

**Version**: 1.0
**Last Updated**: 2025-11-09
**Status**: 🟢 Production Ready (GPU required)
