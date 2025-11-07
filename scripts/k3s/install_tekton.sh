#!/usr/bin/env bash
set -euo pipefail

# Install Tekton Pipelines into K3s cluster for Kubernetes-native CI/CD
# This provides self-hosted, idempotent CI/CD without GitHub Actions dependency

TEKTON_PIPELINE_VERSION="v0.56.0"
TEKTON_TRIGGERS_VERSION="v0.26.0"
TEKTON_DASHBOARD_VERSION="v0.44.0"

# Color codes for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

log() {
    echo -e "${BLUE}[TEKTON]${NC} $*"
}

log_success() {
    echo -e "${GREEN}✅ $*${NC}"
}

log_warning() {
    echo -e "${YELLOW}⚠️  $*${NC}"
}

log_error() {
    echo -e "${RED}❌ ERROR: $*${NC}" >&2
}

# Check if kubectl is available
check_kubectl() {
    if ! command -v kubectl >/dev/null 2>&1; then
        log_error "kubectl not found. Please install kubectl first."
        exit 1
    fi
}

# Check if K3s is running
check_k3s() {
    log "Checking Kubernetes cluster connectivity..."

    # Add timeout to prevent hanging
    if ! timeout 10 kubectl cluster-info >/dev/null 2>&1; then
        log_error "Cannot connect to Kubernetes cluster (connection timed out)"
        log ""
        log "Troubleshooting steps:"
        log "  1. Check your kubeconfig: cat ~/.kube/config | grep server"
        log "  2. Test connection: kubectl get nodes"
        log "  3. If using remote K3s server, ensure it's reachable"
        log "  4. If using local K3s, try: sudo systemctl start k3s"
        log ""
        log "Current kubeconfig server:"
        grep "server:" ~/.kube/config 2>/dev/null || echo "  (kubeconfig not found)"
        exit 1
    fi
    log_success "Connected to Kubernetes cluster"
}

# Check if Tekton is already installed
is_tekton_installed() {
    timeout 10 kubectl get namespace tekton-pipelines >/dev/null 2>&1
}

# Install Tekton Pipelines
install_tekton_pipelines() {
    log "Installing Tekton Pipelines ${TEKTON_PIPELINE_VERSION}..."

    kubectl apply -f "https://storage.googleapis.com/tekton-releases/pipeline/previous/${TEKTON_PIPELINE_VERSION}/release.yaml"

    log "Waiting for Tekton Pipelines to be ready..."
    kubectl wait --for=condition=ready pod \
        -l app.kubernetes.io/part-of=tekton-pipelines \
        -n tekton-pipelines \
        --timeout=300s || {
        log_error "Tekton Pipelines failed to become ready"
        log "Check status: kubectl get pods -n tekton-pipelines"
        return 1
    }

    log_success "Tekton Pipelines installed successfully"
}

# Install Tekton Dashboard (optional, for UI)
install_tekton_dashboard() {
    log "Installing Tekton Dashboard ${TEKTON_DASHBOARD_VERSION}..."

    kubectl apply -f "https://storage.googleapis.com/tekton-releases/dashboard/previous/${TEKTON_DASHBOARD_VERSION}/release.yaml"

    log "Waiting for Tekton Dashboard to be ready..."
    kubectl wait --for=condition=ready pod \
        -l app.kubernetes.io/part-of=tekton-dashboard \
        -n tekton-pipelines \
        --timeout=300s || {
        log_warning "Tekton Dashboard failed to become ready (non-critical)"
        return 0
    }

    log_success "Tekton Dashboard installed successfully"
}

# Install Tekton Triggers (for webhook automation)
install_tekton_triggers() {
    log "Installing Tekton Triggers ${TEKTON_TRIGGERS_VERSION}..."

    kubectl apply -f "https://storage.googleapis.com/tekton-releases/triggers/previous/${TEKTON_TRIGGERS_VERSION}/release.yaml"
    kubectl apply -f "https://storage.googleapis.com/tekton-releases/triggers/previous/${TEKTON_TRIGGERS_VERSION}/interceptors.yaml"

    log "Waiting for Tekton Triggers to be ready..."
    kubectl wait --for=condition=ready pod \
        -l app.kubernetes.io/part-of=tekton-triggers \
        -n tekton-pipelines \
        --timeout=300s || {
        log_warning "Tekton Triggers failed to become ready (non-critical)"
        return 0
    }

    log_success "Tekton Triggers installed successfully"
}

# Create Fluxibri CI namespace
create_ci_namespace() {
    log "Creating fluxibri-ci namespace..."

    kubectl create namespace fluxibri-ci 2>/dev/null || {
        log "Namespace fluxibri-ci already exists"
    }

    log_success "CI namespace ready"
}

