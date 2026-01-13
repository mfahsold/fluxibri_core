#!/bin/bash
# Storage Tiering Setup for K3s Nodes
# Move I/O-heavy workloads (logs, tmp) to SSD
# Keep OS+K3s on SD card (fast boot, small)

set -euo pipefail

# Configuration by node
declare -A NODES=(
    [codeaijetson-desktop]="codeaijetson:nvme0n1"
    [raspillm8850]="codeai:sda"
    [codeai-esprimo-q958]="codeai:sda"
)

# I/O-critical paths to move to SSD
PATHS_TO_MOVE=(
    "/var/log"
    "/tmp"
    "/var/lib/rancher/k3s/agent/containerd"
    "/var/lib/kubelet/pods"
)

echo "=== Storage Tiering Setup ==="
echo "Target: Move /var/log, /tmp, containerd cache to SSD"
echo ""

for node_name in "${!NODES[@]}"; do
    IFS=':' read -r user ssd_dev <<< "${NODES[$node_name]}"
    
    echo ">>> Node: $node_name (user: $user, SSD: $ssd_dev)"
    
    # Check if SSD is available
    device=$(ssh $user@$node_name "lsblk -nd -o NAME | grep $ssd_dev" 2>/dev/null || echo "")
    
    if [ -z "$device" ]; then
        echo "  ❌ SSD $ssd_dev not found"
        continue
    fi
    
    echo "  ✅ SSD detected: $device"
    
    # Check if already partitioned
    part_table=$(ssh $user@$node_name "sudo parted -l $ssd_dev 2>/dev/null | grep 'Partition Table' || echo ''" 2>/dev/null)
    
    if [ -z "$part_table" ]; then
        echo "  📋 Setting up SSD partitions..."
        
        # Create partition table and partition
        ssh $user@$node_name <<EOF
sudo parted -s $ssd_dev mklabel gpt
sudo parted -s $ssd_dev mkpart primary ext4 1MiB 100%
sudo mkfs.ext4 -F ${ssd_dev}p1
echo "Partitions created"
EOF
        
    else
        echo "  ✅ SSD already partitioned"
    fi
    
    # Stop K3s
    echo "  🛑 Stopping K3s..."
    ssh $user@$node_name "sudo systemctl stop k3s 2>/dev/null || true"
    sleep 2
    
    # Mount SSD and migrate data
    for path in "${PATHS_TO_MOVE[@]}"; do
        echo "  🔄 Setting up $path on SSD..."
        
        ssh $user@$node_name <<EOF
# Create mount point on SSD
sudo mkdir -p /mnt/ssd-io
sudo mount ${ssd_dev}p1 /mnt/ssd-io

# Backup existing data
if [ -d "$path" ]; then
    sudo mkdir -p /mnt/ssd-io/data
    sudo mv $path /mnt/ssd-io/data/ || true
fi

# Create empty dir and bind mount
sudo mkdir -p $path
sudo mount --bind /mnt/ssd-io/data$(echo $path | sed 's|/||g') $path || true

# Add to fstab for persistence
echo "/mnt/ssd-io/data$(echo $path | sed 's|/||g') $path none bind,defaults 0 0" | sudo tee -a /etc/fstab > /dev/null
EOF
    done
    
    # Start K3s
    echo "  ✅ Restarting K3s..."
    ssh $user@$node_name "sudo systemctl start k3s"
    sleep 5
    
    echo "  ✅ Setup complete for $node_name"
    echo ""
done

echo "=== Verification ==="
for node_name in "${!NODES[@]}"; do
    IFS=':' read -r user ssd_dev <<< "${NODES[$node_name]}"
    echo ">>> $node_name:"
    ssh $user@$node_name "df -h / /tmp /var/log 2>/dev/null | grep -E '^Filesystem|^/'" || true
    echo ""
done
