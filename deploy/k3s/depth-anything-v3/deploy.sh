#!/bin/bash
set -e

echo "=== Depth Anything V3 Deployment Script ==="

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

NAMESPACE="kubeai-system"
MANIFESTS_DIR="/home/codeai/fluxibri_core/deploy/k3s/depth-anything-v3"

echo -e "${YELLOW}1. Creating namespace (if not exists)...${NC}"
kubectl create namespace $NAMESPACE --dry-run=client -o yaml | kubectl apply -f -

echo -e "${YELLOW}2. Applying PersistentVolumeClaims...${NC}"
kubectl apply -f $MANIFESTS_DIR/pvc.yaml

echo -e "${YELLOW}3. Waiting for PVCs to be bound...${NC}"
kubectl wait --for=jsonpath='{.status.phase}'=Bound pvc/depth-anything-models -n $NAMESPACE --timeout=60s || true
kubectl wait --for=jsonpath='{.status.phase}'=Bound pvc/depth-anything-outputs -n $NAMESPACE --timeout=60s || true

echo -e "${YELLOW}4. Applying Service...${NC}"
kubectl apply -f $MANIFESTS_DIR/service.yaml

echo -e "${YELLOW}5. Applying Deployment...${NC}"
kubectl apply -f $MANIFESTS_DIR/deployment.yaml

echo -e "${YELLOW}6. Applying Ingress...${NC}"
kubectl apply -f $MANIFESTS_DIR/ingress.yaml

echo -e "${YELLOW}7. Waiting for deployment to be ready...${NC}"
kubectl wait --for=condition=available --timeout=300s deployment/depth-anything-v3 -n $NAMESPACE || true

echo -e "${GREEN}=== Deployment Complete ===${NC}"
echo ""
echo "Check status:"
echo "  kubectl get pods -n $NAMESPACE -l app=depth-anything-v3"
echo "  kubectl logs -n $NAMESPACE -l app=depth-anything-v3"
echo ""
echo "Access the service:"
echo "  https://depth-anything.fluxibri.lan"
