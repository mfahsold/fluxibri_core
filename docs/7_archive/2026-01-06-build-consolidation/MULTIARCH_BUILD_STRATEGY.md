---
title: "Multi-Architecture Exo Build Strategy"
summary: "Plan for supporting AMD64 + ARM64 nodes with unified image"
updated: 2026-01-06
---

# Multi-Architecture Exo Build Strategy

## Objective
Enable Exo distributed inference on all 7 cluster nodes:
- 4 ARM64 nodes: Snapdragon, Jetson, RPi5×2 (RUNNING ✓)
- 3 AMD64 nodes: esprimo-q958, fluxibriserver, worker-amd64 (BLOCKED - Need AMD64 image)

## Current Status
- **ARM64 image:** ✓ Built and deployed (192.168.1.12:5000/exo:arm64)
- **AMD64 image:** ✗ Not built yet
- **Multi-arch manifest:** ✗ Not created yet

## Problem
Tagging ARM64 image as "multiarch" doesn't work:
```
docker tag 192.168.1.12:5000/exo:arm64 192.168.1.12:5000/exo:multiarch
# ^ This only copies ARM64, fails on AMD64 nodes with "exec format error"
```

Need true Docker manifest (OCI image index) with separate layers for each platform.

## Solutions (Priority Order)

### ✅ Quick Solution (Current)
**Approach:** Single platform per node group

```bash
# Keep ARM64 nodes on arm64 image
nodeAffinity: kubernetes.io/arch = arm64
image: 192.168.1.12:5000/exo:arm64

# Deploy AMD64 variant to AMD64 nodes separately
nodeAffinity: kubernetes.io/arch = amd64
image: 192.168.1.12:5000/exo:amd64  # TODO: Build this
```

**Pros:** Simple, works immediately after building AMD64 variant  
**Cons:** Two deployments, two images to maintain

### 🔄 Recommended Solution (Medium-term)
**Approach:** True multi-arch manifest with Docker buildx

```bash
# Step 1: Use distributed builders
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/exo:multiarch \
  -t 192.168.1.12:5000/exo:latest \
  -f Dockerfile.exo-multiarch \
  --push .

# Result: OCI image index with both architectures
# K8s scheduler automatically selects correct layer per node
```

**Pros:** Single image, single deployment, K8s handles selection  
**Cons:** Longer build time (~15-20 min), requires working distributed buildkit

**Build time breakdown:**
- Linux base image pull: ~30 sec (cached)
- Git clone exo: ~2 min per arch (shallow clone)
- pip install deps: ~3-5 min per arch (tinygrad slow on build)
- Layer push: ~2 min
- **Total: ~12-15 min for sequential, ~8-10 min for parallel on distributed builders**

### 🚀 Advanced Solution (Production)
**Approach:** Pre-built binaries + minimal image

```dockerfile
FROM python:3.11-slim
COPY exo-dist-linux-amd64 /usr/local/bin/exo  # Minimal binary
EXPOSE 8000 8001 9090 52415
ENTRYPOINT ["/usr/local/bin/exo"]
```

**Pros:** Tiny images, instant deploy  
**Cons:** Need to maintain binary builds, loses modularity

---

## Implementation Path

### Phase 1: Separate Per-Architecture Deployments (This Session ✓)
```
deploy/k3s/exo/exo-arm64.yaml    # nodeAffinity: arm64
deploy/k3s/exo/exo-amd64.yaml    # nodeAffinity: amd64
```

### Phase 2: Unified Multi-Arch Image (Next Session)
```
# Once AMD64 buildx completes:
docker buildx build --platform linux/amd64,linux/arm64 ... --push
# Then: Single deployment, nodeAffinity: [amd64, arm64]
```

---

## Build Instructions

### Option A: Quick AMD64 Build (on single AMD64 node)
```bash
# SSH to esprimo-q958
ssh codeai@192.168.1.157

# Build locally (no buildx complexity)
cd /tmp
docker build -t 192.168.1.12:5000/exo:amd64 -f Dockerfile.exo-multiarch .

# Push to registry
docker push 192.168.1.12:5000/exo:amd64
```

**Time:** ~10 min  
**Pros:** Simple, immediate  
**Cons:** One-node build slower than distributed

