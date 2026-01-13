#!/usr/bin/env bash
set -euo pipefail

# Fluxibri Developer Quickstart
# One-command setup for new developers: check prereqs, offer setup helpers

CYAN='\033[0;36m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

log() { echo -e "${CYAN}[quickstart]${NC} $*"; }
ok() { echo -e "${GREEN}✓${NC} $*"; }
warn() { echo -e "${YELLOW}⚠${NC} $*"; }
err() { echo -e "${RED}✗${NC} $*"; }

# Check prerequisites
check_prereqs() {
  log "Checking prerequisites..."
  local missing=()
  
  command -v docker >/dev/null 2>&1 || missing+=("docker")
  command -v kubectl >/dev/null 2>&1 || missing+=("kubectl")
  command -v make >/dev/null 2>&1 || missing+=("make")
  command -v git >/dev/null 2>&1 || missing+=("git")
  
  if [ ${#missing[@]} -gt 0 ]; then
    err "Missing prerequisites: ${missing[*]}"
    echo "Install: https://docs.docker.com/get-docker/ (docker), https://kubernetes.io/docs/tasks/tools/ (kubectl)"
    return 1
  fi
  
  ok "All prerequisites installed"
}

# Check kubeconfig
check_kube() {
  log "Checking Kubernetes access..."
  
  if ! kubectl cluster-info >/dev/null 2>&1; then
    warn "No Kubernetes cluster reachable"
    echo "  Set up kubeconfig: scp codeai@192.168.1.12:/etc/rancher/k3s/k3s.yaml ~/.kube/config"
    echo "  Then: sed -i 's/127.0.0.1/192.168.1.12/g' ~/.kube/config"
    return 1
  fi
  
  ok "Kubernetes cluster reachable"
  kubectl cluster-info | head -1
}

# Check registry CA
check_registry() {
  log "Checking registry access..."
  
  if curl -sf https://192.168.1.12:5000/v2/_catalog >/dev/null 2>&1; then
    ok "Registry accessible (CA trusted)"
  elif curl -sf --insecure https://192.168.1.12:5000/v2/_catalog >/dev/null 2>&1; then
    warn "Registry accessible but CA not trusted"
    echo "  Install CA: sudo cp certs/ca.crt /etc/docker/certs.d/192.168.1.12:5000/ca.crt"
    echo "  Then: sudo systemctl restart docker"
  else
    err "Registry not accessible"
    return 1
  fi
}

# Offer env setup
setup_env() {
  log "Environment setup..."
  
  if [ ! -f .env.local ]; then
    warn ".env.local not found"
    read -p "Create from template? [Y/n] " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]] || [[ -z $REPLY ]]; then
      cp .env.example .env.local
      ok "Created .env.local (customize as needed)"
    fi
  else
    ok ".env.local exists"
  fi
}

# Offer builder setup
setup_builder() {
  log "Checking distributed builder..."
  
  if docker buildx inspect distributed-builder >/dev/null 2>&1; then
    ok "distributed-builder exists"
    docker buildx inspect distributed-builder | grep -A1 "^Name:"
  else
    warn "distributed-builder not found"
    read -p "Set up distributed builder? [Y/n] " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]] || [[ -z $REPLY ]]; then
      bash scripts/setup-distributed-buildkit.sh
    fi
  fi
}

# Show next steps
next_steps() {
  echo ""
  echo -e "${GREEN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo -e "${GREEN}Quickstart Complete${NC}"
  echo -e "${GREEN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo ""
  echo "📚 Next steps:"
  echo "   1. Deployment modes: docs/2_how-to/deploy/Deployment_Modes.md"
  echo "   2. Build multi-arch:  make -C deploy/k3s build-exo"
  echo "   3. Deploy to cluster: make -C deploy/k3s deploy"
  echo "   4. Run smoke test:    make -C deploy/k3s smoke-exo"
  echo ""
  echo "🔧 Quick commands:"
  echo "   make -C deploy/k3s health    # Cluster health"
  echo "   make -C deploy/k3s status    # Service status"
  echo "   kubectl get nodes            # Node list"
  echo ""
  echo "📖 Full onboarding: docs/2_how-to/dev/Developer_Onboarding.md"
  echo ""
}

main() {
  echo -e "${CYAN}╔═══════════════════════════════════════╗${NC}"
  echo -e "${CYAN}║  Fluxibri Developer Quickstart       ║${NC}"
  echo -e "${CYAN}╚═══════════════════════════════════════╝${NC}"
  echo ""
  
  check_prereqs || exit 1
  check_kube || warn "Kubernetes setup needed"
  check_registry || warn "Registry setup needed"
  setup_env
  setup_builder || warn "Builder setup skipped"
  
  next_steps
}

main "$@"
