#!/usr/bin/env bash
# Twingate Deployment Script
# Deploys Twingate connector on control plane for Zero Trust external access

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"

# Configuration
TWINGATE_NAMESPACE="twingate"
TWINGATE_MANIFEST="$REPO_ROOT/deploy/k3s/security/twingate/twingate-connector.yaml"
LOG_FILE="/tmp/twingate-deployment.log"

log() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [twingate-deploy] $*" | tee -a "$LOG_FILE"
}

warn() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [twingate-deploy] WARNING: $*" | tee -a "$LOG_FILE"
}

error() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') [twingate-deploy] ERROR: $*" | tee -a "$LOG_FILE"
}

# Check prerequisites
check_prerequisites() {
    log "Checking prerequisites..."
    
    # Check kubectl
    if ! command -v kubectl >/dev/null 2>&1; then
        error "kubectl is not installed or not in PATH"
        exit 1
    fi
    
    # Check cluster connectivity
    if ! kubectl cluster-info >/dev/null 2>&1; then
        error "Cannot connect to Kubernetes cluster"
        exit 1
    fi
    
    # Check if control plane node exists
    local control_plane_count
    control_plane_count=$(kubectl get nodes -l node-role.kubernetes.io/control-plane=true --no-headers | wc -l)
    
    if [[ $control_plane_count -eq 0 ]]; then
        error "No control plane nodes found in cluster"
        exit 1
    fi
    
    log "Prerequisites check passed"
    log "Found $control_plane_count control plane node(s)"
}

# Deploy Twingate namespace and components
deploy_twingate() {
    log "Deploying Twingate to cluster..."
    
    # Apply the Twingate manifest
    kubectl apply -f "$TWINGATE_MANIFEST"
    
    log "Twingate components deployed successfully"
}

# Wait for Twingate connector to be ready
wait_for_twingate() {
    log "Waiting for Twingate connector to be ready..."
    
    # Wait for deployment to be available
    kubectl wait --for=condition=available --timeout=300s deployment/twingate-connector -n "$TWINGATE_NAMESPACE"
    
    # Wait for pod to be ready
    kubectl wait --for=condition=ready --timeout=300s pod -l app=twingate-connector -n "$TWINGATE_NAMESPACE"
    
    log "Twingate connector is ready"
}

# Verify Twingate deployment
verify_twingate() {
    log "Verifying Twingate deployment..."
    
    # Check namespace
    if ! kubectl get namespace "$TWINGATE_NAMESPACE" >/dev/null 2>&1; then
        error "Twingate namespace not created"
        exit 1
    fi
    
    # Check deployment
    if ! kubectl get deployment twingate-connector -n "$TWINGATE_NAMESPACE" >/dev/null 2>&1; then
        error "Twingate deployment not found"
        exit 1
    fi
    
    # Check pod status
    local pod_status
    pod_status=$(kubectl get pod -l app=twingate-connector -n "$TWINGATE_NAMESPACE" -o jsonpath='{.items[0].status.phase}')
    
    if [[ "$pod_status" != "Running" ]]; then
        error "Twingate pod is not running (status: $pod_status)"
        kubectl describe pod -l app=twingate-connector -n "$TWINGATE_NAMESPACE"
        exit 1
    fi
    
    # Check if pod is scheduled on control plane
    local node_name
    node_name=$(kubectl get pod -l app=twingate-connector -n "$TWINGATE_NAMESPACE" -o jsonpath='{.items[0].spec.nodeName}')
    
    local node_labels
    node_labels=$(kubectl get node "$node_name" -o jsonpath='{.metadata.labels}')
    
    if [[ "$node_labels" != *"node-role.kubernetes.io/control-plane"* ]]; then
        warn "Twingate connector is not running on control plane node ($node_name)"
    else
        log "Twingate connector successfully scheduled on control plane node: $node_name"
    fi
    
    log "Twingate deployment verification completed successfully"
}

