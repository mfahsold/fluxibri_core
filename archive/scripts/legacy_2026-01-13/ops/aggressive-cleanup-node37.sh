#!/bin/bash
#
# Aggressive Disk Cleanup - Node 192.168.1.37
# CRITICAL: 95% full (417G/466G used)
#
# Major Space Wasters Found:
#   - /var/lib/docker: 131GB (Docker running parallel to K3s)
#   - /var/lib/kubelet: 62GB
#   - /var/lib/rancher: 12GB
#   - /var/lib/exo-models: 8.3GB
#

set -euo pipefail

NODE_IP="192.168.1.37"
NODE_USER="codeai"

echo "╔═══════════════════════════════════════════════════════════╗"
echo "║  AGGRESSIVE CLEANUP: ${NODE_IP}"
echo "║  Current: 95% full (417G/466G)"
echo "║  Target: Free 100-150GB"
echo "╚═══════════════════════════════════════════════════════════╝"
echo

# Check initial disk usage
echo "[INFO] Initial disk usage:"
ssh ${NODE_USER}@${NODE_IP} "df -h / | tail -1"
echo

# ============================================================================
# PHASE 1: Docker Cleanup (Potential 100GB+ savings)
# ============================================================================

echo "[PHASE 1] Docker Cleanup"
echo "────────────────────────────────────────────────────────────"

# Stop all docker containers
echo "[ACTION] Stopping Docker containers..."
ssh ${NODE_USER}@${NODE_IP} "sudo docker stop \$(sudo docker ps -aq) 2>/dev/null || true"

# Remove all docker containers
echo "[ACTION] Removing Docker containers..."
ssh ${NODE_USER}@${NODE_IP} "sudo docker rm \$(sudo docker ps -aq) 2>/dev/null || true"

# Remove all docker images
echo "[ACTION] Removing Docker images..."
ssh ${NODE_USER}@${NODE_IP} "sudo docker rmi \$(sudo docker images -q) 2>/dev/null || true"

# Prune docker system
echo "[ACTION] Pruning Docker system..."
ssh ${NODE_USER}@${NODE_IP} "sudo docker system prune -a -f --volumes 2>/dev/null || true"

# Clean docker build cache
echo "[ACTION] Cleaning Docker build cache..."
ssh ${NODE_USER}@${NODE_IP} "sudo docker builder prune -a -f 2>/dev/null || true"

echo "[✓] Docker cleanup complete"
echo

# ============================================================================
# PHASE 2: containerd/K3s Cleanup
# ============================================================================

echo "[PHASE 2] containerd/K3s Cleanup"
echo "────────────────────────────────────────────────────────────"

# Prune unused containerd images
echo "[ACTION] Pruning containerd images..."
ssh ${NODE_USER}@${NODE_IP} "sudo crictl rmi --prune 2>/dev/null || true"

# Remove dangling images
echo "[ACTION] Removing dangling images..."
ssh ${NODE_USER}@${NODE_IP} "sudo crictl rmi \$(sudo crictl images -q --filter 'dangling=true') 2>/dev/null || true"

echo "[✓] containerd cleanup complete"
echo

# ============================================================================
# PHASE 3: System Cleanup
# ============================================================================

echo "[PHASE 3] System Cleanup"
echo "────────────────────────────────────────────────────────────"

# Clean journals
echo "[ACTION] Cleaning journals (keep 7 days)..."
ssh ${NODE_USER}@${NODE_IP} "sudo journalctl --vacuum-time=7d"

# Clean apt cache
echo "[ACTION] Cleaning apt cache..."
ssh ${NODE_USER}@${NODE_IP} "sudo apt-get clean && sudo apt-get autoclean"

# Clean tmp
echo "[ACTION] Cleaning /tmp..."
ssh ${NODE_USER}@${NODE_IP} "sudo find /tmp -type f -atime +7 -delete 2>/dev/null || true"

# Clean old kernels
echo "[ACTION] Removing old kernels..."
ssh ${NODE_USER}@${NODE_IP} "sudo apt-get autoremove --purge -y 2>/dev/null || true"

echo "[✓] System cleanup complete"
echo

# ============================================================================
# FINAL REPORT
# ============================================================================

echo "╔═══════════════════════════════════════════════════════════╗"
echo "║  CLEANUP COMPLETE"
echo "╚═══════════════════════════════════════════════════════════╝"
echo

echo "[INFO] Final disk usage:"
ssh ${NODE_USER}@${NODE_IP} "df -h / | tail -1"
echo

echo "[INFO] Space breakdown:"
ssh ${NODE_USER}@${NODE_IP} "sudo du -h --max-depth=1 /var/lib 2>/dev/null | sort -rh | head -10"
echo

echo "[SUCCESS] Cleanup complete!"
echo "[RECOMMENDATION] Consider stopping Docker service permanently:"
echo "  ssh ${NODE_USER}@${NODE_IP} 'sudo systemctl stop docker && sudo systemctl disable docker'"
