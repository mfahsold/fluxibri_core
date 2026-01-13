#!/bin/bash
#
# Cluster Health Check
# Verify cluster components are healthy
#

set -euo pipefail

log_info() { echo "[INFO] $*"; }
log_success() { echo "[✓] $*"; }
log_error() { echo "[ERR] $*" >&2; }

# Check Kubernetes nodes
log_info "Checking Kubernetes nodes..."
if kubectl get nodes --no-headers | grep -v " Ready" | grep -q .; then
  log_error "Some nodes are not ready"
  kubectl get nodes
  exit 1
else
  log_success "All nodes are ready"
fi

# Check core services
log_info "Checking core services..."
services=("kube-system/coredns" "kube-system/local-path-provisioner" "default/searxng")

for svc in "${services[@]}"; do
  namespace=$(echo "$svc" | cut -d'/' -f1)
  name=$(echo "$svc" | cut -d'/' -f2)

  if ! kubectl get pods -n "$namespace" -l "app=$name" --no-headers | grep -q " Running"; then
    log_error "Service $svc is not running"
    kubectl get pods -n "$namespace" -l "app=$name"
    exit 1
  fi
done

log_success "All core services are running"

# Check registry
log_info "Checking container registry..."
if ! curl -s "http://192.168.1.12:5000/v2/_catalog" | grep -q "repositories"; then
  log_error "Container registry is not accessible"
  exit 1
else
  log_success "Container registry is accessible"
fi

log_success "Cluster health check passed"