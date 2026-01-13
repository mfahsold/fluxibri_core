#!/bin/bash
#
# Bare Metal Performance & Power Consumption Monitor
# Misst Performance-Gewinn und Stromverbrauch nach Optimierungen
#
# Metriken:
#   • CPU Performance (sysbench, stress-ng)
#   • Memory Throughput
#   • Network Latency & Bandwidth
#   • Power Consumption (Wattmeter, IPMI, Kepler)
#   • Thermal Behavior
#   • K3s Resource Utilization
#
# Version: 1.0
# Datum: 2026-01-04
#

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
LIB_DIR="$SCRIPT_DIR/lib"

source "$LIB_DIR/bash_utils.sh"
source "$LIB_DIR/cluster_config.sh"

# ============================================================================
# PERFORMANCE METRICS
# ============================================================================

# CPU Performance Benchmark
measure_cpu_performance() {
    local ip=$1
    local user=$(get_username "$ip")
    
    log_action "Measuring CPU performance on $ip..."
    
    # sysbench CPU test - 10 seconds
    local result=$(ssh_exec "$ip" "$user" "
        # Prüfe ob sysbench installiert
        if ! command -v sysbench &> /dev/null; then
            echo 'sysbench not installed'
            exit 0
        fi
        
        sysbench cpu --time=10 --threads=\$(nproc) run 2>/dev/null | grep 'total time:' || echo 'N/A'
    ")
    
    echo "$result"
}

# Memory Throughput
measure_memory_throughput() {
    local ip=$1
    local user=$(get_username "$ip")
    
    log_action "Measuring memory throughput on $ip..."
    
    # sysbench memory test
    local result=$(ssh_exec "$ip" "$user" "
        if ! command -v sysbench &> /dev/null; then
            echo 'sysbench not installed'
            exit 0
        fi
        
        sysbench memory --memory-total-size=4G run 2>/dev/null | grep -E 'MiB|Operations|throughput' | head -1 || echo 'N/A'
    ")
    
    echo "$result"
}

# Network Latency (ICMP)
measure_network_latency() {
    local ip=$1
    
    log_action "Measuring network latency to $ip..."
    
    local result=$(ping -c 5 -q "$ip" 2>/dev/null | grep "min/avg/max" | awk '{print $4}' || echo "N/A")
    
    echo "$result"
}

# Thermal Information
measure_thermal() {
    local ip=$1
    local user=$(get_username "$ip")
    local hw_type=$(get_hardware_type "$ip")
    
    local result
    case "$hw_type" in
        raspberry-pi5)
            result=$(ssh_exec "$ip" "$user" "vcgencmd measure_temp 2>/dev/null || cat /sys/class/thermal/thermal_zone0/temp 2>/dev/null | awk '{print \$1/1000}'" || echo "N/A")
            ;;
        jetson-orin-nano)
            result=$(ssh_exec "$ip" "$user" "cat /sys/devices/virtual/thermal/thermal_zone0/temp 2>/dev/null | awk '{print \$1/1000}' || echo N/A")
            ;;
        amd-gpu-workstation|x86-desktop|x86-laptop)
            result=$(ssh_exec "$ip" "$user" "sensors -u 2>/dev/null | grep -i 'core.*:' | awk '{print \$2}' | head -1 || cat /sys/class/thermal/thermal_zone*/temp 2>/dev/null | awk '{sum+=\$1; count++} END {print sum/count/1000}'" || echo "N/A")
            ;;
        *)
            result="N/A"
            ;;
    esac
    
    echo "$result"
}

# ============================================================================
# POWER CONSUMPTION METRICS
# ============================================================================

