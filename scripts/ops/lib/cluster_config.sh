#!/bin/bash
#
# Cluster Configuration Library
# Zentrale Quelle für Node-Konfigurationen
#
# Version: 1.0
# Datum: 2026-01-04
#

# ============================================================================
# CLUSTER NODE CONFIGURATION
# Format: IP:HOSTNAME:USER:HARDWARE_TYPE:ROLE:CPU_GOVERNOR
# ============================================================================

declare -gA CLUSTER_NODES=(
    # Control Plane
    ["192.168.1.12"]="raspillm8850:codeai:raspberry-pi5:control-plane:performance"
    
    # GPU/Inference Workers
    ["192.168.1.16"]="codeai-fluxibriserver:codeai:amd-gpu-workstation:worker:performance"
    ["192.168.1.15"]="codeaijetson-desktop:codeaijetson:jetson-orin-nano:worker:performance"
    
    # Regular Workers
    ["192.168.1.37"]="codeai-worker-amd64:codeai:x86-desktop:worker:performance"
    ["192.168.1.157"]="codeai-esprimo-q958:codeai:x86-desktop:worker:performance"
    ["192.168.1.237"]="codeai-thinkpad-t14s-gen-6:codeai:x86-laptop:worker:schedutil"
    ["192.168.1.17"]="pi-worker-1:codeai:raspberry-pi5:worker:performance"
    ["192.168.1.240"]="codeai:codeai:x86-desktop:worker:performance"
)

# ============================================================================
# NODE ACCESSOR FUNCTIONS
# ============================================================================

# Get hostname by IP
get_hostname() {
    local ip=$1
    echo "${CLUSTER_NODES[$ip]}" | cut -d: -f1
}

# Get username by IP
get_username() {
    local ip=$1
    echo "${CLUSTER_NODES[$ip]}" | cut -d: -f2
}

# Get hardware type by IP
get_hardware_type() {
    local ip=$1
    echo "${CLUSTER_NODES[$ip]}" | cut -d: -f3
}

# Get node role (control-plane, worker)
get_node_role() {
    local ip=$1
    echo "${CLUSTER_NODES[$ip]}" | cut -d: -f4
}

# Get desired CPU governor by IP
get_cpu_governor() {
    local ip=$1
    echo "${CLUSTER_NODES[$ip]}" | cut -d: -f5
}

# ============================================================================
# NODE ITERATION HELPERS
# ============================================================================

# Iterate over all nodes
for_all_nodes() {
    local callback=$1
    for ip in "${!CLUSTER_NODES[@]}"; do
        $callback "$ip"
    done
}

# Iterate over worker nodes only
for_worker_nodes() {
    local callback=$1
    for ip in "${!CLUSTER_NODES[@]}"; do
        if [ "$(get_node_role "$ip")" = "worker" ]; then
            $callback "$ip"
        fi
    done
}

# Iterate over control plane nodes only
for_control_plane_nodes() {
    local callback=$1
    for ip in "${!CLUSTER_NODES[@]}"; do
        if [ "$(get_node_role "$ip")" = "control-plane" ]; then
            $callback "$ip"
        fi
    done
}

# Iterate over nodes by hardware type
for_hardware_type() {
    local hw_type=$1
    local callback=$2
    for ip in "${!CLUSTER_NODES[@]}"; do
        if [ "$(get_hardware_type "$ip")" = "$hw_type" ]; then
            $callback "$ip"
        fi
    done
}

# ============================================================================
# EXPORT FUNCTIONS
# ============================================================================

export -f get_hostname
export -f get_username
export -f get_hardware_type
export -f get_node_role
export -f get_cpu_governor
export -f for_all_nodes
export -f for_worker_nodes
export -f for_control_plane_nodes
export -f for_hardware_type
