---
title: "Distributed Build & Registry Setup - Quick Start"
summary: "5-minute setup guide for distributed multi-architecture container builds"
updated: 2026-01-06
---

# Distributed Build & Registry Setup - Quick Start

**Status:** ✅ Registry available and ready | Buildkit distributed across 7 nodes

---

## Current State

| Component | Status | Location |
|-----------|--------|----------|
| **Registry** | ✅ Running | http://192.168.1.12:5000 (LoadBalancer on all nodes) |
| **Buildkit** | 🔄 Ready to setup | All 7 nodes |
| **K3s Cluster** | ✅ Running | 7 nodes, all Ready |
| **GPU Nodes** | ✅ Ready | AMD RX 7900, Jetson Orin, Qualcomm Adreno |

---

## Quick Start (5 Minutes)

### 1️⃣ Setup Distributed Buildkit

```bash
cd ~/fluxibri_core
bash scripts/setup-distributed-buildkit.sh
```

**What it does:**
- Installs buildkit on all 7 accessible cluster nodes
- Creates docker buildx distributed builder
- Configures registry access
- Takes ~2-3 minutes

### 2️⃣ Verify Setup

```bash
# Check builder status
docker buildx ls
docker buildx inspect distributed-builder

# Check registry
curl http://192.168.1.12:5000/v2/_catalog | jq
```

### 3️⃣ Build Your First Multi-Architecture Image

```bash
# Simple example: build exo with GPU support
cd ~/fluxibri_core
bash scripts/build-example-multiarch.sh

# Or manual build:
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/myapp:latest \
  --push \
  .
```

---

## Architecture

```
                     Docker buildx Controller
                     (your laptop / control node)
                              ↓
        ┌─────────────────────┼─────────────────────┐
        ↓                      ↓                      ↓
   AMD64 Nodes (3)       ARM64 Nodes (3)       Mixed (1)
   ┌─────────────┐       ┌─────────────┐      ┌──────────┐
   │ GPU AMD    │       │ Jetson     │      │Snapdragon│
   │ x86 Workers│       │ Pi5        │      │(ARM+AMD) │
   └─────┬───────┘       └─────┬──────┘      └─────┬────┘
         ↓                      ↓                    ↓
    ROCm GPU                CUDA GPU           tinygrad GPU
    (7900 XTX)         (Orin Nano)         (SM8250 Adreno)
         ↓                      ↓                    ↓
         └──────────────────┬───┴────────────────────┘
                            ↓
                    Registry (192.168.1.12:5000)
                    (LoadBalancer on all nodes)
                            ↓
                    K3s Cluster (auto-pull)
```

---

## Key Files

| File | Purpose |
|------|---------|
| `scripts/setup-distributed-buildkit.sh` | One-command distributed buildkit setup |
| `scripts/build-example-multiarch.sh` | Example multi-arch build execution |
| `Dockerfile.exo-gpu-multiarch` | Multi-platform GPU-accelerated Dockerfile |
| `docs/3_reference/Multi_Arch_Build_Complete_Reference.md` | Complete build guide (700+ lines) |
| `docs/3_reference/REGISTRY_BUILD_QUICKREF.md` | Command reference & troubleshooting |

---

## Common Tasks

### Build & Push Image

```bash
# Build for AMD64 + ARM64 simultaneously
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/myapp:latest \
  --push \
  .

# With caching (faster on rebuilds)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/myapp:latest \
  --cache-from type=registry,ref=192.168.1.12:5000/myapp:buildcache \
  --cache-to type=registry,ref=192.168.1.12:5000/myapp:buildcache,mode=max \
  --push \
  .
```

### Test Image on Different Platforms

```bash
# Test on AMD64 (GPU x86 node)
docker run --rm --platform linux/amd64 \
  192.168.1.12:5000/myapp:latest \
  --version

# Test on ARM64 (Jetson node)
docker run --rm --platform linux/arm64 \
  192.168.1.12:5000/myapp:latest \
  --version
```

### Monitor Registry

```bash
# List all images
curl http://192.168.1.12:5000/v2/_catalog | jq

# Show specific image info
curl http://192.168.1.12:5000/v2/myapp/tags/list | jq

# Check image manifests
docker buildx imagetools inspect 192.168.1.12:5000/myapp:latest
```

### Check Builder Status

```bash
# Full builder status
docker buildx inspect distributed-builder

# Verbose output with node details
docker buildx inspect distributed-builder --verbose

# View build cache usage
docker buildx du
```

---

## Hardware Capabilities

### GPU-Accelerated Nodes

| Node | IP | Hardware | GPU | Driver |
|------|----|-----------|----|--------|
| **GPU Station** | 192.168.1.16 | Desktop | AMD RX 7900 XTX | ROCm ✅ |
| **Jetson** | 192.168.1.15 | Jetson Orin | NVIDIA | CUDA ✅ |
| **Laptop** | 192.168.1.237 | ThinkPad T14s | Adreno SM8250 | tinygrad ✅ |

### CPU-Only Nodes

| Node | IP | Hardware | Cores | Memory |
|------|----|-----------|----|--------|
| **Control Plane** | 192.168.1.12 | RPi5 | 4 | 8GB |
| **Worker 1** | 192.168.1.37 | x86 Desktop | 4 | 13GB |
| **Worker 2** | 192.168.1.157 | x86 Desktop | 4 | 6GB |
| **Worker 3** | 192.168.1.17 | RPi5 | 4 | 7GB |

---

## Troubleshooting

### Builder not found
```bash
# Setup buildkit
bash scripts/setup-distributed-buildkit.sh

# Switch to distributed builder
docker buildx use distributed-builder
```

### Registry not accessible
```bash
# Check registry status
kubectl get svc -n registry
kubectl get pods -n registry

# Verify connectivity
curl http://192.168.1.12:5000/v2/_catalog
```

### Build hangs or fails
```bash
# Check buildkit logs on node
ssh codeaijetson@192.168.1.15 "docker logs -f buildkit"

# Monitor builder
docker buildx inspect distributed-builder --verbose

# See detailed build output
docker buildx build --progress=plain -t test:latest .
```

### Image won't pull on ARM node
```bash
# Ensure image was built for arm64
docker buildx imagetools inspect 192.168.1.12:5000/myapp:latest

# Test directly on node
ssh codeaijetson@192.168.1.15 "docker run --rm 192.168.1.12:5000/myapp:latest"
```

---

## Next Steps

1. **Setup:** `bash scripts/setup-distributed-buildkit.sh`
2. **Build Example:** `bash scripts/build-example-multiarch.sh`
3. **Read Guide:** `docs/3_reference/Multi_Arch_Build_Complete_Reference.md`
4. **Deploy:** Update K3s deployments to use registry images

---

## See Also

- [Complete Build Guide](../3_reference/Multi_Arch_Build_Complete_Reference.md)
- [Command Reference](../3_reference/REGISTRY_BUILD_QUICKREF.md)
- [K3s Cluster Status](./CLUSTER_STATE.md)
- [GPU/NPU Hardware Details](./GPU_NPU_ANALYSIS.md)

---

**Last Updated:** 2026-01-06
**Registry Status:** ✅ Available at http://192.168.1.12:5000
**Buildkit Setup:** 🔄 Ready to deploy
