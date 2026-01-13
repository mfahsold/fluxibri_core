#!/bin/bash
# Fix registry config on node 192.168.1.240 (codeai)
# This node requires interactive sudo authentication

set -e

NODE="192.168.1.240"
USER="codeai"
REGISTRY_CONFIG="$(pwd)/deploy/k3s/core/system/registries.yaml"

echo "════════════════════════════════════════════════════════"
echo "Fix Registry Config: Node codeai (192.168.1.240)"
echo "════════════════════════════════════════════════════════"
echo ""
echo "This script will configure HTTP registry access on node $NODE"
echo "You will be prompted for SSH password and sudo password."
echo ""
read -p "Press Enter to continue or Ctrl+C to cancel..."
echo ""

# Step 1: Copy config file
echo "Step 1/3: Copying registry config..."
if scp "$REGISTRY_CONFIG" "${USER}@${NODE}:/tmp/registries.yaml"; then
    echo "  ✅ Config file copied to /tmp/registries.yaml"
else
    echo "  ❌ Failed to copy config file"
    exit 1
fi
echo ""

# Step 2: Install config (requires sudo)
echo "Step 2/3: Installing config (requires sudo password)..."
if ssh -t "${USER}@${NODE}" "sudo install -D -m 0644 /tmp/registries.yaml /etc/rancher/k3s/registries.yaml && sudo rm /tmp/registries.yaml"; then
    echo "  ✅ Config installed to /etc/rancher/k3s/registries.yaml"
else
    echo "  ❌ Failed to install config"
    exit 1
fi
echo ""

# Step 3: Restart k3s-agent
echo "Step 3/3: Restarting k3s-agent..."
if ssh -t "${USER}@${NODE}" "sudo systemctl daemon-reload && sudo systemctl restart k3s-agent"; then
    echo "  ✅ k3s-agent restarted"
else
    echo "  ❌ Failed to restart k3s-agent"
    exit 1
fi
echo ""

echo "════════════════════════════════════════════════════════"
echo "✅ Node $NODE configured successfully!"
echo "════════════════════════════════════════════════════════"
echo ""
echo "Next steps:"
echo "  1. Verify node status: kubectl get node codeai"
echo "  2. Test image pull: kubectl run test-240 --image=192.168.1.12:5000/fluxibri/mcp-filesystem:latest --restart=Never --overrides='{\"spec\":{\"nodeSelector\":{\"kubernetes.io/hostname\":\"codeai\"}}}'"
echo "  3. Check pull success: kubectl get pod test-240 -o wide"
echo "  4. Cleanup: kubectl delete pod test-240"
echo ""
