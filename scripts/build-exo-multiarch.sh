#!/usr/bin/env bash
set -euo pipefail

# build-exo-multiarch.sh
# Convenience wrapper to build/push Exo images for amd64 and arm64 using the distributed builder.

REGISTRY=${REGISTRY:-192.168.1.12:5000}
IMAGE=${IMAGE:-exo}
AMD_TAG=${AMD_TAG:-v2-stdout-amd64-fix}
ARM_TAG=${ARM_TAG:-v2-fixed-arm64}
DOCKERFILE=${DOCKERFILE:-Dockerfile.exo-cached}
BUILDER=${BUILDER:-distributed-builder}

echo "Builder:    $BUILDER"
echo "Registry:   $REGISTRY"
echo "Image:      $IMAGE"
echo "AMD64 tag:  $AMD_TAG"
echo "ARM64 tag:  $ARM_TAG"
echo "Dockerfile: $DOCKERFILE"
echo ""

build_push() {
  local platform=$1
  local tag=$2
  local ref="$REGISTRY/$IMAGE:$tag"
  echo "\n=== Building $ref for $platform ==="
  if docker buildx build --help | grep -q "registry.insecure"; then
    docker buildx build \
      --builder "$BUILDER" \
      --platform "$platform" \
      -t "$ref" \
      -f "$DOCKERFILE" \
      --output=type=registry,registry.insecure=true,name="$ref" .
  else
    docker buildx build \
      --builder "$BUILDER" \
      --platform "$platform" \
      -t "$ref" \
      -f "$DOCKERFILE" \
      --push .
  fi
}

build_push linux/amd64 "$AMD_TAG"
build_push linux/arm64 "$ARM_TAG"

echo "\n✓ Builds complete. Results:"
echo "  - $REGISTRY/$IMAGE:$AMD_TAG (amd64)"
echo "  - $REGISTRY/$IMAGE:$ARM_TAG (arm64)"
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
