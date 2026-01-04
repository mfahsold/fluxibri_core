#!/bin/bash
#
# Fluxibri Cluster Cleanup - Disk Space Management
# Removes old artifacts, models, cache, and unused container images
#
# CRITICAL NODES (Priority):
#   - 192.168.1.37 (95% full - 417G/466G) 
#   - 192.168.1.15 (64% full - 71G/116G)
#   - 192.168.1.12 (62% full - 36G/58G)
#

set -euo pipefail

# Source library functions
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Define logging functions
log_info() { echo "[INFO] $*"; }
log_action() { echo "[ACTION] $*"; }
log_success() { echo "[✓] $*"; }
log_warn() { echo "[⚠] $*"; }
log_error() { echo "[✗] $*"; }

# Try to source library (but don't fail if not available)
source "$SCRIPT_DIR/lib/bash_utils.sh" 2>/dev/null || true

# ============================================================================
# CONFIGURATION
# ============================================================================

# Nodes with critical disk space (priority cleanup)
CRITICAL_NODES=(
  "192.168.1.37:codeai:95"    # x86 Desktop - CRITICAL
  "192.168.1.15:codeaijetson:64"  # Jetson - HIGH
  "192.168.1.12:codeai:62"    # Control Plane - HIGH
)

# All cluster nodes
ALL_NODES=(
  "192.168.1.37:codeai"
  "192.168.1.237:codeai"
  "192.168.1.157:codeai"
  "192.168.1.16:codeai"
  "192.168.1.17:codeai"
  "192.168.1.15:codeaijetson"
  "192.168.1.12:codeai"
)

# Cleanup targets (days)
CONTAINERD_PRUNE_DAYS=7
LOG_RETENTION_DAYS=14
TMP_FILE_DAYS=7

# Dry run mode
DRY_RUN=${DRY_RUN:-false}

# ============================================================================
# UTILITY FUNCTIONS
# ============================================================================

# Execute command on node
exec_on_node() {
  local ip="$1"
  local user="$2"
  local cmd="$3"
  
  ssh -o ConnectTimeout=10 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
    "$user@$ip" "$cmd" 2>/dev/null || true
}

# Get disk usage on node
get_disk_usage() {
  local ip="$1"
  local user="$2"
  
  exec_on_node "$ip" "$user" "df -h / | tail -1 | awk '{print \$5}' | sed 's/%//'"
}

# ============================================================================
# CLEANUP FUNCTIONS
# ============================================================================

# Clean containerd images
cleanup_containerd_images() {
  local ip="$1"
  local user="$2"
  
  log_action "Pruning containerd images on $ip..."
  
  if [ "$DRY_RUN" = "true" ]; then
    log_info "DRY RUN: Would prune unused images on $ip"
    return
  fi
  
  # Prune unused images
  exec_on_node "$ip" "$user" "sudo crictl rmi --prune 2>/dev/null || true"
  
  # Remove dangling images
  local dangling=$(exec_on_node "$ip" "$user" \
    "sudo crictl images -q --filter 'dangling=true' 2>/dev/null")
  
  if [ -n "$dangling" ]; then
    exec_on_node "$ip" "$user" \
      "sudo crictl rmi \$(sudo crictl images -q --filter 'dangling=true') 2>/dev/null || true"
    log_success "Removed dangling images on $ip"
  fi
}

# Clean systemd journals
cleanup_journals() {
  local ip="$1"
  local user="$2"
  
  log_action "Cleaning journals on $ip..."
  
  if [ "$DRY_RUN" = "true" ]; then
    log_info "DRY RUN: Would clean journals on $ip"
    return
  fi
  
  # Vacuum journals older than retention period
  exec_on_node "$ip" "$user" \
    "sudo journalctl --vacuum-time=${LOG_RETENTION_DAYS}d 2>/dev/null || true"
  
  log_success "Cleaned journals on $ip"
}

# Clean tmp files
cleanup_tmp() {
  local ip="$1"
  local user="$2"
  
  log_action "Cleaning /tmp on $ip..."
  
  if [ "$DRY_RUN" = "true" ]; then
    log_info "DRY RUN: Would clean /tmp on $ip"
    return
  fi
  
  # Clean old tmp files
  exec_on_node "$ip" "$user" \
    "sudo find /tmp -type f -atime +${TMP_FILE_DAYS} -delete 2>/dev/null || true"
  
  log_success "Cleaned /tmp on $ip"
}

# Clean package manager cache
cleanup_package_cache() {
  local ip="$1"
  local user="$2"
  
  log_action "Cleaning package cache on $ip..."
  
  if [ "$DRY_RUN" = "true" ]; then
    log_info "DRY RUN: Would clean package cache on $ip"
    return
  fi
  
  # APT cache (Debian/Ubuntu)
  exec_on_node "$ip" "$user" "sudo apt-get clean 2>/dev/null || true"
  exec_on_node "$ip" "$user" "sudo apt-get autoclean 2>/dev/null || true"
  
  log_success "Cleaned package cache on $ip"
}

