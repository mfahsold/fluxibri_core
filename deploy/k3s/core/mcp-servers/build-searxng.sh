#!/bin/bash
# Build and push SearXNG MCP Server (multi-arch)

set -euo pipefail

REGISTRY="${REGISTRY:-registry.registry.svc.cluster.local:5000}"
NAMESPACE="fluxibri"
IMAGE_NAME="mcp-searxng"
VERSION="${VERSION:-latest}"
PLATFORMS="${PLATFORMS:-linux/amd64,linux/arm64}"

echo "[INFO] Building SearXNG MCP Server (multi-arch)..."
echo "  Image: $REGISTRY/$NAMESPACE/$IMAGE_NAME:$VERSION"
echo "  Platforms: $PLATFORMS"

cd "$(dirname "$0")"

# Build and push with buildx
docker buildx build \
  --platform "$PLATFORMS" \
  --tag "$REGISTRY/$NAMESPACE/$IMAGE_NAME:$VERSION" \
  --file Dockerfile.searxng \
  --push \
  --progress=plain \
  .

echo "[✓] SearXNG MCP Server built and pushed successfully!"
echo "    Deploy with: kubectl apply -k deploy/k3s/core/mcp-servers/"
