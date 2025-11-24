# ML Model Storage and Intelligent Routing Architecture

## Executive Summary

Your cluster needs:
1. **Shared model cache** - Avoid downloading 50GB+ models multiple times
2. **Smart model routing** - Direct inference to appropriate hardware (CPU/AMD GPU/NVIDIA GPU/Axera NPU)

**Good News**: **KubeAI already handles intelligent routing!** You just need to add shared storage.

## Current Architecture

### ✅ Smart Routing (Already Working)

**KubeAI** is already configured with resource profiles for each hardware type:

| Resource Profile | Hardware | Use Case | Example Models |
|-----------------|----------|----------|----------------|
| `cpu-light` | Any CPU | Embeddings, <1B params | nomic-embed-text |
| `cpu-medium` | x86-64 | 3-7B params | Llama-3.2-3B |
| `pi5-cpu` | Pi 5 ARM64 | 3B models | Qwen2.5-3B |
| `axera-npu:1` | Axera AX630C | 0.6-1.7B edge | Qwen3-1.7B |
| `amd-gpu-rx7900` | AMD RX 7900 XTX | 7-14B models | Qwen-2.5-14B-Coder |
| `jetson-nano-gpu` | Jetson Nano | 1-2B edge | Phi-2 |

**How it works:**
```yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: my-model
spec:
  resourceProfile: amd-gpu-rx7900  # KubeAI routes to AMD GPU node
  url: hf://TheBloke/Llama-3-8B-GGUF/llama-3-8b.Q4_K_M.gguf
```

KubeAI automatically:
- Schedules pods on correct hardware via `nodeSelector`
- Load balances across replicas using `LeastLoad` strategy
- Auto-scales based on request volume
- Downloads models from HuggingFace/S3/PVC

### ❌ Storage Problem (Needs Fixing)

**Current**: Each model uses individual ReadWriteOnce (RWO) PersistentVolume
- ❌ Can't share models between pods
- ❌ Wastes disk space with duplicates
- ❌ Slow cold starts (must download each time)
- ❌ ComfyUI needs 50-100+ models

**Example current storage**:
```
Node 1: qwen-model.safetensors (5GB)
Node 2: qwen-model.safetensors (5GB)  ← Duplicate!
Node 3: qwen-model.safetensors (5GB)  ← Duplicate!
```

## Recommended Solutions

### Option 1: MinIO (S3-Compatible Storage) ⭐ RECOMMENDED

**Why MinIO?**
- Industry standard for ML/AI workloads
- Native HuggingFace integration
- Versioning and lifecycle policies
- Web UI for management
- Works with KubeAI's `hf://` URLs via S3 backend
- Distributed, resilient, fast

**Architecture:**
```
┌────────────────────────────────────────────────────┐
│ MinIO S3 Storage (Shared across cluster)          │
│                                                    │
│  /models/                                          │
│    ├── stable-diffusion-xl/                       │
│    ├── llama-3-8b/                                │
│    ├── qwen-2.5-14b-coder/                        │
│    └── comfyui-checkpoints/                       │
│         ├── sd_xl_base_1.0.safetensors (6.9GB)    │
│         ├── sd_xl_refiner_1.0.safetensors (6.1GB) │
│         └── ...                                    │
└────────────────────────────────────────────────────┘
         ▲                    ▲                    ▲
         │                    │                    │
    ┌────┴────┐          ┌────┴────┐         ┌────┴────┐
    │ ComfyUI │          │ KubeAI  │         │ KubeAI  │
    │   Pod   │          │AMD GPU  │         │Jetson   │
    │         │          │  Pod    │         │  Pod    │
    └─────────┘          └─────────┘         └─────────┘
```

**Benefits:**
- ✅ All pods access same model files
- ✅ Download once, use everywhere
- ✅ Works with `mc` CLI for easy management
- ✅ S3 API compatible with HuggingFace Hub
- ✅ Web UI: http://minio.fluxibri.lan
- ✅ Lifecycle policies (auto-delete old versions)

**Storage Requirements:**
- ~200-500GB for typical ComfyUI + LLM setup
- Can use existing node storage or NAS

### Option 2: NFS with ReadWriteMany (RWX) PVC

**Why NFS?**
- Simple setup
- Direct filesystem access (fast)
- Works with existing KubeAI `pvc://` URLs
- No application changes needed

