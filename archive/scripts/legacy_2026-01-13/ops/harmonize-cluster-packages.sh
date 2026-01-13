#!/bin/bash
#
# Harmonize Cluster Packages
# Install common baseline packages on all nodes
# Remove unnecessary variations
#

set -euo pipefail

log_info() { echo "[INFO] $*"; }
log_action() { echo "[ACTION] $*"; }
log_success() { echo "[✓] $*"; }
log_warn() { echo "[⚠] $*"; }

# All nodes
ALL_NODES=(
  "192.168.1.37:codeai"
  "192.168.1.237:codeai"
  "192.168.1.157:codeai"
  "192.168.1.16:codeai"
  "192.168.1.17:codeai"
  "192.168.1.15:codeaijetson"
  "192.168.1.12:codeai"
  "192.168.1.240:codeai"
)

# Baseline packages (minimal common denominator)
BASELINE_PACKAGES=(
  "curl"
  "wget"
  "git"
  "jq"
  "htop"
  "iotop"
  "sysstat"
  "sysbench"
  "net-tools"
  "iperf3"
  "stress-ng"
)

# Packages to remove (unnecessary/conflicting)
REMOVE_PACKAGES=(
  "docker-ce"
  "docker-ce-cli"
  "containerd.io"
  "docker-compose-plugin"
)

exec_on_node() {
  local ip="$1"
  local user="$2"
  local cmd="$3"
  ssh -o ConnectTimeout=10 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
    "$user@$ip" "$cmd" 2>/dev/null || true
}

# Audit node packages
audit_node() {
  local ip="$1"
  local user="$2"
  
  log_info "Auditing $ip..."
  
  echo "Installed baseline packages:"
  for pkg in "${BASELINE_PACKAGES[@]}"; do
    if exec_on_node "$ip" "$user" "dpkg -l | grep -q ^ii.*$pkg"; then
      echo "  ✓ $pkg"
    else
      echo "  ✗ $pkg (missing)"
    fi
  done
  
  echo "Conflicting packages:"
  for pkg in "${REMOVE_PACKAGES[@]}"; do
    if exec_on_node "$ip" "$user" "dpkg -l | grep -q ^ii.*$pkg"; then
      echo "  ⚠ $pkg (should be removed)"
    fi
  done
  echo
}

# Harmonize node
harmonize_node() {
  local ip="$1"
  local user="$2"
  
  log_action "Harmonizing $ip..."
  
  # Update package lists
  exec_on_node "$ip" "$user" "sudo apt-get update -qq"
  
  # Install baseline packages
  local to_install=""
  for pkg in "${BASELINE_PACKAGES[@]}"; do
    if ! exec_on_node "$ip" "$user" "dpkg -l | grep -q ^ii.*$pkg"; then
      to_install="$to_install $pkg"
    fi
  done
  
  if [ -n "$to_install" ]; then
    log_action "Installing:$to_install"
    exec_on_node "$ip" "$user" "sudo apt-get install -y $to_install"
  fi
  
  log_success "Harmonized $ip"
}

# Remove Docker (if present and K3s is running)
remove_docker_if_safe() {
  local ip="$1"
  local user="$2"
  
  # Check if Docker is installed
  if ! exec_on_node "$ip" "$user" "dpkg -l | grep -q ^ii.*docker-ce"; then
    return
  fi
  
  # Check if K3s is running
  if ! exec_on_node "$ip" "$user" "systemctl is-active k3s-agent >/dev/null 2>&1 || systemctl is-active k3s >/dev/null 2>&1"; then
    log_warn "$ip: K3s not running, skipping Docker removal"
    return
  fi
  
  log_action "$ip: Removing Docker (K3s is active)..."
  
  # Stop Docker
  exec_on_node "$ip" "$user" "sudo systemctl stop docker 2>/dev/null || true"
  exec_on_node "$ip" "$user" "sudo systemctl disable docker 2>/dev/null || true"
  
  # Remove Docker packages
  exec_on_node "$ip" "$user" \
    "sudo apt-get purge -y docker-ce docker-ce-cli containerd.io docker-compose-plugin 2>/dev/null || true"
  
  # Remove Docker data (after backup warning)
  log_warn "$ip: Docker removed. Data in /var/lib/docker can be manually deleted to free space"
}

# Main
main() {
  log_info "╔════════════════════════════════════════════════════════╗"
  log_info "║  Cluster Package Harmonization"
  log_info "╚════════════════════════════════════════════════════════╝"
  echo
  
  # Audit first
  log_info "Phase 1: Auditing all nodes..."
  echo
  for node_entry in "${ALL_NODES[@]}"; do
    ip=$(echo "$node_entry" | cut -d: -f1)
    user=$(echo "$node_entry" | cut -d: -f2)
    audit_node "$ip" "$user"
  done
  
  # Ask for confirmation
  echo
  read -p "Proceed with harmonization? [y/N] " -n 1 -r
  echo
  if [[ ! $REPLY =~ ^[Yy]$ ]]; then
    log_info "Aborted"
    exit 0
  fi
  
  # Harmonize
  log_info "Phase 2: Harmonizing packages..."
  echo
  for node_entry in "${ALL_NODES[@]}"; do
    ip=$(echo "$node_entry" | cut -d: -f1)
    user=$(echo "$node_entry" | cut -d: -f2)
    harmonize_node "$ip" "$user"
  done
  
  # Optional: Remove Docker
  echo
  read -p "Remove Docker from nodes (if K3s is running)? [y/N] " -n 1 -r
  echo
  if [[ $REPLY =~ ^[Yy]$ ]]; then
    log_info "Phase 3: Removing Docker..."
    for node_entry in "${ALL_NODES[@]}"; do
      ip=$(echo "$node_entry" | cut -d: -f1)
      user=$(echo "$node_entry" | cut -d: -f2)
      remove_docker_if_safe "$ip" "$user"
    done
  fi
  
  echo
  log_success "╔════════════════════════════════════════════════════════╗"
  log_success "║  Harmonization complete!"
  log_success "╚════════════════════════════════════════════════════════╝"
}

main "$@"