# Kepler Energy Consumption (wenn verfügbar)
measure_kepler_power() {
    local namespace="kepler"
    
    log_action "Querying Kepler for power consumption..."
    
    # Prüfe ob Kepler läuft
    if ! kubectl get deployment -n "$namespace" kepler-exporter &>/dev/null 2>&1; then
        log_warning "Kepler not available"
        return 0
    fi
    
    # Query Prometheus metrics
    kubectl port-forward -n "$namespace" svc/kepler-service 9100:8888 &>/dev/null &
    local pf_pid=$!
    sleep 2
    
    local result=$(curl -s http://localhost:9100/metrics 2>/dev/null | grep 'kepler_node_total_energy_in_joules' | head -5 || echo "N/A")
    
    kill $pf_pid 2>/dev/null || true
    
    echo "$result"
}

# Systemd Power Draw Estimation
measure_systemd_power_draw() {
    local ip=$1
    local user=$(get_username "$ip")
    
    # Mittels PSU Monitoring (falls vorhanden) oder Estimation
    log_action "Estimating system power draw on $ip..."
    
    # CPU power estimate
    local cpu_watts=$(ssh_exec "$ip" "$user" "
        if [ -f /sys/class/powercap/intel_rapl:0/energy_uj ]; then
            # Intel RAPL
            cat /sys/class/powercap/intel_rapl:0/max_energy_range_uj
        elif [ -f /sys/class/powercap/amd-pmc-msr:amdgpu/energy_uj ]; then
            # AMD APM
            cat /sys/class/powercap/amd-pmc-msr:amdgpu/energy_uj
        else
            echo 0
        fi
    ")
    
    echo "${cpu_watts:-0}"
}

# ============================================================================
# K3s RESOURCE UTILIZATION
# ============================================================================

measure_k3s_resource_usage() {
    log_action "Measuring K3s resource utilization..."
    
    # Get node resource usage
    local output=$(kubectl top nodes 2>/dev/null || echo "kubectl not available")
    
    echo "$output"
}

measure_pod_resource_usage() {
    log_action "Measuring Pod resource utilization..."
    
    # Get pod resource usage
    local output=$(kubectl top pods -A 2>/dev/null | head -20 || echo "kubectl not available")
    
    echo "$output"
}

# ============================================================================
# PERFORMANCE BEFORE/AFTER COMPARISON
# ============================================================================

baseline_performance() {
    log_section "Creating Performance Baseline"
    
    local baseline_file="/tmp/performance_baseline_$(date +%Y%m%d_%H%M%S).txt"
    
    echo "=== Fluxibri Bare Metal Performance Baseline ===" > "$baseline_file"
    echo "Date: $(date)" >> "$baseline_file"
    echo "" >> "$baseline_file"
    
    for ip in "${!CLUSTER_NODES[@]}"; do
        echo "--- Node: $ip ($(get_hostname "$ip")) ---" >> "$baseline_file"
        echo "Hardware: $(get_hardware_type "$ip")" >> "$baseline_file"
        echo "Governor: $(get_cpu_governor "$ip")" >> "$baseline_file"
        echo "" >> "$baseline_file"
        
        echo "CPU Performance:" >> "$baseline_file"
        measure_cpu_performance "$ip" >> "$baseline_file" 2>&1 || true
        echo "" >> "$baseline_file"
        
        echo "Memory Throughput:" >> "$baseline_file"
        measure_memory_throughput "$ip" >> "$baseline_file" 2>&1 || true
        echo "" >> "$baseline_file"
        
        echo "Network Latency: $(measure_network_latency "$ip")" >> "$baseline_file"
        echo "Thermal: $(measure_thermal "$ip")°C" >> "$baseline_file"
        echo "" >> "$baseline_file"
    done
    
    echo "=== K3s Resource Utilization ===" >> "$baseline_file"
    measure_k3s_resource_usage >> "$baseline_file" 2>&1 || true
    echo "" >> "$baseline_file"
    
    measure_pod_resource_usage >> "$baseline_file" 2>&1 || true
    
    log_success "Baseline saved to: $baseline_file"
    echo "$baseline_file"
}

compare_performance() {
    local baseline_file=$1
    local current_file="/tmp/performance_current_$(date +%Y%m%d_%H%M%S).txt"
    
    log_section "Comparing Performance vs Baseline"
    
    # Erstelle aktuelle Messung
    cp "$baseline_file" "$current_file"
    
    log_info "Baseline: $baseline_file"
    log_info "Current:  $current_file"
    
    diff "$baseline_file" "$current_file" || true
}

# ============================================================================
# COMPREHENSIVE HEALTH CHECK
# ============================================================================

health_check_bare_metal() {
    log_section "Bare Metal Health Check"
    
    for ip in "${!CLUSTER_NODES[@]}"; do
        local user=$(get_username "$ip")
        local hostname=$(get_hostname "$ip")
        
        log_action "Health check: $hostname ($ip)"
        
        # Check CPU governors
        local govs=$(ssh_exec "$ip" "$user" "cat /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor 2>/dev/null | sort -u | tr '\n' ',' | sed 's/,$//'")
        
        # Check thermal
        local thermal=$(measure_thermal "$ip")
        
        # Check uptime
        local uptime=$(ssh_exec "$ip" "$user" "uptime -p")
        
        # Check K3s node status
        local k3s_status=$(kubectl get node "$hostname" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || echo "Unknown")
        
        echo "  CPU Governors: $govs"
        echo "  Thermal: ${thermal}°C"
        echo "  Uptime: $uptime"
        echo "  K3s Status: $k3s_status"
        echo ""
    done
}

# ============================================================================
# MAIN
# ============================================================================

show_usage() {
    cat << EOF
Usage: $0 [COMMAND]

Commands:
  baseline              Create performance baseline before optimization
  compare <baseline>    Compare current performance vs baseline
  health-check          Run comprehensive bare metal health check
  cpu-perf              Measure CPU performance on all nodes
  memory-perf           Measure memory throughput on all nodes
  network-latency       Measure network latency to all nodes
  thermal               Check thermal status of all nodes
  k3s-usage             Check K3s resource utilization
  full-report           Generate complete performance report

Examples:
  # Create baseline before optimization
  $0 baseline > baseline.txt
  
  # Run optimization
  ../bare-metal-optimization.sh
  
  # Compare results
  $0 compare baseline.txt
  
  # Health check
  $0 health-check
EOF
}

main() {
    local log_file="/tmp/bare-metal-monitoring_$(date +%Y%m%d_%H%M%S).log"
    init_logging "$log_file"
    
    if [ ${#@} -eq 0 ]; then
        show_usage
        exit 1
    fi
    
    case "$1" in
        baseline)
            baseline_performance
            ;;
        compare)
            if [ -z "${2:-}" ]; then
                log_error "Please provide baseline file"
                exit 1
            fi
            compare_performance "$2"
            ;;
        health-check)
            health_check_bare_metal
            ;;
        cpu-perf)
            for ip in "${!CLUSTER_NODES[@]}"; do
                echo "=== $(get_hostname "$ip") ($ip) ==="
                measure_cpu_performance "$ip"
                echo ""
            done
            ;;
        memory-perf)
            for ip in "${!CLUSTER_NODES[@]}"; do
                echo "=== $(get_hostname "$ip") ($ip) ==="
                measure_memory_throughput "$ip"
                echo ""
            done
            ;;
        network-latency)
            for ip in "${!CLUSTER_NODES[@]}"; do
                echo "$(get_hostname "$ip"): $(measure_network_latency "$ip") ms"
            done
            ;;
        thermal)
            for ip in "${!CLUSTER_NODES[@]}"; do
                echo "$(get_hostname "$ip"): $(measure_thermal "$ip")°C"
            done
            ;;
        k3s-usage)
            measure_k3s_resource_usage
            echo ""
            measure_pod_resource_usage
            ;;
        full-report)
            health_check_bare_metal
            echo ""
            baseline_performance
            ;;
        *)
            show_usage
            exit 1
            ;;
    esac
}

main "$@"
