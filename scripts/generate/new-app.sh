#!/bin/bash
# ==============================================================================
# Fluxibri Service Scaffolding (Canonical SOTA 2026)
# ==============================================================================
# Generates a new service directory following the canonical structure.
# ==============================================================================

set -euo pipefail

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
BLUE='\033[0;34m'
NC='\033[0m'

# Paths
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
TEMPLATE_DIR="$ROOT_DIR/deploy/k3s/templates/app"

# Configuration (DRY - fetch from config-global.yaml if possible)
CONFIG_GLOBAL="$ROOT_DIR/deploy/k3s/config-global.yaml"
REGISTRY_URL=$(grep -A3 'registry:' "$CONFIG_GLOBAL" 2>/dev/null | grep 'url:' | awk '{print $2}' | tr -d '"' || echo "registry.registry.svc.cluster.local:5000")

usage() {
    echo "Usage: $0 <app-name> [tier (minimal|small|medium|large|gpu)]"
    echo "Example: $0 my-new-api small"
    exit 1
}

if [[ $# -lt 1 ]]; then
    usage
fi

APP_NAME="$1"
TIER="${2:-small}"
TARGET_DIR="$ROOT_DIR/deploy/k3s/apps/$APP_NAME"
IMAGE_DIR="$ROOT_DIR/images/$APP_NAME"

if [[ -d "$TARGET_DIR" ]]; then
    echo -e "${RED}Error: Service $APP_NAME already exists at $TARGET_DIR${NC}"
    exit 1
fi

echo -e "${BLUE}Generating canonical service: $APP_NAME ($TIER tier)...${NC}"

# 1. Create Deployment Directory
mkdir -p "$TARGET_DIR"
cp "$TEMPLATE_DIR"/* "$TARGET_DIR/"

# 2. Customize Manifests
# Handle both names (app name and tier)
sed -i "s/APP_NAME/$APP_NAME/g" "$TARGET_DIR/deployment.yaml" 2>/dev/null || true
sed -i "s/APP_NAME/$APP_NAME/g" "$TARGET_DIR/kustomization.yaml" 2>/dev/null || true
sed -i "s/tier: small/tier: $TIER/g" "$TARGET_DIR/deployment.yaml" 2>/dev/null || true
# Replace image placeholder with canonical registry path
sed -i "s|image: IMAGE_PLACEHOLDER|image: $REGISTRY_URL/$APP_NAME:latest|g" "$TARGET_DIR/deployment.yaml" 2>/dev/null || true

# 3. Create Image Directory
mkdir -p "$IMAGE_DIR"
if [[ ! -f "$IMAGE_DIR/Dockerfile" ]]; then
    cat > "$IMAGE_DIR/Dockerfile" <<DOCKER
FROM python:3.11-slim
WORKDIR /app
COPY . .
# RUN pip install -r requirements.txt
CMD ["python", "-c", "print('Hello from $APP_NAME on Fluxibri Cluster!')"]
DOCKER
fi

# 4. Create Multi-arch Build Helper
cat > "$TARGET_DIR/build.sh" <<BUILD
#!/bin/bash
# Multi-arch build helper for $APP_NAME
set -e
cd "\$(dirname "\$0")/../../.."
make -C deploy/k3s build-app APP=$APP_NAME DOCKERFILE=../../images/$APP_NAME/Dockerfile
BUILD
chmod +x "$TARGET_DIR/build.sh"

# 5. Add to apps kustomization
APPS_KUSTOMIZATION="$ROOT_DIR/deploy/k3s/apps/kustomization.yaml"
if [[ -f "$APPS_KUSTOMIZATION" ]]; then
    if ! grep -q "- $APP_NAME" "$APPS_KUSTOMIZATION"; then
        # Ensure we add it to the resources: list
        sed -i "/resources:/a \  - $APP_NAME" "$APPS_KUSTOMIZATION"
    fi
fi

# 6. Success message
echo -e "${GREEN}✓ Created deployment manifests at: deploy/k3s/apps/$APP_NAME${NC}"
echo -e "${GREEN}✓ Created base Dockerfile at: images/$APP_NAME/Dockerfile${NC}"
echo ""
echo -e "${YELLOW}Next steps:${NC}"
echo "  1. Customize your Dockerfile in images/$APP_NAME/"
echo "  2. Customize your manifests in deploy/k3s/apps/$APP_NAME/"
echo "  3. Build: cd deploy/k3s/apps/$APP_NAME && ./build.sh"
echo "  4. Deploy: make -C deploy/k3s deploy-apps"
