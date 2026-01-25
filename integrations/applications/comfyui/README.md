---
title: "ComfyUI Integration"
summary: Node-based UI for Stable Diffusion and advanced image generation workflows
updated: 2025-11-28
---

# ComfyUI Integration

**Purpose**: Powerful node-based interface for AI image generation with Stable Diffusion
**Use Cases**: Design prototyping, marketing assets, scientific visualization, creative workflows
**Complexity**: Medium (requires understanding of diffusion models)

---

## 🎨 Overview

**ComfyUI** is a node-based graphical interface for **Stable Diffusion** that allows you to build complex image generation workflows by connecting processing nodes (like Blender's node editor or Unreal Engine's Blueprints).

**Why ComfyUI + Fluxibri?**
- **Local inference**: All models run on your hardware (no API costs, full privacy)
- **Workflow reusability**: Save and share complex generation pipelines
- **Model flexibility**: Use any Stable Diffusion checkpoint, LoRA, ControlNet
- **Energy-aware**: Schedule batch rendering during solar hours
- **Integration-ready**: Connect to n8n for automated workflows

**Perfect for**:
- Design teams creating marketing assets
- Researchers prototyping scientific visualizations
- Studios iterating on concept art
- Organizations requiring GDPR-compliant image generation

---

## ⚡ Quick Start

### Prerequisites

**Infrastructure**:
- Kubernetes cluster with GPU nodes (NVIDIA preferred)
- Fluxibri core services deployed
- 50+ GB storage for models (PersistentVolume)
- Ingress controller (Traefik or NGINX)

**GPU Requirements**:
- **Minimum**: 8 GB VRAM (SDXL at 512x512)
- **Recommended**: 12+ GB VRAM (SDXL at 1024x1024)
- **Optimal**: 24+ GB VRAM (multi-model workflows, batch processing)

### Installation (Helm - Recommended)

```bash
# Add Fluxibri Helm repo
helm repo add fluxibri https://charts.fluxibri.org
helm repo update

# Create namespace
kubectl create namespace comfyui

# Deploy ComfyUI
helm install comfyui fluxibri/comfyui \
  --namespace comfyui \
  --set ingress.enabled=true \
  --set ingress.hosts[0].host=comfyui.yourdomain.com \
  --set persistence.size=100Gi \
  --set resources.limits.nvidia\.com/gpu=1

# Wait for deployment
kubectl wait --for=condition=ready pod -l app=comfyui -n comfyui --timeout=300s
```

**Access**: Open `https://comfyui.yourdomain.com` (or port-forward: `kubectl port-forward -n comfyui svc/comfyui 8188:8188`)

### Installation (Manual)

See [installation-guide/manual.md](./installation-guide/manual.md) for step-by-step Kubernetes YAML deployment.

---

## 🔧 Configuration

### Basic Setup

**1. Model Downloads**

ComfyUI needs Stable Diffusion models. Download to `/models/checkpoints/`:

```bash
# Option A: Download manually
kubectl exec -n comfyui deploy/comfyui -- wget \
  https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/resolve/main/sd_xl_base_1.0.safetensors \
  -P /models/checkpoints/

# Option B: Use ComfyUI Manager (recommended)
# Access ComfyUI → Manager → Install Models → Search "SDXL Base"
```

**Recommended starter models**:
- **SDXL Base 1.0** (6.5 GB): Best quality, slow
- **SD 1.5** (2 GB): Fast, lower quality
- **Stable Cascade** (experimental): Multi-stage generation

**2. Enable GPU Acceleration**

Edit deployment values:

```yaml
resources:
  limits:
    nvidia.com/gpu: 1  # Request 1 GPU
  requests:
    memory: 16Gi
    cpu: 4
```

**3. Configure Storage**

Models and outputs need persistent storage:

```yaml
persistence:
  enabled: true
  size: 100Gi  # Adjust for number of models
  storageClass: longhorn  # Or your storage class
```

---

## 🚀 Integration with Fluxibri

### 1. API Backend for Workflows

ComfyUI can call **Fluxibri's OpenAI-compatible API** for text generation (e.g., generating prompts):