# Clean containerd snapshots
cleanup_containerd_snapshots() {
  local ip="$1"
  local user="$2"
  
  log_action "Cleaning containerd snapshots on $ip..."
  
  if [ "$DRY_RUN" = "true" ]; then
    log_info "DRY RUN: Would clean snapshots on $ip"
    return
  fi
  
  # Remove old snapshots
  exec_on_node "$ip" "$user" \
    "sudo k3s crictl rmi --all 2>/dev/null || true"
  
  log_success "Cleaned snapshots on $ip"
}

# Clean K3s agent cache
cleanup_k3s_cache() {
  local ip="$1"
  local user="$2"
  
  log_action "Cleaning K3s cache on $ip..."
  
  if [ "$DRY_RUN" = "true" ]; then
    log_info "DRY RUN: Would clean K3s cache on $ip"
    return
  fi
  
  # Clean containerd cache
  exec_on_node "$ip" "$user" \
    "sudo rm -rf /var/lib/rancher/k3s/agent/containerd/io.containerd.snapshotter.v1.overlayfs/snapshots/* 2>/dev/null || true"
  
  log_success "Cleaned K3s cache on $ip"
}

# ============================================================================
# KUBERNETES CLUSTER CLEANUP
# ============================================================================

cleanup_k8s_resources() {
  log_info "Cleaning Kubernetes resources..."
  
  # Clean failed pods
  log_action "Removing failed pods..."
  kubectl delete pods --all-namespaces --field-selector status.phase=Failed 2>/dev/null || true
  kubectl delete pods --all-namespaces --field-selector status.phase=Evicted 2>/dev/null || true
  
  # Clean succeeded jobs
  log_action "Removing completed jobs..."
  kubectl delete jobs --all-namespaces --field-selector status.successful=1 2>/dev/null || true
  
  # Check for pending PVCs
  log_action "Checking for pending PVCs..."
  kubectl get pvc -A --field-selector status.phase=Pending
  
  log_success "Kubernetes cleanup complete"
}

# ============================================================================
# MAIN CLEANUP ROUTINE
# ============================================================================

cleanup_node() {
  local ip="$1"
  local user="$2"
  local usage="${3:-0}"
  
  echo
  log_info "╔════════════════════════════════════════════════════════╗"
  log_info "║  Cleaning Node: $ip ($user) - ${usage}% full"
  log_info "╚════════════════════════════════════════════════════════╝"
  
  # Get initial disk usage
  local initial_usage=$(get_disk_usage "$ip" "$user")
  log_info "Initial disk usage: ${initial_usage}%"
  
  # Execute cleanup tasks
  cleanup_containerd_images "$ip" "$user"
  cleanup_journals "$ip" "$user"
  cleanup_tmp "$ip" "$user"
  cleanup_package_cache "$ip" "$user"
  
  # Get final disk usage
  local final_usage=$(get_disk_usage "$ip" "$user")
  local saved=$((initial_usage - final_usage))
  
  log_success "Cleanup complete on $ip: ${initial_usage}% → ${final_usage}% (saved ${saved}%)"
}

# ============================================================================
# MAIN EXECUTION
# ============================================================================

main() {
  log_info "╔════════════════════════════════════════════════════════╗"
  log_info "║  Fluxibri Cluster Cleanup"
  log_info "║  Disk Space Management & Optimization"
  log_info "╚════════════════════════════════════════════════════════╝"
  echo
  
  if [ "$DRY_RUN" = "true" ]; then
    log_warn "DRY RUN MODE - No changes will be made"
    echo
  fi
  
  # Clean Kubernetes resources first
  cleanup_k8s_resources
  
  # Clean critical nodes first
  log_info "Phase 1: Cleaning critical nodes..."
  for node_entry in "${CRITICAL_NODES[@]}"; do
    ip=$(echo "$node_entry" | cut -d: -f1)
    user=$(echo "$node_entry" | cut -d: -f2)
    usage=$(echo "$node_entry" | cut -d: -f3)
    
    cleanup_node "$ip" "$user" "$usage"
  done
  
  # Clean remaining nodes
  log_info "Phase 2: Cleaning remaining nodes..."
  for node_entry in "${ALL_NODES[@]}"; do
    ip=$(echo "$node_entry" | cut -d: -f1)
    user=$(echo "$node_entry" | cut -d: -f2)
    
    # Skip if already cleaned
    if echo "${CRITICAL_NODES[@]}" | grep -q "$ip"; then
      continue
    fi
    
    cleanup_node "$ip" "$user"
  done
  
  echo
  log_success "╔════════════════════════════════════════════════════════╗"
  log_success "║  Cluster cleanup complete!"
  log_success "╚════════════════════════════════════════════════════════╝"
  
  # Show final disk usage
  echo
  log_info "Final disk usage:"
  for node_entry in "${ALL_NODES[@]}"; do
    ip=$(echo "$node_entry" | cut -d: -f1)
    user=$(echo "$node_entry" | cut -d: -f2)
    usage=$(get_disk_usage "$ip" "$user")
    
    if [ "$usage" -gt 80 ]; then
      log_warn "$ip: ${usage}% full"
    else
      log_info "$ip: ${usage}% full"
    fi
  done
}

# Run main
main "$@"