### Option B: Distributed Multi-Arch Build (Recommended)
```bash
# From control-plane (laptop)
cd /home/codeai/fluxibri_core

# Ensure buildkit is running
docker buildx ls | grep distributed-builder

# Build for both platforms simultaneously
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/exo:multiarch \
  -t 192.168.1.12:5000/exo:latest \
  -f Dockerfile.exo-multiarch \
  --push \
  .
```

**Time:** ~12 min (distributed)  
**Pros:** Parallel builds, proper multi-arch manifest  
**Cons:** Requires working buildkit (see deploy/k3s/buildkit/ for setup)

### Option C: Pre-Built AMD64 Binary
```bash
# Build on AMD64 node, extract binary
ssh codeai@192.168.1.157
docker build -t exo-amd64:latest Dockerfile.exo-multiarch
docker create exo-amd64:latest
docker cp <container>:/usr/local/bin/python exo-python-amd64
scp exo-python-amd64 control-plane:/tmp/

# Then use minimal Dockerfile
FROM python:3.11-slim
COPY exo-python-amd64 /usr/local/bin/python
...
```

**Time:** ~5 min (compile once, deploy everywhere)  
**Pros:** Tiny image size, fast deploy  
**Cons:** Python binary coupling, updates harder

---

## Current Dockerfiles

### Dockerfile.exo-multiarch (Recommended)
- Multi-platform ready (uses base images with multi-arch support)
- Git clone + pip install (full repeatability)
- TINYGRAD_GPU=1 for auto GPU selection
- ~2.2GB image size (both architectures when manifest created)

### Dockerfile.exo-simple (Minimal)
- Earlier version, same approach as multiarch
- Can be used for experimentation

---

## Registry Verification

Once build completes, verify in registry:

```bash
# Via registry API
curl -s https://192.168.1.12:5000/v2/exo/manifests/multiarch

# Output shows both platforms:
{
  "manifests": [
    {
      "mediaType": "application/vnd.docker.distribution.manifest.v2+json",
      "platform": {
        "architecture": "amd64",
        ...
      }
    },
    {
      "mediaType": "application/vnd.docker.distribution.manifest.v2+json",
      "platform": {
        "architecture": "arm64",
        ...
      }
    }
  ]
}
```

## Testing on AMD64 Nodes

Once image is pushed:

```bash
# Update nodeAffinity to allow amd64
kubectl apply -k deploy/k3s/exo/

# Monitor pods
kubectl get pods -n kubeai-system -l app=exo -w

# Expected: 7 pods total
#   - 4 on ARM64 nodes (Snapdragon, Jetson, RPi5×2)
#   - 3 on AMD64 nodes (esprimo-q958, fluxibriserver, worker-amd64)
```

### Test Inference on AMD64
```bash
# Forward to exo service
kubectl port-forward -n kubeai-system svc/exo-api 8000:8000

# Test via API
curl -X POST http://localhost:8000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama-3.2-3b",
    "messages": [{"role": "user", "content": "Hello from AMD64!"}]
  }'
```

---

## Next Steps

1. **Session Today:**
   - [ ] Complete distributed buildx for multiarch image (in progress)
   - [ ] Verify image in registry with both platforms
   - [ ] Update nodeAffinity to [amd64, arm64]
   - [ ] Deploy and validate all 7 nodes Running

2. **Performance Tuning:**
   - [ ] Benchmark on each node type (CPU, memory, throughput)
   - [ ] Monitor GPU usage (Jetson CUDA vs others)
   - [ ] Optimize resource requests/limits per architecture

3. **Model Curation:**
   - [ ] Micro model: phi-2 (1B, for edge inference)
   - [ ] General: mistral-7b (7B, balanced)
   - [ ] Heavy: llama-3.1-70b (70B, distributed sharding)

---

## Monitoring

During build:
```bash
# Watch distributed builders
watch -n 5 'docker buildx ls | grep distributed'

# Monitor registry disk usage
df -h /var/lib/registry

# Check cluster load
watch -n 10 'kubectl top nodes && echo "---" && kubectl top pods -A | head -10'
```

---

## Rollback Plan

If AMD64 build fails:
```bash
# Keep ARM64-only deployment
kubectl apply -k deploy/k3s/exo-arm64/
# OR
kubectl delete daemonset exo-node -n kubeai-system
kubectl apply -f deploy/k3s/exo/exo.yaml  # With nodeAffinity: arm64 reverted
```

---

**Last Updated:** 2026-01-06  
**Status:** In Progress - Awaiting multi-arch build completion
