#!/bin/bash
# deploy/k3s/deploy_n8n.sh
# Idempotent n8n deployment script
# 
# Usage:
#   ./deploy_n8n.sh              # Deploy or update n8n
#   ./deploy_n8n.sh --config     # Update config only (no pod restart)
#   ./deploy_n8n.sh --rollout    # Force rollout restart
#   ./deploy_n8n.sh --uninstall  # Remove n8n completely

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NAMESPACE="kubeai-system"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

info() {
    echo -e "${GREEN}[INFO]${NC} $*"
}

warn() {
    echo -e "${YELLOW}[WARN]${NC} $*"
}

error() {
    echo -e "${RED}[ERROR]${NC} $*"
}

# Check if namespace exists
ensure_namespace() {
    if ! kubectl get namespace "$NAMESPACE" &>/dev/null; then
        info "Creating namespace: $NAMESPACE"
        kubectl create namespace "$NAMESPACE"
    fi
}

# Deploy or update configuration
deploy_config() {
    info "Deploying n8n configuration..."
    
    # Apply ConfigMap and Secrets (idempotent)
    kubectl apply -f "$SCRIPT_DIR/n8n-config.yaml"
    
    info "✅ Configuration updated"
}

# Deploy full n8n stack
deploy_full() {
    info "Deploying n8n stack..."
    
    ensure_namespace
    
    # Apply configuration first
    deploy_config
    
    # Apply main deployment
    kubectl apply -f "$SCRIPT_DIR/n8n.yaml"
    
    info "✅ n8n deployment complete"
    
    # Wait for pods to be ready
    info "Waiting for n8n pod to be ready..."
    kubectl wait --for=condition=ready pod \
        -l app=n8n \
        -n "$NAMESPACE" \
        --timeout=120s || {
        warn "Timeout waiting for pod. Check status with: kubectl get pods -n $NAMESPACE"
        return 1
    }
    
    info "✅ n8n is ready!"
}

# Rollout restart (force pod recreation)
rollout_restart() {
    info "Rolling out n8n deployment..."
    kubectl rollout restart deployment/n8n -n "$NAMESPACE"
    kubectl rollout status deployment/n8n -n "$NAMESPACE" --timeout=120s
    info "✅ Rollout complete"
}

# Uninstall n8n
uninstall() {
    warn "Uninstalling n8n from namespace: $NAMESPACE"
    read -p "Are you sure? This will delete all n8n data! (yes/no): " confirm
    
    if [ "$confirm" != "yes" ]; then
        info "Uninstall cancelled"
        return 0
    fi
    
    kubectl delete -f "$SCRIPT_DIR/n8n.yaml" || true
    kubectl delete -f "$SCRIPT_DIR/n8n-config.yaml" || true
    
    info "✅ n8n uninstalled"
}

# Show current configuration
show_config() {
    info "Current n8n configuration:"
    echo ""
    kubectl get configmap n8n-config -n "$NAMESPACE" -o yaml 2>/dev/null || {
        error "ConfigMap not found. Deploy first with: $0"
        return 1
    }
}

# Show status
show_status() {
    info "n8n Status:"
    echo ""
    kubectl get pods,svc,ingress -n "$NAMESPACE" -l app=n8n
    echo ""
    
    POD=$(kubectl get pods -n "$NAMESPACE" -l app=n8n -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || echo "")
    
    if [ -n "$POD" ]; then
        info "n8n Pod: $POD"
        echo ""
        kubectl get pod "$POD" -n "$NAMESPACE" -o wide
        echo ""
        
        # Test KubeAI endpoint
        info "Testing KubeAI endpoint from n8n pod..."
        kubectl exec -n "$NAMESPACE" "$POD" -- \
            wget -q -O- --timeout=3 \
            http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models 2>/dev/null | \
            head -c 200 && echo "..." || warn "KubeAI endpoint unreachable"
        echo ""
    fi
    
    info "Access n8n at: https://n8n.fluxibri.lan/"
    info "Username: $(kubectl get secret n8n-secret -n $NAMESPACE -o jsonpath='{.data.N8N_BASIC_AUTH_USER}' | base64 -d)"
}

# Main
case "${1:-}" in
    --config)
        deploy_config
        info "💡 Configuration updated. Restart pod to apply: $0 --rollout"
        ;;
    --rollout)
        rollout_restart
        ;;
    --uninstall)
        uninstall
        ;;
    --show-config)
        show_config
        ;;
    --status)
        show_status
        ;;
    --help|-h)
        echo "Usage: $0 [OPTIONS]"
        echo ""
        echo "Options:"
        echo "  (no args)       Deploy or update n8n (idempotent)"
        echo "  --config        Update ConfigMap only (no pod restart)"
        echo "  --rollout       Force rollout restart (apply config changes)"
        echo "  --show-config   Show current configuration"
        echo "  --status        Show deployment status"
        echo "  --uninstall     Remove n8n completely"
        echo "  --help          Show this help"
        ;;
    "")
        deploy_full
        show_status
        ;;
    *)
        error "Unknown option: $1"
        echo "Use --help for usage information"
        exit 1
        ;;
esac
