#!/usr/bin/env bash
# Start local registry and build all images with Buildx.
# The script expects each node to expose Docker over TCP.
set -euo pipefail

# Start local registry if not running
if ! docker ps --format '{{.Names}}' | grep -q '^flux-registry$'; then
    docker compose -f docker-compose.registry.yml up -d
fi

# Setup or extend builder
bash scripts/setup_buildx_builder.sh

# Build and push images to the registry
REGISTRY_HOST=${REGISTRY_HOST:-localhost} \
REGISTRY_PORT=${REGISTRY_PORT:-5000} \
TAG=${TAG:-dev} \
docker buildx bake --push

