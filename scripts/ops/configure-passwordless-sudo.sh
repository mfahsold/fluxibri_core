#!/bin/bash
# Configure passwordless sudo on cluster nodes that need it

set -euo pipefail

# Nodes that need passwordless sudo configured
NODES_NEEDING_SUDO=(
    "codeai@192.168.1.240"
    "codeaijetson@192.168.1.15"
)

echo "════════════════════════════════════════════════════════"
echo "Configuring passwordless sudo on cluster nodes"
echo "════════════════════════════════════════════════════════"
echo ""

for node in "${NODES_NEEDING_SUDO[@]}"; do
    echo "Configuring: $node"

    # Extract username from node string
    username=$(echo "$node" | cut -d'@' -f1)

    # Configure passwordless sudo
    if ssh "$node" "echo '$username ALL=(ALL) NOPASSWD:ALL' | sudo tee /etc/sudoers.d/$username > /dev/null"; then
        echo "  ✅ Passwordless sudo configured for $username on $node"
    else
        echo "  ❌ Failed to configure passwordless sudo on $node"
    fi
    echo ""
done

echo "════════════════════════════════════════════════════════"
echo "Verification"
echo "════════════════════════════════════════════════════════"
echo ""

for node in "${NODES_NEEDING_SUDO[@]}"; do
    if ssh "$node" "sudo -n true" 2>/dev/null; then
        echo "  ✅ $node - passwordless sudo working"
    else
        echo "  ❌ $node - passwordless sudo not working"
    fi
done

echo ""
echo "✅ Passwordless sudo configuration complete!"