**Node setup**:
1. Add **"HTTP Request"** node (via ComfyUI Manager)
2. Configure:
   - **URL**: `http://fluxibri-api.fluxibri.svc:8000/v1/chat/completions`
   - **Method**: POST
   - **Body**:
     ```json
     {
       "model": "[Performance Model]",
       "messages": [{"role": "user", "content": "Generate a Stable Diffusion prompt for: futuristic cityscape"}],
       "max_tokens": 100
     }
     ```
3. Extract `choices[0].message.content` → feed to **"CLIP Text Encode"** node

**Use case**: Auto-generate diverse prompts for batch rendering.

### 2. n8n Integration (Automated Rendering)

Trigger ComfyUI workflows from **n8n** (e.g., "generate product image when new item added to CRM"):

**n8n workflow**:
1. **Trigger**: Webhook (CRM sends product data)
2. **HTTP Request**: Call ComfyUI API (`POST /prompt`)
   - **URL**: `http://comfyui.comfyui.svc:8188/prompt`
   - **Body**:
     ```json
     {
       "prompt": {
         "1": {"class_type": "CheckpointLoaderSimple", "inputs": {"ckpt_name": "sd_xl_base_1.0.safetensors"}},
         "2": {"class_type": "CLIPTextEncode", "inputs": {"text": "{{$json.product_description}}", "clip": ["1", 1]}},
         "3": {"class_type": "KSampler", "inputs": {"seed": 42, "steps": 20, "model": ["1", 0], "positive": ["2", 0]}},
         "4": {"class_type": "SaveImage", "inputs": {"images": ["3", 0]}}
       }
     }
     ```
3. **Wait**: Poll `/history` endpoint for completion
4. **Download**: Get image from `/view?filename=...`
5. **Upload**: Send to S3 or CRM

**Example**: Auto-generate product mockups for e-commerce.

### 3. Energy-Aware Batch Rendering

ComfyUI workflows can be **scheduled during solar hours** using Fluxibri's energy-aware scheduler:

**Kubernetes CronJob**:
```yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: comfyui-batch-render
  namespace: comfyui
spec:
  schedule: "0 12 * * *"  # Daily at noon (peak solar)
  jobTemplate:
    spec:
      template:
        spec:
          affinity:
            nodeAffinity:
              requiredDuringSchedulingIgnoredDuringExecution:
                nodeSelectorTerms:
                - matchExpressions:
                  - key: energy-source
                    operator: In
                    values: ["solar"]
          containers:
          - name: batch-render
            image: curlimages/curl
            command:
            - sh
            - -c
            - |
              for i in {1..100}; do
                curl -X POST http://comfyui.comfyui.svc:8188/prompt \
                  -H "Content-Type: application/json" \
                  -d '{"prompt": {...}}'  # Your workflow JSON
                sleep 60  # Wait between renders
              done
```

**Result**: 100 images generated using solar power.

### 4. Warp-Core RAG for Style References

Use **Warp-Core** to store reference images and retrieve similar styles:

**Workflow**:
1. Embed reference images into Warp-Core (via CLIP embeddings)
2. At render time: Query Warp-Core for "images similar to user upload"
3. Use retrieved images as **ControlNet** or **IP-Adapter** inputs
4. Generate new images in matching style

**Use case**: "Generate product photo in same style as our brand guidelines" (auto-retrieve from vector DB).

---

## 🎯 Example Workflows

### Workflow 1: Basic Text-to-Image

**Goal**: Generate image from text prompt

**Nodes**:
1. **Load Checkpoint** → `sd_xl_base_1.0.safetensors`
2. **CLIP Text Encode (Positive)** → `"astronaut riding a horse on Mars, photorealistic"`
3. **CLIP Text Encode (Negative)** → `"blurry, low quality, distorted"`
4. **Empty Latent Image** → `1024x1024`
5. **KSampler** → `steps=30, cfg=7.0, sampler=DPM++ 2M Karras`
6. **VAE Decode** → Decode latent to image
7. **Save Image** → Output to `/outputs/`

**Execution time**: 10-20 seconds (NVIDIA A100), 60-120 seconds (RTX 3060)

### Workflow 2: ControlNet (Pose-Guided)

**Goal**: Generate image matching pose from reference photo

**Nodes**:
1. **Load Image** → Upload reference photo
2. **Preprocessor (OpenPose)** → Extract skeletal pose
3. **Load Checkpoint** → SDXL base
4. **Load ControlNet** → `control_v11p_sd15_openpose`
5. **Apply ControlNet** → Combine pose + prompt
6. **KSampler** → Generate
7. **Save Image**

