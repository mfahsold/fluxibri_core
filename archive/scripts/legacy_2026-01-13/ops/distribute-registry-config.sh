#!/bin/bash
# Distribute HTTP registry config to all cluster nodes
# Part of standard cluster setup - ensures all nodes can pull from 192.168.1.12:5000

set -euo pipefail

REGISTRY_CONFIG="/home/codeai/fluxibri_core/deploy/k3s/core/system/registries.yaml"
TARGET_PATH="/etc/rancher/k3s/registries.yaml"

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

echo "🔧 Distributing registry config to all cluster nodes..."
echo "Source: $REGISTRY_CONFIG"
echo "Target: $TARGET_PATH on all nodes"
echo ""

SUCCESS=0
FAILED=0

for node_name in "${!NODES[@]}"; do
    user_host="${NODES[$node_name]}"
    echo "📦 Processing node: $node_name ($user_host)"
    
    # Copy config file
    if scp -o ConnectTimeout=10 "$REGISTRY_CONFIG" "$user_host:/tmp/registries.yaml" 2>&1; then
        # Install with correct permissions
        if ssh -o ConnectTimeout=10 "$user_host" "sudo install -D -m 0644 /tmp/registries.yaml $TARGET_PATH && rm /tmp/registries.yaml" 2>&1; then
            echo "  ✅ Config installed"
            
            # Restart k3s service (control-plane vs agent)
            if [[ "$node_name" == "raspillm8850" ]]; then
                if ssh "$user_host" "sudo systemctl daemon-reload && sudo systemctl restart k3s" 2>&1; then
                    echo "  ✅ k3s restarted (control-plane)"
                else
                    echo "  ⚠️  k3s restart failed"
                fi
            else
                if ssh "$user_host" "sudo systemctl daemon-reload && sudo systemctl restart k3s-agent" 2>&1; then
                    echo "  ✅ k3s-agent restarted"
                else
                    echo "  ⚠️  k3s-agent restart failed"
                fi
            fi
            
            ((SUCCESS++))
        else
            echo "  ❌ Failed to install config"
            ((FAILED++))
        fi
    else
        echo "  ❌ Failed to copy config (node offline or SSH issue)"
        ((FAILED++))
    fi
    echo ""
done

echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "📊 Summary: $SUCCESS successful, $FAILED failed"
echo ""

if [ $SUCCESS -gt 0 ]; then
    echo "✅ Registry config distributed. Labeling nodes..."
    echo ""
    
    # Label all successfully configured nodes
    for node_name in "${!NODES[@]}"; do
        if kubectl label node "$node_name" fluxibri.ai/registry-ready=true --overwrite 2>/dev/null; then
            echo "  ✅ Labeled: $node_name"
        else
            echo "  ⚠️  Failed to label: $node_name (may not be in cluster)"
        fi
    done
fi

echo ""
echo "🎯 Next steps:"
echo "  1. Verify all nodes labeled: kubectl get nodes -L fluxibri.ai/registry-ready"
echo "  2. Remove nodeSelector from mcp-searxng deployment"
echo "  3. Test image pull on all nodes: kubectl run test-pull --image=192.168.1.12:5000/fluxibri/mcp-filesystem:latest --restart=Never"
echo ""
