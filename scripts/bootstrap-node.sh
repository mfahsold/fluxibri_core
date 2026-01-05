#!/bin/bash
# bootstrap-node.sh - Unified node baseline setup for Fluxibri cluster
# Usage: bash bootstrap-node.sh [--node-ip IP] [--node-name NAME]
#
# This script establishes a consistent baseline across all K3s nodes:
# - User accounts and SSH keys
# - Essential packages and tools
# - K3s configuration (registries, TLS)
# - Monitoring agents
# - Security hardening

set -e

# Configuration
SCRIPT_VERSION="1.0.0"
CLUSTER_NAME="${CLUSTER_NAME:-fluxibri}"
CONTROL_PLANE="${CONTROL_PLANE:-192.168.1.12}"
REGISTRY_URL="${REGISTRY_URL:-registry.fluxibri.lan:5000}"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

log_info() { echo -e "${BLUE}[INFO]${NC} $*"; }
log_success() { echo -e "${GREEN}[SUCCESS]${NC} $*"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
log_error() { echo -e "${RED}[ERROR]${NC} $*"; }

# Parse arguments
NODE_IP=""
NODE_NAME=""
while [[ $# -gt 0 ]]; do
    case $1 in
        --node-ip) NODE_IP="$2"; shift 2 ;;
        --node-name) NODE_NAME="$2"; shift 2 ;;
        --help|-h)
            cat <<EOF
Fluxibri Node Bootstrap Script v${SCRIPT_VERSION}

Usage: $0 [OPTIONS]

Options:
  --node-ip IP        Node IP address (required for remote setup)
  --node-name NAME    Node hostname (optional)
  --help             Show this help

Examples:
  # Local setup (run on the node itself)
  sudo bash $0

  # Remote setup (run from workstation)
  bash $0 --node-ip 192.168.1.37 --node-name worker-amd64

Environment Variables:
  CLUSTER_NAME       Cluster name (default: fluxibri)
  CONTROL_PLANE      Control plane IP (default: 192.168.1.12)
  REGISTRY_URL       Registry URL (default: registry.fluxibri.lan:5000)
EOF
            exit 0
            ;;
        *) log_error "Unknown option: $1"; exit 1 ;;
    esac
done

# Determine if local or remote
if [[ -n "$NODE_IP" ]]; then
    log_info "Remote setup mode: $NODE_IP"
    REMOTE=true
else
    log_info "Local setup mode: $(hostname)"
    REMOTE=false
fi

# Phase 1: User Accounts & SSH
setup_users() {
    log_info "Phase 1: Setting up user accounts..."
    
    # Standard user: codeai (GID/UID 1000)
    if ! id codeai &>/dev/null; then
        sudo useradd -m -u 1000 -s /bin/bash codeai
        log_success "Created user: codeai"
    else
        log_info "User codeai already exists"
    fi
    
    # Add to docker group (if exists)
    if getent group docker &>/dev/null; then
        sudo usermod -aG docker codeai
    fi
    
    # Add to sudo group
    sudo usermod -aG sudo codeai
    
    # Setup SSH keys
    sudo mkdir -p /home/codeai/.ssh
    sudo chmod 700 /home/codeai/.ssh
    
    # Copy authorized_keys from control plane (if not local)
    if [[ "$REMOTE" == "true" ]]; then
        scp codeai@${CONTROL_PLANE}:.ssh/authorized_keys /tmp/authorized_keys.tmp
        sudo mv /tmp/authorized_keys.tmp /home/codeai/.ssh/authorized_keys
        sudo chmod 600 /home/codeai/.ssh/authorized_keys
        sudo chown -R codeai:codeai /home/codeai/.ssh
        log_success "SSH keys synchronized from control plane"
    fi
    
    # Passwordless sudo for codeai
    echo "codeai ALL=(ALL) NOPASSWD:ALL" | sudo tee /etc/sudoers.d/codeai > /dev/null
    log_success "User accounts configured"
}

# Phase 2: Essential Packages
install_baseline_packages() {
    log_info "Phase 2: Installing baseline packages..."
    
    # Detect OS
    if [[ -f /etc/os-release ]]; then
        . /etc/os-release
        OS_ID="$ID"
    else
        log_error "Cannot detect OS"
        return 1
    fi
    
    # Common packages
    PACKAGES=(
        curl wget git vim htop iotop tmux
        net-tools iftop iperf3 nmap
        jq yq unzip tar gzip
        build-essential
    )
    
    case "$OS_ID" in
        ubuntu|debian)
            sudo apt update
            sudo DEBIAN_FRONTEND=noninteractive apt install -y "${PACKAGES[@]}"
            ;;
        *)
            log_warn "Unsupported OS: $OS_ID, skipping package install"
            ;;
    esac
    
    log_success "Baseline packages installed"
}