**Use case**: Generate character in specific pose (e.g., "business person shaking hands" with pose from stock photo).

### Workflow 3: Batch Rendering with Variations

**Goal**: Generate 10 variations of same prompt (different seeds)

**Nodes**:
1. **Load Checkpoint** → SDXL
2. **CLIP Text Encode** → Your prompt
3. **KSampler** → `seed=random`, connect to **Random Seed** node
4. **Loop** → Repeat 10 times (via custom node)
5. **Save Image** → Unique filename per iteration

**Use case**: Generate multiple product mockup options for client review.

### Workflow 4: Upscaling with Tiled VAE

**Goal**: Upscale 1024x1024 to 4096x4096 without OOM

**Nodes**:
1. **Load Image** → 1024x1024 input
2. **Upscale Model Loader** → `RealESRGAN_x4plus`
3. **Image Upscale** → 4x scale
4. **Tiled VAE Encode** → Split into tiles (avoid GPU OOM)
5. **KSampler (Img2Img)** → Refine details, `denoise=0.3`
6. **Tiled VAE Decode** → Merge tiles
7. **Save Image** → 4096x4096 output

**Use case**: Print-ready marketing materials.

---

## 🔐 Security & Access Control

### Authentication

ComfyUI has **no built-in auth**. Secure with:

**Option 1: Ingress Basic Auth** (simple)
```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: comfyui
  annotations:
    nginx.ingress.kubernetes.io/auth-type: basic
    nginx.ingress.kubernetes.io/auth-secret: comfyui-basic-auth
spec:
  rules:
  - host: comfyui.yourdomain.com
    http:
      paths:
      - path: /
        backend:
          service:
            name: comfyui
            port:
              number: 8188
```

Create secret:
```bash
htpasswd -c auth username
kubectl create secret generic comfyui-basic-auth --from-file=auth -n comfyui
```

**Option 2: OAuth2 Proxy** (SSO)
- Use OAuth2 Proxy sidecar (Google, GitHub, Keycloak)
- See [Fluxibri SSO docs](../../docs/5_development/sso-integration.md)

### Network Policies

Restrict ComfyUI to only necessary traffic:

```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: comfyui-netpol
  namespace: comfyui
spec:
  podSelector:
    matchLabels:
      app: comfyui
  policyTypes:
  - Ingress
  - Egress
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          name: ingress-nginx  # Only ingress controller
    ports:
    - protocol: TCP
      port: 8188
  egress:
  - to:  # Allow model downloads
    - namespaceSelector: {}
    ports:
    - protocol: TCP
      port: 443  # HTTPS for HuggingFace
```

---

## 🛠️ Troubleshooting

### Issue 1: "CUDA out of memory"

**Symptoms**: Workflow fails with OOM error

**Solutions**:
1. **Reduce resolution**: Use 512x512 instead of 1024x1024
2. **Enable model offloading**: Set `--lowvram` flag in deployment args
   ```yaml
   args: ["--listen", "0.0.0.0", "--lowvram"]
   ```
3. **Use tiled VAE**: For large images, use Tiled VAE Encode/Decode nodes
4. **Reduce batch size**: Generate 1 image at a time instead of 4

### Issue 2: Slow generation times

**Symptoms**: >2 minutes per image on GPU

**Checklist**:
- ✅ GPU is detected: `kubectl logs -n comfyui deploy/comfyui | grep "CUDA"`
- ✅ GPU is allocated: `kubectl describe pod -n comfyui | grep "nvidia.com/gpu"`
- ✅ Using efficient sampler: DPM++ 2M Karras > Euler a (3x faster, similar quality)
- ✅ Reduce steps: 20-30 steps sufficient for most use cases (not 50+)

**Optimization**:
```python
# In KSampler node:
steps: 25  # Not 50
sampler_name: "dpmpp_2m"  # Fast
scheduler: "karras"
```

### Issue 3: Models not showing up

**Symptoms**: Model dropdown is empty

**Checklist**:
1. **Correct path**: Models must be in `/models/checkpoints/*.safetensors`
   ```bash
   kubectl exec -n comfyui deploy/comfyui -- ls /models/checkpoints/
   ```
