#!/bin/bash
# scripts/setup-developer-environment.sh
# One-step setup for new developers joining Fluxibri

set -e

echo "╔════════════════════════════════════════════════════════════╗"
echo "║  Fluxibri Developer Environment Setup                      ║"
echo "╚════════════════════════════════════════════════════════════╝"
echo ""

# Check prerequisites
echo "1️⃣  Checking prerequisites..."

PREREQS_OK=true

# Docker/Buildx
if ! command -v docker &> /dev/null; then
    echo "   ❌ Docker not installed"
    PREREQS_OK=false
else
    DOCKER_VERSION=$(docker --version)
    echo "   ✅ $DOCKER_VERSION"
fi

# kubectl
if ! command -v kubectl &> /dev/null; then
    echo "   ⚠️  kubectl not installed"
    echo "      Install: brew install kubectl  OR  apt install kubectl"
    PREREQS_OK=false
else
    KUBECTL_VERSION=$(kubectl version --client --short 2>/dev/null)
    echo "   ✅ $KUBECTL_VERSION"
fi

# Git
if ! command -v git &> /dev/null; then
    echo "   ❌ Git not installed"
    PREREQS_OK=false
else
    echo "   ✅ $(git --version)"
fi

if [ "$PREREQS_OK" = false ]; then
    echo ""
    echo "❌ Some prerequisites missing. Install and re-run."
    exit 1
fi

# Setup kubeconfig
echo ""
echo "2️⃣  Configuring Kubernetes access..."

if [ -z "$KUBECONFIG" ] && [ ! -f "$HOME/.kube/config" ]; then
    echo "   ⚠️  kubeconfig not found"
    echo ""
    echo "   How to get kubeconfig:"
    echo "   1. Contact admin: codeai@fluxibri.lan"
    echo "   2. Request: /etc/rancher/k3s/k3s.yaml from control plane"
    echo "   3. Place at: ~/.kube/config"
    echo "   4. Edit: Replace 127.0.0.1 with 192.168.1.12"
    echo ""
    read -p "   Press Enter when kubeconfig is ready..."
fi

# Test cluster access
if kubectl cluster-info > /dev/null 2>&1; then
    CLUSTER_NAME=$(kubectl config current-context)
    echo "   ✅ Connected to cluster: $CLUSTER_NAME"
else
    echo "   ❌ Cannot connect to cluster"
    echo "   Verify kubeconfig: cat ~/.kube/config"
    exit 1
fi

# Setup Docker Buildx
echo ""
echo "3️⃣  Configuring Docker Buildx for multi-arch builds..."

# Check if fluxibri-cluster builder exists
if docker buildx ls | grep -q fluxibri-cluster; then
    echo "   ℹ️  Builder 'fluxibri-cluster' already exists"
else
    echo "   Creating remote buildkit builder..."
    
    # First, ensure buildkit pods are running in cluster
    if ! kubectl get deployment -n kube-system buildkit-amd64 > /dev/null 2>&1; then
        echo "   ℹ️  Deploying buildkit pods to cluster..."
        kubectl apply -f deploy/k3s/build/buildkit-builders.yaml
        
        echo "   Waiting for buildkit pods to be ready (this may take 2-3 minutes)..."
        kubectl wait --for=condition=ready pod \
            -l app=buildkit \
            -n kube-system \
            --timeout=300s || true
    fi
    
    # Setup buildx context
    docker buildx create \
        --name fluxibri-cluster \
        --driver remote \
        --driver-opt network=host \
        tcp://127.0.0.1:1234 || true
    
    echo "   ℹ️  Note: You may need to port-forward buildkit:"
    echo "       kubectl port-forward -n kube-system service/buildkit 1234:1234 &"
fi

docker buildx use fluxibri-cluster
echo "   ✅ Buildx configured for multi-arch builds"

# Git configuration
echo ""
echo "4️⃣  Configuring Git..."

GIT_USER=$(git config user.name 2>/dev/null || echo "")
if [ -z "$GIT_USER" ]; then
    echo "   ℹ️  Git user.name not configured"
    read -p "   Enter your name: " GIT_USER
    git config --global user.name "$GIT_USER"
fi

GIT_EMAIL=$(git config user.email 2>/dev/null || echo "")
if [ -z "$GIT_EMAIL" ]; then
    echo "   ℹ️  Git user.email not configured"
    read -p "   Enter your email: " GIT_EMAIL
    git config --global user.email "$GIT_EMAIL"
fi

echo "   ✅ Git configured as: $GIT_USER <$GIT_EMAIL>"

# SSH key for GitHub (optional)
echo ""
echo "5️⃣  Checking SSH key for GitHub..."

if [ -f "$HOME/.ssh/id_ed25519" ]; then
    echo "   ✅ SSH key found: ~/.ssh/id_ed25519"
else
    echo "   ⚠️  No SSH key for GitHub"
    echo ""
    echo "   Generate SSH key:"
    echo "   ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519 -N ''"
    echo ""
    echo "   Add to GitHub:"
    echo "   cat ~/.ssh/id_ed25519.pub  # Copy & paste to GitHub Settings"
