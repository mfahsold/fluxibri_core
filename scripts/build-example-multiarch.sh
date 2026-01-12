#!/bin/bash
# build-example-multiarch.sh
# Example: Build images with GPU support for AMD64 + ARM64
# Usage: IMAGE_NAME=myapp DOCKERFILE=Dockerfile bash build-example-multiarch.sh latest

set -e

# Configuration (Environment variable overrides)
REGISTRY="${REGISTRY:-192.168.1.12:5000}"
FLUXIBRI_REGISTRY="${FLUXIBRI_REGISTRY:-$REGISTRY}"
IMAGE_NAME="${IMAGE_NAME:-exo}"
VERSION="${1:-latest}"
PLATFORMS="${PLATFORMS:-linux/amd64,linux/arm64}"
DOCKERFILE="${DOCKERFILE:-${2:-Dockerfile.exo-gpu-multiarch}}"

# ⚠️  CRITICAL: Validate registry URL
CLUSTER_REGISTRY="192.168.1.12:30500"
CLUSTER_REGISTRY_CLUSTERIP="10.43.173.243:5000"
if [ "$FLUXIBRI_REGISTRY" != "$CLUSTER_REGISTRY" ] && [ "$FLUXIBRI_REGISTRY" != "$CLUSTER_REGISTRY_CLUSTERIP" ]; then
    echo "❌ ERROR: Invalid registry URL"
    echo ""
    echo "   Your registry: $FLUXIBRI_REGISTRY"
    echo "   Cluster expects: $CLUSTER_REGISTRY or $CLUSTER_REGISTRY_CLUSTERIP"
    echo ""
    echo "   Fix: export REGISTRY=$CLUSTER_REGISTRY"
    echo "        export FLUXIBRI_REGISTRY=$CLUSTER_REGISTRY"
    echo "        (or use ClusterIP for distributed builds)"
    echo ""
    echo "   For external projects (Montage-AI), see:"
    echo "   docs/2_how-to/build/Quick_Start_Guide.md"
    echo ""
    exit 1
fi

IMAGE="${FLUXIBRI_REGISTRY}/${IMAGE_NAME}:${VERSION}"
BUILDCACHE="${FLUXIBRI_CACHE_REF:-${FLUXIBRI_REGISTRY}/${IMAGE_NAME}:buildcache}"

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║    Fluxibri Multi-Architecture Build: $IMAGE_NAME"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""
echo "Configuration:"
echo "  Registry:       $FLUXIBRI_REGISTRY"
echo "  Image:          $IMAGE"
echo "  Platforms:      $PLATFORMS"
echo "  Dockerfile:     $DOCKERFILE"
echo "  Build cache:    $BUILDCACHE"
echo "  Builder:        ${BUILDER:-insecure-multiarch}"
echo ""
echo "Environment Variables (override defaults):"
echo "  REGISTRY / FLUXIBRI_REGISTRY: Registry URL"
echo "  IMAGE_NAME:     Image name (default: exo)"
echo "  PLATFORMS:      Target platforms (default: linux/amd64,linux/arm64)"
echo "  DOCKERFILE:     Dockerfile path"
echo "  BUILDER:        Buildx builder name (default: insecure-multiarch)"
echo ""

# Step 1: Verify registry is reachable
echo "[1/8] Verifying registry '$FLUXIBRI_REGISTRY'..."
# Use enhanced healthcheck with retries (if available)
HEALTH_CHECK_SCRIPT="$(cd "$(dirname "$0")" && pwd)/registry-healthcheck.sh"
if bash "$HEALTH_CHECK_SCRIPT" --wait 10 --timeout 5 >/dev/null 2>&1; then
    echo "✅ Registry reachable"
else
    echo "⚠️  WARNING: Registry not reachable (after retries)"
    echo ""
    echo "   Registry: $FLUXIBRI_REGISTRY"
    echo "   Status: Connection refused or timeout"
    echo ""
    echo "   Check:"
    echo "   1. Registry running: kubectl get pods -n registry"
    echo "   2. Network access: curl http://$FLUXIBRI_REGISTRY/v2/_catalog"
    echo "   3. Run healthcheck manually: $HEALTH_CHECK_SCRIPT --wait 10 --json"
    echo ""
    echo "   Continuing anyway (may fail during push)..."
    echo ""
    sleep 2
fi

