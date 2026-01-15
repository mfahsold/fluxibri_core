#!/bin/bash
set -e

# Configuration
REGISTRIES_FILE="deploy/k3s/core/system/registries.yaml"
SSH_OPTS="-o StrictHostKeyChecking=no -o ConnectTimeout=5"

# Node Definitions: "IP|USER|ROLE"
# Role: server (k3s) or agent (k3s-agent)
#
# IMPORTANT: Replace placeholder IPs with your actual cluster node IPs
# <CONTROL_PLANE_IP> - Control plane node (e.g., 192.168.1.12)
# <CLUSTER_NODE_IP>  - Worker node IPs in your cluster
#
# Example configuration (customize for your environment):
NODES=(
    "<CONTROL_PLANE_IP>|<user>|server"     # Control Plane node
    "<CLUSTER_NODE_IP>|<user>|agent"       # GPU worker (e.g., Jetson)
    "<NFS_SERVER_IP>|<user>|agent"         # NFS/Storage server
    "<CLUSTER_NODE_IP>|<user>|agent"       # Worker node
    "<CLUSTER_NODE_IP>|<user>|agent"       # Worker node
    "<CLUSTER_NODE_IP>|<user>|agent"       # Worker node
    "<CLUSTER_NODE_IP>|<user>|agent"       # Worker node
    "<CLUSTER_NODE_IP>|<user>|agent"       # Worker node
)

# Relative path adjustment if running from root
if [ ! -f "$REGISTRIES_FILE" ]; then
    # Try looking relative to script location if we are not in root
    SCRIPT_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"
    ROOT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
    REGISTRIES_FILE="$ROOT_DIR/deploy/k3s/core/system/registries.yaml"
fi

echo "🚀 Starting registry configuration rollout..."
echo "📂 Source file: $REGISTRIES_FILE"

if [ ! -f "$REGISTRIES_FILE" ]; then
    echo "❌ Error: Registry file not found at $REGISTRIES_FILE"
    exit 1
fi

for node in "${NODES[@]}"; do
    IFS='|' read -r IP USER ROLE <<< "$node"
    
    SERVICE_NAME="k3s-agent"
    if [ "$ROLE" == "server" ]; then
        SERVICE_NAME="k3s"
    fi

    echo "---------------------------------------------------"
    echo "🖥️  Processing Node: $IP ($USER)"
    
    # 1. Copy File
    echo "   📤 Copying registries.yaml..."
    if scp $SSH_OPTS "$REGISTRIES_FILE" "${USER}@${IP}:/tmp/registries.yaml"; then
        # 2. Move to destination and set permissions (requires sudo)
        echo "   🔒 Installing to /etc/rancher/k3s/registries.yaml..."
        ssh $SSH_OPTS "${USER}@${IP}" "sudo mkdir -p /etc/rancher/k3s && sudo mv /tmp/registries.yaml /etc/rancher/k3s/registries.yaml && sudo chown root:root /etc/rancher/k3s/registries.yaml && sudo chmod 0600 /etc/rancher/k3s/registries.yaml"
        
        # 3. Restart Service
        echo "   🔄 Restarting ${SERVICE_NAME}..."
        ssh $SSH_OPTS "${USER}@${IP}" "sudo systemctl restart ${SERVICE_NAME}"
        
        echo "   ✅ Success!"
    else
        echo "   ❌ Failed to connect or copy to $IP"
    fi
done

echo "---------------------------------------------------"
echo "🎉 Rollout complete!"