**Architecture:**
```
┌────────────────────────────────────────────────────┐
│ NFS Server (codeai-fluxibriserver: 192.168.1.16)  │
│ /mnt/nfs-models/                                   │
│    ├── huggingface/                                │
│    ├── comfyui/                                    │
│    └── ollama/                                     │
└────────────────────────────────────────────────────┘
         ▲                    ▲                    ▲
         │ (mount)            │ (mount)            │ (mount)
    ┌────┴────┐          ┌────┴────┐         ┌────┴────┐
    │ PVC RWX │          │ PVC RWX │         │ PVC RWX │
    │ Pod 1   │          │ Pod 2   │         │ Pod 3   │
    └─────────┘          └─────────┘         └─────────┘
```

**Benefits:**
- ✅ Simplest to set up
- ✅ Fast local network access
- ✅ Works with existing PVC workflow
- ✅ No app changes needed

**Drawbacks:**
- ⚠️ Single point of failure
- ⚠️ No built-in versioning
- ⚠️ Manual lifecycle management

### Option 3: Longhorn (Cloud-Native Storage)

**Why Longhorn?**
- Purpose-built for Kubernetes
- RWX support
- Built-in replication (3 copies)
- Snapshots and backups
- Web UI for management

**Benefits:**
- ✅ Highly available (replicated)
- ✅ Easy snapshots/backups
- ✅ No external NFS server needed
- ✅ Works with K3s natively

**Drawbacks:**
- ⚠️ Higher resource overhead
- ⚠️ More complex setup
- ⚠️ Requires 3+ nodes for replication

## Comparison Matrix

| Solution | Setup Complexity | Performance | Availability | Management | Cost (Resources) |
|----------|-----------------|-------------|--------------|------------|------------------|
| **MinIO** | Medium | Fast (S3) | High (distributed) | Excellent (Web UI) | Medium |
| **NFS** | Low | Fastest (local) | Low (single server) | Manual | Low |
| **Longhorn** | High | Fast | High (replicated) | Good (Web UI) | High |

## Recommended Implementation: MinIO + NFS Hybrid

**Best of both worlds:**
1. **MinIO** - Primary storage for downloaded models (S3 API)
2. **NFS** - Fast local cache for frequently-used models
3. **KubeAI** - Smart routing (already configured)

### How it Works

```
User Request → KubeAI → Resource Profile → Hardware Selection
                                                    │
                                                    ▼
                                    ┌───────────────────────────┐
                                    │ Check local NFS cache     │
                                    │ /nfs-cache/model.gguf     │
                                    └────┬──────────────────┬───┘
                                         │ Hit              │ Miss
                                         ▼                  ▼
                                    ┌─────────┐      ┌──────────────┐
                                    │ Use     │      │ Download from│
                                    │ cached  │      │ MinIO S3     │
                                    │ model   │      │ + Cache      │
                                    └─────────┘      └──────────────┘
```

## Implementation Plan

### Phase 1: Deploy MinIO (Primary Storage)

**1. Install MinIO**
```bash
cd /home/matthias/fluxibri_core/deploy/k3s/apps
mkdir -p minio
```

Create `/home/matthias/fluxibri_core/deploy/k3s/apps/minio/minio.yaml`:
```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: minio-storage
  namespace: kubeai-system
spec:
  accessModes: [ReadWriteOnce]
  resources:
    requests:
      storage: 500Gi
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: minio
  namespace: kubeai-system
spec:
  selector:
    matchLabels:
      app: minio
  template:
    metadata:
      labels:
        app: minio
    spec:
      containers:
      - name: minio
        image: minio/minio:latest
        args:
        - server
        - /data
        - --console-address
        - :9001
        env:
        - name: MINIO_ROOT_USER
          value: admin
        - name: MINIO_ROOT_PASSWORD
          value: changeme123  # CHANGE THIS!
        ports:
        - containerPort: 9000
          name: api
        - containerPort: 9001
          name: console
        volumeMounts:
        - name: storage
          mountPath: /data
      volumes:
      - name: storage
        persistentVolumeClaim:
          claimName: minio-storage
---
apiVersion: v1
kind: Service
metadata:
  name: minio
  namespace: kubeai-system
spec:
  selector:
    app: minio
  ports:
  - name: api
    port: 9000
    targetPort: 9000
  - name: console
    port: 9001
    targetPort: 9001
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: minio-ingress
  namespace: kubeai-system
  annotations:
    traefik.ingress.kubernetes.io/router.entrypoints: web
spec:
  rules:
  - host: minio.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: minio
            port:
              number: 9001
```

**2. Apply MinIO**
```bash
kubectl apply -f /home/matthias/fluxibri_core/deploy/k3s/apps/minio/minio.yaml
```

**3. Access MinIO Console**
- URL: http://minio.fluxibri.lan
- Username: `admin`
- Password: `changeme123` (change in YAML!)

