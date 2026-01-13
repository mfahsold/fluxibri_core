#!/bin/bash
# K3s Cluster Hardening & Performance Tuning
# Applied per-node for robustness and throughput

set -euo pipefail

echo "=== K3s Cluster Hardening & Performance Optimization ===" && echo ""

# Nodes to configure
NODES=(
    "codeaijetson:codeaijetson-desktop"
    "codeai:raspillm8850"
    "codeai:codeai-fluxibriserver"
    "codeai:codeai-esprimo-q958"
)

for entry in "${NODES[@]}"; do
    IFS=':' read -r user node_name <<< "$entry"
    
    echo ">>> Node: $node_name"
    
    ssh $user@$node_name <<'NODEEOF'

# 1. Kernel Tuning for I/O & Network Performance
echo "🔧 Kernel tuning..."
sudo tee /etc/sysctl.d/99-k3s-performance.conf > /dev/null <<EOF
# I/O Scheduler: Use 'deadline' for SSDs, 'noop' for best throughput
# Already optimal in modern kernels, verify:
# cat /sys/block/nvme0n1/queue/scheduler

# Network Performance
net.ipv4.tcp_max_syn_backlog = 5120
net.core.netdev_max_backlog = 5120
net.ipv4.tcp_tw_reuse = 1
net.ipv4.ip_local_port_range = 1024 65535

# Container Networking
net.ipv4.ip_forward = 1
net.ipv4.conf.all.forwarding = 1
net.ipv6.conf.all.forwarding = 1

# Memory & Swap
vm.overcommit_memory = 1
vm.max_map_count = 262144
vm.swappiness = 10

# File Descriptors
fs.file-max = 2097152
fs.inotify.max_user_watches = 524288
EOF

sudo sysctl -p /etc/sysctl.d/99-k3s-performance.conf > /dev/null

# 2. Enable Swap (for memory pressure resilience)
echo "💾 Setting up swap..."
if ! grep -q swapfile /etc/fstab; then
    # Create 2GB swap
    sudo fallocate -l 2G /swapfile 2>/dev/null || sudo dd if=/dev/zero of=/swapfile bs=1G count=2
    sudo chmod 600 /swapfile
    sudo mkswap /swapfile
    echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab > /dev/null
    sudo swapon /swapfile
    echo "✅ Swap enabled"
else
    echo "✅ Swap already configured"
fi

# 3. Log Rotation for K3s
echo "📋 Configuring log rotation..."
sudo tee /etc/logrotate.d/k3s > /dev/null <<EOF
/var/log/kubernetes/*.log {
    daily
    rotate 7
    compress
    delaycompress
    missingok
    notifempty
    create 0640 root root
}

/var/log/pods/*/*.log {
    daily
    rotate 3
    compress
    delaycompress
    missingok
    notifempty
}
EOF

# Force rotation
sudo logrotate -f /etc/logrotate.d/k3s

# 4. Resource Limits (prevent cache bloat)
echo "📊 Configuring kubelet resource limits..."
sudo mkdir -p /etc/rancher/k3s
sudo tee /etc/rancher/k3s/kubelet-config.yaml > /dev/null <<EOF
apiVersion: kubelet.config.k8s.io/v1beta1
kind: KubeletConfiguration
maxPods: 110
maxOpenFiles: 1000000
maxConnections: 1000
imageMinimumGCAge: 2m
imageGCHighThresholdPercent: 85
imageGCLowThresholdPercent: 80
eventRecordQPS: 5
kubeAPIQPS: 50
kubeAPIBurst: 100
EOF

echo "✅ Node $HOSTNAME hardened & optimized"

NODEEOF
    
    echo "  ✅ Complete"
    echo ""
done

echo "=== Verification ==="
echo "Check kernel settings applied:"
ssh codeai@raspillm8850 "sysctl net.ipv4.tcp_tw_reuse net.ipv4.ip_forward vm.swappiness"
