#!/bin/bash
# Emergency Disk Cleanup Script for Full Nodes
# Auto-cleans containerd cache, logs, and temporary files

set -euo pipefail

DISK_THRESHOLD=90  # Trigger cleanup if disk usage > 90%

echo "=== Emergency Disk Cleanup ==="
echo ""

# Function to cleanup a node
cleanup_node() {
    local node=$1
    local user=$2
    
    echo ">>> Checking node: $node"
    
    # Get current disk usage
    disk_usage=$(ssh ${user}@${node} "df / | tail -1 | awk '{print \$5}' | sed 's/%//'" 2>/dev/null || echo "100")
    
    if [ "$disk_usage" -ge "$DISK_THRESHOLD" ]; then
        echo "⚠️  Disk usage: ${disk_usage}% (threshold: ${DISK_THRESHOLD}%)"
        echo "🧹 Starting cleanup..."
        
        # 1. Clean container images (unused/dangling)
        ssh ${user}@${node} "sudo crictl rmi --prune 2>/dev/null || true"
        
        # 2. Clean journald logs (keep 3 days)
        ssh ${user}@${node} "sudo journalctl --vacuum-time=3d 2>/dev/null || true"
        
        # 3. Clean kubernetes logs
        ssh ${user}@${node} "sudo find /var/log/pods -type f -mtime +7 -delete 2>/dev/null || true"
        
        # 4. Clean temp files
        ssh ${user}@${node} "sudo find /tmp -type f -atime +1 -delete 2>/dev/null || true"
        
        # 5. Clean apt cache
        ssh ${user}@${node} "sudo apt-get clean 2>/dev/null || true"
        
        # Check new disk usage
        new_usage=$(ssh ${user}@${node} "df / | tail -1 | awk '{print \$5}' | sed 's/%//'" 2>/dev/null || echo "100")
        freed=$((disk_usage - new_usage))
        
        echo "✅ Cleanup complete: ${disk_usage}% → ${new_usage}% (freed: ${freed}%)"
    else
        echo "✅ Disk OK: ${disk_usage}%"
    fi
    echo ""
}

# Cleanup all nodes (adjust user/host as needed)
cleanup_node "codeaijetson-desktop" "codeaijetson"
cleanup_node "raspillm8850" "codeai"
cleanup_node "codeai-esprimo-q958" "codeai"
cleanup_node "pi-worker-1" "codeai"

echo "=== Cleanup Summary ==="
kubectl get nodes -o custom-columns=NAME:.metadata.name,DISK:.status.allocatable.ephemeral-storage,TAINTS:.spec.taints

echo ""
echo "💡 If disk-pressure taints persist, wait 1-2 minutes for kubelet to update."
