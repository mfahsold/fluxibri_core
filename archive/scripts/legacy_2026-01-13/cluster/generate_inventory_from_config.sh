#!/usr/bin/env bash
# Generate scripts/cluster/inventory.csv from deploy/k3s/config-global.yaml.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
CONFIG_GLOBAL_LIB="$REPO_ROOT/scripts/ops/lib/config_global.sh"

CONFIG_PATH=""
OUTPUT_PATH="$SCRIPT_DIR/inventory.csv"
DEFAULT_USER="codeai"

show_help() {
    cat <<'EOF'
Usage: generate_inventory_from_config.sh [OPTIONS]

Options:
  --config PATH   Path to config-global.yaml (default: repo deploy/k3s/config-global.yaml)
  --output PATH   Output inventory.csv path (default: scripts/cluster/inventory.csv)
  --user USER     Default SSH user when not provided in config (default: codeai)
  --help          Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --config)
            CONFIG_PATH="$2"
            shift 2
            ;;
        --output)
            OUTPUT_PATH="$2"
            shift 2
            ;;
        --user)
            DEFAULT_USER="$2"
            shift 2
            ;;
        -h|--help)
            show_help
            exit 0
            ;;
        *)
            echo "Unknown option: $1" >&2
            show_help
            exit 1
            ;;
    esac
done

if [[ ! -f "$CONFIG_GLOBAL_LIB" ]]; then
    echo "ERROR: config_global.sh not found at $CONFIG_GLOBAL_LIB" >&2
    exit 1
fi

# shellcheck source=/dev/null
source "$CONFIG_GLOBAL_LIB"

if [[ -z "$CONFIG_PATH" ]]; then
    CONFIG_PATH="$(config_global_default_path)"
fi

if [[ ! -f "$CONFIG_PATH" ]]; then
    echo "ERROR: config-global.yaml not found at $CONFIG_PATH" >&2
    exit 1
fi

node_lines=$(config_global_nodes_full "$CONFIG_PATH" || true)
if [[ -z "$node_lines" ]]; then
    echo "ERROR: no nodes loaded from config-global.yaml (parser unavailable?)." >&2
    exit 1
fi

{
    echo "ip,user,role,hostname_hint,labels"
    while IFS='|' read -r name ip arch role gpu user; do
        [[ -z "$ip" || -z "$name" ]] && continue
        ssh_user="$user"
        if [[ -z "$ssh_user" ]]; then
            ssh_user="$DEFAULT_USER"
        fi

        inventory_role="worker"
        if [[ "$role" == "control-plane" ]]; then
            inventory_role="master"
        fi

        labels=()
        if [[ "$role" == "control-plane" ]]; then
            labels+=("node-role.kubernetes.io/control-plane=true")
        fi
        if [[ -n "$arch" ]]; then
            labels+=("fluxibri.ai/architecture=$arch")
        fi
        if [[ -n "$gpu" ]]; then
            labels+=("fluxibri.ai/gpu-enabled=true" "fluxibri.ai/gpu-type=$gpu")
        else
            labels+=("fluxibri.ai/gpu-enabled=false")
        fi

        label_csv=""
        if [[ ${#labels[@]} -gt 0 ]]; then
            label_csv=$(IFS=,; echo "${labels[*]}")
        fi

        echo "${ip},${ssh_user},${inventory_role},${name},${label_csv}"
    done <<< "$node_lines"
} > "$OUTPUT_PATH"

echo "Wrote inventory: $OUTPUT_PATH"
