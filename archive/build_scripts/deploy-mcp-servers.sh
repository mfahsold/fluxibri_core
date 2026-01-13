#!/bin/bash
# MCP Servers - Quick Deployment Reference
# SOTA Anthropic Official MCP Servers for Fluxibri
# Usage: bash deploy-mcp-servers.sh [build|deploy|validate|cleanup]

set -euo pipefail

REGISTRY="192.168.1.12:5000"
NAMESPACE="mcp-servers"
MCP_DIR="deploy/k3s/core/mcp-servers"

# Colors
GREEN='\033[0;32m'
BLUE='\033[0;34m'
RED='\033[0;31m'
NC='\033[0m'

log_section() {
  echo -e "\n${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo -e "${BLUE}▶ $1${NC}"
  echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}\n"
}

log_success() {
  echo -e "${GREEN}✓${NC} $1"
}

log_error() {
  echo -e "${RED}✗${NC} $1"
  exit 1
}

build_images() {
  log_section "Building Multi-Arch Docker Images"
  
  echo "This will build and push 3 official Anthropic MCP servers:"
  echo "  • mcp-filesystem (TypeScript/Node.js)"
  echo "  • mcp-fetch (Python 3.11)"
  echo "  • mcp-git (Python 3.11)"
  echo ""
  echo "Platforms: linux/amd64, linux/arm64"
  echo "Registry: ${REGISTRY}/fluxibri/"
  echo ""
  read -p "Continue with build? (y/n) " -n 1 -r
  echo
  if [[ ! $REPLY =~ ^[Yy]$ ]]; then
    log_error "Build cancelled"
  fi
  
  cd "${MCP_DIR}"
  bash build-all-mcp-servers.sh
  cd - > /dev/null
  
  log_success "Images built and pushed successfully"
  echo ""
  echo "Built images:"
  docker image ls | grep mcp- || true
}

validate_manifests() {
  log_section "Validating Kubernetes Manifests"
  
  echo "Checking manifest syntax..."
  kubectl apply -k "${MCP_DIR}" --dry-run=client -o yaml > /tmp/mcp-manifests.yaml
  
  log_success "Manifests are valid"
  
  echo ""
  echo "Would create the following resources:"
  kubectl apply -k "${MCP_DIR}" --dry-run=client -o yaml | \
    grep -E "^kind:|^  name:" | \
    awk '{if(/^kind/) {kind=$2} else {print "  " kind ": " $2}}'
}

deploy_servers() {
  log_section "Deploying MCP Servers to Cluster"
  
  echo "Deploying to namespace: ${NAMESPACE}"
  echo ""
  
  # Apply manifests
  kubectl apply -k "${MCP_DIR}"
  
  log_success "Deployment manifest applied"
  
  # Wait for readiness
  echo ""
  echo "Waiting for pods to become ready (timeout: 5 minutes)..."
  kubectl wait --for=condition=ready pod \
    -l app.kubernetes.io/component=mcp-server \
    -n ${NAMESPACE} \
    --timeout=300s || log_error "Pods failed to become ready"
  
  log_success "All MCP servers are running!"
}

validate_deployment() {
  log_section "Validating Deployment"
  
  echo "Checking pod status..."
  kubectl get pods -n ${NAMESPACE}
  
  echo ""
  echo "Checking services..."
  kubectl get svc -n ${NAMESPACE}
  
  echo ""
  echo "Checking resource usage..."
  kubectl top pods -n ${NAMESPACE} 2>/dev/null || echo "Metrics not available yet"
  
  echo ""
  echo "Testing service discovery..."
  kubectl run --rm -it test-dns --image=alpine:latest \
    --restart=Never -n ${NAMESPACE} -- \
    nslookup mcp-filesystem.${NAMESPACE}.svc.cluster.local || true
  
  log_success "Validation complete!"
}

cleanup_deployment() {
  log_section "Cleaning Up MCP Servers"
  
  echo "This will remove all MCP servers from the cluster."
  echo ""
  read -p "Continue with cleanup? (y/n) " -n 1 -r
  echo
  if [[ ! $REPLY =~ ^[Yy]$ ]]; then
    echo "Cleanup cancelled"
    return
  fi
  
  kubectl delete -k "${MCP_DIR}" --ignore-not-found=true
  
  log_success "MCP servers removed from cluster"
}

show_logs() {
  log_section "MCP Server Logs"
  
  echo "Showing logs for Filesystem server..."
  echo ""
  kubectl logs -f deployment/mcp-filesystem -n ${NAMESPACE} --tail=20
}

show_status() {
  log_section "MCP Servers Status"
  
  echo "Namespace Status:"
  kubectl get namespace ${NAMESPACE} || echo "Namespace not created yet"
  
  echo ""
  echo "Pod Status:"
  kubectl get pods -n ${NAMESPACE} -o wide || echo "No pods running"
  
  echo ""
  echo "Service Status:"
  kubectl get svc -n ${NAMESPACE} || echo "No services created"
  
  echo ""
  echo "Replica Status:"
  kubectl get deployment -n ${NAMESPACE} -o wide || echo "No deployments"
}

full_deployment() {
  log_section "Full MCP Servers Deployment Pipeline"
  
  echo "This will execute the complete deployment pipeline:"
  echo "  1. Build multi-arch images"
  echo "  2. Validate manifests"
  echo "  3. Deploy to cluster"
  echo "  4. Validate deployment"
  echo ""
  read -p "Continue with full deployment? (y/n) " -n 1 -r
  echo
  if [[ ! $REPLY =~ ^[Yy]$ ]]; then
    echo "Deployment cancelled"
    return
  fi
  
  build_images
  validate_manifests
  deploy_servers
  validate_deployment
  
  log_success "Full deployment pipeline completed!"
  echo ""
  echo "Next steps:"
  echo "  1. Configure MCP Router to route to these servers"
  echo "  2. Test with AI agents (Copilot, Claude, Continue)"
  echo "  3. Monitor performance: kubectl top pods -n ${NAMESPACE}"
  echo "  4. View logs: kubectl logs -f deployment/mcp-fetch -n ${NAMESPACE}"
}

# Usage
case "${1:-help}" in
  build)
    build_images
    ;;
  deploy)
    deploy_servers
    ;;
  validate)
    validate_deployment
    ;;
  cleanup)
    cleanup_deployment
    ;;
  full)
    full_deployment
    ;;
  logs)
    show_logs
    ;;
  status)
    show_status
    ;;
  *)
    echo "Usage: $0 {build|deploy|validate|cleanup|logs|status|full}"
    echo ""
    echo "Commands:"
    echo "  build     - Build multi-arch Docker images"
    echo "  deploy    - Deploy servers to cluster"
    echo "  validate  - Validate manifests and deployment"
    echo "  cleanup   - Remove servers from cluster"
    echo "  logs      - Show server logs"
    echo "  status    - Show server status"
    echo "  full      - Complete deployment pipeline"
    echo ""
    echo "Examples:"
    echo "  # Full automated deployment"
    echo "  bash deploy-mcp-servers.sh full"
    echo ""
    echo "  # Step-by-step deployment"
    echo "  bash deploy-mcp-servers.sh build"
    echo "  bash deploy-mcp-servers.sh validate"
    echo "  bash deploy-mcp-servers.sh deploy"
    echo ""
    echo "  # Check status"
    echo "  bash deploy-mcp-servers.sh status"
    echo "  bash deploy-mcp-servers.sh logs"
    ;;
esac
