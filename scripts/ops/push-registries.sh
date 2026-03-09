#!/usr/bin/env bash
#
# Compatibility shim for the legacy registry push path.
# Canonical path: scripts/ops/push-registry-config.sh
#

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CANONICAL_SCRIPT="${SCRIPT_DIR}/push-registry-config.sh"
NODE_SSH_LIB="${SCRIPT_DIR}/lib/node_ssh.sh"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
NC='\033[0m'

if [[ -f "$NODE_SSH_LIB" ]]; then
    # shellcheck source=/dev/null
    source "$NODE_SSH_LIB"
fi

restart_nodes() {
    local target_node="${1:-}"
    local node_name ssh_target restarted=0 failed=0
    local nodes=()

    if [[ -n "$target_node" ]]; then
        nodes=("$(node_ssh_name "$target_node")")
    elif declare -F node_ssh_all_names >/dev/null 2>&1; then
        while IFS= read -r node_name; do
            [[ -n "$node_name" ]] && nodes+=("$node_name")
        done < <(node_ssh_all_names)
    fi

    if [[ ${#nodes[@]} -eq 0 ]]; then
        echo -e "${YELLOW}No config-driven node inventory found; skipping restart phase.${NC}"
        return 0
    fi

    echo -e "${CYAN}Restarting K3s services on ${#nodes[@]} node(s)...${NC}"
    for node_name in "${nodes[@]}"; do
        ssh_target="$(node_ssh_target "$node_name")"
        if ssh -n -o BatchMode=yes -o ConnectTimeout=5 -o StrictHostKeyChecking=accept-new "$ssh_target" \
            "sudo systemctl restart k3s 2>/dev/null || sudo systemctl restart k3s-agent 2>/dev/null"; then
            echo -e "  ${GREEN}${node_name}: restarted${NC}"
            restarted=$((restarted + 1))
        else
            echo -e "  ${RED}${node_name}: restart failed${NC}"
            failed=$((failed + 1))
        fi
    done

    echo -e "${CYAN}Restart summary:${NC} ${restarted} OK, ${failed} failed"
    [[ "$failed" -eq 0 ]]
}

main() {
    local restart_k3s=false
    local target_node=""
    local passthrough=()
    local arg

    while [[ $# -gt 0 ]]; do
        arg="$1"
        case "$arg" in
            --restart)
                restart_k3s=true
                shift
                ;;
            --node)
                target_node="${2:-}"
                passthrough+=("$1" "${2:-}")
                shift 2
                ;;
            *)
                passthrough+=("$1")
                shift
                ;;
        esac
    done

    if [[ ! -f "$CANONICAL_SCRIPT" ]]; then
        echo -e "${RED}Canonical script missing: ${CANONICAL_SCRIPT}${NC}"
        exit 1
    fi

    echo -e "${CYAN}Legacy shim:${NC} redirecting to scripts/ops/push-registry-config.sh"
    bash "$CANONICAL_SCRIPT" "${passthrough[@]}"

    if [[ "$restart_k3s" != true ]]; then
        return 0
    fi

    case " ${passthrough[*]} " in
        *" --check "*|*" --dry-run "*)
            echo -e "${YELLOW}Skipping restart because the canonical command ran in check/dry-run mode.${NC}"
            return 0
            ;;
    esac

    restart_nodes "$target_node"
}

main "$@"
