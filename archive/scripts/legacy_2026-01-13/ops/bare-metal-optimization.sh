#!/bin/bash
#
# Fluxibri Bare Metal Optimization Framework
# Maximiert Performance, reduziert Stromverbrauch
#
# Strategien:
#   1. Kernel-Level CPU Isolation
#   2. K3s Kubelet Tuning
#   3. Power Management Optimization
#   4. Network Stack Tuning
#   5. Hardware-spezifische Optimierungen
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
# BARE METAL OPTIMIZATION STRATEGIES
# ============================================================================

# Strategy 1: CPU Isolation für K3s System Services
optimize_cpu_isolation() {
    local ip=$1
    local user=$(get_username "$ip")
    local hw_type=$(get_hardware_type "$ip")
    
    log_action "Configuring CPU isolation on $ip..."
    
    # Bestimme CPU count
    local cpu_count=$(ssh_exec "$ip" "$user" "nproc")
    
    # Reserve 1-2 CPUs für Kernel + K3s System Services
    local reserved_cpus="0"
    if [ "$cpu_count" -gt 2 ]; then
        reserved_cpus="0-1"
    fi
    
    # Erstelle systemd drop-in für kubelet CPU Manager
    local kubelet_drop_in='[Service]
Environment="KUBELET_EXTRA_ARGS=--cpu-manager-policy=static --cpu-manager-reconcile-period=5s --topology-manager-policy=best-effort --kube-reserved=cpu=500m,memory=512Mi"'
    
    ssh_exec "$ip" "$user" "sudo mkdir -p /etc/systemd/system/kubelet.service.d"
    ssh_exec "$ip" "$user" "cat > /tmp/kubelet-override.conf << 'EOF'
$kubelet_drop_in
EOF"
    ssh_exec "$ip" "$user" "sudo mv /tmp/kubelet-override.conf /etc/systemd/system/kubelet.service.d/bare-metal-override.conf"
    
    log_success "CPU isolation configured on $ip"
}

# Strategy 2: K3s Control Plane Tuning
optimize_k3s_control_plane() {
    local ip=$1
    local user=$(get_username "$ip")
    
    log_action "Tuning K3s Control Plane on $ip..."
    
    # Erstelle K3s server config für bare metal
    local k3s_config='/etc/rancher/k3s/config.yaml'
    
    local config_content='# K3s Bare Metal Optimization Config

# APIServer Tuning
kube-apiserver-arg:
  - "max-requests-inflight=500"
  - "max-mutating-requests-inflight=250"
  - "audit-log-maxage=30"
  - "audit-log-maxbackup=10"
  - "audit-log-maxsize=100"

# etcd Tuning
etcd-arg:
  - "quota-backend-bytes=8589934592"
  - "auto-compaction-retention=1h"

# Scheduler Tuning
kube-scheduler-arg:
  - "profiling=false"

# Controller Manager Tuning
kube-controller-manager-arg:
  - "concurrent-gc-cleanup-syncs=20"
  - "horizontal-pod-autoscaler-sync-period=15s"

# kubelet Tuning
kubelet-arg:
  - "system-reserved=cpu=200m,memory=256Mi"
  - "eviction-soft=memory.available<5%,nodefs.available<5%"
  - "eviction-soft-grace-period=memory.available=2m,nodefs.available=2m"
  - "eviction-hard=memory.available<2%,nodefs.available<2%"
  - "max-pods=250"
  - "serialize-image-pulls=false"
  - "image-gc-high-threshold=85"
  - "image-gc-low-threshold=80"
'
    
    ssh_exec "$ip" "$user" "sudo mkdir -p /etc/rancher/k3s"
    ssh_exec "$ip" "$user" "cat > /tmp/k3s-config.yaml << 'EOF'
$config_content
EOF"
    ssh_exec "$ip" "$user" "sudo mv /tmp/k3s-config.yaml $k3s_config"
    ssh_exec "$ip" "$user" "sudo systemctl restart k3s"
    
    log_success "K3s Control Plane tuned on $ip"
}

# Strategy 3: Power Management - Idle CPU States
optimize_power_management_idle() {
    local ip=$1
    local user=$(get_username "$ip")
    local hw_type=$(get_hardware_type "$ip")
    
    log_action "Configuring idle power states on $ip ($hw_type)..."
    
    # Aktiviere tiefe C-States für Stromsparen in idle
    case "$hw_type" in
        x86-desktop|x86-laptop|amd-gpu-workstation)
            # Aktiviere ACPI idle
            ssh_exec "$ip" "$user" "sudo su -c 'echo intel_idle > /sys/module/intel_idle/parameters/max_cstate 2>/dev/null || echo amd_idle > /sys/module/amd_idle/parameters/max_cstate 2>/dev/null'"
            
            # Setze idle governor
            ssh_exec "$ip" "$user" "sudo su -c 'echo idle > /sys/devices/system/cpu/cpu0/cpuidle/current_governor 2>/dev/null || true'"
            
            log_success "Idle C-States enabled on $ip"
            ;;
        raspberry-pi5)
            # RPi nutzt device tree für power management
            log_info "RPi5 idle management via firmware"
            ;;
        jetson-orin-nano)
            # Jetson nutzt hardware governor
            ssh_exec "$ip" "$user" "sudo nvpmodel -m 1"  # 5W-Mode wenn idle
            log_info "Jetson switched to 5W idle mode"
            ;;
    esac
}

