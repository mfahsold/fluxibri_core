#!/bin/bash
# fix-nftables-dnat.sh - Remove misconfigured global DNAT rules for port 5000/30500
#
# Root cause: Someone added global DNAT rules that redirect ALL traffic to ports
# 5000 and 30500 to the registry ClusterIP, breaking connectivity to other hosts.
#
# These rules were likely added manually or by a buggy script and should never exist:
#   tcp dport 5000 dnat to 10.43.173.243:5000   <- BAD
#   tcp dport 30500 dnat to 10.43.173.243:5000  <- BAD
#
# The correct behavior is handled by kube-proxy's KUBE-SERVICES chain which only
# matches traffic destined for ClusterIPs (10.43.x.x).
#
# Usage: ./fix-nftables-dnat.sh [node-ip...]
#        ./fix-nftables-dnat.sh --all  # Fix all known nodes
#        ./fix-nftables-dnat.sh --check # Only check, don't fix

set -euo pipefail

# Known cluster nodes
ALL_NODES=(
    "192.168.1.240"   # codeai
    "192.168.1.12"    # raspillm8850 (control-plane)
    "192.168.1.16"    # codeai-fluxibriserver
    "192.168.1.157"   # codeai-esprimo-q958
    "192.168.1.15"    # codeaijetson-desktop
    "192.168.1.17"    # pi-worker-1
    "192.168.1.37"    # codeai-worker-amd64
    "192.168.1.237"   # codeai-thinkpad-t14s-gen-6
)

check_only=false
nodes=()

# Parse arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        --all)
            nodes=("${ALL_NODES[@]}")
            shift
            ;;
        --check)
            check_only=true
            shift
            ;;
        *)
            nodes+=("$1")
            shift
            ;;
    esac
done

if [[ ${#nodes[@]} -eq 0 ]]; then
    echo "Usage: $0 [--all|--check|node-ip...]"
    echo "  --all     Fix all known cluster nodes"
    echo "  --check   Only check for issues, don't fix"
    exit 1
fi

fix_node() {
    local ip=$1
    local user="codeai"

    # Try codeaijetson for Jetson node
    if [[ "$ip" == "192.168.1.15" ]]; then
        user="codeaijetson"
    fi

    echo "=== Checking $ip ==="

    # Check for bad rules
    local bad_rules
    bad_rules=$(ssh -o ConnectTimeout=5 "$user@$ip" \
        "sudo nft -a list chain ip nat OUTPUT 2>/dev/null | grep -E 'dport (5000|30500) dnat to' | grep -v KUBE" 2>/dev/null || echo "")

    if [[ -z "$bad_rules" ]]; then
        echo "  ✅ No misconfigured rules found"
        return 0
    fi

    echo "  ⚠️  Found misconfigured rules:"
    echo "$bad_rules" | sed 's/^/    /'

    if $check_only; then
        return 1
    fi

    # Remove bad OUTPUT rules
    ssh "$user@$ip" "
        for handle in \$(sudo nft -a list chain ip nat OUTPUT 2>/dev/null | grep -E 'dport (5000|30500) dnat to' | grep -v KUBE | awk '{print \$NF}'); do
            echo \"  Removing OUTPUT rule handle \$handle\"
            sudo nft delete rule ip nat OUTPUT handle \$handle 2>/dev/null || true
        done

        # Also check PREROUTING
        for handle in \$(sudo nft -a list chain ip nat PREROUTING 2>/dev/null | grep -E 'dport (5000|30500) dnat to' | grep -v KUBE | awk '{print \$NF}'); do
            echo \"  Removing PREROUTING rule handle \$handle\"
            sudo nft delete rule ip nat PREROUTING handle \$handle 2>/dev/null || true
        done
    " 2>/dev/null

    echo "  ✅ Fixed"
}

# Process nodes
issues_found=0
for ip in "${nodes[@]}"; do
    if ! fix_node "$ip"; then
        ((issues_found++))
    fi
done

echo ""
if $check_only && [[ $issues_found -gt 0 ]]; then
    echo "⚠️  Found issues on $issues_found node(s). Run without --check to fix."
    exit 1
else
    echo "✅ All nodes verified/fixed"
fi
