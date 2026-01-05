#!/bin/bash
# Build MCP Gateway image for all architectures
# This script builds the MCP Gateway Docker image and pushes it to the local registry

set -e

REGISTRY="${REGISTRY:-192.168.1.12:5000}"
IMAGE="mcp-gateway"
VERSION="${VERSION:-latest}"
PLATFORMS="${PLATFORMS:-linux/amd64,linux/arm64}"

echo "🏗️  Building MCP Gateway Image"
echo "========================================"
echo "Registry:   $REGISTRY"
echo "Image:      $IMAGE:$VERSION"
echo "Platforms:  $PLATFORMS"
echo "Dockerfile: infra/docker/go/mcp_gateway.Dockerfile"
echo ""

# Check prerequisites
if ! command -v docker &> /dev/null; then
    echo "❌ Docker not found. Installing..."
    sudo apt update && sudo apt install -y docker.io
    sudo usermod -aG docker $USER
    newgrp docker <<EOF
    echo "✅ Docker installed"
EOF
fi

if ! command -v docker buildx &> /dev/null; then
    echo "⚠️  docker buildx not found, setting up..."
    docker buildx create --use || docker buildx use default
fi

# Build and push image
echo "🔨 Building image..."
docker buildx build \
    --platform "$PLATFORMS" \
    -t "$REGISTRY/$IMAGE:$VERSION" \
    -f infra/docker/go/mcp_gateway.Dockerfile \
    --push \
    --progress=plain \
    . 2>&1

echo ""
echo "✅ Image built and pushed to: $REGISTRY/$IMAGE:$VERSION"
echo ""
echo "📋 Verifying image in registry..."
curl -s "http://$REGISTRY/v2/$IMAGE/tags/list" | jq . || echo "⚠️  Registry query failed (expected if registry requires auth)"

echo ""
echo "🚀 Next: Deploy with:"
echo "   kubectl apply -k deploy/k3s/core/mcp-gateway/"
