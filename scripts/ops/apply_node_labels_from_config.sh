#!/usr/bin/env bash
# Apply node labels from deploy/k3s/config-global.yaml (idempotent).

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
CONFIG_GLOBAL_LIB="$REPO_ROOT/scripts/ops/lib/config_global.sh"

CONFIG_PATH=""
DRY_RUN=false
MATCH_MODE="auto" # auto | ip | name

show_help() {
    cat <<'EOF'
Usage: apply_node_labels_from_config.sh [OPTIONS]

Options:
  --config PATH   Path to config-global.yaml (default: repo deploy/k3s/config-global.yaml)
  --match MODE    Match nodes by ip, name, or auto (default: auto)
  --dry-run       Print kubectl commands without executing
  --help          Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --config)
            CONFIG_PATH="$2"
            shift 2
            ;;
        --match)
            MATCH_MODE="$2"
            shift 2
            ;;
        --dry-run)
            DRY_RUN=true
            shift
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

if ! command -v kubectl >/dev/null 2>&1; then
    echo "ERROR: kubectl not found." >&2
    exit 1
fi

if ! kubectl cluster-info >/dev/null 2>&1; then
    echo "ERROR: cannot connect to cluster (check kubeconfig)." >&2
    exit 1
fi

if [[ -f "$CONFIG_GLOBAL_LIB" ]]; then
    # shellcheck source=/dev/null
    source "$CONFIG_GLOBAL_LIB"
else
    echo "ERROR: config_global.sh not found at $CONFIG_GLOBAL_LIB" >&2
    exit 1
fi

if [[ -z "$CONFIG_PATH" ]]; then
    CONFIG_PATH="$(config_global_default_path)"
fi

if [[ ! -f "$CONFIG_PATH" ]]; then
    echo "ERROR: config-global.yaml not found at $CONFIG_PATH" >&2
    exit 1
fi

declare -A NODE_BY_IP
declare -A NODE_BY_NAME

while IFS='|' read -r node_name node_ip; do
    [[ -n "$node_name" ]] && NODE_BY_NAME["$node_name"]="$node_name"
    [[ -n "$node_ip" ]] && NODE_BY_IP["$node_ip"]="$node_name"
done < <(kubectl get nodes -o jsonpath='{range .items[*]}{.metadata.name}{"|"}{range .status.addresses[?(@.type=="InternalIP")]}{.address}{end}{"\n"}{end}')

if [[ ${#NODE_BY_NAME[@]} -eq 0 ]]; then
    echo "ERROR: no nodes found in the cluster." >&2
    exit 1
fi

apply_labels() {
    local target_node=$1
    shift
    local labels=("$@")

    if [[ "$DRY_RUN" == "true" ]]; then
        echo "kubectl label node $target_node ${labels[*]} --overwrite"
        return 0
    fi

    kubectl label node "$target_node" "${labels[@]}" --overwrite >/dev/null || return 1
}

echo "Applying labels from $CONFIG_PATH"

node_lines=$(config_global_nodes_full "$CONFIG_PATH" || true)
if [[ -z "$node_lines" ]]; then
    echo "ERROR: no nodes loaded from config-global.yaml (parser unavailable?)." >&2
    exit 1
fi

while IFS='|' read -r name ip arch role gpu_type ssd_type user; do
    [[ -z "$name" && -z "$ip" ]] && continue

    target=""
    case "$MATCH_MODE" in
        ip)
            [[ -n "$ip" ]] && target="${NODE_BY_IP[$ip]:-}"
            ;;
        name)
            [[ -n "$name" ]] && target="${NODE_BY_NAME[$name]:-}"
            ;;
        auto)
            [[ -n "$ip" ]] && target="${NODE_BY_IP[$ip]:-}"
            if [[ -z "$target" && -n "$name" ]]; then
                target="${NODE_BY_NAME[$name]:-}"
            fi
            ;;
        *)
            echo "ERROR: invalid --match value: $MATCH_MODE" >&2
            exit 1
            ;;
    esac

    if [[ -z "$target" ]]; then
        echo "WARN: no matching cluster node for config entry name='$name' ip='$ip'" >&2
        continue
    fi

    labels=()
    if [[ -n "$arch" ]]; then
        labels+=("fluxibri.ai/architecture=$arch")
    fi

    if [[ -n "$gpu_type" && "$gpu_type" != "none" ]]; then
        labels+=("fluxibri.ai/gpu-enabled=true" "fluxibri.ai/gpu-type=$gpu_type")
    else
        labels+=("fluxibri.ai/gpu-enabled=false" "fluxibri.ai/gpu-type-")
    fi

    if [[ -n "$ssd_type" ]]; then
        labels+=("fluxibri.ai/ssd-type=$ssd_type")
        if [[ "$ssd_type" == "nvme" ]]; then
            labels+=("fluxibri.ai/model-cache=true")
        fi
    fi

    if [[ "$role" == "control-plane" ]]; then
        labels+=("node-role.kubernetes.io/control-plane=true")
    fi

    if [[ ${#labels[@]} -eq 0 ]]; then
        echo "WARN: no labels to apply for node '$target'" >&2
        continue
    fi

    if apply_labels "$target" "${labels[@]}"; then
        echo "OK: labeled $target"
    else
        echo "WARN: failed to label $target" >&2
    fi
done <<< "$node_lines"

echo "Done."
