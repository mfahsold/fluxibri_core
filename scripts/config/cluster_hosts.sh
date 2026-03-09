#!/usr/bin/env bash
#
# Compatibility host inventory for older ops scripts.
# Canonical source: deploy/k3s/config-global.yaml
#

cluster_hosts_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cluster_hosts_repo_root="$(cd "${cluster_hosts_dir}/../.." && pwd)"
cluster_hosts_config_lib="${cluster_hosts_repo_root}/scripts/ops/lib/config_global.sh"

HOSTS_CONFIG=()
CONTROL_PLANE_IP="${CONTROL_PLANE_IP:-}"
INGRESS_IP="${INGRESS_IP:-}"

cluster_hosts_role_label() {
    local node_role="$1"
    local gpu_type="$2"

    if [[ "$node_role" == "control-plane" ]]; then
        printf '%s\n' "Control Plane"
        return 0
    fi

    case "$gpu_type" in
        nvidia-tegra|amd-rocm|qualcomm-adreno)
            printf '%s\n' "GPU Worker"
            ;;
        intel-igpu)
            printf '%s\n' "Inference Worker"
            ;;
        *)
            printf '%s\n' "Worker"
            ;;
    esac
}

cluster_hosts_load_from_config() {
    local line name ip arch node_role gpu_type ssd_type user label
    local first_worker_ip=""

    [[ -f "$cluster_hosts_config_lib" ]] || return 1

    # shellcheck source=/dev/null
    source "$cluster_hosts_config_lib"
    eval "$(config_global_export 2>/dev/null || true)"

    while IFS= read -r line; do
        [[ -z "$line" ]] && continue
        IFS='|' read -r name ip arch node_role gpu_type ssd_type user <<< "$line"
        [[ -n "$ip" ]] || continue

        label="$(cluster_hosts_role_label "$node_role" "$gpu_type")"
        HOSTS_CONFIG+=("${label}|${name}|${ip}|${user:-$(id -un)}")

        if [[ "$node_role" == "control-plane" && -z "$CONTROL_PLANE_IP" ]]; then
            CONTROL_PLANE_IP="$ip"
        fi

        if [[ "$node_role" != "control-plane" && -z "$first_worker_ip" ]]; then
            first_worker_ip="$ip"
        fi
    done < <(config_global_nodes_full 2>/dev/null || true)

    if [[ -z "$INGRESS_IP" ]]; then
        INGRESS_IP="${first_worker_ip:-${REGISTRY_EXTERNAL_IP:-${CONTROL_PLANE_HOST:-$CONTROL_PLANE_IP}}}"
    fi

    [[ ${#HOSTS_CONFIG[@]} -gt 0 ]]
}

cluster_hosts_load_from_kubectl() {
    local line name ip role

    command -v kubectl >/dev/null 2>&1 || return 1

    while IFS= read -r line; do
        [[ -z "$line" ]] && continue
        IFS='|' read -r name ip role <<< "$line"
        [[ -n "$ip" ]] || continue

        if [[ "$role" == "control-plane" ]]; then
            HOSTS_CONFIG+=("Control Plane|${name}|${ip}|$(id -un)")
            if [[ -z "$CONTROL_PLANE_IP" ]]; then
                CONTROL_PLANE_IP="$ip"
            fi
        else
            HOSTS_CONFIG+=("Worker|${name}|${ip}|$(id -un)")
            if [[ -z "$INGRESS_IP" ]]; then
                INGRESS_IP="$ip"
            fi
        fi
    done < <(
        kubectl get nodes -o jsonpath='{range .items[*]}{.metadata.name}{"|"}{.status.addresses[?(@.type=="InternalIP")].address}{"|"}{range $k,$v := .metadata.labels}{if eq $k "node-role.kubernetes.io/control-plane"}control-plane{end}{end}{"\n"}{end}' 2>/dev/null || true
    )

    if [[ -z "$INGRESS_IP" ]]; then
        INGRESS_IP="$CONTROL_PLANE_IP"
    fi

    [[ ${#HOSTS_CONFIG[@]} -gt 0 ]]
}

if ! cluster_hosts_load_from_config; then
    cluster_hosts_load_from_kubectl >/dev/null 2>&1 || true
fi

export CONTROL_PLANE_IP
export INGRESS_IP