# Step 2: Verify builder is available
BUILDER_NAME="${BUILDER:-insecure-multiarch}"
echo "[2/8] Verifying builder '$BUILDER_NAME'..."
if ! docker buildx inspect "$BUILDER_NAME" &>/dev/null; then
    echo "❌ ERROR: Builder '$BUILDER_NAME' not found"
    echo ""
    echo "   Setup Instructions:"
    echo "   1. Run: bash scripts/setup-distributed-buildkit.sh"
    echo "   2. Verify: docker buildx ls"
    echo "   3. Set BUILDER env var if using custom builder name"
    echo ""
    exit 1
fi
echo "✅ Builder '$BUILDER_NAME' available"

# Show builder nodes
echo "   Builder nodes:"
docker buildx inspect "$BUILDER_NAME" 2>/dev/null | grep -E "Node:|Platform:" | sed 's/^/     /'

# Step 2: Verify registry accessibility
echo ""
echo "[2/7] Verifying registry accessibility..."
if curl -s -m 5 "http://$FLUXIBRI_REGISTRY/v2/_catalog" &>/dev/null; then
    echo "✅ Registry accessible at $FLUXIBRI_REGISTRY"
    IMAGE_COUNT=$(curl -s "http://$FLUXIBRI_REGISTRY/v2/_catalog" | jq -r '.repositories | length' 2>/dev/null || echo "?")
    echo "   Images in registry: $IMAGE_COUNT"
else
    echo "❌ ERROR: Registry not accessible at $FLUXIBRI_REGISTRY"
    echo ""
    echo "   Troubleshooting:"
    echo "   1. Verify registry is running: kubectl get pods -n registry"
    echo "   2. Check connectivity: curl -s http://$FLUXIBRI_REGISTRY/v2/_catalog"
    echo "   3. Verify correct registry URL in config-global.yaml"
    echo ""
    echo "   Current registry: $FLUXIBRI_REGISTRY"
    echo "   Expected: 192.168.1.12:5000 (cluster standard)"
    echo ""
    exit 1
fi

# Step 3: Validate build context
echo ""
echo "[3/7] Validating build context..."
if [ ! -f "$DOCKERFILE" ]; then
    echo "❌ ERROR: Dockerfile not found: $DOCKERFILE"
    echo ""
    echo "   Available Dockerfiles:"
    find . -maxdepth 2 -name "Dockerfile*" -type f | sed 's/^/     /'
    echo ""
    echo "   Set DOCKERFILE environment variable to specify custom Dockerfile"
    echo ""
    exit 1
fi
echo "✅ Dockerfile found: $DOCKERFILE"

# Step 4: Check for common dependency files (informational only)
echo ""
echo "[4/7] Checking build dependencies..."
COMMON_FILES=("requirements.txt" "setup.py" "pyproject.toml" "package.json" "go.mod" "Cargo.toml")
FOUND_FILES=0
for file in "${COMMON_FILES[@]}"; do
    if [ -f "$file" ]; then
        echo "  ✅ $file found"
        FOUND_FILES=$((FOUND_FILES + 1))
    fi
done

if [ $FOUND_FILES -eq 0 ]; then
    echo "  ⚠️  No common dependency files found (this may be intentional)"
fi

# Step 5: Check cache
echo ""
echo "[5/7] Checking build cache..."
if curl -s "http://$FLUXIBRI_REGISTRY/v2/${IMAGE_NAME}/tags/list" | jq -e '.tags[] | select(. == "buildcache")' &>/dev/null; then
    echo "✅ Build cache available (rebuild will be faster)"
else
    echo "⚠️  No build cache found (first build may take longer)"
fi

# Detect HTTPS support for registry cache importer (some internal registries are HTTP-only)
echo ""
echo "[5b/7] Checking registry HTTPS support for cache importer..."
if curl -s --head --max-time 5 "https://$FLUXIBRI_REGISTRY/v2/_catalog" >/dev/null 2>&1; then
    echo "✅ Registry supports HTTPS; enabling registry cache import/export"
    CACHE_ARGS="--cache-from type=registry,ref=$BUILDCACHE --cache-to type=registry,ref=$BUILDCACHE,mode=max"
else
    echo "⚠️ Registry does not support HTTPS (HTTP-only). Disabling registry cache import/export to avoid buildx HTTPS errors."
    CACHE_ARGS=""
fi

# Step 6: Build image
echo ""
echo "[6/7] Building multi-architecture image..."
echo "      Target platforms: $PLATFORMS"
echo "      This may take several minutes on first build..."
echo ""

