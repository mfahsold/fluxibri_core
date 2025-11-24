#!/bin/bash
set -e

echo "========================================="
echo "Fluxibri Model Management System Deploy"
echo "========================================="

NAMESPACE="kubeai-system"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check if namespace exists
if ! kubectl get namespace $NAMESPACE &> /dev/null; then
    log_warn "Namespace $NAMESPACE does not exist. Creating..."
    kubectl create namespace $NAMESPACE
fi

# Step 1: Initialize Storage Structure
log_info "Step 1/5: Initializing storage structure..."
kubectl apply -f "$SCRIPT_DIR/model-storage-setup.yaml"

log_info "Waiting for storage init job to complete..."
if kubectl wait --for=condition=complete job/model-storage-init -n $NAMESPACE --timeout=120s; then
    log_info "Storage structure created successfully!"
else
    log_error "Storage init job failed or timed out"
    kubectl logs -n $NAMESPACE job/model-storage-init --tail=50
    exit 1
fi

# Step 2: Deploy Model Manager
log_info "Step 2/5: Deploying Model Manager..."
kubectl apply -f "$SCRIPT_DIR/model-manager.yaml"

log_info "Waiting for Model Manager to be ready..."
if kubectl wait --for=condition=available deployment/model-manager -n $NAMESPACE --timeout=180s; then
    log_info "Model Manager deployed successfully!"
else
    log_error "Model Manager deployment failed"
    kubectl logs -n $NAMESPACE deployment/model-manager --tail=50
    exit 1
fi

# Step 3: Deploy Smart Router
log_info "Step 3/5: Deploying ComfyUI Smart Router..."
kubectl apply -f "$SCRIPT_DIR/comfyui-smart-router.yaml"

log_info "Waiting for Smart Router to be ready..."
if kubectl wait --for=condition=available deployment/comfyui-router -n $NAMESPACE --timeout=120s; then
    log_info "Smart Router deployed successfully!"
else
    log_error "Smart Router deployment failed"
    kubectl logs -n $NAMESPACE deployment/comfyui-router --tail=50
    exit 1
fi

# Step 4: Check if multi-backend ComfyUI should be deployed
log_info "Step 4/5: Checking ComfyUI deployments..."

read -p "Deploy multi-backend ComfyUI? (y/n) " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    if [ -f "$SCRIPT_DIR/../comfyui/comfyui-multi-backend.yaml" ]; then
        log_info "Deploying multi-backend ComfyUI..."
        kubectl apply -f "$SCRIPT_DIR/../comfyui/comfyui-multi-backend.yaml"
        log_info "ComfyUI backends deployed!"
    else
        log_warn "comfyui-multi-backend.yaml not found, skipping..."
    fi
else
    log_info "Skipping multi-backend ComfyUI deployment"
fi

# Step 5: Optional - Update Ingress to route through Smart Router
log_info "Step 5/5: Ingress configuration..."

read -p "Update ComfyUI Ingress to route through Smart Router? (y/n) " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    log_info "Updating Ingress to point to Smart Router..."
    kubectl patch ingress comfyui-ingress -n $NAMESPACE \
      --type='json' \
      -p='[{"op": "replace", "path": "/spec/rules/0/http/paths/0/backend/service/name", "value": "comfyui-router"}]' \
      || log_warn "Failed to update Ingress (may not exist yet)"
fi

echo ""
echo "========================================="
log_info "Deployment complete!"
echo "========================================="
echo ""
echo "Services deployed:"
echo "  - Model Manager:    https://models.fluxibri.lan"
echo "  - ComfyUI Router:   http://comfyui-router (internal)"
echo "  - ComfyUI:          https://comfyui.fluxibri.lan"
echo ""
echo "Next steps:"
echo "  1. Check Model Manager: kubectl logs -f -n $NAMESPACE deployment/model-manager"
echo "  2. Check Smart Router:  kubectl logs -f -n $NAMESPACE deployment/comfyui-router"
echo "  3. Test model download: curl -X GET https://models.fluxibri.lan/api/models"
echo ""
echo "See README.md for usage examples and API documentation"
