---
title: "Exo Multi-Architecture Build Guide"
summary: "Build and push exo inference images for AMD64 and ARM64 architectures"
updated: 2026-01-06
---

# Exo Multi-Architecture Build Guide

This guide documents the working build process for exo distributed inference images supporting both AMD64 and ARM64 architectures.

## Overview

**Dockerfile:** `Dockerfile.exo-cached`  
**Registry:** `192.168.1.12:5000`  
**Architectures:** `linux/amd64`, `linux/arm64`

## Build Features

- ✅ **MLX Support:** CPU variant for Linux inference (MLX >=0.30.1, mlx-lm >=0.28.3)
- ✅ **Offline Tokenizer:** Pre-downloaded o200k_base.tiktoken encodings
- ✅ **3-Model Whitelist:** llama-3.2-1b, llama-3.1-8b, gpt-oss-20b
- ✅ **BuildKit Cache:** Optimized layer splitting for faster rebuilds
- ✅ **Multi-Arch:** Native builds for both AMD64 and ARM64

## Build Metrics (2026-01-06)

| Architecture | Image Size | Build Time | Cache Hit |
|--------------|------------|------------|-----------|
| AMD64        | 7.74 GB    | ~60s       | Yes       |
| ARM64        | 1.26 GB    | ~5s        | Yes       |

## Build Process

### Known Issue: docker buildx --push Hang

**Problem:** `docker buildx build --push` with distributed builders stalls during the push phase with zero network activity, despite the registry being operational.

**Root Cause:** Buildkit daemon state issue in distributed builder setup prevents remote push initiation.

**Workaround:** Build with `--load` to local daemon, then push directly.

### Working Build Commands

#### AMD64 Build

```bash
# Build and load into local Docker
docker buildx build \
  --file Dockerfile.exo-cached \
  --platform linux/amd64 \
  --tag 192.168.1.12:5000/exo:latest \
  --load \
  .

# Push to registry
docker push 192.168.1.12:5000/exo:latest
```

#### ARM64 Build

```bash
# Build and push
docker build \
  --file Dockerfile.exo-cached \
  --tag 192.168.1.12:5000/exo:latest-arm64 \
  --platform linux/arm64 \
  .

docker push 192.168.1.12:5000/exo:latest-arm64
```

#### Alternative: Single-Platform Build (No buildx)

```bash
# AMD64
docker build \
  --file Dockerfile.exo-cached \
  --tag 192.168.1.12:5000/exo:latest \
  --platform linux/amd64 \
  . && \
docker push 192.168.1.12:5000/exo:latest

# ARM64
docker build \
  --file Dockerfile.exo-cached \
  --tag 192.168.1.12:5000/exo:latest-arm64 \
  --platform linux/arm64 \
  . && \
docker push 192.168.1.12:5000/exo:latest-arm64
```

## Multi-Arch Manifest (Optional)

To create a unified tag that auto-selects architecture:

```bash
docker manifest create 192.168.1.12:5000/exo:unified \
  192.168.1.12:5000/exo:latest \
  192.168.1.12:5000/exo:latest-arm64

docker manifest annotate 192.168.1.12:5000/exo:unified \
  192.168.1.12:5000/exo:latest --arch amd64

docker manifest annotate 192.168.1.12:5000/exo:unified \
  192.168.1.12:5000/exo:latest-arm64 --arch arm64

docker manifest push 192.168.1.12:5000/exo:unified
```

## Verification

### Check Local Images

```bash
docker image ls | grep exo
```

Expected output:
```
192.168.1.12:5000/exo    latest        b099822534b3   7.74GB
192.168.1.12:5000/exo    latest-arm64  ccf3e821702a   1.26GB
```

### Check Registry

```bash
curl -s http://192.168.1.12:5000/v2/exo/tags/list | jq
```

Expected output:
```json
{
  "name": "exo",
  "tags": ["latest", "latest-arm64", "latest-amd64", ...]
}
```

### Test Pull

```bash
# AMD64 node
docker pull 192.168.1.12:5000/exo:latest

# ARM64 node
docker pull 192.168.1.12:5000/exo:latest-arm64
```

## Deployment

### Kubernetes DaemonSet

The exo DaemonSet in `deploy/k3s/exo/exo.yaml` uses:

```yaml
image: 192.168.1.12:5000/exo:latest
```

Kubernetes automatically pulls the correct architecture based on node platform:
- AMD64 nodes → `exo:latest` (7.74GB)
- ARM64 nodes → `exo:latest-arm64` (1.26GB) OR `exo:latest` with manifest list

### Manual Architecture Selection

To force a specific architecture:

```yaml
spec:
  nodeSelector:
    kubernetes.io/arch: amd64  # or arm64
  containers:
  - name: exo
    image: 192.168.1.12:5000/exo:latest-arm64  # explicit tag
```

## Troubleshooting

### Build Hangs at "pushing layers"

**Symptoms:**
- `docker buildx build --push` shows "#25 pushing layers" with no progress
- No network connections to registry (verified with `netstat -anp | grep 5000`)
- Registry is operational (responds to `curl` requests)

**Solution:**
Use `--load` + `docker push` workflow instead of `--push`:
```bash
docker buildx build --load ... && docker push ...
```

### ARM64 Build Size Mismatch

**Expected:** ARM64 images are typically smaller (1.26GB vs 7.74GB) due to:
- Architecture-specific binary sizes
- Different dependency resolutions
- Compiler optimizations

This is **normal** and not an error.

### Cache Not Working

Verify BuildKit cache mount is working:
```bash
docker buildx du --verbose
```

Clear cache if needed:
```bash
docker buildx prune -a
```

### Registry Push Fails with TLS Error

Ensure registry is configured for HTTP (not HTTPS):
```bash
# /etc/docker/daemon.json
{
  "insecure-registries": ["192.168.1.12:5000"]
}
```

## Maintenance

### Rebuild After Exo Upstream Update

```bash
# Clear git cache layer
docker buildx prune -f --filter type=source.local

# Rebuild both architectures
./scripts/build-exo-multiarch.sh
```

### Update Model Whitelist

Edit `Dockerfile.exo-cached` layer 8:
```dockerfile
RUN printf '# 3-Model Whitelist Override\n...' > /app/src/exo/shared/models/model_meta.py
```

Then rebuild both architectures.

## References

- **Dockerfile:** `Dockerfile.exo-cached`
- **Deployment:** `deploy/k3s/exo/exo.yaml`
- **Registry:** `http://192.168.1.12:5000/v2/_catalog`
- **Buildx Troubleshooting:** See AGENTS.md for distributed builder setup

## Changelog

- **2026-01-06:** Initial multi-arch build with `--load` workaround for buildx push hang
- **Image Sizes:** AMD64 7.74GB, ARM64 1.26GB
- **Build Time:** <60s with cache for both architectures
