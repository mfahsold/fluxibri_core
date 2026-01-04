#!/bin/bash
# Join a new node to Fluxibri K3s cluster
# Usage: ./join_node_to_cluster.sh <node_hostname> <node_ip>

set -euo pipefail

# Configuration
CONTROL_PLANE="192.168.1.12"
CONTROL_USER="codeai"
K3S_VERSION="v1.33.6+k3s1"

NODE_HOSTNAME="${1:-}"
NODE_IP="${2:-}"

if [[ -z "$NODE_HOSTNAME" || -z "$NODE_IP" ]]; then
    echo "Usage: $0 <node_hostname> <node_ip>"
    echo "Example: $0 thinkpad-t14s 192.168.1.237"
    exit 1
fi

echo "=== Fluxibri Node Join Script ==="
echo "Control Plane: $CONTROL_PLANE"
echo "New Node: $NODE_HOSTNAME ($NODE_IP)"
echo ""

# Step 1: Get join token (try multiple methods)
echo "[1/5] Fetching K3s join token..."
K3S_TOKEN=""

# Method 1: Direct file read (preferred)
if K3S_TOKEN=$(ssh "$CONTROL_USER@$CONTROL_PLANE" 'sudo cat /var/lib/rancher/k3s/server/node-token 2>/dev/null' 2>/dev/null); then
    echo "✓ Token retrieved from file"
elif K3S_TOKEN=$(ssh "$CONTROL_USER@$CONTROL_PLANE" 'sudo grep "node-token" /etc/rancher/k3s/config.yaml 2>/dev/null | cut -d: -f2 | tr -d " "' 2>/dev/null); then
    echo "✓ Token retrieved from config.yaml"
else
    echo "✗ Failed to retrieve token - filesystem may have issues"
    echo "  Attempting manual token generation..."
    
    # Generate a new token as fallback
    K3S_TOKEN=$(ssh "$CONTROL_USER@$CONTROL_PLANE" 'sudo k3s token create --ttl=24h 2>&1' | tail -1)
    
    if [[ -n "$K3S_TOKEN" && ! "$K3S_TOKEN" =~ "error" ]]; then
        echo "✓ Generated new temporary token (24h TTL)"
    else
        echo "✗ Failed to generate token. Manual intervention required."
        echo ""
        echo "On control plane ($CONTROL_PLANE), run:"
        echo "  sudo k3s token create --ttl=24h"
        exit 1
    fi
fi

if [[ -z "$K3S_TOKEN" ]]; then
    echo "✗ Token is empty. Aborting."
    exit 1
fi

TOKEN_PREVIEW="${K3S_TOKEN:0:20}...${K3S_TOKEN: -10}"
echo "Token: $TOKEN_PREVIEW"
echo ""

# Step 2: Generate installation commands for the new node
echo "[2/5] Generating installation commands..."

cat > "/tmp/k3s_join_${NODE_HOSTNAME}.sh" <<EOF
#!/bin/bash
# K3s Agent installation for $NODE_HOSTNAME
# Generated: $(date)
# Execute this script ON THE NEW NODE ($NODE_IP)

set -euo pipefail

echo "=== K3s Agent Installation ==="
echo "Node: $NODE_HOSTNAME"
echo "IP: $NODE_IP"
echo "Control Plane: https://$CONTROL_PLANE:6443"
echo ""

# Install K3s agent
curl -sfL https://get.k3s.io | \\
  K3S_URL="https://$CONTROL_PLANE:6443" \\
  K3S_TOKEN="$K3S_TOKEN" \\
  INSTALL_K3S_VERSION="$K3S_VERSION" \\
  K3S_NODE_NAME="$NODE_HOSTNAME" \\
  sh -s - agent \\
    --node-ip="$NODE_IP" \\
    --node-label="kubernetes.io/role=worker" \\
    --node-label="node.fluxibri.io/tier=compute"

echo ""
echo "=== Installation Complete ==="
echo "Verify with: sudo systemctl status k3s-agent"
echo "Check logs: sudo journalctl -u k3s-agent -f"
EOF

chmod +x "/tmp/k3s_join_${NODE_HOSTNAME}.sh"
echo "✓ Installation script created: /tmp/k3s_join_${NODE_HOSTNAME}.sh"
echo ""

# Step 3: Display manual execution instructions
echo "[3/5] Manual Execution Required"
echo "════════════════════════════════════════════════════════════"
echo ""
echo "COPY AND EXECUTE THIS COMMAND ON NODE $NODE_IP:"
echo ""
echo "curl -sfL https://get.k3s.io | \\"
echo "  K3S_URL=\"https://$CONTROL_PLANE:6443\" \\"
echo "  K3S_TOKEN=\"$K3S_TOKEN\" \\"
echo "  INSTALL_K3S_VERSION=\"$K3S_VERSION\" \\"
echo "  K3S_NODE_NAME=\"$NODE_HOSTNAME\" \\"
echo "  sh -s - agent \\"
echo "    --node-ip=\"$NODE_IP\" \\"
echo "    --node-label=\"kubernetes.io/role=worker\" \\"
echo "    --node-label=\"node.fluxibri.io/tier=compute\""
echo ""
echo "════════════════════════════════════════════════════════════"
echo ""
echo "Or copy the script to the node:"
echo "  scp /tmp/k3s_join_${NODE_HOSTNAME}.sh $CONTROL_USER@$NODE_IP:/tmp/"
echo "  ssh $CONTROL_USER@$NODE_IP 'sudo bash /tmp/k3s_join_${NODE_HOSTNAME}.sh'"
echo ""

# Step 4: Wait for user confirmation
read -p "[4/5] Press ENTER after running the command on $NODE_IP..."

# Step 5: Verify node joined
echo "[5/5] Verifying node registration..."
sleep 3

if kubectl get node "$NODE_HOSTNAME" &>/dev/null; then
    echo "✓ Node $NODE_HOSTNAME successfully joined!"
    kubectl get node "$NODE_HOSTNAME" -o wide
else
    echo "✗ Node not found in cluster yet. Check installation logs on $NODE_IP:"
    echo "  ssh $CONTROL_USER@$NODE_IP 'sudo journalctl -u k3s-agent -n 50'"
fi

echo ""
echo "=== Node Join Complete ==="
