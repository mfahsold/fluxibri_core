#!/bin/bash
# Distribute DNS resilience config to nodes missing it
# Based on audit results 2026-01-09

set -uo pipefail

# Nodes missing DNS resilience config (from audit)
declare -A NODES=(
    ["codeai-esprimo-q958"]="codeai@192.168.1.157"
    ["pi-worker-1"]="codeai@192.168.1.17"
    ["codeai-thinkpad-t14s-gen-6"]="codeai@192.168.1.237"
    ["codeai"]="codeai@192.168.1.240"
    ["codeaijetson-desktop"]="codeaijetson@192.168.1.15"
)

DNS_CONFIG=$(cat <<'EOF'
nameserver 8.8.8.8
nameserver 8.8.4.4
nameserver 1.1.1.1
options timeout:2 attempts:3 rotate
EOF
)

echo "════════════════════════════════════════════════════════"
echo "DNS Resilience Distribution"
echo "════════════════════════════════════════════════════════"
echo "Date: $(date '+%Y-%m-%d %H:%M:%S')"
echo "Nodes to configure: ${#NODES[@]}"
echo ""

SUCCESS=0
FAILED=0

for node_name in "${!NODES[@]}"; do
    user_host="${NODES[$node_name]}"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo "Configuring: $node_name ($user_host)"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    
    # Check if already exists
    if ssh -o ConnectTimeout=3 "$user_host" "test -f /etc/rancher/k3s/resolv.conf" 2>/dev/null; then
        echo "⚠️  DNS config already exists, skipping..."
        ((SUCCESS++))
        continue
    fi
    
    # Create directory
    if ! ssh -o ConnectTimeout=3 "$user_host" "sudo mkdir -p /etc/rancher/k3s" 2>/dev/null; then
        echo "❌ Failed to create directory"
        ((FAILED++))
        continue
    fi
    
    # Write config
    if echo "$DNS_CONFIG" | ssh "$user_host" "sudo tee /etc/rancher/k3s/resolv.conf > /dev/null"; then
        echo "✅ DNS config written"
        
        # Verify
        if ssh "$user_host" "sudo cat /etc/rancher/k3s/resolv.conf | grep -q '8.8.8.8'"; then
            echo "✅ Verified: DNS config correct"
            
            # Restart k3s service (agent on workers)
            if ssh "$user_host" "sudo systemctl restart k3s-agent && sleep 2 && sudo systemctl is-active k3s-agent" 2>/dev/null; then
                echo "✅ k3s-agent restarted"
                ((SUCCESS++))
            else
                echo "⚠️  Warning: k3s-agent restart may have failed"
                ((SUCCESS++))  # Still count as success since config is applied
            fi
        else
            echo "❌ Verification failed"
            ((FAILED++))
        fi
    else
        echo "❌ Failed to write config"
        ((FAILED++))
    fi
    
    echo ""
done

echo "════════════════════════════════════════════════════════"
echo "Distribution Summary"
echo "════════════════════════════════════════════════════════"
echo "Total nodes: ${#NODES[@]}"
echo "Successful: $SUCCESS"
echo "Failed: $FAILED"
echo ""

if [ $FAILED -eq 0 ]; then
    echo "✅ All nodes configured successfully"
    exit 0
else
    echo "⚠️  Some nodes failed. Review output above."
    exit 1
fi
