#!/bin/bash
# Remote build script for K3s nodes
# Builds MCP Gateway image on the K3s control plane node via SSH

set -e

CONTROL_PLANE_IP="${CONTROL_PLANE_IP:-192.168.1.12}"
CONTROL_PLANE_USER="${CONTROL_PLANE_USER:-codeai}"
REGISTRY="${REGISTRY:-192.168.1.12:5000}"

echo "🏗️  Remote Build on K3s Control Plane"
echo "========================================"
echo "Target: ssh://${CONTROL_PLANE_USER}@${CONTROL_PLANE_IP}"
echo "Registry: $REGISTRY"
echo ""

# Build script to run on remote node
BUILD_SCRIPT='
#!/bin/bash
set -e

cd /home/codeai/fluxibri_core

REGISTRY="192.168.1.12:5000"
IMAGE="mcp-gateway"
VERSION="latest"

echo "🔨 Building MCP Gateway..."

# Use nerdctl (K3s native) or docker
BUILDER="nerdctl"
if ! command -v nerdctl &> /dev/null; then
    BUILDER="docker"
fi

echo "Using builder: $BUILDER"

# Build for current architecture first (fast)
$BUILDER build \
    -t "$REGISTRY/$IMAGE:$VERSION" \
    -f infra/docker/go/mcp_gateway.Dockerfile \
    . 2>&1 | tail -20

# Push to registry
echo ""
echo "📤 Pushing to registry..."
$BUILDER push "$REGISTRY/$IMAGE:$VERSION"

echo "✅ Build complete!"
echo "Image: $REGISTRY/$IMAGE:$VERSION"
'

# Execute on remote
echo "Executing build on $CONTROL_PLANE_IP..."
ssh "${CONTROL_PLANE_USER}@${CONTROL_PLANE_IP}" bash << 'EOF'
#!/bin/bash
set -e

cd /home/codeai/fluxibri_core

REGISTRY="192.168.1.12:5000"
IMAGE="mcp-gateway"
VERSION="latest"

echo "🔨 Building MCP Gateway on K3s node..."

# Try nerdctl first (K3s native), fallback to docker
if command -v nerdctl &> /dev/null; then
    BUILDER="nerdctl"
    echo "✅ Using nerdctl (K3s native)"
elif command -v docker &> /dev/null; then
    BUILDER="docker"
    echo "✅ Using docker"
else
    echo "❌ Neither nerdctl nor docker found"
    exit 1
fi

# Build image
$BUILDER build \
    -t "$REGISTRY/$IMAGE:$VERSION" \
    -f infra/docker/go/mcp_gateway.Dockerfile \
    . 2>&1

# Push to registry
echo ""
echo "📤 Pushing to local registry..."
$BUILDER push "$REGISTRY/$IMAGE:$VERSION"

echo ""
echo "✅ Build complete!"
echo "Image: $REGISTRY/$IMAGE:$VERSION"
EOF

echo ""
echo "✅ Remote build completed successfully!"
echo ""
echo "🚀 Deploy with:"
echo "   kubectl apply -k deploy/k3s/core/mcp-gateway/"