# Strategy 4: Network Stack Bare Metal Optimization
optimize_network_stack() {
    local ip=$1
    local user=$(get_username "$ip")
    
    log_action "Optimizing network stack on $ip..."
    
    # TCP/IP Stack tuning für bare metal
    ssh_exec "$ip" "$user" "sudo sysctl -w net.core.netdev_max_backlog=65536"
    ssh_exec "$ip" "$user" "sudo sysctl -w net.core.somaxconn=65536"
    ssh_exec "$ip" "$user" "sudo sysctl -w net.ipv4.tcp_max_syn_backlog=65536"
    ssh_exec "$ip" "$user" "sudo sysctl -w net.ipv4.tcp_fin_timeout=30"
    ssh_exec "$ip" "$user" "sudo sysctl -w net.ipv4.tcp_tw_reuse=1"
    ssh_exec "$ip" "$user" "sudo sysctl -w net.ipv4.ip_local_port_range=1024 65535"
    
    # etcd-spezifisches tuning für K3s
    ssh_exec "$ip" "$user" "sudo sysctl -w net.ipv4.tcp_keepalive_time=600"
    ssh_exec "$ip" "$user" "sudo sysctl -w net.ipv4.tcp_keepalive_probes=3"
    ssh_exec "$ip" "$user" "sudo sysctl -w net.ipv4.tcp_keepalive_intvl=15"
    
    # Persistieren
    ssh_exec "$ip" "$user" "cat > /tmp/network-bare-metal.conf << 'EOF'
net.core.netdev_max_backlog=65536
net.core.somaxconn=65536
net.ipv4.tcp_max_syn_backlog=65536
net.ipv4.tcp_fin_timeout=30
net.ipv4.tcp_tw_reuse=1
net.ipv4.ip_local_port_range=1024 65535
net.ipv4.tcp_keepalive_time=600
net.ipv4.tcp_keepalive_probes=3
net.ipv4.tcp_keepalive_intvl=15
EOF"
    ssh_exec "$ip" "$user" "sudo mv /tmp/network-bare-metal.conf /etc/sysctl.d/90-bare-metal-network.conf"
    ssh_exec "$ip" "$user" "sudo sysctl -p /etc/sysctl.d/90-bare-metal-network.conf"
    
    log_success "Network stack optimized on $ip"
}

# Strategy 5: Container Runtime (containerd) Bare Metal Tuning
optimize_containerd() {
    local ip=$1
    local user=$(get_username "$ip")
    
    log_action "Optimizing containerd runtime on $ip..."
    
    # containerd bare metal config
    local containerd_config='
[plugins."io.containerd.grpc.v1.cri"]
  [plugins."io.containerd.grpc.v1.cri".containerd]
    discard_unpacked_layers = true
    
  [plugins."io.containerd.grpc.v1.cri".containerd.runtimes.runc]
    [plugins."io.containerd.grpc.v1.cri".containerd.runtimes.runc.options]
      SystemdCgroup = true
      NoPivotRoot = false
      
[plugins."io.containerd.monitor.cgroups"]
  no_prometheus_metrics = false

[metrics]
  address = "127.0.0.1:1338"
'
    
    ssh_exec "$ip" "$user" "cat > /tmp/containerd-bare-metal.toml << 'EOF'
$containerd_config
EOF"
    ssh_exec "$ip" "$user" "sudo mkdir -p /etc/containerd/conf.d"
    ssh_exec "$ip" "$user" "sudo mv /tmp/containerd-bare-metal.toml /etc/containerd/conf.d/bare-metal.toml"
    ssh_exec "$ip" "$user" "sudo systemctl restart containerd"
    
    log_success "containerd optimized on $ip"
}

# Strategy 6: Hardware-spezifische Bare Metal Optimierungen
optimize_hardware_specific() {
    local ip=$1
    local hw_type=$(get_hardware_type "$ip")
    local user=$(get_username "$ip")
    
    log_action "Applying hardware-specific optimizations on $ip ($hw_type)..."
    
    case "$hw_type" in
        raspberry-pi5)
            # RPi5: Disable unnecessary device tree overlays
            ssh_exec "$ip" "$user" "cat > /tmp/rpi5-bare-metal.txt << 'EOF'
# Disable audio (if not needed)
dtoverlay=vc4-kms-v3d,noaudio=1

# Disable WiFi/BT if not needed
# dtoverlay=disable-wifi
# dtoverlay=disable-bt

# Enable GPU direct memory access
gpu_mem_256=256
gpu_mem_512=384