# Create RBAC for Tekton Triggers
create_triggers_rbac() {
    log "Creating RBAC for Tekton Triggers..."

    kubectl apply -f - <<EOF
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: tekton-triggers-sa
  namespace: fluxibri-ci
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: tekton-triggers-role
  namespace: fluxibri-ci
rules:
  - apiGroups: ["triggers.tekton.dev"]
    resources: ["eventlisteners", "triggerbindings", "triggertemplates", "interceptors"]
    verbs: ["get", "list", "watch"]
  - apiGroups: ["tekton.dev"]
    resources: ["pipelineruns", "pipelineresources", "taskruns"]
    verbs: ["create", "get", "list", "watch"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: tekton-triggers-rolebinding
  namespace: fluxibri-ci
subjects:
  - kind: ServiceAccount
    name: tekton-triggers-sa
    namespace: fluxibri-ci
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: tekton-triggers-role
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: tekton-triggers-clusterrole
rules:
  - apiGroups: [""]
    resources: ["configmaps", "secrets"]
    verbs: ["get", "list", "watch"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: tekton-triggers-clusterrolebinding
subjects:
  - kind: ServiceAccount
    name: tekton-triggers-sa
    namespace: fluxibri-ci
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: tekton-triggers-clusterrole
EOF

    log_success "RBAC configured"
}

# Install Tekton CLI (tkn) if not present
install_tekton_cli() {
    if command -v tkn >/dev/null 2>&1; then
        log "tkn CLI already installed: $(tkn version --component cli)"
        return 0
    fi

    log "Installing Tekton CLI (tkn)..."

    # Detect OS and architecture
    OS=$(uname -s | tr '[:upper:]' '[:lower:]')
    ARCH=$(uname -m)

    case $ARCH in
        x86_64) ARCH="x86_64" ;;
        aarch64|arm64) ARCH="arm64" ;;
        armv7l) ARCH="armv7" ;;
        *) log_error "Unsupported architecture: $ARCH"; return 1 ;;
    esac

    TKN_VERSION="0.35.0"
    TKN_URL="https://github.com/tektoncd/cli/releases/download/v${TKN_VERSION}/tkn_${TKN_VERSION}_${OS^}_${ARCH}.tar.gz"

    log "Downloading tkn CLI from ${TKN_URL}..."

    # Download to temp directory
    TMP_DIR=$(mktemp -d)
    curl -sL "$TKN_URL" | tar xz -C "$TMP_DIR"

    # Install to /usr/local/bin (requires sudo)
    if [[ $EUID -ne 0 ]]; then
        log "Installing tkn CLI (requires sudo)..."
        sudo mv "$TMP_DIR/tkn" /usr/local/bin/tkn
        sudo chmod +x /usr/local/bin/tkn
    else
        mv "$TMP_DIR/tkn" /usr/local/bin/tkn
        chmod +x /usr/local/bin/tkn
    fi

    rm -rf "$TMP_DIR"

    log_success "tkn CLI installed: $(tkn version --component cli)"
}

# Display next steps
show_next_steps() {
    log ""
    log_success "Tekton installation complete!"
    log ""
    log "📦 Installed components:"
    log "  - Tekton Pipelines ${TEKTON_PIPELINE_VERSION}"
    log "  - Tekton Dashboard ${TEKTON_DASHBOARD_VERSION}"
    log "  - Tekton Triggers ${TEKTON_TRIGGERS_VERSION}"
    log "  - Tekton CLI (tkn)"
    log ""
    log "🚀 Next steps:"
    log ""
    log "1. Deploy Fluxibri CI pipelines:"
    log "   kubectl apply -f tekton/tasks/"
    log "   kubectl apply -f tekton/pipelines/"
    log ""
    log "2. Access Tekton Dashboard:"
    log "   kubectl port-forward -n tekton-pipelines svc/tekton-dashboard 9097:9097"
    log "   Open: http://localhost:9097"
    log ""
    log "3. List available pipelines:"
    log "   tkn pipeline list -n fluxibri-ci"
    log ""
    log "4. Manually trigger a pipeline run:"
    log "   tkn pipeline start fluxibri-ci -n fluxibri-ci"
    log ""
    log "5. Watch pipeline execution:"
    log "   tkn pipelinerun logs -f -n fluxibri-ci"
    log ""
    log "📚 Documentation:"
    log "   Tekton: https://tekton.dev/docs/"
    log "   Fluxibri CI: ./docs/installation/IDEMPOTENT_INSTALL.md"
    log ""
}

# Main installation flow
main() {
    log "Starting Tekton installation for Fluxibri CI/CD"
    log ""

    # Pre-flight checks
    check_kubectl
    check_k3s

    # Check if already installed
    if is_tekton_installed; then
        log_warning "Tekton is already installed"
        log "To reinstall, first remove with: kubectl delete namespace tekton-pipelines"

        # Still offer to install CLI
        install_tekton_cli

        log ""
        log "Tekton components:"
        kubectl get pods -n tekton-pipelines
        exit 0
    fi

    # Install components
    install_tekton_pipelines
    install_tekton_dashboard
    install_tekton_triggers
    create_ci_namespace
    create_triggers_rbac
    install_tekton_cli

    # Show status
    log ""
    log "Tekton component status:"
    kubectl get pods -n tekton-pipelines

    # Show next steps
    show_next_steps
}

# Handle script arguments
case "${1:-}" in
    --uninstall)
        log "Uninstalling Tekton..."
        kubectl delete namespace tekton-pipelines
        kubectl delete clusterrole tekton-triggers-clusterrole
        kubectl delete clusterrolebinding tekton-triggers-clusterrolebinding
        log_success "Tekton uninstalled"
        exit 0
        ;;
    --status)
        log "Tekton installation status:"
        kubectl get pods -n tekton-pipelines 2>/dev/null || {
            log "Tekton is not installed"
            exit 1
        }
        exit 0
        ;;
    --help|-h)
        echo "Usage: $0 [OPTIONS]"
        echo ""
        echo "Install Tekton Pipelines into K3s cluster for CI/CD"
        echo ""
        echo "Options:"
        echo "  --uninstall    Uninstall Tekton"
        echo "  --status       Check Tekton installation status"
        echo "  -h, --help     Show this help message"
        echo ""
        exit 0
        ;;
    "")
        main
        ;;
    *)
        log_error "Unknown option: $1"
        echo "Use --help for usage information"
        exit 1
        ;;
esac
