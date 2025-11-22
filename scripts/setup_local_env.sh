#!/bin/bash
set -e

# Colors
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

echo -e "${BLUE}🚀 Fluxibri Local Development Environment Setup (SOTA)${NC}"
echo "========================================================"

# 1. Dependency Check
echo -e "\n${YELLOW}[1/5] Checking dependencies...${NC}"

if ! command -v docker &> /dev/null; then
    echo -e "${RED}❌ Docker is not installed.${NC}"
    exit 1
fi
echo -e "${GREEN}✓ Docker found${NC}"

if ! command -v k3d &> /dev/null; then
    echo -e "${RED}❌ k3d is not installed.${NC}"
    echo "Install with: curl -s https://raw.githubusercontent.com/k3d-io/k3d/main/install.sh | bash"
    exit 1
fi
echo -e "${GREEN}✓ k3d found${NC}"

if ! command -v helm &> /dev/null; then
    echo -e "${RED}❌ Helm is not installed.${NC}"
    echo "Install with: sudo snap install helm --classic"
    exit 1
fi
echo -e "${GREEN}✓ Helm found${NC}"

if ! command -v kubectl &> /dev/null; then
    echo -e "${RED}❌ kubectl is not installed.${NC}"
    exit 1
fi
echo -e "${GREEN}✓ kubectl found${NC}"

# 2. Cluster Creation
echo -e "\n${YELLOW}[2/5] Creating local k3d cluster 'fluxibri-local'...${NC}"
if k3d cluster list | grep -q "fluxibri-local"; then
    echo -e "${BLUE}Cluster already exists. Skipping creation.${NC}"
else
    k3d cluster create --config deploy/k3s/k3d-local-dev.yaml
    echo -e "${GREEN}✓ Cluster created${NC}"
fi

# 3. Core Infrastructure (Traefik, etc.)
echo -e "\n${YELLOW}[3/5] Deploying Core Infrastructure...${NC}"

# Install Traefik CRDs manually since we disabled the default Traefik
kubectl apply -f https://raw.githubusercontent.com/traefik/traefik/v3.0/docs/content/reference/dynamic-configuration/kubernetes-crd-definition-v1.yml || echo "Traefik CRDs might already exist"

# Apply Core (Traefik, etc.)
kubectl apply -f deploy/k3s/core/traefik/
kubectl apply -f deploy/k3s/core/networking/ || echo "Some networking resources failed (likely missing CRDs like Middleware/ClusterIssuer), continuing..."

# Skip storage/monitoring for lightweight local dev unless requested
echo -e "${GREEN}✓ Core stack applied${NC}"

# 4. KubeAI Operator & Apps (Helm)
echo -e "\n${YELLOW}[4/5] Installing KubeAI Stack (Operator + Open WebUI)...${NC}"
helm repo add kubeai https://www.kubeai.org
helm repo update

# Install KubeAI with Open WebUI enabled via our enhanced values
helm upgrade --install kubeai kubeai/kubeai \
  --namespace kubeai-system \
  --create-namespace \
  -f deploy/k3s/apps/open-webui/kubeai-values-open-webui-enhanced.yaml \
  --wait \
  --timeout 10m

# Apply CPU Models (since we are likely on a laptop without massive GPU)
kubectl apply -f deploy/k3s/kubeai/kubeai-cpu-models.yaml
echo -e "${GREEN}✓ KubeAI Stack installed${NC}"

# 5. Verification
echo -e "\n${YELLOW}[5/5] Verifying...${NC}"
kubectl get pods -n kubeai-system

echo -e "\n${GREEN}✅ Setup Complete!${NC}"
echo "--------------------------------------------------------"
echo "Access Open WebUI at: http://localhost:8080"
echo "KubeAI API at:        http://localhost:8080/openai/v1"
echo "--------------------------------------------------------"
echo "To stop the cluster: k3d cluster stop fluxibri-local"
echo "To delete the cluster: k3d cluster delete fluxibri-local"
