#!/usr/bin/env bash
set -euo pipefail

# Smoke test for distributed build environment
# - checks registry reachability (NodePort/ClusterIP)
# - verifies docker buildx and optional builder
# - does a small local build (no push) to ensure buildx works

REPO_ROOT=$(cd "$(dirname "$0")/../.." && pwd)
cd "$REPO_ROOT"

FLUXIBRI_REGISTRY=${FLUXIBRI_REGISTRY:-registry.registry.svc.cluster.local:5000}
CLUSTERIP_REGISTRY=${CLUSTERIP_REGISTRY:-10.43.173.243:5000}
BUILDER=${BUILDER:-distributed-builder}
SMOKE_DOCKERFILE="scripts/ci/Smoke.Dockerfile"
SMOKE_IMAGE="local-smoke:test"
TIMEOUT=${TIMEOUT:-120}

echo "[smoke] Running registry healthcheck..."
if ! bash "$REPO_ROOT/scripts/registry-healthcheck.sh" --wait 10 --timeout 5; then
  echo "[smoke] Registry healthcheck failed after retries; aborting smoke test"
  exit 1
fi

echo "[smoke] Checking buildx availability..."
if ! docker buildx version >/dev/null 2>&1; then
  echo "❌ docker buildx not available on runner"
  exit 1
fi

if docker buildx inspect "$BUILDER" >/dev/null 2>&1; then
  echo "✅ Builder '$BUILDER' available"
else
  echo "⚠️  Builder '$BUILDER' not found, attempting to use default builder (local)"
fi

echo "[smoke] Doing a quick build (no push) to verify buildx works..."
set -x
# Build for local platform only and load into local docker (fast)
docker buildx build --builder ${BUILDER} --platform linux/amd64 -f "$SMOKE_DOCKERFILE" -t "$SMOKE_IMAGE" --load .
set +x

if docker image inspect "$SMOKE_IMAGE" >/dev/null 2>&1; then
  echo "✅ Smoke build succeeded and image available: $SMOKE_IMAGE"
else
  echo "❌ Smoke build failed to produce image"
  exit 1
fi

echo "[smoke] Done"
