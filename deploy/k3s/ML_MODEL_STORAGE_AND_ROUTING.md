---
title: "ML Model Storage and Intelligent Routing"
summary: Shared MinIO+NFS storage and KubeAI routing for LLM/SD models consumed by KubeAI, ComfyUI, Open Web UI, and n8n.
updated: 2025-11-24
---

# ML Model Storage and Intelligent Routing Architecture

## Executive Summary

Your cluster needs:
1. **Shared model cache** - Avoid downloading 50GB+ models multiple times
2. **Smart model routing** - Direct inference to appropriate hardware (CPU/AMD GPU/NVIDIA GPU/Axera NPU)

**Good News**: **KubeAI already handles intelligent routing!** You just need to add shared storage.

## Current Architecture

### Hardware Fit (2025-11-24, current cluster)

| Node | Role | Hardware | Best-fit workload | Notes |
|------|------|-----------|-------------------|-------|
| codeai-fluxibriserver | Worker | 8c / 47GB RAM / **AMD RX 7900 XTX (24GB VRAM)** | 7–14B LLMs, SDXL, ComfyUI GPU | Also best place to host NFS + MinIO (fast disk, always-on) |
| codeaijetson-desktop | Worker | 6c / 7.4GB RAM / **Jetson GPU** | 1–2B edge LLMs, lightweight SD/ControlNet | Limited RAM; keep models small |
| codeai-worker-amd64 | Worker | 4c / 15GB RAM / CPU | 3–4B CPU fallback, embeddings | Good for low-priority CPU jobs |
| matthias-thinkpad-t14s-gen-6 | Worker | 12c / 30GB RAM / CPU | 3–7B CPU models, burst capacity | Mobile; avoid stateful storage |
| pi-worker-1 | Worker | 4c / 16GB RAM / CPU | 3B Pi-optimized models | Edge-only, tiny footprints |
| raspillm8850 | Control Plane | 4c / 16GB RAM / CPU | Control plane only | Keep workloads off |

**Storage currently available:** local-path PVs, SMB share, Jetson SSD, Axera storage. No RWX out of the box → we will create NFS on `codeai-fluxibriserver` and MinIO single-node there. Fits the hardware without new equipment.

**GPU availability:**
- AMD GPU exposed via `rocm/k8s-device-plugin` on `codeai-fluxibriserver` (resource `amd.com/gpu`).
- Jetson GPU exposed via `nvidia/k8s-device-plugin` on `codeaijetson-desktop` (resource `nvidia.com/gpu`).

**Service status to account for:**
- n8n: CrashLoopBackOff (fix readiness probe/port 5678 but storage plan still valid).
- ComfyUI: Pending/CrashLoopBackOff; once storage is in place, schedule on AMD GPU.
- Axera model currently CrashLoopBackOff; not required for this storage plan.

## Problem Statement & Decision Rationale

**Question:** How do we provide shared, hardware-aware model storage and intelligent routing across a heterogeneous cluster (AMD GPU, Jetson, CPU/Pi) today, while allowing future consolidation when larger hardware arrives?

**Chosen approach:**
- **MinIO as source of truth (S3)** – gives versioning, lifecycle, and uniform access for KubeAI, Open Web UI, n8n, and ComfyUI.
- **NFS as near-cache** – fast LAN reads for hot models; simple, no app changes.
- **KubeAI routing** – keeps model placement aligned with device plugins/resourceProfiles.
- **Single anchoring node now (`codeai-fluxibriserver`)** – leverages existing fast disk/GPU; avoids premature HA complexity.
- **Future-ready** – bucket URLs stay stable; we can swap NFS→Longhorn/Ceph or MinIO single-node→erasure-coded cluster without touching model specs.

Trade-offs accepted:
- Single-node MinIO + NFS today (simpler) vs. immediate HA (more ops cost). Mitigation: documented path to scale later.
- Whole-GPU allocation on RX 7900 (no MIG) and small models on Jetson to fit 7.4GB RAM.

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

### Hardware-Validated Deployment (fits today’s nodes)

- **NFS Server location:** `codeai-fluxibriserver` (fast disk + always on). Export `/mnt/nfs-models` (or existing SMB disk) as RWX; use 300–500GB if available. Keeps traffic on LAN, no extra hardware.
- **MinIO location:** Single-node MinIO in `kubeai-system`, backed by a `local-path` PVC on `codeai-fluxibriserver`. Start at 300–500GB; can later migrate bucket data to external storage if added.
- **Model placement by resourceProfile:**
  - `amd-gpu-rx7900`: 7–14B LLMs, SDXL for ComfyUI (runs on `codeai-fluxibriserver`).
  - `nvidia.com/gpu` (Jetson): 1–2B edge LLMs / small ControlNet; keep models <2B to fit 7.4GB RAM.
  - `cpu-medium` (codeai-worker-amd64, thinkpad): 3–4B CPU fallbacks and embeddings.
  - `pi5-cpu`: 3B Pi-optimized (optional; keep small GGUF quant).
  - Axera tier currently unstable; leave disabled until CrashLoop fixed.
