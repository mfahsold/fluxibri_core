#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# build_images_no_buildx.sh - Build Docker images using standard BuildKit (not Buildx)
#
# PROBLEM: docker buildx hangs on ARM64 when resolving Dockerfile parser images
# SOLUTION: Use DOCKER_BUILDKIT=1 docker build instead of docker buildx bake
#
# This script builds the missing images (base, context_builder) that the
# fluxibri up command needs. It's a workaround for ARM64 Buildx issues.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
cd "$PROJECT_ROOT"

# Get TAG from git
TAG=$(git rev-parse --short HEAD)
REGISTRY="${REGISTRY:-localhost:5000}"

echo "🔧 Building images with standard BuildKit (no Buildx) for ARM64"
echo "   TAG: $TAG"
echo "   REGISTRY: $REGISTRY"

# Build base image (required by all other images)
echo ""
echo "📦 Building fluxibri-base..."
DOCKER_BUILDKIT=1 docker build \
  -t "${REGISTRY}/fluxibri-base:${TAG}" \
  -f infra/docker/base/Dockerfile \
  .

# Push to local registry
echo "⬆️  Pushing fluxibri-base to registry..."
docker push "${REGISTRY}/fluxibri-base:${TAG}"

# Build context_builder (depends on base)
echo ""
echo "📦 Building fluxibri-context_builder..."
DOCKER_BUILDKIT=1 docker build \
  --build-arg BASE_IMAGE="${REGISTRY}/fluxibri-base:${TAG}" \
  -t "${REGISTRY}/fluxibri-context_builder:${TAG}" \
  -f infra/docker/context_builder/Dockerfile \
  .

# Push to local registry
echo "⬆️  Pushing fluxibri-context_builder to registry..."
docker push "${REGISTRY}/fluxibri-context_builder:${TAG}"

echo ""
echo "✅ All images built successfully!"
echo "   You can now run: ./fluxibri up --quick"