**4. Create Model Buckets**
```bash
# Install MinIO client
wget https://dl.min.io/client/mc/release/linux-amd64/mc
chmod +x mc
sudo mv mc /usr/local/bin/

# Configure
mc alias set myminio http://minio.kubeai-system.svc.cluster.local:9000 admin changeme123

# Create buckets
mc mb myminio/models
mc mb myminio/comfyui-models
mc mb myminio/huggingface-cache
```

### Phase 2: Set Up NFS Cache (Optional but Recommended)

**On codeai-fluxibriserver (192.168.1.16):**

```bash
# Install NFS server
sudo apt update
sudo apt install -y nfs-kernel-server

# Create shared directory
sudo mkdir -p /mnt/nfs-models
sudo chown nobody:nogroup /mnt/nfs-models
sudo chmod 777 /mnt/nfs-models

# Export directory
echo "/mnt/nfs-models *(rw,sync,no_subtree_check,no_root_squash)" | sudo tee -a /etc/exports

# Apply changes
sudo exportfs -a
sudo systemctl restart nfs-kernel-server
```

**Create RWX PVC for NFS:**

`/home/matthias/fluxibri_core/deploy/k3s/core/storage/nfs-models.yaml`:
```yaml
apiVersion: v1
kind: PersistentVolume
metadata:
  name: nfs-models-pv
spec:
  capacity:
    storage: 500Gi
  accessModes:
    - ReadWriteMany
  nfs:
    server: 192.168.1.16
    path: /mnt/nfs-models
  mountOptions:
    - nfsvers=4.1
    - hard
    - timeo=600
    - retrans=3
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: shared-models-cache
  namespace: kubeai-system
spec:
  accessModes:
    - ReadWriteMany
  resources:
    requests:
      storage: 500Gi
  storageClassName: ""
  volumeName: nfs-models-pv
```

Apply:
```bash
kubectl apply -f /home/matthias/fluxibri_core/deploy/k3s/core/storage/nfs-models.yaml
```

### Phase 3: Configure ComfyUI to Use Shared Storage

Update ComfyUI deployment to mount shared models:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: comfyui-jetson-gpu-rc
  namespace: kubeai-system
spec:
  template:
    spec:
      containers:
      - name: comfyui
        volumeMounts:
        - name: shared-models
          mountPath: /app/models
          subPath: comfyui
        - name: output
          mountPath: /app/output
      volumes:
      - name: shared-models
        persistentVolumeClaim:
          claimName: shared-models-cache
      - name: output
        persistentVolumeClaim:
          claimName: comfyui-data
```

### Phase 4: Configure KubeAI Models with MinIO

Update KubeAI models to use MinIO:

```yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: stable-diffusion-xl
  namespace: kubeai-system
spec:
  engine: OLlama
  resourceProfile: amd-gpu-rx7900
  url: s3://models/stable-diffusion-xl/
  env:
    AWS_ENDPOINT_URL: http://minio.kubeai-system.svc.cluster.local:9000
    AWS_ACCESS_KEY_ID: admin
    AWS_SECRET_ACCESS_KEY: changeme123
```

Or use PVC with shared NFS:
```yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: llama-3-8b
  namespace: kubeai-system
spec:
  engine: OLlama
  resourceProfile: amd-gpu-rx7900
  url: pvc://shared-models-cache/llama-3-8b
```

## Model Download Strategy

### For HuggingFace Models

**Use KubeAI's built-in model loader:**
```yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen-2-5-14b-coder
spec:
  url: hf://Qwen/Qwen2.5-14B-Instruct-GGUF/qwen2.5-14b-instruct-q4_k_m.gguf
  resourceProfile: amd-gpu-high
  # KubeAI downloads to PVC automatically
```

**Manually download to MinIO:**
```bash
# Download from HuggingFace
huggingface-cli download Qwen/Qwen2.5-14B-Instruct-GGUF \
  --local-dir /tmp/qwen-2.5-14b-coder

# Upload to MinIO
mc cp --recursive /tmp/qwen-2.5-14b-coder/ myminio/models/qwen-2.5-14b-coder/
```

### For ComfyUI Models

**Popular model locations:**
- Checkpoints: `s3://comfyui-models/checkpoints/`
- LoRAs: `s3://comfyui-models/loras/`
- ControlNet: `s3://comfyui-models/controlnet/`
- VAE: `s3://comfyui-models/vae/`

