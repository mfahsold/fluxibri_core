#!/bin/bash
#
# Fluxibri Cluster Operations Orchestrator
# Zentrale Verwaltung aller Cluster-Operationen
#
# Verwendung:
#   ./fluxibri-ops.sh cpu-governors       - CPU Governors konfigurieren
#   ./fluxibri-ops.sh cpu-governors-check - Aktuelle CPU Governors prüfen
#   ./fluxibri-ops.sh reboot-all          - Alle Nodes neu starten
#   ./fluxibri-ops.sh cluster-status      - Cluster-Status prüfen
#
# Version: 1.0
# Datum: 2026-01-04
#

set -euo pipefail

# Script directory
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
LIB_DIR="$SCRIPT_DIR/lib"

# Load libraries
source "$LIB_DIR/bash_utils.sh"
source "$LIB_DIR/cluster_config.sh"
source "$LIB_DIR/node_operations.sh"

# ============================================================================
# COMMAND: CPU GOVERNORS
# ============================================================================

cmd_cpu_governors() {
    log_section "Configure CPU Governors Persistently"
    
    for ip in "${!CLUSTER_NODES[@]}"; do
        local governor=$(get_cpu_governor "$ip")
        set_cpu_governor_persistent "$ip" "$governor" || true
    done
    
    log_success "CPU Governors configured!"
}

# ============================================================================
# COMMAND: CPU GOVERNORS CHECK
# ============================================================================

cmd_cpu_governors_check() {
    log_section "Check Current CPU Governors"
    
    echo "CPU Governor Status:"
    echo "────────────────────────────────────────────────────────────────"
    
    for ip in "${!CLUSTER_NODES[@]}"; do
        local hostname=$(get_hostname "$ip")
        local expected=$(get_cpu_governor "$ip")
        local actual=$(get_current_cpu_governor "$ip" || echo "ERROR")
        
        local status="✓"
        if [ "$actual" != "$expected" ]; then
            status="✗"
        fi
        
        printf "  [%s] %-20s: %-15s (expected: %s)\n" "$status" "$hostname" "$actual" "$expected"
    done
    
    echo ""
}

# ============================================================================
# COMMAND: REBOOT ALL
# ============================================================================

cmd_reboot_all() {
    reboot_all_nodes
    
    log_info "Waiting for all nodes to become ready..."
    wait_for_all_nodes_ready
    
    # Check cluster status
    log_section "Cluster Status After Reboot"
    if command_exists kubectl; then
        kubectl get nodes -o wide
    else
        log_warning "kubectl not found, skipping Kubernetes status check"
    fi
}

# ============================================================================
# COMMAND: CLUSTER STATUS
# ============================================================================

cmd_cluster_status() {
    log_section "Cluster Node Status"
    
    echo "Node Information:"
    echo "────────────────────────────────────────────────────────────────"
    
    for ip in "${!CLUSTER_NODES[@]}"; do
        local hostname=$(get_hostname "$ip")
        local user=$(get_username "$ip")
        
        if check_node_reachable "$ip"; then
            local kernel=$(get_kernel_version "$ip" || echo "N/A")
            local cpus=$(get_cpu_count "$ip" || echo "N/A")
            local mem=$(get_memory_mb "$ip" || echo "N/A")
            local gov=$(get_current_cpu_governor "$ip" || echo "N/A")
            
            printf "  %-20s [%s] Kernel: %-20s CPU: %s  Mem: %sGB  Governor: %s\n" \
                "$hostname" "$ip" "$kernel" "$cpus" "$((mem / 1024))" "$gov"
        else
            printf "  %-20s [%s] NOT REACHABLE\n" "$hostname" "$ip"
        fi
    done
    
    echo ""
    
    # Kubernetes cluster status
    if command_exists kubectl; then
        log_section "Kubernetes Cluster Status"
        kubectl get nodes -o wide
    fi
}

# ============================================================================
# COMMAND: NODE INFO
# ============================================================================

cmd_node_info() {
    local ip=$1
    
    if [ -z "$ip" ]; then
        log_error "Usage: $0 node-info <IP>"
        return 1
    fi
    
    log_section "Node Information: $ip"
    
    if ! check_node_reachable "$ip"; then
        log_error "Node not reachable"
        return 1
    fi
    
    local hostname=$(get_hostname "$ip")
    local user=$(get_username "$ip")
    local hw_type=$(get_hardware_type "$ip")
    local role=$(get_node_role "$ip")
    local governor=$(get_cpu_governor "$ip")
    
    echo "Node Details:"
    echo "  Hostname:      $hostname"
    echo "  IP:            $ip"
    echo "  User:          $user"
    echo "  Hardware:      $hw_type"
    echo "  Role:          $role"
    echo "  Desired Governor: $governor"
    echo ""
    
    echo "System Information:"
    echo "  Kernel:        $(get_kernel_version "$ip" || echo "N/A")"
    echo "  OS:            $(get_os_info "$ip" || echo "N/A")"
    echo "  CPUs:          $(get_cpu_count "$ip" || echo "N/A")"
    echo "  Memory:        $(get_memory_mb "$ip" || echo "N/A") MB"
    echo "  CPU Governor:  $(get_current_cpu_governor "$ip" || echo "N/A")"
    echo ""
}

# ============================================================================
# HELP
# ============================================================================

show_help() {
    cat << 'EOF'
╔════════════════════════════════════════════════════════════════════════════╗
║        Fluxibri Cluster Operations Orchestrator                            ║
║        Zentrale Verwaltung aller Cluster-Operationen                       ║
╚════════════════════════════════════════════════════════════════════════════╝

COMMANDS:
────────────────────────────────────────────────────────────────────────────

  cpu-governors
      Configure CPU Governors persistently on all nodes

  cpu-governors-check
      Check current CPU Governor status on all nodes

  reboot-all
      Reboot all nodes and wait until they're ready

  cluster-status
      Show status of all cluster nodes

  node-info <IP>
      Show detailed information for a specific node

  help
      Show this help message

EXAMPLES:
────────────────────────────────────────────────────────────────────────────

  ./fluxibri-ops.sh cpu-governors
  ./fluxibri-ops.sh cpu-governors-check
  ./fluxibri-ops.sh reboot-all
  ./fluxibri-ops.sh cluster-status
  ./fluxibri-ops.sh node-info 192.168.1.16

EOF
}

# ============================================================================
# MAIN
# ============================================================================

main() {
    local command=${1:-help}
    
    # Initialize logging
    local log_file="/tmp/fluxibri-ops_$(date +%Y%m%d_%H%M%S).log"
    init_logging "$log_file"
    
    case "$command" in
        cpu-governors)
            cmd_cpu_governors
            ;;
        cpu-governors-check)
            cmd_cpu_governors_check
            ;;
        reboot-all)
            cmd_reboot_all
            ;;
        cluster-status)
            cmd_cluster_status
            ;;
        node-info)
            cmd_node_info "$2"
            ;;
        help|-h|--help)
            show_help
            ;;
        *)
            log_error "Unknown command: $command"
            show_help
            exit 1
            ;;
    esac
    
    log_info "Log file: $log_file"
}

main "$@"
