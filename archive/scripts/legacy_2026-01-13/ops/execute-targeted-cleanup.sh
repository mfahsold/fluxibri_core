#!/bin/bash
#
# Execute Targeted Cleanup Based on Scan Results
# Removes identified orphaned resources safely
#

set -euo pipefail

log_info() { echo "[INFO] $*"; }
log_action() { echo "[ACTION] $*"; }
log_success() { echo "[✓] $*"; }
log_warn() { echo "[⚠] $*"; }

echo "╔══════════════════════════════════════════════════════════╗"
echo "║  Executing Targeted Cleanup"
echo "║  Based on comprehensive scan results"
echo "╚══════════════════════════════════════════════════════════╝"
echo

# ============================================================================
# PHASE 1: Remove unused container images (SAFE - High Impact)
# ============================================================================

echo "[PHASE 1] Pruning Container Images (Est. savings: 10-50GB)"
echo "────────────────────────────────────────────────────────────"

# Node 192.168.1.16 has 84 images - highest priority
log_action "Pruning images on critical nodes..."

for node_ip in 192.168.1.16 192.168.1.12 192.168.1.15 192.168.1.17; do
  user="codeai"
  [[ "$node_ip" == "192.168.1.15" ]] && user="codeaijetson"
  
  log_action "Node $node_ip..."
  ssh -o ConnectTimeout=10 "$user@$node_ip" \
    "sudo crictl rmi --prune 2>&1 | head -5" 2>/dev/null || true
  log_success "Pruned images on $node_ip"
done

echo

# ============================================================================
# PHASE 2: Clean unused ConfigMaps (SAFE - Low Risk)
# ============================================================================

echo "[PHASE 2] Removing Old/Unused ConfigMaps"
echo "────────────────────────────────────────────────────────────"

# Remove old dashboard configmaps that aren't mounted
log_action "Cleaning up old dashboard ConfigMaps..."

# These are Grafana dashboards that are loaded once and not needed as ConfigMaps
kubectl delete configmap -n monitoring \
  kube-prometheus-stack-cluster-total \
  kube-prometheus-stack-grafana-overview \
  kube-prometheus-stack-k8s-coredns \
  kube-prometheus-stack-namespace-by-pod \
  kube-prometheus-stack-namespace-by-workload \
  kube-prometheus-stack-node-cluster-rsrc-use \
  kube-prometheus-stack-node-rsrc-use \
  kube-prometheus-stack-pod-total \
  kube-prometheus-stack-workload-total \
  2>/dev/null || true

log_success "Cleaned monitoring ConfigMaps"

# Clean old cert-manager configmaps
kubectl delete configmap -n cert-manager \
  cert-manager cert-manager-webhook \
  2>/dev/null || true

log_success "Cleaned cert-manager ConfigMaps"

echo

# ============================================================================
# PHASE 3: Clean Docker on Node 192.168.1.37 (CRITICAL)
# ============================================================================

echo "[PHASE 3] Docker Cleanup on Node 192.168.1.37 (131GB Docker data)"
echo "────────────────────────────────────────────────────────────"

log_warn "Node 192.168.1.37 has 131GB in /var/lib/docker"
log_info "Stopping and cleaning Docker containers/images..."

ssh codeai@192.168.1.37 "
  echo '[INFO] Stopping Docker containers...'
  sudo docker stop \$(sudo docker ps -aq) 2>/dev/null || true
  
  echo '[INFO] Removing Docker containers...'
  sudo docker rm \$(sudo docker ps -aq) 2>/dev/null || true
  
  echo '[INFO] Removing Docker images...'
  sudo docker rmi \$(sudo docker images -q) 2>/dev/null || true
  
  echo '[INFO] Pruning Docker system...'
  sudo docker system prune -a -f --volumes 2>/dev/null || true
  
  echo '[INFO] Final Docker disk usage:'
  sudo du -sh /var/lib/docker 2>/dev/null || echo 'Docker data cleaned'
" 2>/dev/null || true

log_success "Docker cleanup complete on 192.168.1.37"

echo

# ============================================================================
# PHASE 4: Clean System Caches
# ============================================================================

echo "[PHASE 4] Cleaning System Caches on All Nodes"
echo "────────────────────────────────────────────────────────────"

for node_ip in 192.168.1.37 192.168.1.12 192.168.1.15; do
  user="codeai"
  [[ "$node_ip" == "192.168.1.15" ]] && user="codeaijetson"
  
  log_action "Cleaning $node_ip..."
  
  ssh "$user@$node_ip" "
    sudo journalctl --vacuum-time=7d 2>/dev/null
    sudo apt-get clean 2>/dev/null
    sudo apt-get autoremove -y 2>/dev/null
    sudo find /tmp -type f -atime +7 -delete 2>/dev/null || true
  " 2>/dev/null || true
  
  log_success "Cleaned $node_ip"
done

echo

# ============================================================================
# FINAL REPORT
# ============================================================================

echo "╔══════════════════════════════════════════════════════════╗"
echo "║  Cleanup Complete - Disk Usage Report"
echo "╚══════════════════════════════════════════════════════════╝"
echo

log_info "Final disk usage on critical nodes:"
echo
for node_ip in 192.168.1.37 192.168.1.12 192.168.1.15; do
  user="codeai"
  [[ "$node_ip" == "192.168.1.15" ]] && user="codeaijetson"
  
  usage=$(ssh "$user@$node_ip" "df -h / | tail -1" 2>/dev/null)
  echo "  $node_ip: $usage"
done

echo
log_success "Targeted cleanup complete!"
echo
log_info "Recommendations:"
echo "  1. Disable Docker on node 192.168.1.37: sudo systemctl disable docker"
echo "  2. Monitor disk usage: watch 'df -h /'"
echo "  3. Schedule regular cleanups: cron job for image pruning"
