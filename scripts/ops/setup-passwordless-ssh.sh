#!/bin/bash
# Setup passwordless SSH between control host and all cluster nodes
# Required for automated registry config distribution and cluster management

set -euo pipefail

# All cluster nodes with their SSH users
declare -A NODES=(
    ["raspillm8850"]="codeai@192.168.1.12"
    ["codeai-fluxibriserver"]="codeai@192.168.1.16"
    ["codeaijetson-desktop"]="codeaijetson@192.168.1.15"
    ["codeai-worker-amd64"]="codeai@192.168.1.37"
    ["codeai-esprimo-q958"]="codeai@192.168.1.157"
    ["codeai-thinkpad-t14s-gen-6"]="codeai@192.168.1.237"
    ["pi-worker-1"]="codeai@192.168.1.17"
    ["codeai"]="codeai@192.168.1.240"
)

SSH_KEY="$HOME/.ssh/id_rsa"
SSH_PUB_KEY="${SSH_KEY}.pub"

echo "════════════════════════════════════════════════════════"
echo "Passwordless SSH Setup for Fluxibri Cluster"
echo "════════════════════════════════════════════════════════"
echo ""

# Step 1: Ensure SSH key exists
if [ ! -f "$SSH_KEY" ]; then
    echo "⚠️  No SSH key found at $SSH_KEY"
    read -p "Generate new SSH key? (y/N) " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]]; then
        ssh-keygen -t rsa -b 4096 -f "$SSH_KEY" -N "" -C "fluxibri-cluster-admin"
        echo "✅ SSH key generated"
    else
        echo "❌ Aborted. Please generate SSH key manually."
        exit 1
    fi
fi

if [ ! -f "$SSH_PUB_KEY" ]; then
    echo "❌ Public key not found at $SSH_PUB_KEY"
    exit 1
fi

echo "Using SSH public key: $SSH_PUB_KEY"
echo "Key fingerprint: $(ssh-keygen -lf $SSH_PUB_KEY)"
echo ""

# Step 2: Test current status
echo "Step 1/2: Testing current SSH key authentication..."
echo ""

NEED_SETUP=()
for node_name in "${!NODES[@]}"; do
    user_host="${NODES[$node_name]}"
    if ssh -o BatchMode=yes -o ConnectTimeout=3 "$user_host" "exit" 2>/dev/null; then
        echo "  ✅ $node_name ($user_host) - already configured"
    else
        echo "  ❌ $node_name ($user_host) - needs setup"
        NEED_SETUP+=("$user_host")
    fi
done
echo ""

if [ ${#NEED_SETUP[@]} -eq 0 ]; then
    echo "✅ All nodes already have passwordless SSH configured!"
    exit 0
fi

# Step 3: Setup SSH keys for nodes that need it
echo "Step 2/2: Setting up SSH keys for ${#NEED_SETUP[@]} node(s)..."
echo ""
echo "You will be prompted for SSH password for each node."
echo ""

for user_host in "${NEED_SETUP[@]}"; do
    echo "Setting up: $user_host"
    
    # Copy SSH key using ssh-copy-id (interactive)
    if ssh-copy-id -o ConnectTimeout=5 "$user_host" 2>&1; then
        # Verify it worked
        if ssh -o BatchMode=yes -o ConnectTimeout=3 "$user_host" "exit" 2>/dev/null; then
            echo "  ✅ Successfully configured"
        else
            echo "  ⚠️  Setup completed but verification failed"
        fi
    else
        echo "  ❌ Failed to copy SSH key"
    fi
    echo ""
done

# Step 4: Final verification
echo "════════════════════════════════════════════════════════"
echo "Final Verification"
echo "════════════════════════════════════════════════════════"
echo ""

SUCCESS=0
FAILED=0

for node_name in "${!NODES[@]}"; do
    user_host="${NODES[$node_name]}"
    if ssh -o BatchMode=yes -o ConnectTimeout=3 "$user_host" "echo OK" 2>/dev/null | grep -q "OK"; then
        echo "  ✅ $node_name"
        ((SUCCESS++))
    else
        echo "  ❌ $node_name (still requires password)"
        ((FAILED++))
    fi
done

echo ""
echo "════════════════════════════════════════════════════════"
echo "Summary: $SUCCESS successful, $FAILED failed"
echo "════════════════════════════════════════════════════════"

if [ $FAILED -gt 0 ]; then
    echo ""
    echo "⚠️  Some nodes still require password authentication."
    echo "Manual fix: ssh-copy-id <user>@<host>"
    exit 1
fi

echo ""
echo "✅ All cluster nodes configured for passwordless SSH!"
echo ""
echo "Next steps:"
echo "  1. Test automation: bash scripts/ops/distribute-registry-config.sh"
echo "  2. Enable SSH key forwarding: Add 'ForwardAgent yes' to ~/.ssh/config"
echo ""
