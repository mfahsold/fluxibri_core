#!/bin/bash
# Comprehensive cluster node audit using passwordless SSH
# Checks registry config, k3s status, resources, and system health

set -uo pipefail  # Removed -e to continue after node failures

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

declare -A NODE_ROLES=(
    ["raspillm8850"]="control-plane"
    ["codeai-fluxibriserver"]="worker"
    ["codeaijetson-desktop"]="worker"
    ["codeai-worker-amd64"]="worker"
    ["codeai-esprimo-q958"]="worker"
    ["codeai-thinkpad-t14s-gen-6"]="worker"
    ["pi-worker-1"]="worker"
    ["codeai"]="worker"
)

echo "════════════════════════════════════════════════════════"
echo "Fluxibri Cluster Node Audit"
echo "════════════════════════════════════════════════════════"
echo "Date: $(date '+%Y-%m-%d %H:%M:%S')"
echo "Total nodes: ${#NODES[@]}"
echo ""

# Color codes for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

check_registry_config() {
    local node=$1
    local user_host=$2
    
    if ssh -o ConnectTimeout=3 "$user_host" "test -f /etc/rancher/k3s/registries.yaml" 2>/dev/null; then
        # Check if it contains our registry
        if ssh "$user_host" "grep -q '192.168.1.12:5000' /etc/rancher/k3s/registries.yaml" 2>/dev/null; then
            echo -e "${GREEN}✅${NC} Registry config present and correct"
        else
            echo -e "${YELLOW}⚠️${NC}  Registry config exists but may be incorrect"
        fi
    else
        echo -e "${RED}❌${NC} Registry config missing"
        return 1
    fi
}

check_k3s_service() {
    local node=$1
    local user_host=$2
    local role=$3
    
    local service_name="k3s"
    if [ "$role" = "worker" ]; then
        service_name="k3s-agent"
    fi
    
    local status=$(ssh -o ConnectTimeout=3 "$user_host" "systemctl is-active $service_name" 2>/dev/null || echo "unknown")
    
    if [ "$status" = "active" ]; then
        echo -e "${GREEN}✅${NC} $service_name running"
    else
        echo -e "${RED}❌${NC} $service_name not running (status: $status)"
        return 1
    fi
}

check_disk_space() {
    local node=$1
    local user_host=$2
    
    local usage=$(ssh -o ConnectTimeout=3 "$user_host" "df -h / | tail -1 | awk '{print \$5}' | sed 's/%//'" 2>/dev/null || echo "unknown")
    
    if [ "$usage" != "unknown" ]; then
        if [ "$usage" -lt 80 ]; then
            echo -e "${GREEN}✅${NC} Disk usage: ${usage}%"
        elif [ "$usage" -lt 90 ]; then
            echo -e "${YELLOW}⚠️${NC}  Disk usage: ${usage}% (getting high)"
        else
            echo -e "${RED}❌${NC} Disk usage: ${usage}% (critical)"
            return 1
        fi
    else
        echo -e "${YELLOW}⚠️${NC}  Could not check disk usage"
    fi
}

check_memory() {
    local node=$1
    local user_host=$2
    
    local mem_info=$(ssh -o ConnectTimeout=3 "$user_host" "free -h | grep Mem | awk '{print \$3\"/\"\$2}'" 2>/dev/null || echo "unknown")
    
    if [ "$mem_info" != "unknown" ]; then
        echo -e "${GREEN}✅${NC} Memory: $mem_info"
    else
        echo -e "${YELLOW}⚠️${NC}  Could not check memory"
    fi
}

check_dns_resilience() {
    local node=$1
    local user_host=$2
    
    if ssh -o ConnectTimeout=3 "$user_host" "test -f /etc/rancher/k3s/resolv.conf" 2>/dev/null; then
        if ssh "$user_host" "grep -q '8.8.8.8' /etc/rancher/k3s/resolv.conf" 2>/dev/null; then
            echo -e "${GREEN}✅${NC} DNS resilience configured"
        else
            echo -e "${YELLOW}⚠️${NC}  DNS resilience not configured"
        fi
    else
        echo -e "${YELLOW}⚠️${NC}  DNS resolv.conf not found"
    fi
}

