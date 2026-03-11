#!/usr/bin/env bash
#
# Harden K3s nodes with explicit eviction thresholds and resource reservations.
# This script injects --eviction-hard and --kube-reserved into /etc/systemd/system/k3s.service (or k3s-agent)
# to prevent OOM kills from freezing the OS.
#
# SOTA 2026 Resilience Strategy

set -euo pipefail

RED='\033[0;31m'
GREEN='\033[0;32m'
CYAN='\033[0;36m'
NC='\033[0m'

NODES=(
    "raspillm8850:192.168.1.12:codeai"
    "codeai-fluxibriserver:192.168.1.179:codeai"
    "codeai-worker-amd64:192.168.1.37:codeai"
    "codeai-esprimo-q958:192.168.1.157:codeai"
    "pi-worker-1:192.168.1.219:codeai"
    "codeai-thinkpad-t14s-gen-6:192.168.1.237:codeai"
)

# Eviction settings (SOTA baseline)
# 500Mi RAM / 2Gi Disk / 5% PIDs
EVICTION_HARD="memory.available<500Mi,nodefs.available<2Gi,imagefs.available<2Gi"
KUBE_RESERVED="cpu=200m,memory=500Mi,ephemeral-storage=1Gi"

harden_node() {
    local name=$1
    local ip=$2
    local user=$3
    
    echo -e "${CYAN}Hardening $name ($ip)...${NC}"
    
    local svc_file="/etc/systemd/system/k3s.service"
    local check_cmd="[ -f /etc/systemd/system/k3s-agent.service ] && echo 'k3s-agent.service' || echo 'k3s.service'"
    local svc_name=$(ssh -n "$user@$ip" "$check_cmd")
    local svc_path="/etc/systemd/system/$svc_name"

    # Injection logic (idempotent via grep)
    ssh -n "$user@$ip" "sudo bash -c '
        if ! grep -q \"eviction-hard\" $svc_path; then
            echo \"  Adding hardening flags to $svc_path\"
            sed -i \"/ExecStart/ s|$| --eviction-hard=$EVICTION_HARD --kube-reserved=$KUBE_RESERVED |\" $svc_path
            systemctl daemon-reload
            systemctl restart $svc_name
            echo \"  $svc_name restarted with new limits\"
        else
            echo \"  $name already hardened\"
        fi
    '"
}

main() {
    for node_info in "${NODES[@]}"; do
        IFS=':' read -r name ip user <<< "$node_info"
        harden_node "$name" "$ip" "$user" || echo -e "${RED}Failed to harden $name${NC}"
    done
}

main "$@"
