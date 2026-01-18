#!/usr/bin/env bash
# ==============================================================================
# Push registries.yaml to all K3s cluster nodes
# ==============================================================================
# Distributes the containerd registry configuration to enable HTTP registry access
# via ClusterIP for consistent image pulls across all nodes.
#
# Usage: ./push-registries.sh [--restart]
#   --restart: Also restart k3s on each node to pick up the new config
#
# Prerequisites:
#   - SSH access to all nodes (ssh-agent with keys loaded)
#   - sudo access on all nodes (passwordless or agent)
# ==============================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
REGISTRIES_SRC="${REPO_ROOT}/deploy/k3s/core/system/registries.yaml"
REGISTRIES_DST="/etc/rancher/k3s/registries.yaml"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
RED='\033[0;31m'
NC='\033[0m'

# Parse args
RESTART_K3S=false
if [[ "${1:-}" == "--restart" ]]; then
    RESTART_K3S=true
fi

echo -e "${GREEN}Fluxibri: Push registries.yaml to all nodes${NC}"
echo "Source: ${REGISTRIES_SRC}"
echo ""

# Verify source exists
if [[ ! -f "${REGISTRIES_SRC}" ]]; then
    echo -e "${RED}ERROR: ${REGISTRIES_SRC} not found${NC}"
    exit 1
fi

# Get all node IPs from kubectl
echo "Fetching node list from cluster..."
NODE_DATA=$(kubectl get nodes -o jsonpath='{range .items[*]}{.metadata.name}{" "}{.status.addresses[?(@.type=="InternalIP")].address}{"\n"}{end}')

if [[ -z "${NODE_DATA}" ]]; then
    echo -e "${RED}ERROR: Could not get node list from kubectl${NC}"
    exit 1
fi

echo "Found nodes:"
echo "${NODE_DATA}" | sed 's/^/  /'
echo ""

# Push to each node
FAILED_NODES=()
SUCCESS_NODES=()

while IFS=' ' read -r NODE_NAME NODE_IP; do
    [[ -z "${NODE_NAME}" ]] && continue

    echo -e "${YELLOW}[${NODE_NAME}]${NC} ${NODE_IP}"

    # Try to push via SSH
    if ssh -o ConnectTimeout=5 -o StrictHostKeyChecking=accept-new "codeai@${NODE_IP}" "sudo mkdir -p /etc/rancher/k3s && cat > /tmp/registries.yaml && sudo mv /tmp/registries.yaml ${REGISTRIES_DST}" < "${REGISTRIES_SRC}" 2>/dev/null; then
        echo -e "  ${GREEN}✓ Config pushed${NC}"

        # Optionally restart k3s
        if [[ "${RESTART_K3S}" == "true" ]]; then
            echo "  Restarting k3s..."
            if ssh -o ConnectTimeout=5 "codeai@${NODE_IP}" "sudo systemctl restart k3s 2>/dev/null || sudo systemctl restart k3s-agent 2>/dev/null" 2>/dev/null; then
                echo -e "  ${GREEN}✓ k3s restarted${NC}"
            else
                echo -e "  ${YELLOW}⚠ Could not restart k3s (may need manual restart)${NC}"
            fi
        fi

        SUCCESS_NODES+=("${NODE_NAME}")
    else
        echo -e "  ${RED}✗ Failed to push config${NC}"
        FAILED_NODES+=("${NODE_NAME}")
    fi
done <<< "${NODE_DATA}"

echo ""
echo "═══════════════════════════════════════"
echo -e "${GREEN}Success:${NC} ${#SUCCESS_NODES[@]} nodes"
if [[ ${#FAILED_NODES[@]} -gt 0 ]]; then
    echo -e "${RED}Failed:${NC} ${#FAILED_NODES[@]} nodes (${FAILED_NODES[*]})"
    echo ""
    echo "For failed nodes, manually copy the config:"
    echo "  scp ${REGISTRIES_SRC} codeai@<NODE_IP>:/tmp/"
    echo "  ssh codeai@<NODE_IP> 'sudo mv /tmp/registries.yaml ${REGISTRIES_DST}'"
    if [[ "${RESTART_K3S}" != "true" ]]; then
        echo ""
        echo "Then restart k3s to apply:"
        echo "  ssh codeai@<NODE_IP> 'sudo systemctl restart k3s-agent'"
    fi
fi

if [[ "${RESTART_K3S}" != "true" && ${#SUCCESS_NODES[@]} -gt 0 ]]; then
    echo ""
    echo -e "${YELLOW}Note:${NC} Run with --restart to restart k3s on all nodes,"
    echo "or manually restart to apply the new config:"
    echo "  ./push-registries.sh --restart"
fi