**Download script example:**
```bash
#!/bin/bash
# download-comfyui-models.sh

MODELS_DIR="/mnt/nfs-models/comfyui"

# SDXL Base Model (6.9GB)
wget -O "$MODELS_DIR/checkpoints/sd_xl_base_1.0.safetensors" \
  https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/resolve/main/sd_xl_base_1.0.safetensors

# SDXL Refiner (6.1GB)
wget -O "$MODELS_DIR/checkpoints/sd_xl_refiner_1.0.safetensors" \
  https://huggingface.co/stabilityai/stable-diffusion-xl-refiner-1.0/resolve/main/sd_xl_refiner_1.0.safetensors

# Upload to MinIO
mc cp --recursive "$MODELS_DIR/" myminio/comfyui-models/
```

## Monitoring and Maintenance

### Check Model Storage Usage

**MinIO:**
```bash
mc du myminio/models
mc du myminio/comfyui-models
```

**NFS:**
```bash
df -h /mnt/nfs-models
du -sh /mnt/nfs-models/*
```

**PVC:**
```bash
kubectl exec -n kubeai-system deployment/comfyui -- df -h /app/models
```

### Model Lifecycle Policies

**MinIO lifecycle rule** (auto-delete old versions after 90 days):
```bash
mc ilm rule add myminio/models \
  --expire-days 90 \
  --prefix "old-versions/"
```

### Backup Strategy

**MinIO backup:**
```bash
mc mirror myminio/models /backup/minio-models
```

**NFS backup:**
```bash
rsync -av /mnt/nfs-models/ /backup/nfs-models/
```

## Cost and Resource Estimates

### Storage Requirements

| Component | Size Range | Notes |
|-----------|------------|-------|
| ComfyUI Checkpoints | 50-150GB | SD, SDXL, Flux models |
| ComfyUI LoRAs | 10-50GB | Style adapters |
| LLM Models (GGUF) | 3-20GB each | Quantized format |
| Total Recommended | **200-500GB** | Grows with usage |

### Resource Requirements

**MinIO:**
- CPU: 1-2 cores
- Memory: 2-4GB
- Storage: 200-500GB (expandable)
- Network: Preferably 10GbE (model downloads)

**NFS Server:**
- CPU: Minimal (1 core)
- Memory: 2GB
- Storage: Same as MinIO (or subset for cache)
- Network: 1GbE minimum, 10GbE recommended

## Troubleshooting

### Issue: Slow model loading

**Solution:** Use NFS cache alongside MinIO
- First request: Download from MinIO to NFS cache
- Subsequent requests: Serve from NFS (fast local access)

### Issue: Out of disk space

**Solution:** Implement lifecycle policies
```bash
# Delete models older than 60 days
find /mnt/nfs-models -type f -mtime +60 -delete

# Or use MinIO lifecycle rules
mc ilm rule add myminio/models --expire-days 60
```

### Issue: Model download failures

**Check MinIO connectivity:**
```bash
kubectl run -it --rm debug --image=curlimages/curl --restart=Never -- \
  curl -v http://minio.kubeai-system.svc.cluster.local:9000
```

**Check NFS mount:**
```bash
kubectl exec -n kubeai-system deployment/comfyui -- ls -la /app/models
```

## Security Considerations

### MinIO Access Control

**Create read-only user for inference pods:**
```bash
mc admin user add myminio inference-readonly ReadOnlyPassword123
mc admin policy attach myminio readonly --user inference-readonly
```

**Update model deployments:**
```yaml
env:
- name: AWS_ACCESS_KEY_ID
  value: inference-readonly
- name: AWS_SECRET_ACCESS_KEY
  valueFrom:
    secretKeyRef:
      name: minio-readonly-secret
      key: password
```

### NFS Security

**Restrict NFS access by IP:**
```bash
# Edit /etc/exports
/mnt/nfs-models 192.168.1.0/24(rw,sync,no_subtree_check,no_root_squash)
sudo exportfs -a
```

## References and Further Reading

- [KubeAI Documentation](https://www.kubeai.org/docs)
- [MinIO for Machine Learning](https://min.io/solutions/machine-learning)
- [Kubernetes Storage Concepts](https://kubernetes.io/docs/concepts/storage/)
- [ComfyUI Model Management](https://github.com/comfyanonymous/ComfyUI)
- [HuggingFace Hub S3](https://huggingface.co/docs/huggingface_hub/guides/download#download-files-to-local-folder)

## Next Steps

1. ✅ **Decision**: Choose storage solution (MinIO, NFS, or hybrid)
2. 🚀 **Deploy**: Set up chosen storage infrastructure
3. 🔧 **Migrate**: Move existing models to shared storage
4. 📊 **Monitor**: Set up usage tracking and alerts
5. 🔄 **Optimize**: Tune caching and lifecycle policies
