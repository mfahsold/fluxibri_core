#!/bin/bash
# Headscale Deployment Script for Fluxibri
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NAMESPACE="headscale"

echo "🚀 Deploying Headscale for Fluxibri..."

# Color codes
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Check prerequisites
echo "📋 Checking prerequisites..."

if ! command -v kubectl &> /dev/null; then
    echo -e "${RED}❌ kubectl not found. Please install kubectl.${NC}"
    exit 1
fi

if ! kubectl cluster-info &> /dev/null; then
    echo -e "${RED}❌ Cannot connect to Kubernetes cluster.${NC}"
    exit 1
fi

echo -e "${GREEN}✅ Prerequisites OK${NC}"

# Generate secure password if not exists
if ! kubectl get secret -n "$NAMESPACE" headscale-db-credentials &> /dev/null; then
    echo "🔐 Generating secure database password..."
    POSTGRES_PASSWORD=$(openssl rand -base64 32)

    # Update password in manifests
    echo "   Updating postgres.yaml..."
    sed -i "s/CHANGEME_GENERATE_SECURE_PASSWORD/$POSTGRES_PASSWORD/g" \
        "$SCRIPT_DIR/base/postgres.yaml"

    echo "   Updating headscale-config.yaml..."
    sed -i "s/CHANGEME_GENERATE_SECURE_PASSWORD/$POSTGRES_PASSWORD/g" \
        "$SCRIPT_DIR/base/headscale-config.yaml"

    echo -e "${GREEN}✅ Password generated and configured${NC}"
else
    echo -e "${YELLOW}⚠️  Secret already exists, skipping password generation${NC}"
fi

# Deploy using kustomize
echo "🔨 Deploying Headscale resources..."
kubectl apply -k "$SCRIPT_DIR/base/"

# Wait for database to be ready
echo "⏳ Waiting for PostgreSQL to be ready..."
kubectl wait --for=condition=ready pod \
    -l app=headscale-db \
    -n "$NAMESPACE" \
    --timeout=300s

echo -e "${GREEN}✅ PostgreSQL is ready${NC}"

# Wait for Headscale to be ready
echo "⏳ Waiting for Headscale to be ready..."
kubectl wait --for=condition=ready pod \
    -l app=headscale \
    -n "$NAMESPACE" \
    --timeout=300s

echo -e "${GREEN}✅ Headscale is ready${NC}"

# Show status
echo ""
echo "📊 Deployment Status:"
kubectl get all -n "$NAMESPACE"

echo ""
echo "🌐 Ingress:"
kubectl get ingress -n "$NAMESPACE"

echo ""
echo -e "${GREEN}✅ Headscale deployed successfully!${NC}"
echo ""
echo "📝 Next steps:"
echo "   1. Create your first user:"
echo "      kubectl exec -n $NAMESPACE -it deployment/headscale -- headscale users create fluxibri"
echo ""
echo "   2. Create a pre-authentication key:"
echo "      kubectl exec -n $NAMESPACE -it deployment/headscale -- headscale preauthkeys create --user fluxibri --reusable --expiration 24h"
echo ""
echo "   3. Connect a node:"
echo "      sudo tailscale up --login-server=https://headscale.fluxibri.lan --authkey=YOUR_KEY"
echo ""
echo "   4. Check Headscale health:"
echo "      curl https://headscale.fluxibri.lan/health"
echo ""
echo "📚 Full documentation: infrastructure/kubernetes/headscale/README.md"
