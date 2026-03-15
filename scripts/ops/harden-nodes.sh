#!/usr/bin/env bash
#
# Harden K3s nodes with dynamic kubelet eviction and image-GC thresholds.
# Canonical, config-driven path (no hardcoded node IPs/users).
#

set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "${script_dir}/../.." && pwd)"

# shellcheck source=/dev/null
source "${script_dir}/lib/node_ssh.sh"

RED='\033[0;31m'
GREEN='\033[0;32m'
CYAN='\033[0;36m'
YELLOW='\033[1;33m'
NC='\033[0m'

MODE="check"
TARGET_NODE=""
CONFIG_PATH="$(node_ssh_config_path)"

# Dynamic defaults: percentage-based disk thresholds scale with node size.
EVICTION_HARD="${EVICTION_HARD:-memory.available<500Mi,nodefs.available<8%,imagefs.available<8%}"
EVICTION_MINIMUM_RECLAIM="${EVICTION_MINIMUM_RECLAIM:-nodefs.available=2Gi,imagefs.available=2Gi}"
KUBE_RESERVED="${KUBE_RESERVED:-cpu=200m,memory=500Mi,ephemeral-storage=2Gi}"
IMAGE_GC_HIGH_THRESHOLD="${IMAGE_GC_HIGH_THRESHOLD:-80}"
IMAGE_GC_LOW_THRESHOLD="${IMAGE_GC_LOW_THRESHOLD:-65}"
CONFIG_FILE="/etc/rancher/k3s/config.yaml.d/30-fluxibri-storage-gc.yaml"

usage() {
    cat <<EOF
Usage: $(basename "$0") [--check|--apply] [--node <name|ip>] [--config <path>]

Examples:
  bash scripts/ops/harden-nodes.sh --check
  bash scripts/ops/harden-nodes.sh --apply --node codeai-worker-amd64

Environment overrides:
  EVICTION_HARD
  EVICTION_MINIMUM_RECLAIM
  KUBE_RESERVED
  IMAGE_GC_HIGH_THRESHOLD
  IMAGE_GC_LOW_THRESHOLD
EOF
}

parse_args() {
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --check)
                MODE="check"
                shift
                ;;
            --apply)
                MODE="apply"
                shift
                ;;
            --node)
                TARGET_NODE="${2:-}"
                shift 2
                ;;
            --config)
                CONFIG_PATH="${2:-}"
                shift 2
                ;;
            -h|--help)
                usage
                exit 0
                ;;
            *)
                echo -e "${RED}Unknown argument: $1${NC}"
                usage
                exit 1
                ;;
        esac
    done
}

node_list() {
    if [[ -n "$TARGET_NODE" ]]; then
        printf '%s\n' "$TARGET_NODE"
        return 0
    fi

    node_ssh_all_names "$CONFIG_PATH"
}

render_config() {
    cat <<EOF
kubelet-arg:
  - "eviction-hard=${EVICTION_HARD}"
  - "eviction-minimum-reclaim=${EVICTION_MINIMUM_RECLAIM}"
  - "kube-reserved=${KUBE_RESERVED}"
  - "image-gc-high-threshold=${IMAGE_GC_HIGH_THRESHOLD}"
  - "image-gc-low-threshold=${IMAGE_GC_LOW_THRESHOLD}"
EOF
}

harden_node() {
    local node_ref="$1"
    local target name ip user svc_name
    local ssh_opts=(-n -o BatchMode=yes -o ConnectTimeout=8 -o StrictHostKeyChecking=accept-new)

    name="$(node_ssh_name "$node_ref" "$CONFIG_PATH")"
    ip="$(node_ssh_ip "$node_ref" "$CONFIG_PATH")"
    user="$(node_ssh_user "$node_ref" "$CONFIG_PATH")"
    target="${user}@${ip}"

    echo -e "${CYAN}[$MODE] ${name} (${target})${NC}"

    svc_name="$(ssh "${ssh_opts[@]}" "$target" "if [ -f /etc/systemd/system/k3s-agent.service ]; then echo k3s-agent; else echo k3s; fi")"

    if [[ "$MODE" == "check" ]]; then
        ssh "${ssh_opts[@]}" "$target" "set -e; \
            echo '  service='${svc_name}; \
            if [ -f '${CONFIG_FILE}' ]; then echo '  config=present'; else echo '  config=missing'; fi; \
            systemctl is-active ${svc_name} || true; \
            df -h / | tail -1" || return 1
        return 0
    fi

    local cfg
    cfg="$(render_config)"

        if ! ssh "${ssh_opts[@]}" "$target" "set -e; \
                sudo -n mkdir -p /etc/rancher/k3s/config.yaml.d; \
        cat > /tmp/fluxibri-storage-gc.yaml <<'EOF_CFG'
${cfg}
EOF_CFG
                sudo -n mv /tmp/fluxibri-storage-gc.yaml '${CONFIG_FILE}'; \
                sudo -n chmod 0644 '${CONFIG_FILE}'; \
        if [ -f /etc/systemd/system/${svc_name}.service ]; then \
                    sudo -n sed -E -i 's/ --eviction-hard=[^ ]+//g; s/ --kube-reserved=[^ ]+//g; s/ --image-gc-high-threshold=[^ ]+//g; s/ --image-gc-low-threshold=[^ ]+//g; s/ --eviction-minimum-reclaim=[^ ]+//g' /etc/systemd/system/${svc_name}.service || true; \
        fi; \
                sudo -n systemctl daemon-reload; \
                sudo -n systemctl restart ${svc_name}; \
        sleep 2; \
        systemctl is-active ${svc_name}; \
        echo '  applied=${CONFIG_FILE}'; \
                df -h / | tail -1"; then
                echo -e "${RED}  remote apply failed on ${name} (likely missing passwordless sudo).${NC}"
                return 1
        fi

    echo -e "${GREEN}  ✓ ${name} hardened${NC}"
}

main() {
    parse_args "$@"

    if [[ ! -f "$CONFIG_PATH" ]]; then
        echo -e "${RED}Config file not found: ${CONFIG_PATH}${NC}"
        exit 1
    fi

    local failed=0
    while IFS= read -r node; do
        [[ -z "$node" ]] && continue
        if ! harden_node "$node"; then
            echo -e "${RED}  ✗ failed: ${node}${NC}"
            failed=1
        fi
    done < <(node_list)

    if [[ $failed -ne 0 ]]; then
        echo -e "${YELLOW}Completed with failures.${NC}"
        exit 1
    fi

    echo -e "${GREEN}All requested nodes processed (${MODE}).${NC}"
}

main "$@"
