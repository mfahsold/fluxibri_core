#!/bin/bash
#
# Deep Cleanup Scan - Find ALL orphaned files and waste
# Scans: /var/lib, /var/cache, /var/log, /tmp, /home, /opt
#

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Define logging functions
log_info() { echo "[INFO] $*"; }
log_action() { echo "[ACTION] $*"; }
log_success() { echo "[✓] $*"; }
log_warn() { echo "[⚠] $*"; }
log_critical() { echo "[🔴 CRITICAL] $*"; }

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

# Execute on node
exec_on_node() {
  local ip="$1"
  local user="$2"
  local cmd="$3"
  ssh -o ConnectTimeout=10 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
    "$user@$ip" "$cmd" 2>/dev/null || true
}

# Deep scan node
deep_scan_node() {
  local ip="$1"
  local user="$2"
  
  echo
  log_info "═══════════════════════════════════════════════════════"
  log_info "  Deep Scan: $ip ($user)"
  log_info "═══════════════════════════════════════════════════════"
  
  # Disk usage overview
  log_action "Disk usage overview..."
  exec_on_node "$ip" "$user" "df -h / | tail -1"
  echo
  
  # Find large directories (>1GB)
  log_action "Large directories (>1GB)..."
  exec_on_node "$ip" "$user" \
    "sudo find /var/lib /var/cache /var/log /opt /home -mindepth 1 -maxdepth 3 -type d -exec du -sh {} + 2>/dev/null | grep -E '^[0-9.]+G' | sort -rh | head -20"
  echo
  
  # Find orphaned Docker data
  log_action "Checking for orphaned Docker data..."
  exec_on_node "$ip" "$user" \
    "sudo du -sh /var/lib/docker 2>/dev/null || echo 'No Docker found'"
  echo
  
  # Find old log files (>30 days)
  log_action "Old log files (>30 days, >100MB)..."
  exec_on_node "$ip" "$user" \
    "sudo find /var/log -type f -mtime +30 -size +100M -exec ls -lh {} \; 2>/dev/null | head -10"
  echo
  
  # Find large temp files
  log_action "Large temp files (>100MB)..."
  exec_on_node "$ip" "$user" \
    "sudo find /tmp /var/tmp -type f -size +100M -exec ls -lh {} \; 2>/dev/null | head -10"
  echo
  
  # Find old containerd snapshots
  log_action "Containerd snapshots..."
  exec_on_node "$ip" "$user" \
    "sudo du -sh /var/lib/rancher/k3s/agent/containerd/io.containerd.snapshotter.v1.overlayfs/snapshots 2>/dev/null || echo 'Not found'"
  echo
  
  # Find old kernels
  log_action "Old kernels..."
  exec_on_node "$ip" "$user" \
    "dpkg -l | grep -E 'linux-image|linux-headers' | grep -v \$(uname -r | cut -d'-' -f1-2) | awk '{print \$2}' | head -10"
  echo
  
  # Find package cache
  log_action "Package manager cache..."
  exec_on_node "$ip" "$user" \
    "sudo du -sh /var/cache/apt/archives 2>/dev/null || echo '0'"
  echo
  
  # Find journal size
  log_action "Journal size..."
  exec_on_node "$ip" "$user" \
    "sudo journalctl --disk-usage 2>/dev/null || echo 'Not using systemd'"
  echo
  
  # Find snap cache
  log_action "Snap cache..."
  exec_on_node "$ip" "$user" \
    "sudo du -sh /var/lib/snapd/snaps 2>/dev/null || echo 'No snaps'"
  echo
  
  # Find old model files
  log_action "Model files..."
  exec_on_node "$ip" "$user" \
    "sudo find /var/lib -name '*.gguf' -o -name '*.bin' -o -name '*.safetensors' 2>/dev/null | xargs -r du -sh | sort -rh | head -10"
  echo
  
  # Find duplicate files (by size)
  log_action "Potential duplicate large files (>500MB, same size)..."
  exec_on_node "$ip" "$user" \
    "sudo find /var/lib /opt -type f -size +500M -exec ls -lh {} \; 2>/dev/null | awk '{print \$5}' | sort | uniq -d | wc -l"
  echo
}

# Main
main() {
  log_info "╔════════════════════════════════════════════════════════╗"
  log_info "║  Deep Cleanup Scan - Orphaned Files & Waste"
  log_info "╚════════════════════════════════════════════════════════╝"
  echo
  
  for node_entry in "${ALL_NODES[@]}"; do
    ip=$(echo "$node_entry" | cut -d: -f1)
    user=$(echo "$node_entry" | cut -d: -f2)
    deep_scan_node "$ip" "$user"
  done
  
  echo
  log_success "╔════════════════════════════════════════════════════════╗"
  log_success "║  Deep scan complete!"
  log_success "╚════════════════════════════════════════════════════════╝"
}

main "$@"
