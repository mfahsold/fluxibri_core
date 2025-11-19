#!/bin/bash

# SSH Connectivity Test Script
# Tests SSH access to all cluster nodes

echo "🔍 SSH Connectivity Test - $(date)"
echo "=================================="

# Define nodes to test
declare -A NODES=(
    ["raspberrypi5"]="codeai@192.168.1.13"
    ["pi-worker-1"]="codeai@192.168.1.220"
    ["codeai-fluxibriserver"]="codeai@192.168.1.215"
    ["codeaijetson-desktop"]="codeaijetson@192.168.1.155"
)

# Colors for output
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Function to test SSH connectivity
test_ssh() {
    local node_name=$1
    local ssh_target=$2
    
    echo -n "Testing $node_name ($ssh_target)... "
    
    # Test SSH connectivity with timeout
    if timeout 10 ssh -o ConnectTimeout=5 -o BatchMode=yes -o StrictHostKeyChecking=no "$ssh_target" "hostname && uptime" >/dev/null 2>&1; then
        echo -e "${GREEN}✅ ACCESSIBLE${NC}"
        
        # Get additional info if connection succeeds
        hostname=$(timeout 5 ssh -o ConnectTimeout=3 -o BatchMode=yes -o StrictHostKeyChecking=no "$ssh_target" "hostname 2>/dev/null" | tr -d '\r')
        uptime=$(timeout 5 ssh -o ConnectTimeout=3 -o BatchMode=yes -o StrictHostKeyChecking=no "$ssh_target" "uptime | awk '{print \$3, \$4}' | sed 's/,//' 2>/dev/null" | tr -d '\r')
        os=$(timeout 5 ssh -o ConnectTimeout=3 -o BatchMode=yes -o StrictHostKeyChecking=no "$ssh_target" "lsb_release -d 2>/dev/null | cut -f2 || cat /etc/os-release 2>/dev/null | grep PRETTY_NAME | cut -d'\"' -f2" | tr -d '\r')
        
        echo "   Hostname: $hostname"
        echo "   Uptime: $uptime"
        echo "   OS: $os"
    else
        echo -e "${RED}❌ FAILED${NC}"
    fi
    echo ""
}

# Function to test basic network connectivity
test_ping() {
    local node_name=$1
    local ip=$2
    
    echo -n "Pinging $node_name ($ip)... "
    if ping -c 1 -W 3 "$ip" >/dev/null 2>&1; then
        echo -e "${GREEN}✅ REACHABLE${NC}"
        return 0
    else
        echo -e "${RED}❌ UNREACHABLE${NC}"
        return 1
    fi
}

# Function to check SSH port availability
test_ssh_port() {
    local node_name=$1
    local ip=$2
    
    echo -n "Checking SSH port (22) on $node_name ($ip)... "
    if timeout 3 nc -z "$ip" 22 >/dev/null 2>&1; then
        echo -e "${GREEN}✅ PORT 22 OPEN${NC}"
        return 0
    else
        echo -e "${RED}❌ PORT 22 CLOSED${NC}"
        return 1
    fi
}

echo "🌐 Network Connectivity Tests"
echo "============================="

# Test network connectivity first
for node_name in "${!NODES[@]}"; do
    ssh_target="${NODES[$node_name]}"
    ip=$(echo "$ssh_target" | cut -d'@' -f2)
    test_ping "$node_name" "$ip"
done

echo ""
echo "🔌 Port Connectivity Tests"
echo "==========================="

# Test SSH port availability
for node_name in "${!NODES[@]}"; do
    ssh_target="${NODES[$node_name]}"
    ip=$(echo "$ssh_target" | cut -d'@' -f2)
    test_ssh_port "$node_name" "$ip"
done

echo ""
echo "🔑 SSH Authentication Tests"
echo "==========================="

# Test SSH authentication
for node_name in "${!NODES[@]}"; do
    ssh_target="${NODES[$node_name]}"
    test_ssh "$node_name" "$ssh_target"
done

echo "=================================="
echo "🎯 Summary"
echo "=================================="

# Generate summary
accessible_count=0
total_count=${#NODES[@]}

for node_name in "${!NODES[@]}"; do
    ssh_target="${NODES[$node_name]}"
    if timeout 10 ssh -o ConnectTimeout=5 -o BatchMode=yes -o StrictHostKeyChecking=no "$ssh_target" "hostname" >/dev/null 2>&1; then
        ((accessible_count++))
    fi
done

echo "Accessible nodes: $accessible_count/$total_count"

if [ $accessible_count -eq $total_count ]; then
    echo -e "${GREEN}✅ All nodes are accessible!${NC}"
elif [ $accessible_count -gt 0 ]; then
    echo -e "${YELLOW}⚠️  Some nodes are not accessible. Check the details above.${NC}"
else
    echo -e "${RED}❌ No nodes are accessible. Check network connectivity and SSH keys.${NC}"
fi

echo ""
echo "🔧 Troubleshooting Commands"
echo "==========================="
echo "# If SSH fails, test basic connectivity:"
echo "ping -c 3 192.168.1.13  # raspberrypi5"
echo "ping -c 3 192.168.1.220 # pi-worker-1"  
echo "ping -c 3 192.168.1.215 # codeai-fluxibriserver"
echo "ping -c 3 192.168.1.155 # codeaijetson-desktop"
echo ""
echo "# If ping works but SSH fails, check SSH keys:"
echo "ssh -v codeai@192.168.1.13"
echo ""
echo "# Manual SSH commands for individual testing:"
echo "ssh codeai@192.168.1.13      # raspberrypi5 (K3s Control Plane)"
echo "ssh codeai@192.168.1.220     # pi-worker-1 (K3s Worker)"
echo "ssh codeai@192.168.1.215     # codeai-fluxibriserver (GPU Worker)"
echo "ssh codeaijetson@192.168.1.155 # codeaijetson-desktop (Jetson)"
