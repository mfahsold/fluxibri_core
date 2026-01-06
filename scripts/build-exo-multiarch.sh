#!/bin/bash
# Exo Multi-Architecture Build Script
# Usage: ./scripts/build-exo-multiarch.sh [tag]
# Default tag: latest

set -e

TAG="${1:-latest}"
REGISTRY="192.168.1.12:5000"
DOCKERFILE="Dockerfile.exo-cached"

echo "=== Building Exo Multi-Arch Images ==="
echo "Registry: $REGISTRY"
echo "Tag: $TAG"
echo "Dockerfile: $DOCKERFILE"
echo ""

# Build AMD64
echo ">>> Building AMD64..."
docker buildx build \
  --file "$DOCKERFILE" \
  --platform linux/amd64 \
  --tag "$REGISTRY/exo:$TAG" \
  --load \
  .

echo ">>> Pushing AMD64..."
docker push "$REGISTRY/exo:$TAG"

# Build ARM64
echo ">>> Building ARM64..."
docker build \
  --file "$DOCKERFILE" \
  --tag "$REGISTRY/exo:$TAG-arm64" \
  --platform linux/arm64 \
  .

echo ">>> Pushing ARM64..."
docker push "$REGISTRY/exo:$TAG-arm64"

# Summary
echo ""
echo "=== Build Complete ==="
docker image ls | grep "$REGISTRY/exo" | grep "$TAG"
echo ""
echo "Registry tags:"
curl -s "http://$REGISTRY/v2/exo/tags/list" | jq -r '.tags | join(", ")'
echo ""
echo "✓ Multi-arch images ready at $REGISTRY/exo:$TAG"
