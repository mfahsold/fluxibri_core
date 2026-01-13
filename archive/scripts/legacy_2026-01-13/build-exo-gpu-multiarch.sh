#!/usr/bin/env bash
# Build multi-arch GPU-optimized Exo image
# Supports: AMD64 (ROCm), ARM64 (NVIDIA Jetson CUDA)
# Created: 2026-01-09

set -euo pipefail

REGISTRY="${REGISTRY:-192.168.1.12:5000}"
IMAGE_NAME="${IMAGE_NAME:-fluxibri/exo-gpu}"
TAG="${TAG:-latest}"
DOCKERFILE="${DOCKERFILE:-Dockerfile.exo-gpu-multiarch}"
PLATFORMS="${PLATFORMS:-linux/amd64,linux/arm64}"

echo "🔨 Building GPU-optimized Exo image..."
echo "   Registry: $REGISTRY"
echo "   Image: $IMAGE_NAME:$TAG"
echo "   Platforms: $PLATFORMS"
echo "   Dockerfile: $DOCKERFILE"

# Check if builder exists
if ! docker buildx inspect insecure-multiarch &>/dev/null; then
    echo "⚠️  Builder 'insecure-multiarch' not found. Creating..."
    bash scripts/setup-distributed-buildkit.sh
fi

# Build and push
docker buildx build \
    --builder insecure-multiarch \
    --file "$DOCKERFILE" \
    --platform "$PLATFORMS" \
    --tag "$REGISTRY/$IMAGE_NAME:$TAG" \
    --push \
    --progress=plain \
    .

echo "✅ Multi-arch GPU image built: $REGISTRY/$IMAGE_NAME:$TAG"
echo "   Platforms: $PLATFORMS"
echo ""
echo "Next steps:"
echo "  1. Deploy to GPU nodes: kubectl apply -k deploy/k3s/exo/"
echo "  2. Verify GPU access: kubectl logs -l app=exo -n exo-system"