fi

# Setup aliases and paths
echo ""
echo "6️⃣  Adding helpful aliases to ~/.bashrc..."

BASHRC_FILE="$HOME/.bashrc"

# Check if aliases already exist
if ! grep -q "alias k=" "$BASHRC_FILE"; then
    cat >> "$BASHRC_FILE" << 'EOF'

# ===== Fluxibri Aliases =====
alias k='kubectl'
alias kctx='kubectl config use-context'
alias kns='kubectl config set-context --current --namespace'
alias kp='kubectl get pods -o wide'
alias kd='kubectl describe'
alias kl='kubectl logs -f'
alias kex='kubectl exec -it'
alias krr='kubectl rollout restart'
alias kgf='kubectl get -f'
alias kdel='kubectl delete'

# Kubeconfig
export KUBECONFIG="$HOME/.kube/config"

# Docker Buildx (multi-arch)
export DOCKER_BUILDKIT=1
export BUILDKIT_HOST=docker-container://buildkit

# Fluxibri cluster endpoint
export FLUXIBRI_API=https://api.fluxibri.lan
export FLUXIBRI_CLUSTER=192.168.1.12
EOF

    echo "   ✅ Aliases added to ~/.bashrc"
fi

# Create developer notes
echo ""
echo "7️⃣  Creating developer quick reference..."

QUICKREF="$HOME/.fluxibri-dev-notes.md"
cat > "$QUICKREF" << 'EOF'
# Fluxibri Developer Quick Reference

## Cluster Info
- Control Plane: 192.168.1.12 (Raspberry Pi 5)
- Nodes: 7 (ARM64 + AMD64 + GPU)
- Kubernetes: v1.34.3
- Registry: 192.168.1.12:5000

## Essential Commands

### Cluster Access
```bash
kubectl cluster-info
kubectl get nodes -o wide
kubectl top nodes
```

### Build Multi-Arch Image
```bash
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/myapp:1.0.0 \
  --push .
```

### Deploy Application
```bash
kubectl apply -k deploy/k3s/apps/myapp/overlays/production
kubectl rollout status deployment/myapp -n apps -w
```

### View Logs
```bash
kubectl logs -f -n apps deployment/myapp
```

### Port Forward (Dev Testing)
```bash
kubectl port-forward -n apps service/myapp 8000:8000
curl http://localhost:8000/health
```

### Debug Pod
```bash
kubectl debug pod/<pod-name> -n apps -it -- /bin/bash
```

## Documentation
- Deployment Guide: docs/2_how-to/deploy/Developer_Deployment_Guide.md
- Application Guide: docs/2_how-to/deploy/Application_Deployment_Guide.md
- Build Guide: docs/2_how-to/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md
- Cluster Audit: docs/5_development/PRODUCTION_READINESS_AUDIT.md

## Important
- All code changes → Git (GitHub)
- All manifests → Kustomize (deploy/k3s/)
- All images → Private registry (192.168.1.12:5000)
- No hardcoded secrets (use Kubernetes Secret)
- Health checks required for all deployments

## Support
Contact: codeai@fluxibri.lan
Status: https://status.fluxibri.lan
EOF

echo "   ✅ Quick reference: $QUICKREF"

# Final verification
echo ""
echo "8️⃣  Final verification..."

echo -n "   Cluster health... "
if kubectl get nodes | grep -q "Ready"; then
    echo "✅"
else
    echo "❌"
    exit 1
fi

echo -n "   Registry access... "
if curl -s http://192.168.1.12:5000/v2/_catalog > /dev/null 2>&1; then
    echo "✅"
else
    echo "⚠️  (May need buildkit port-forward)"
fi

echo -n "   Docker Buildx... "
if docker buildx ls | grep -q fluxibri-cluster; then
    echo "✅"
else
    echo "⚠️  (Check buildkit pods)"
fi

# Summary
echo ""
echo "════════════════════════════════════════════════════════════"
echo "✅ Developer Environment Ready!"
echo "════════════════════════════════════════════════════════════"
echo ""
echo "📋 Next Steps:"
echo ""
echo "   1. Source configuration:"
echo "      source ~/.bashrc"
echo ""
echo "   2. Clone repository (if not already):"
echo "      git clone ssh://git@github.com:fluxibri/fluxibri-core.git"
echo "      cd fluxibri-core"
echo ""
echo "   3. Start developing:"
echo "      vi cmd/myapp/main.go"
echo ""
echo "   4. Follow Developer_Deployment_Guide:"
echo "      docs/2_how-to/deploy/Developer_Deployment_Guide.md"
echo ""
echo "💡 Tips:"
echo "   • Use 'k' alias for kubectl (e.g., 'k get pods')"
echo "   • Buildkit runs in cluster, not local Docker daemon"
echo "   • All images multi-arch by default (amd64 + arm64)"
echo "   • Port-forward for local testing: k port-forward svc/myapp 8000:8000"
echo ""
echo "📚 Documentation:"
echo "   cat ~/.fluxibri-dev-notes.md"
echo ""
