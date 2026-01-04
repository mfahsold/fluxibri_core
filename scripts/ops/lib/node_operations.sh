#!/bin/bash
#
# Node Operations Library
# Zentrale Funktionen für Node-Operationen
#
# Version: 1.0
# Datum: 2026-01-04
#

# ============================================================================
# NODE OPERATIONS
# ============================================================================

# Check if node is reachable
check_node_reachable() {
    local ip=$1
    if is_host_reachable "$ip"; then
        return 0
    else
        log_error "Node $ip not reachable"
        return 1
    fi
}

# Get node info
get_node_info() {
    local ip=$1
    local user=$(get_username "$ip")
    
    log_debug "Fetching node info for $ip..."
    
    ssh_exec "$ip" "$user" "uname -a"
}

# Get node kernel version
get_kernel_version() {
    local ip=$1
    local user=$(get_username "$ip")
    
    ssh_exec "$ip" "$user" "uname -r"
}

# Get node OS info
get_os_info() {
    local ip=$1
    local user=$(get_username "$ip")
    
    ssh_exec "$ip" "$user" "cat /etc/os-release | grep PRETTY_NAME | cut -d'=' -f2"
}

# Get CPU count
get_cpu_count() {
    local ip=$1
    local user=$(get_username "$ip")
    
    ssh_exec "$ip" "$user" "nproc"
}

# Get memory (MB)
get_memory_mb() {
    local ip=$1
    local user=$(get_username "$ip")
    
    ssh_exec "$ip" "$user" "free -m | grep Mem | awk '{print \$2}'"
}

# ============================================================================
# CPU GOVERNOR OPERATIONS
# ============================================================================

# Get current CPU governor
get_current_cpu_governor() {
    local ip=$1
    local user=$(get_username "$ip")
    
    ssh_exec "$ip" "$user" "cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null"
}

# Set CPU governor (temporary, until next reboot)
set_cpu_governor_temp() {
    local ip=$1
    local user=$(get_username "$ip")
    local governor=$2
    
    log_action "Setting CPU governor to $governor on $ip (temporary)..."
    ssh_exec "$ip" "$user" "echo $governor | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor > /dev/null"
}

# Create systemd service for persistent CPU governor
set_cpu_governor_persistent() {
    local ip=$1
    local user=$(get_username "$ip")
    local governor=$2
    
    log_action "Creating persistent CPU governor service on $ip ($governor)..."
    
    local service_content='[Unit]
Description=Set CPU Governor to '"$governor"'
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
ExecStart=/bin/bash -c '"'"'for cpu in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do echo '"$governor"' > $cpu 2>/dev/null; done'"'"'
RemainAfterExit=yes
StandardOutput=journal

[Install]
WantedBy=multi-user.target'
    
    # Write service file
    ssh_exec "$ip" "$user" "cat > /tmp/cpu-governor.service << 'SERVICEOF'
$service_content
SERVICEOF"
    
    # Install service
    ssh_exec "$ip" "$user" "sudo mv /tmp/cpu-governor.service /etc/systemd/system/"
    ssh_exec "$ip" "$user" "sudo systemctl daemon-reload"
    ssh_exec "$ip" "$user" "sudo systemctl enable cpu-governor.service"
    ssh_exec "$ip" "$user" "sudo systemctl start cpu-governor.service"
    
    # Verify
    sleep 1
    local result=$(get_current_cpu_governor "$ip")
    if [ "$result" = "$governor" ]; then
        log_success "CPU governor persistent on $ip: $governor"
        return 0
    else
        log_warning "Verification failed on $ip (current: $result)"
        return 1
    fi
}

# ============================================================================
# REBOOT OPERATIONS
# ============================================================================

# Reboot node
reboot_node() {
    local ip=$1
    local user=$(get_username "$ip")
    
    log_action "Rebooting $ip as user $user..."
    ssh_exec "$ip" "$user" "sudo reboot" &
}

# Reboot all nodes
reboot_all_nodes() {
    log_section "Rebooting all nodes"
    
    read -p "WARNING: All nodes will be rebooted! Continue? [y/N] " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Yy]$ ]]; then
        log_warning "Reboot cancelled"
        return 0
    fi
    
    log_info "Sending reboot commands..."
    
    for_all_nodes reboot_node
    wait
    
    log_success "Reboot commands sent to all nodes!"
    log_info "Waiting 60 seconds before cluster health check..."
    sleep 60
}

# Wait for node to be ready
wait_for_node_ready() {
    local ip=$1
    local timeout=${2:-300}  # Default 5 minutes
    local elapsed=0
    
    while [ $elapsed -lt $timeout ]; do
        if is_host_reachable "$ip"; then
            log_success "Node $ip is ready"
            return 0
        fi
        
        log_debug "Waiting for node $ip... ($elapsed/$timeout)"
        sleep 5
        elapsed=$((elapsed + 5))
    done
    
    log_error "Node $ip did not become ready within $timeout seconds"
    return 1
}

# Wait for all nodes to be ready
wait_for_all_nodes_ready() {
    log_section "Waiting for all nodes to be ready"
    
    local failed_nodes=()
    
    for ip in "${!CLUSTER_NODES[@]}"; do
        if ! wait_for_node_ready "$ip" 300; then
            failed_nodes+=("$ip")
        fi
    done
    
    if [ ${#failed_nodes[@]} -eq 0 ]; then
        log_success "All nodes are ready!"
        return 0
    else
        log_error "Failed nodes: ${failed_nodes[*]}"
        return 1
    fi
}

# ============================================================================
# EXPORT FUNCTIONS
# ============================================================================

export -f check_node_reachable
export -f get_node_info
export -f get_kernel_version
export -f get_os_info
export -f get_cpu_count
export -f get_memory_mb
export -f get_current_cpu_governor
export -f set_cpu_governor_temp
export -f set_cpu_governor_persistent
export -f reboot_node
export -f reboot_all_nodes
export -f wait_for_node_ready
export -f wait_for_all_nodes_ready