- **Frontends sharing the cache:** Open Web UI (chat + SDXL trigger), n8n (agents/flows), ComfyUI (image), KubeAI API. All read from the same MinIO/NFS stores—no extra downloads per pod.

This layout avoids new hardware, uses existing GPUs efficiently, and allows gradual scale-out (add Longhorn or external NAS later without changing URLs).

### Future: Centralize Caches When Bigger Hardware Arrives

- **MinIO scale-out:** Convert single-node MinIO to distributed/erasure-coded set (3–4 nodes) when additional disks/nodes land; keep the same `s3://` URLs so models don’t need redeploys.
- **RWX upgrade:** Replace NFS cache PVC with Longhorn or CephFS for replicated RWX; keep the claim name `shared-models-cache` so mounts stay stable.
- **Tiered caching:** Retain NFS/Longhorn near-cache on the GPU node for hot models; MinIO stays authoritative for versioning and cross-node access.
- **Bigger GPU box:** Add a second AMD/NVIDIA server; create new resourceProfiles (e.g., `amd-gpu-rdna3b`, `nvidia-gpu-a100`) and pin heavy models there without changing storage paths.
- **Jetson/edge nodes:** Keep a tiny on-node cache for ≤2B models; still fetch from MinIO so updates propagate automatically.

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

### Service Consumers: Open Web UI and n8n

- **Open Web UI (chat + image generation bridge)**
  - Point the UI at the KubeAI gateway so it reuses the same MinIO/NFS-backed models (no extra downloads):
    ```bash
    kubectl set env deployment/open-webui -n kubeai-system \
      OPENAI_API_BASE_URL=http://kubeai.kubeai-system.svc.cluster.local/v1 \
      OPENAI_API_KEY=sk-dummy
    ```
    *(Use `/openai/v1` if your ingress expects that path; keep it consistent with the KubeAI service URL you expose.)*
  - If you scale Open Web UI beyond one replica, move `deploy/k3s/_misc/bases/openwebui/open-webui-pipelines-pvc.yaml` to an RWX class (NFS/Longhorn) so chat history/tools survive rescheduling; the model weights still come from KubeAI/ComfyUI via the shared storage described above.
  - For image workflows launched from Open Web UI, keep ComfyUI mounted to `shared-models-cache` so SDXL/LoRA assets are fetched once and reused.

- **n8n (automation + agents)**
  - Set OpenAI credentials in n8n to the same KubeAI endpoint/key as Open Web UI; all LLM nodes then reuse centrally cached models instead of downloading locally.
  - Store binary payloads (images, PDFs) produced by KubeAI/ComfyUI nodes in MinIO to avoid filling pod disks and to keep artifacts close to the model cache:
    ```bash
    # In ConfigMap / env for the n8n deployment
    N8N_BINARY_DATA_MODE=s3
    N8N_AWS_S3_ENDPOINT=http://minio.kubeai-system.svc.cluster.local:9000
    N8N_AWS_S3_BUCKET=automation-binaries
    N8N_AWS_ACCESS_KEY_ID=admin
    N8N_AWS_SECRET_ACCESS_KEY=changeme123
    ```
  - Result: workflows call the same routed models, artifacts land in the shared object store, and no duplicate model downloads occur on n8n pods.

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

1. ✅ **Decision**: Hybrid with current hardware (MinIO + NFS) on `codeai-fluxibriserver`
2. 🚀 **Deploy**: 
   - Start NFS export on `codeai-fluxibriserver` (300–500GB) → apply `nfs-models.yaml`
   - Deploy single-node MinIO in `kubeai-system` (local-path PVC pinned to `codeai-fluxibriserver`)
3. 🔧 **Migrate**: Move existing GGUF/SDXL/LoRA assets into MinIO buckets and warm NFS cache for hot models
4. 🧪 **Validate clients**: Point Open Web UI and n8n to KubeAI; verify ComfyUI mounts `shared-models-cache`
5. 📊 **Monitor**: Track MinIO/NFS usage and GPU node pressure (Prometheus); alert on cache >80%
6. 🔄 **Optimize**: Add lifecycle rules, prefetch most-used models per node (AMD vs Jetson vs CPU)