# Display configuration instructions
show_configuration_instructions() {
    log "Twingate deployment completed. Next steps:"
    echo ""
    echo "🎉 Twingate has been deployed successfully!"
    echo ""
    echo "📋 Configuration Required:"
    echo "1. Update Twingate secrets with your API tokens:"
    echo "   kubectl edit secret twingate-secrets -n $TWINGATE_NAMESPACE"
    echo ""
    echo "2. Configure Twingate services in the admin console:"
    echo "   - Import services from ConfigMap: $TWINGATE_NAMESPACE/twingate-config"
    echo "   - Set up user groups and access policies"
    echo ""
    echo "3. Services available for external access:"
    echo "   - fluxibri-admin (Kubernetes API: 6443)"
    echo "   - fluxibri-monitoring (Grafana: 3000)"
    echo "   - fluxibri-registry (Container Registry: 5000)"
    echo "   - fluxibri-llama-box (LLM Inference: 8080)"
    echo ""
    echo "4. Monitor Twingate status:"
    echo "   kubectl get pods -n $TWINGATE_NAMESPACE"
    echo "   kubectl logs -f deployment/twingate-connector -n $TWINGATE_NAMESPACE"
    echo ""
    echo "🔒 Security Notes:"
    echo "   - Twingate connector is running on control plane (always-on)"
    echo "   - Network policies restrict access to authorized namespaces only"
    echo "   - All external access goes through Zero Trust verification"
    echo ""
}

# Show deployment status
show_status() {
    log "Showing deployment status..."
    echo ""
    echo "📊 Twingate Deployment Status:"
    echo "================================"
    echo ""
    
    echo "Namespace:"
    kubectl get namespace "$TWINGATE_NAMESPACE" -o wide
    echo ""
    
    echo "Deployment:"
    kubectl get deployment twingate-connector -n "$TWINGATE_NAMESPACE" -o wide
    echo ""
    
    echo "Pods:"
    kubectl get pods -n "$TWINGATE_NAMESPACE" -o wide
    echo ""
    
    echo "Services:"
    kubectl get services -n "$TWINGATE_NAMESPACE" -o wide
    echo ""
    
    echo "Network Policies:"
    kubectl get networkpolicy -n "$TWINGATE_NAMESPACE" -o wide
    echo ""
}

# Cleanup function
cleanup() {
    log "Deployment completed. Log file: $LOG_FILE"
}

# Usage function
usage() {
    cat <<'EOF'
Usage: deploy_twingate.sh [command]

Deploy Twingate Zero Trust connector to the Kubernetes cluster.

Commands:
  deploy    Deploy Twingate to the cluster (default)
  status    Show current Twingate deployment status
  verify    Verify Twingate deployment
  cleanup   Remove Twingate from the cluster

Examples:
  ./deploy_twingate.sh
  ./deploy_twingate.sh status
  ./deploy_twingate.sh verify
  ./deploy_twingate.sh cleanup

Notes:
  - Twingate connector will be scheduled on control plane node (always-on)
  - Requires kubectl access to the cluster
  - Secrets must be configured manually after deployment
EOF
}

# Cleanup function to remove Twingate
cleanup_twingate() {
    log "Removing Twingate from cluster..."
    
    # Remove Twingate namespace (this removes everything)
    kubectl delete namespace "$TWINGATE_NAMESPACE" --ignore-not-found=true
    
    log "Twingate has been removed from the cluster"
}

# Main function
main() {
    local command="${1:-deploy}"
    
    case "$command" in
        "deploy")
            check_prerequisites
            deploy_twingate
            wait_for_twingate
            verify_twingate
            show_status
            show_configuration_instructions
            ;;
        "status")
            show_status
            ;;
        "verify")
            verify_twingate
            show_status
            ;;
        "cleanup")
            cleanup_twingate
            ;;
        *)
            usage
            exit 1
            ;;
    esac
    
    cleanup
}

# Set up cleanup on exit
trap cleanup EXIT

# Run main function with all arguments
main "$@"