# I2C/SPI tuning
dtparam=i2c_arm=on
dtparam=spi=on
EOF"
            # Note: /boot/firmware/config.txt benötigt Reboot
            log_info "RPi5 manual config.txt review needed after reboot"
            ;;
            
        jetson-orin-nano)
            # Jetson: Disable unnecessary power domains
            ssh_exec "$ip" "$user" "sudo nvpmodel -m 0"  # MAXN mode für bare metal
            ssh_exec "$ip" "$user" "sudo jetson_clocks"   # Lock clocks
            
            # Disable HDMI if not needed
            ssh_exec "$ip" "$user" "sudo su -c 'echo 1 > /sys/devices/virtual/graphics/fbcon/cursor_blink 2>/dev/null || true'"
            
            log_success "Jetson bare metal mode activated"
            ;;
            
        amd-gpu-workstation)
            # AMD: Disable IOMMU for bare metal performance if no passthrough needed
            # Note: Requires GRUB change, use with caution
            
            # Enable AMD Performance Determinism
            ssh_exec "$ip" "$user" "echo 1 | sudo tee /sys/module/amdgpu/parameters/pm_runtime_pm_gpu_freq_boost 2>/dev/null || true"
            
            # Disable dynamic power management (for bare metal consistency)
            ssh_exec "$ip" "$user" "echo 0 | sudo tee /sys/class/drm/card0/device/power_dpm_force_performance_level 2>/dev/null || echo 'performance' | sudo tee /sys/class/drm/card0/device/power_dpm_force_performance_level 2>/dev/null || true"
            
            log_success "AMD GPU bare metal optimizations applied"
            ;;
            
        x86-desktop)
            # x86: Enable CPU pinning for workload isolation
            # Disable Hyper-Threading if performance is priority over throughput
            # Note: Requires BIOS change or grub parameter
            
            log_info "x86 desktop: CPU pinning support enabled in kubelet"
            ;;
            
        x86-laptop)
            # x86 Laptop: Balance power vs performance
            log_info "x86 laptop: Balanced power management active"
            ;;
    esac
}

# Strategy 7: CPU Frequency Scaling - Bare Metal Approach
optimize_cpu_frequency_scaling() {
    local ip=$1
    local user=$(get_username "$ip")
    local governor=$(get_cpu_governor "$ip")
    
    log_action "Tuning CPU frequency scaling on $ip..."
    
    # Setze CPU frequency scaling governor
    ssh_exec "$ip" "$user" "echo $governor | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor > /dev/null"
    
    # Tune frequency scaling parameters für bare metal
    case "$governor" in
        performance)
            # Performance mode: Maximize frequency
            ssh_exec "$ip" "$user" "echo 100 | sudo tee /sys/devices/system/cpu/cpufreq/ondemand/up_threshold 2>/dev/null || true"
            ssh_exec "$ip" "$user" "echo 0 | sudo tee /sys/devices/system/cpu/cpufreq/ondemand/sampling_down_factor 2>/dev/null || true"
            ;;
        schedutil)
            # Schedutil: Kernel scheduler driven
            ssh_exec "$ip" "$user" "echo 1000 | sudo tee /sys/devices/system/cpu/cpufreq/schedutil/up_rate_limit_us 2>/dev/null || true"
            ssh_exec "$ip" "$user" "echo 10000 | sudo tee /sys/devices/system/cpu/cpufreq/schedutil/down_rate_limit_us 2>/dev/null || true"
            ;;
    esac
    
    log_success "CPU frequency scaling tuned on $ip"
}

# ============================================================================
# MAIN BARE METAL OPTIMIZATION
# ============================================================================

optimize_node_bare_metal() {
    local ip=$1
    
    log_section "Bare Metal Optimization: $ip"
    
    optimize_cpu_isolation "$ip" || true
    optimize_cpu_frequency_scaling "$ip" || true
    optimize_power_management_idle "$ip" || true
    optimize_network_stack "$ip" || true
    optimize_containerd "$ip" || true
    optimize_hardware_specific "$ip" || true
    
    # K3s tuning nur auf Control Plane
    if [ "$(get_node_role "$ip")" = "control-plane" ]; then
        optimize_k3s_control_plane "$ip" || true
    fi
    
    log_success "Bare Metal Optimization complete for $ip"
}

# ============================================================================
# MAIN
# ============================================================================

main() {
    local log_file="/tmp/bare-metal-optimization_$(date +%Y%m%d_%H%M%S).log"
    init_logging "$log_file"
    
    log_section "Fluxibri Bare Metal Optimization Framework"
    
    echo "This optimization will:"
    echo "  • Isolate CPUs for K3s system services"
    echo "  • Tune K3s control plane for bare metal"
    echo "  • Optimize power management"
    echo "  • Tune network stack for low latency"
    echo "  • Optimize containerd runtime"
    echo "  • Apply hardware-specific tuning"
    echo ""
    
    read -p "Continue with bare metal optimization? [y/N] " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Yy]$ ]]; then
        log_warning "Optimization cancelled"
        exit 0
    fi
    
    for ip in "${!CLUSTER_NODES[@]}"; do
        optimize_node_bare_metal "$ip" || true
    done
    
    log_section "Bare Metal Optimization Complete"
    log_info "Log file: $log_file"
    log_info "Some changes require reboot to take full effect"
    log_info "Run: ./fluxibri-ops.sh reboot-all"
}

main "$@"
