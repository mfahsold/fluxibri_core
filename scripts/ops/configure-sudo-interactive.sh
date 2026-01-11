#!/bin/bash
# Interactive script to configure passwordless sudo on nodes that need it

set -euo pipefail

# Node that still needs passwordless sudo
NODE="codeai@192.168.1.240"
USERNAME="codeai"

echo "════════════════════════════════════════════════════════"
echo "Interactive passwordless sudo setup for $NODE"
echo "════════════════════════════════════════════════════════"
echo ""
echo "This will configure passwordless sudo for $USERNAME on $NODE"
echo "You'll need to enter the sudo password when prompted."
echo ""

# Configure passwordless sudo interactively
echo "Configuring passwordless sudo on $NODE..."
ssh -t "$NODE" "sudo sh -c \"echo '$USERNAME ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/$USERNAME\""

echo ""
echo "Verifying configuration..."
if ssh "$NODE" "sudo -n true" 2>/dev/null; then
    echo "✅ Passwordless sudo successfully configured on $NODE"
else
    echo "❌ Passwordless sudo verification failed on $NODE"
    exit 1
fi

echo ""
echo "🎉 All cluster nodes now have passwordless sudo configured!"