#!/bin/bash
# Multi-architecture vLLM build script
# Builds native images on actual hardware nodes (not QEMU emulation)
# Pushes to local registry: 192.168.1.12:5000/fluxibri/vllm

set -e

VLLM_VERSION="0.6.3.post1"
REGISTRY="192.168.1.12:5000"
IMAGE_NAME="${REGISTRY}/fluxibri/vllm"
IMAGE_TAG="v${VLLM_VERSION}"

# Node IP mappings
AMD64_NODE_IP="192.168.1.16"      # fluxibriserver (ROCm)
JETSON_NODE_IP="192.168.1.15"     # codeaijetson-desktop (CUDA ARM)
T14S_NODE_IP="192.168.1.237"      # codeai-thinkpad-t14s-gen-6 (CPU-only)

DOCKER_BUILDX_BUILDER="insecure-multiarch"

log() {
  echo "[$(date +'%Y-%m-%d %H:%M:%S')] $*"
}

error() {
  echo "[ERROR] $*" >&2
  exit 1
}

# Step 1: Verify buildkit configuration
log "Verifying distributed buildkit setup..."
if ! docker buildx ls | grep -q "${DOCKER_BUILDX_BUILDER}"; then
  error "Builder '${DOCKER_BUILDX_BUILDER}' not found. Run: make mcp-builder-ensure"
fi

docker buildx use "${DOCKER_BUILDX_BUILDER}"
log "Using builder: ${DOCKER_BUILDX_BUILDER}"

# Step 2: Verify registry accessibility
log "Checking registry connectivity..."
if ! curl -sf http://${REGISTRY}/v2/_catalog > /dev/null; then
  error "Registry ${REGISTRY} not accessible"
fi
log "Registry ${REGISTRY} OK"

# Step 3: Build for AMD64 (native on fluxibriserver)
log "=== Building for AMD64 (ROCm) on fluxibriserver ==="
log "Will compile natively on ${AMD64_NODE_IP} using BuildKit distributed builder"

docker buildx build \
  --platform linux/amd64 \
  --builder "${DOCKER_BUILDX_BUILDER}" \
  --build-arg VLLM_VERSION="${VLLM_VERSION}" \
  --build-arg TARGETARCH=amd64 \
  --build-arg CUDA_ARM_AVAILABLE=0 \
  -t "${IMAGE_NAME}:amd64-${IMAGE_TAG}" \
  -t "${IMAGE_NAME}:amd64-latest" \
  --push \
  -f deploy/k3s/exo/Dockerfile.vllm-multiarch \
  . || error "AMD64 build failed"

log "✓ AMD64 image pushed: ${IMAGE_NAME}:amd64-${IMAGE_TAG}"

# Step 4: Build for ARM64 - Jetson (CUDA ARM)
log "=== Building for ARM64 with CUDA (Jetson) ==="
log "Will compile natively using qemu-user or native ARM builder"

docker buildx build \
  --platform linux/arm64 \
  --builder "${DOCKER_BUILDX_BUILDER}" \
  --build-arg VLLM_VERSION="${VLLM_VERSION}" \
  --build-arg TARGETARCH=arm64 \
  --build-arg CUDA_ARM_AVAILABLE=1 \
  -t "${IMAGE_NAME}:jetson-${IMAGE_TAG}" \
  -t "${IMAGE_NAME}:jetson-latest" \
  --push \
  -f deploy/k3s/exo/Dockerfile.vllm-multiarch \
  . || error "ARM64 (Jetson) build failed"

log "✓ ARM64 (Jetson) image pushed: ${IMAGE_NAME}:jetson-${IMAGE_TAG}"

# Step 5: Build for ARM64 - T14s (CPU-only)
log "=== Building for ARM64 CPU-only (T14s Adreno) ==="

docker buildx build \
  --platform linux/arm64 \
  --builder "${DOCKER_BUILDX_BUILDER}" \
  --build-arg VLLM_VERSION="${VLLM_VERSION}" \
  --build-arg TARGETARCH=arm64 \
  --build-arg CUDA_ARM_AVAILABLE=0 \
  -t "${IMAGE_NAME}:t14s-cpu-${IMAGE_TAG}" \
  -t "${IMAGE_NAME}:t14s-cpu-latest" \
  --push \
  -f deploy/k3s/exo/Dockerfile.vllm-multiarch \
  . || error "ARM64 CPU-only build failed"

log "✓ ARM64 CPU-only image pushed: ${IMAGE_NAME}:t14s-cpu-${IMAGE_TAG}"

# Step 6: Create multi-arch manifest (optional - for generic :latest tag)
log "=== Creating multi-arch manifest ==="

docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --builder "${DOCKER_BUILDX_BUILDER}" \
  --build-arg VLLM_VERSION="${VLLM_VERSION}" \
  -t "${IMAGE_NAME}:${IMAGE_TAG}" \
  -t "${IMAGE_NAME}:latest" \
  --push \
  -f deploy/k3s/exo/Dockerfile.vllm-multiarch \
  . || error "Multi-arch manifest build failed"

log "✓ Multi-arch images available:"
log "  - ${IMAGE_NAME}:${IMAGE_TAG} (universal)"
log "  - ${IMAGE_NAME}:amd64-${IMAGE_TAG} (ROCm optimized)"
log "  - ${IMAGE_NAME}:jetson-${IMAGE_TAG} (CUDA ARM optimized)"
log "  - ${IMAGE_NAME}:t14s-cpu-${IMAGE_TAG} (CPU-only)"

# Step 7: Verify images in registry
log "=== Verifying registry contents ==="
curl -s http://${REGISTRY}/v2/_catalog | jq '.repositories' | grep vllm || log "Warning: vllm not yet visible in registry catalog"

log "=== Build Complete ==="
log "Next steps:"
log "  1. Update StatefulSet to use multi-arch image tags:"
log "     - amd64: image: ${IMAGE_NAME}:amd64-${IMAGE_TAG}"
log "     - jetson: image: ${IMAGE_NAME}:jetson-${IMAGE_TAG}"
log "     - t14s: image: ${IMAGE_NAME}:t14s-cpu-${IMAGE_TAG}"
log "  2. Or use universal tag and let Kubernetes select based on node arch"
log "  3. Deploy: kubectl apply -f deploy/k3s/exo/vllm-statefulset.yaml"
