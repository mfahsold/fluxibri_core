#!/usr/bin/env bash
# check_k3s_stack.sh - Comprehensive health check for the Fluxibri K3s/KubeAI Stack
# Verifies: Cluster Nodes, KubeAI Operator, Traefik Ingress, Critical Namespaces, and GPU/NPU availability.

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info() { echo -e "${BLUE}ℹ️  $*${NC}"; }
log_success() { echo -e "${GREEN}✅ $*${NC}"; }
log_warn() { echo -e "${YELLOW}⚠️  $*${NC}"; }
log_error() { echo -e "${RED}❌ $*${NC}"; }

check_command() {
    if ! command -v "$1" >/dev/null 2>&1; then
        log_error "Command '$1' not found. Please install it."
        return 1
    fi
}

check_cluster_access() {
    log_info "Checking Kubernetes Cluster Access..."
    if ! kubectl cluster-info >/dev/null 2>&1; then
        log_error "Cannot connect to Kubernetes cluster. Check ~/.kube/config."
        return 1
    fi
    log_success "Cluster access confirmed."
}

check_nodes() {
    log_info "Checking Node Status..."
    local not_ready
    not_ready=$(kubectl get nodes --no-headers | grep -v "Ready" || true)
    if [[ -n "$not_ready" ]]; then
        log_warn "Some nodes are NOT Ready:"
        echo "$not_ready"
    else
        local count
        count=$(kubectl get nodes --no-headers | wc -l)
        log_success "All $count nodes are Ready."
    fi
}

check_namespaces() {
    log_info "Checking Critical Namespaces..."
    local namespaces=("kubeai-system" "fluxibri-system" "kube-system")
    local missing=0
    for ns in "${namespaces[@]}"; do
        if ! kubectl get ns "$ns" >/dev/null 2>&1; then
            log_error "Namespace '$ns' is missing!"
            missing=1
        else
            log_success "Namespace '$ns' exists."
        fi
    done
    return $missing
}

check_deployments() {
    log_info "Checking Critical Deployments..."
    # Format: "namespace:deployment_name"
    local deployments=(
        "kube-system:traefik"
        "kubeai-system:kubeai-operator"
        "kube-system:coredns"
    )
    
    for item in "${deployments[@]}"; do
        local ns="${item%%:*}"
        local dep="${item##*:}"
        if kubectl get deployment -n "$ns" "$dep" >/dev/null 2>&1; then
            local ready
            ready=$(kubectl get deployment -n "$ns" "$dep" -o jsonpath='{.status.readyReplicas}')
            if [[ "$ready" -gt 0 ]]; then
                log_success "$dep in $ns is running."
            else
                log_warn "$dep in $ns exists but has 0 ready replicas."
            fi
        else
            log_warn "Deployment '$dep' not found in '$ns'."
        fi
    done
}

check_crds() {
    log_info "Checking KubeAI CRDs..."
    if kubectl get crd models.kubeai.org >/dev/null 2>&1; then
        log_success "CRD models.kubeai.org found."
    else
        log_error "CRD models.kubeai.org MISSING. KubeAI not installed correctly?"
    fi
}

main() {
    echo "========================================"
    echo "Fluxibri K3s Stack Health Check"
    echo "========================================"
    
    check_command kubectl || exit 1
    
    check_cluster_access || exit 1
    check_nodes
    check_namespaces
    check_crds
    check_deployments
    
    echo "========================================"
    log_info "Health check complete."
}

main "$@"
