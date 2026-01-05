#!/bin/bash
# build-example-multiarch.sh
# Example: Build exo with GPU support for AMD64 + ARM64

set -e

# Configuration
REGISTRY="192.168.1.12:5000"
IMAGE_NAME="${IMAGE_NAME:-exo}"
VERSION="${1:-latest}"
PLATFORMS="linux/amd64,linux/arm64"
DOCKERFILE="${2:-Dockerfile.exo-gpu-multiarch}"

IMAGE="${REGISTRY}/${IMAGE_NAME}:${VERSION}"
BUILDCACHE="${REGISTRY}/${IMAGE_NAME}:buildcache"

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║         Multi-Architecture Build Example: $IMAGE_NAME                  ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""
echo "Configuration:"
echo "  Registry:    $REGISTRY"
echo "  Image:       $IMAGE"
echo "  Platforms:   $PLATFORMS"
echo "  Dockerfile:  $DOCKERFILE"
echo "  Build cache: $BUILDCACHE"
echo ""

# Step 1: Verify builder is available
echo "[1/6] Verifying distributed builder..."
if ! docker buildx inspect distributed-builder &>/dev/null; then
    echo "❌ ERROR: 'distributed-builder' not found"
    echo "   Run: bash scripts/setup-distributed-buildkit.sh"
    exit 1
fi
echo "✅ Builder available"

# Step 2: Verify registry accessibility
echo ""
echo "[2/6] Verifying registry accessibility..."
if curl -s "$REGISTRY/v2/_catalog" &>/dev/null; then
    echo "✅ Registry accessible at $REGISTRY"
else
    echo "⚠️  WARNING: Registry not accessible at $REGISTRY"
    echo "   This may cause push to fail"
fi

# Step 3: Validate Dockerfile
echo ""
echo "[3/6] Validating Dockerfile..."
if [ ! -f "$DOCKERFILE" ]; then
    echo "❌ ERROR: Dockerfile not found: $DOCKERFILE"
    exit 1
fi
echo "✅ Dockerfile found"

# Step 4: Check for required files
echo ""
echo "[4/6] Checking for required files..."
REQUIRED_FILES=("requirements.txt" "setup.py")
MISSING_FILES=0
for file in "${REQUIRED_FILES[@]}"; do
    if [ -f "$file" ]; then
        echo "  ✅ $file"
    else
        echo "  ⚠️  $file not found (may be needed)"
        MISSING_FILES=$((MISSING_FILES + 1))
    fi
done

# Step 5: Build image
echo ""
echo "[5/6] Building multi-architecture image..."
echo "      This may take several minutes on first build..."
echo ""

BUILD_CMD="docker buildx build \
  --platform $PLATFORMS \
  -t $IMAGE \
  -t ${REGISTRY}/${IMAGE_NAME}:latest \
  --cache-from type=registry,ref=$BUILDCACHE \
  --cache-to type=registry,ref=$BUILDCACHE,mode=max \
  --push \
  --progress=plain \
  -f $DOCKERFILE"

# Add build args if needed
if [ -n "$BUILD_ARGS" ]; then
    BUILD_CMD="$BUILD_CMD $BUILD_ARGS"
fi

BUILD_CMD="$BUILD_CMD ."

# Execute build
if eval "$BUILD_CMD"; then
    echo ""
    echo "✅ Build successful!"
else
    echo ""
    echo "❌ Build failed. Check error messages above."
    exit 1
fi

# Step 6: Inspect result
echo ""
echo "[6/6] Inspecting final image..."
echo ""

docker buildx imagetools inspect $IMAGE

# Summary
echo ""
echo "╔════════════════════════════════════════════════════════════════╗"
echo "║                 ✅ Build Complete!                             ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""
echo "Image Details:"
echo "  Full name: $IMAGE"
echo "  Registry:  $REGISTRY"
echo ""
echo "Verify image in registry:"
echo "  curl $REGISTRY/v2/${IMAGE_NAME}/manifests/$VERSION"
echo ""
echo "Next steps:"
echo ""
echo "1. Test on different platforms:"
echo "   docker run --rm --platform linux/amd64 $IMAGE --version"
echo "   docker run --rm --platform linux/arm64 $IMAGE --version"
echo ""
echo "2. Deploy to K3s:"
echo "   kubectl set image deployment/exo exo=$IMAGE -n default"
echo ""
echo "3. Monitor deployment:"
echo "   kubectl rollout status deployment/exo -n default"
echo ""

# Cache statistics
echo "Build Cache Statistics:"
docker buildx du | tail -10
