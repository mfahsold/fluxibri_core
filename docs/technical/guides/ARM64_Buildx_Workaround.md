---
title: "ARM64 Docker Buildx Workaround"
summary: How to build Fluxibri images on ARM64 systems when Buildx hangs
updated: 2025-10-06
---

# ARM64 Docker Buildx Workaround

## Problem

On ARM64 systems (e.g., Snapdragon X Elite, Apple Silicon), `docker buildx bake` hangs indefinitely when resolving Dockerfile parser images:

```
#8 [latentreasoner] resolve image config for docker-image://docker.io/docker/dockerfile:1.4
```

**Symptoms**:
- Zero CPU utilization during build
- Build process never completes
- No error messages, just indefinite waiting

**Root Cause**:
- Docker Buildx uses QEMU emulation for multi-platform builds
- QEMU emulation on ARM64 is unstable when resolving image configs
- Docker official docs confirm: "QEMU emulation is much slower than native builds"

## Solution

Use **standard BuildKit** (`DOCKER_BUILDKIT=1 docker build`) instead of **Buildx** (`docker buildx bake`).

### Quick Fix Script

Run the workaround script that builds missing images with BuildKit:

```bash
chmod +x scripts/build_images_no_buildx.sh
./scripts/build_images_no_buildx.sh
```

This script:
1. Builds `fluxibri-base` image with `DOCKER_BUILDKIT=1 docker build`
2. Builds `fluxibri-context_builder` image (depends on base)
3. Pushes both images to the local registry (`localhost:5000`)

After running the script, start the stack normally:

```bash
./fluxibri up --quick
```

### Manual Build (if needed)

If you need to build other images manually:

```bash
# Get the current TAG
TAG=$(git rev-parse --short HEAD)
REGISTRY=localhost:5000

# Build base image (required by all other images)
DOCKER_BUILDKIT=1 docker build \
  -t ${REGISTRY}/fluxibri-base:${TAG} \
  -f infra/docker/base/Dockerfile \
  .

# Push to local registry
docker push ${REGISTRY}/fluxibri-base:${TAG}

# Build context_builder (depends on base)
DOCKER_BUILDKIT=1 docker build \
  --build-arg BASE_IMAGE=${REGISTRY}/fluxibri-base:${TAG} \
  -t ${REGISTRY}/fluxibri-context_builder:${TAG} \
  -f infra/docker/context_builder/Dockerfile \
  .

# Push to local registry
docker push ${REGISTRY}/fluxibri-context_builder:${TAG}
```

### Build Times

On ARM64 systems (e.g., Snapdragon X Elite):
- **Base image**: ~90 seconds (includes FAISS compilation from source)
- **Context_builder**: ~40 seconds
- **Total**: ~2 minutes (vs. infinite hang with Buildx)

## Why BuildKit Works

- **BuildKit** (`DOCKER_BUILDKIT=1`) uses native ARM64 builds without emulation
- **Buildx** (`docker buildx bake`) attempts multi-platform builds with QEMU emulation
- On ARM64 systems, native builds are **significantly faster** and **more stable**

## Environment Variables

The `.env` file contains these Buildx-disabling flags (ineffective for Go code):

```bash
# Disable Buildx for ARM64 systems (use standard Docker build instead)
# Note: These only affect docker-compose, not the Go builder code
DOCKER_BUILDKIT=0
COMPOSE_DOCKER_CLI_BUILD=0
```

**Important**: These flags disable BuildKit for `docker compose build`, but the Fluxibri build system uses Go code (`pkg/builder/build.go`) that calls `docker buildx bake` directly, so the workaround script is needed.

## References

- Docker documentation: [Multi-platform builds](https://docs.docker.com/build/building/multi-platform/)
- Docker recommendation: "Use multiple native nodes or cross-compilation instead of QEMU emulation"
- Fluxibri workaround script: `scripts/build_images_no_buildx.sh`

## Future Work

Long-term solution: Modify `pkg/builder/build.go` to detect ARM64 architecture and automatically use `docker build` instead of `docker buildx bake` when running on native ARM64 systems.