check_container_runtime() {
    local node=$1
    local user_host=$2
    
    local runtime=$(ssh -o ConnectTimeout=3 "$user_host" "crictl version 2>/dev/null | grep RuntimeVersion | awk '{print \$2}'" 2>/dev/null || echo "unknown")
    
    if [ "$runtime" != "unknown" ]; then
        echo -e "${GREEN}✅${NC} Container runtime: $runtime"
    else
        echo -e "${YELLOW}⚠️${NC}  Could not check container runtime"
    fi
}

check_kernel() {
    local node=$1
    local user_host=$2
    
    local kernel=$(ssh -o ConnectTimeout=3 "$user_host" "uname -r" 2>/dev/null || echo "unknown")
    
    if [ "$kernel" != "unknown" ]; then
        echo -e "${GREEN}✅${NC} Kernel: $kernel"
    else
        echo -e "${YELLOW}⚠️${NC}  Could not check kernel version"
    fi
}

check_uptime() {
    local node=$1
    local user_host=$2
    
    local uptime=$(ssh -o ConnectTimeout=3 "$user_host" "uptime -p" 2>/dev/null || echo "unknown")
    
    if [ "$uptime" != "unknown" ]; then
        echo -e "${GREEN}✅${NC} Uptime: $uptime"
    else
        echo -e "${YELLOW}⚠️${NC}  Could not check uptime"
    fi
}

# Track overall results
TOTAL_NODES=${#NODES[@]}
HEALTHY_NODES=0
NODES_WITH_ISSUES=0

# Audit each node
for node_name in "${!NODES[@]}"; do
    user_host="${NODES[$node_name]}"
    role="${NODE_ROLES[$node_name]}"
    
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo "Node: $node_name ($user_host) [$role]"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    
    # Check SSH connectivity first
    if ! ssh -o BatchMode=yes -o ConnectTimeout=3 "$user_host" "exit" 2>/dev/null; then
        echo -e "${RED}❌ SSH connection failed (passwordless auth not working)${NC}"
        ((NODES_WITH_ISSUES++))
        echo ""
        continue
    fi
    
    # Run all checks
    ISSUES=0
    
    check_registry_config "$node_name" "$user_host" || ((ISSUES++))
    check_k3s_service "$node_name" "$user_host" "$role" || ((ISSUES++))
    check_disk_space "$node_name" "$user_host" || ((ISSUES++))
    check_memory "$node_name" "$user_host"
    check_dns_resilience "$node_name" "$user_host"
    check_container_runtime "$node_name" "$user_host"
    check_kernel "$node_name" "$user_host"
    check_uptime "$node_name" "$user_host"
    
    echo ""
    
    if [ $ISSUES -eq 0 ]; then
        echo -e "${GREEN}✅ Node Status: HEALTHY${NC}"
        ((HEALTHY_NODES++))
    else
        echo -e "${YELLOW}⚠️  Node Status: HAS ISSUES ($ISSUES critical checks failed)${NC}"
        ((NODES_WITH_ISSUES++))
    fi
    
    echo ""
done

# Summary
echo "════════════════════════════════════════════════════════"
echo "Audit Summary"
echo "════════════════════════════════════════════════════════"
echo "Total nodes: $TOTAL_NODES"
echo -e "Healthy nodes: ${GREEN}$HEALTHY_NODES${NC}"
if [ $NODES_WITH_ISSUES -gt 0 ]; then
    echo -e "Nodes with issues: ${YELLOW}$NODES_WITH_ISSUES${NC}"
fi
echo ""

if [ $NODES_WITH_ISSUES -eq 0 ]; then
    echo -e "${GREEN}✅ All nodes are healthy and properly configured!${NC}"
    exit 0
else
    echo -e "${YELLOW}⚠️  Some nodes have issues that need attention.${NC}"
    echo ""
    echo "Recommended actions:"
    echo "  1. Fix registry config: bash scripts/ops/distribute-registry-config.sh"
    echo "  2. Restart failed services: ssh <user>@<host> 'sudo systemctl restart k3s-agent'"
    echo "  3. Clean disk space: kubectl apply -f deploy/k3s/iac/cleanup-cronjob.yaml"
    echo "  4. Setup DNS resilience: See deploy/k3s/core/networking/dns-resilience/"
    echo ""
    exit 1
fi