# Build command with standard options
BUILD_CMD="docker buildx build \
    --builder ${BUILDER:-insecure-multiarch} \
  --platform $PLATFORMS \
  -t $IMAGE \
  $CACHE_ARGS \
  --push \
  --progress=plain \
  -f $DOCKERFILE"

# Add custom build args if specified
if [ -n "$BUILD_ARGS" ]; then
    echo "   Adding custom build args: $BUILD_ARGS"
    BUILD_CMD="$BUILD_CMD $BUILD_ARGS"
fi

BUILD_CMD="$BUILD_CMD ."

# Show command for debugging
echo "   Build command:"
echo "   $BUILD_CMD" | sed 's/ --/\n     --/g'
echo ""

# Execute build with timing
BUILD_START=$(date +%s)
if eval "$BUILD_CMD"; then
    BUILD_END=$(date +%s)
    BUILD_DURATION=$((BUILD_END - BUILD_START))
    echo ""
    echo "✅ Build successful! (took ${BUILD_DURATION}s)"
else
    BUILD_END=$(date +%s)
    BUILD_DURATION=$((BUILD_END - BUILD_START))
    echo ""
    echo "❌ Build failed after ${BUILD_DURATION}s"
    echo ""
    echo "   Common issues:"
    echo "   1. Builder nodes unreachable: ssh codeai@192.168.1.12 'echo OK'"
    echo "   2. Registry full: curl http://$FLUXIBRI_REGISTRY/v2/_catalog"
    echo "   3. Dependency errors: Check Dockerfile for missing packages"
    echo ""
    echo "   Debug with:"
    echo "   docker buildx build --builder ${BUILDER:-insecure-multiarch} --platform $PLATFORMS -f $DOCKERFILE --progress=plain ."
    echo ""
    exit 1
fi

# Step 7: Verify image in registry
echo ""
echo "[7/7] Verifying image in registry..."
sleep 2  # Give registry time to sync

if curl -s "http://$FLUXIBRI_REGISTRY/v2/${IMAGE_NAME}/tags/list" | jq -e '.tags' &>/dev/null; then
    echo "✅ Image available in registry"
    echo ""
    echo "   Available tags:"
    curl -s "http://$FLUXIBRI_REGISTRY/v2/${IMAGE_NAME}/tags/list" | jq -r '.tags[]' | sed 's/^/     /'
    echo ""
    
    # Verify multi-arch manifest
    echo "   Multi-arch manifest:"
    docker buildx imagetools inspect "$IMAGE" 2>/dev/null | grep -E "Name:|MediaType:|Platform:" | sed 's/^/     /' || echo "     (unable to inspect)"

    # Optional post-build verification (set VERIFY_POSTBUILD=1 to enable)
    if [ "${VERIFY_POSTBUILD:-0}" = "1" ]; then
        echo "[7b/7] Running post-build multi-arch verification..."
        if ! bash "$(dirname "$0")/verify-multiarch.sh" "$IMAGE" "$PLATFORMS"; then
            echo "❌ Post-build verification failed for $IMAGE"
            exit 1
        fi
    fi
else
    echo "⚠️  Could not verify image in registry (may need to wait for sync)"
fi

echo ""
echo "═══════════════════════════════════════════════════════════════"
echo "✅ BUILD COMPLETE"
echo "═══════════════════════════════════════════════════════════════"
echo ""
echo "Image Details:"
echo "  Name:       $IMAGE"
echo "  Registry:   $FLUXIBRI_REGISTRY"
echo "  Platforms:  $PLATFORMS"
echo "  Duration:   ${BUILD_DURATION}s"
echo ""
echo "Next Steps:"
echo ""
echo "  1. Verify multi-arch manifest:"
echo "     docker buildx imagetools inspect $IMAGE"
echo ""
echo "  2. Deploy to cluster (via Kustomize - recommended):"
echo "     kubectl apply -k deploy/k3s/${IMAGE_NAME}/"
echo ""
echo "  3. Or update existing deployment:"
echo "     kubectl set image deployment/${IMAGE_NAME} ${IMAGE_NAME}=$IMAGE"
echo ""
echo "  4. Monitor rollout:"
echo "     kubectl rollout status deployment/${IMAGE_NAME}"
echo ""
echo "  5. Verify pods on both architectures:"
echo "     kubectl get pods -l app=${IMAGE_NAME} -o wide"
echo ""
echo "Documentation: docs/2_how-to/build/Distributed_Build_Deploy_Guide.md"
echo ""
