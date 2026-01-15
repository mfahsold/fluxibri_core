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
#
# IMPORTANT: Replace placeholder IPs with your actual cluster node IPs
# <CONTROL_PLANE_IP> - Control plane node IP
# <NFS_SERVER_IP>    - NFS/Storage server IP
# <CLUSTER_NODE_IP>  - Worker node IPs
#
# Example: ["192.168.1.12"]="hostname:user:hw-type:role:governor"
# ============================================================================

declare -gA CLUSTER_NODES=(
    # Control Plane
    # Replace <CONTROL_PLANE_IP> with your control plane IP (e.g., 192.168.1.12)
    ["<CONTROL_PLANE_IP>"]="<hostname>:<user>:raspberry-pi5:control-plane:performance"

    # GPU/Inference Workers
    # Replace <NFS_SERVER_IP> with your NFS/GPU server IP (e.g., 192.168.1.16)
    ["<NFS_SERVER_IP>"]="<hostname>:<user>:amd-gpu-workstation:worker:performance"
    # Replace <CLUSTER_NODE_IP> with your worker node IPs
    ["<CLUSTER_NODE_IP>"]="<hostname>:<user>:jetson-orin-nano:worker:performance"

    # Regular Workers
    # Add your worker nodes below with their IPs
    ["<CLUSTER_NODE_IP>"]="<hostname>:<user>:x86-desktop:worker:performance"
    ["<CLUSTER_NODE_IP>"]="<hostname>:<user>:x86-desktop:worker:performance"
    ["<CLUSTER_NODE_IP>"]="<hostname>:<user>:x86-laptop:worker:schedutil"
    ["<CLUSTER_NODE_IP>"]="<hostname>:<user>:raspberry-pi5:worker:performance"
    ["<CLUSTER_NODE_IP>"]="<hostname>:<user>:x86-desktop:worker:performance"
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