# Phase 3: K3s Registry Configuration
setup_k3s_registry() {
    log_info "Phase 3: Configuring K3s registry..."
    
    # Check if TLS certificates exist
    if [[ ! -f /etc/rancher/k3s/registry-tls/registry.crt ]]; then
        log_warn "Registry TLS certificates not found"
        log_info "Run: bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh"
        return 1
    fi
    
    # Verify registries.yaml
    if [[ ! -f /etc/rancher/k3s/registries.yaml ]]; then
        log_warn "registries.yaml not found"
        return 1
    fi
    
    log_success "K3s registry configuration present"
}

# Phase 4: Monitoring Agents
install_monitoring() {
    log_info "Phase 4: Installing monitoring agents..."
    
    # Node exporter (for Prometheus)
    if ! systemctl is-active --quiet node_exporter; then
        log_info "Node exporter not installed (will be deployed via DaemonSet)"
    fi
    
    # Kepler (energy monitoring)
    log_info "Kepler will be deployed via K3s DaemonSet"
    
    log_success "Monitoring configuration verified"
}

# Phase 5: Security Hardening
security_hardening() {
    log_info "Phase 5: Applying security hardening..."
    
    # Firewall (basic rules)
    if command -v ufw &>/dev/null; then
        sudo ufw --force enable
        sudo ufw allow ssh
        sudo ufw allow from 192.168.1.0/24
        log_success "Firewall configured"
    fi
    
    # Disable unnecessary services
    for service in bluetooth cups; do
        if systemctl is-active --quiet "$service"; then
            sudo systemctl stop "$service"
            sudo systemctl disable "$service"
            log_info "Disabled service: $service"
        fi
    done
    
    log_success "Security hardening applied"
}

# Phase 6: Validation
validate_setup() {
    log_info "Phase 6: Validating setup..."
    
    local errors=0
    
    # Check user
    if ! id codeai &>/dev/null; then
        log_error "User codeai not found"
        ((errors++))
    fi
    
    # Check SSH
    if [[ ! -d /home/codeai/.ssh ]]; then
        log_error "SSH directory not found"
        ((errors++))
    fi
    
    # Check K3s
    if ! command -v k3s &>/dev/null; then
        log_warn "K3s not installed (expected for worker nodes joining later)"
    fi
    
    # Check registry access
    if ! curl -k https://${REGISTRY_URL}/v2/ &>/dev/null; then
        log_warn "Cannot reach registry at ${REGISTRY_URL}"
    fi
    
    if [[ $errors -eq 0 ]]; then
        log_success "Validation passed"
        return 0
    else
        log_error "Validation failed with $errors errors"
        return 1
    fi
}

# Main execution
main() {
    echo "╔════════════════════════════════════════════════════════════════╗"
    echo "║  Fluxibri Node Bootstrap v${SCRIPT_VERSION}                     ║"
    echo "╚════════════════════════════════════════════════════════════════╝"
    echo ""
    echo "Cluster: $CLUSTER_NAME"
    echo "Control Plane: $CONTROL_PLANE"
    echo "Registry: $REGISTRY_URL"
    echo "Node: ${NODE_NAME:-$(hostname)} (${NODE_IP:-local})"
    echo ""
    
    if [[ $EUID -ne 0 ]]; then
        log_error "This script must be run as root (use sudo)"
        exit 1
    fi
    
    setup_users
    install_baseline_packages
    setup_k3s_registry
    install_monitoring
    security_hardening
    validate_setup
    
    echo ""
    echo "╔════════════════════════════════════════════════════════════════╗"
    echo "║  ✅ Node Bootstrap Complete                                    ║"
    echo "╚════════════════════════════════════════════════════════════════╝"
    echo ""
    echo "Next steps:"
    echo "  1. Join node to K3s cluster (if not already joined):"
    echo "     curl -sfL https://get.k3s.io | K3S_URL=https://${CONTROL_PLANE}:6443 \\"
    echo "       K3S_TOKEN=\$(ssh codeai@${CONTROL_PLANE} sudo cat /var/lib/rancher/k3s/server/node-token) \\"
    echo "       sh -s - agent"
    echo ""
    echo "  2. Verify node joined:"
    echo "     kubectl get nodes"
    echo ""
    echo "  3. Run cluster audit:"
    echo "     bash scripts/audit-cluster-consistency.sh"
    echo ""
}

# Execute
main "$@"