2. **File format**: Use `.safetensors` (not `.ckpt` or `.pt`)
3. **Restart**: Restart pod to reload model list
   ```bash
   kubectl rollout restart -n comfyui deploy/comfyui
   ```

### Issue 4: Ingress returns 502

**Symptoms**: Can't access ComfyUI via domain

**Debug**:
```bash
# Check pod is running
kubectl get pods -n comfyui

# Check service exists
kubectl get svc -n comfyui

# Test internal connectivity
kubectl run -n comfyui curl --image=curlimages/curl -it --rm -- \
  curl http://comfyui:8188

# Check ingress
kubectl describe ingress -n comfyui
```

**Common fix**: Ensure service port matches container port (8188).

### Issue 5: Node execution failures

**Symptoms**: Workflow fails at specific node

**Debug**:
1. **Check logs**: ComfyUI prints errors to stdout
   ```bash
   kubectl logs -n comfyui deploy/comfyui --tail=100
   ```
2. **Missing custom nodes**: Install via ComfyUI Manager
   - Access Manager → "Install Missing Nodes" (auto-detects from workflow JSON)
3. **Incompatible node versions**: Update all nodes via Manager
4. **Check node inputs**: Ensure all required inputs are connected

---

## 📊 Performance Tuning

### Model Selection Trade-offs

| Model | Size | VRAM | Speed | Quality | Use Case |
|-------|------|------|-------|---------|----------|
| SD 1.5 | 2 GB | 4 GB | ★★★★★ | ★★★☆☆ | Quick prototypes, low-end GPUs |
| SDXL Base | 6.5 GB | 8 GB | ★★★☆☆ | ★★★★★ | Production quality, marketing |
| SDXL Turbo | 6.5 GB | 8 GB | ★★★★☆ | ★★★★☆ | Fast iterations, fewer steps |
| Stable Cascade | 14 GB | 16 GB | ★★☆☆☆ | ★★★★★ | Highest quality, research |

### Sampler Comparison

| Sampler | Steps Needed | Speed | Quality | Notes |
|---------|--------------|-------|---------|-------|
| Euler a | 30-50 | ★★★☆☆ | ★★★☆☆ | Creative, varied results |
| DPM++ 2M Karras | 20-30 | ★★★★★ | ★★★★☆ | **Recommended** (fast + quality) |
| DDIM | 30-40 | ★★★☆☆ | ★★★★☆ | Deterministic, reproducible |
| UniPC | 15-25 | ★★★★★ | ★★★★☆ | Fastest, slight quality loss |

**Recommendation**: Start with **DPM++ 2M Karras at 25 steps**.

### Batch Processing Optimization

**CronJob for overnight batch rendering**:
```yaml
spec:
  schedule: "0 2 * * *"  # 2 AM (off-peak)
  concurrencyPolicy: Forbid  # Don't overlap jobs
  successfulJobsHistoryLimit: 3
  failedJobsHistoryLimit: 1
  jobTemplate:
    spec:
      template:
        spec:
          nodeSelector:
            energy-source: grid  # Use grid power at night
          containers:
          - name: batch
            resources:
              limits:
                nvidia.com/gpu: 1
                memory: 16Gi
```

---

## 🔗 Related Resources

- **[n8n Integration](../n8n/README.md)**: Automate ComfyUI workflows
- **[Open WebUI](../open-webui/README.md)**: Chat interface (can call ComfyUI via API)
- **[Energy Scheduler](../../../products/energy-scheduler/README.md)**: Schedule rendering during solar hours
- **[ComfyUI Official Docs](https://github.com/comfyanonymous/ComfyUI)**: Upstream documentation
- **[ComfyUI Workflows](https://comfyworkflows.com/)**: Community workflow library
- **[Model Repository (HuggingFace)](https://huggingface.co/models?pipeline_tag=text-to-image)**: Download models

---

## 📞 Support

**Community**:
- [GitHub Discussions](https://github.com/<user>/fluxibri_core/discussions)
- [ComfyUI Discord](https://discord.gg/comfyui)

**Commercial Support**:
- Email: support@fluxibri.com
- Consulting: €150/hour (setup, workflow design, optimization)

---

*Last updated: 2025-11-28*
*Questions or corrections? Open an issue at [github.com/<user>/fluxibri_core](https://github.com/<user>/fluxibri_core/issues)*
