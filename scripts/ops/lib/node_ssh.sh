#!/usr/bin/env bash
#
# Shared helpers for resolving node SSH targets from deploy/k3s/config-global.yaml.
#

node_ssh_lib_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [[ -f "${node_ssh_lib_dir}/config_global.sh" ]]; then
    # shellcheck source=/dev/null
    source "${node_ssh_lib_dir}/config_global.sh"
fi

node_ssh_default_config() {
    if declare -F config_global_default_path >/dev/null 2>&1; then
        config_global_default_path
        return 0
    fi

    local repo_root
    repo_root="$(cd "${node_ssh_lib_dir}/../../.." && pwd)"
    echo "${repo_root}/deploy/k3s/config-global.yaml"
}

node_ssh_config_path() {
    if [[ -n "${CONFIG_GLOBAL:-}" ]]; then
        echo "$CONFIG_GLOBAL"
        return 0
    fi

    node_ssh_default_config
}

node_ssh_lines() {
    local config_path="${1:-$(node_ssh_config_path)}"

    if ! declare -F config_global_nodes_full >/dev/null 2>&1; then
        return 0
    fi

    config_global_nodes_full "$config_path" 2>/dev/null || true
}

node_ssh_match_line() {
    local node_ref="$1"
    local config_path="${2:-$(node_ssh_config_path)}"
    local line name ip _arch _role _gpu_type _ssd_type _user

    while IFS= read -r line; do
        [[ -z "$line" ]] && continue
        IFS='|' read -r name ip _arch _role _gpu_type _ssd_type _user <<< "$line"
        if [[ "$node_ref" == "$name" || "$node_ref" == "$ip" ]]; then
            printf '%s\n' "$line"
            return 0
        fi
    done < <(node_ssh_lines "$config_path")

    return 1
}

node_ssh_name() {
    local node_ref="$1"
    local config_path="${2:-$(node_ssh_config_path)}"
    local line name ip _arch _role _gpu_type _ssd_type _user

    line="$(node_ssh_match_line "$node_ref" "$config_path" || true)"
    if [[ -n "$line" ]]; then
        IFS='|' read -r name ip _arch _role _gpu_type _ssd_type _user <<< "$line"
        printf '%s\n' "$name"
        return 0
    fi

    printf '%s\n' "$node_ref"
}

node_ssh_ip() {
    local node_ref="$1"
    local config_path="${2:-$(node_ssh_config_path)}"
    local line name ip _arch _role _gpu_type _ssd_type _user

    line="$(node_ssh_match_line "$node_ref" "$config_path" || true)"
    if [[ -n "$line" ]]; then
        IFS='|' read -r name ip _arch _role _gpu_type _ssd_type _user <<< "$line"
        printf '%s\n' "$ip"
        return 0
    fi

    printf '%s\n' "$node_ref"
}

node_ssh_user() {
    local node_ref="$1"
    local config_path="${2:-$(node_ssh_config_path)}"
    local line name ip _arch _role _gpu_type _ssd_type user

    if [[ -n "${SSH_USER:-}" ]]; then
        printf '%s\n' "$SSH_USER"
        return 0
    fi

    line="$(node_ssh_match_line "$node_ref" "$config_path" || true)"
    if [[ -n "$line" ]]; then
        IFS='|' read -r name ip _arch _role _gpu_type _ssd_type user <<< "$line"
        if [[ -n "$user" ]]; then
            printf '%s\n' "$user"
            return 0
        fi
    fi

    id -un
}

node_ssh_target() {
    local node_ref="$1"
    local config_path="${2:-$(node_ssh_config_path)}"
    local user ip

    user="$(node_ssh_user "$node_ref" "$config_path")"
    ip="$(node_ssh_ip "$node_ref" "$config_path")"
    printf '%s@%s\n' "$user" "$ip"
}

node_ssh_all_names() {
    local config_path="${1:-$(node_ssh_config_path)}"
    local line name ip _arch _role _gpu_type _ssd_type _user

    while IFS= read -r line; do
        [[ -z "$line" ]] && continue
        IFS='|' read -r name ip _arch _role _gpu_type _ssd_type _user <<< "$line"
        printf '%s\n' "$name"
    done < <(node_ssh_lines "$config_path")
}

node_ssh_control_planes() {
    local config_path="${1:-$(node_ssh_config_path)}"
    local line name ip _arch role _gpu_type _ssd_type _user

    while IFS= read -r line; do
        [[ -z "$line" ]] && continue
        IFS='|' read -r name ip _arch role _gpu_type _ssd_type _user <<< "$line"
        if [[ "$role" == "control-plane" ]]; then
            printf '%s\n' "$name"
        fi
    done < <(node_ssh_lines "$config_path")
}
