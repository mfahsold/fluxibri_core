#!/bin/bash

# Fluxibri Core - Performance Optimization Script for ARM64
# This script optimizes system performance for Qualcomm ARM64 hardware

echo "🚀 Starting performance optimization for ARM64 system..."

# Function to check if running as root
check_root() {
    if [[ $EUID -ne 0 ]]; then
        echo "❌ This script must be run as root. Try: sudo $0"
        exit 1
    fi
}

# Function to backup current configuration
backup_configs() {
    echo "📋 Creating backup of current configuration..."
    cp /etc/default/grub /etc/default/grub.backup.$(date +%Y%m%d_%H%M%S)
    cp /etc/sysctl.conf /etc/sysctl.conf.backup.$(date +%Y%m%d_%H%M%S) 2>/dev/null || true
}

# Function to optimize kernel parameters
optimize_kernel() {
    echo "⚙️  Optimizing kernel parameters for ARM64..."

    # Create optimized sysctl configuration
    cat > /etc/sysctl.d/99-arm64-optimization.conf << 'EOF'
# ARM64 Performance Optimizations for Qualcomm Hardware

# Memory management
vm.swappiness=10
vm.dirty_ratio=5
vm.dirty_background_ratio=2
vm.vfs_cache_pressure=50

# Network optimizations
net.core.rmem_max=134217728
net.core.wmem_max=134217728
net.core.netdev_max_backlog=5000
net.unix.max_dgram_qlen=1000

# CPU frequency scaling
kernel.sched_autogroup_enabled=0
kernel.sched_cfs_bandwidth_slice_us=3000

# IO optimizations
vm.dirty_expire_centisecs=3000
vm.dirty_writeback_centisecs=500

# Disable NMI watchdog for better performance
kernel.nmi_watchdog=0
EOF

    # Apply sysctl changes
    sysctl -p /etc/sysctl.d/99-arm64-optimization.conf

    echo "✅ Kernel parameters optimized"
}

# Function to optimize CPU performance
optimize_cpu() {
    echo "🔥 Optimizing CPU performance..."

    # Set CPU governor to performance mode
    for cpu in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do
        echo "performance" > "$cpu" 2>/dev/null || true
    done

    # Disable CPU idle states for maximum performance
    echo 1 > /sys/devices/system/cpu/cpuidle/state1/disable 2>/dev/null || true
    echo 1 > /sys/devices/system/cpu/cpuidle/state2/disable 2>/dev/null || true

    echo "✅ CPU performance optimized"
}

# Function to optimize GPU settings
optimize_gpu() {
    echo "🎮 Optimizing GPU settings..."

    # Create GPU optimization rules
    cat > /etc/udev/rules.d/99-gpu-optimization.rules << 'EOF'
# GPU Performance Optimization Rules

# Set GPU power control to maximum performance
SUBSYSTEM=="drm", DRIVERS=="msm", ATTR{device/power_dpm_force_performance_level}="high"

# Disable GPU power management for maximum performance
SUBSYSTEM=="drm", DRIVERS=="msm", ATTR{device/power_dpm_state}="performance"
EOF

    # Reload udev rules
    udevadm control --reload-rules && udevadm trigger

    echo "✅ GPU settings optimized"
}

# Function to optimize storage performance
optimize_storage() {
    echo "💾 Optimizing storage performance..."

    # Optimize NVMe settings
    cat > /etc/udev/rules.d/99-nvme-optimization.rules << 'EOF'
# NVMe Performance Optimization

# Set NVMe power management to maximum performance
SUBSYSTEM=="block", KERNEL=="nvme*", ATTR{queue/scheduler}="none"
SUBSYSTEM=="block", KERNEL=="nvme*", ATTR{device/power_state}="0"
EOF

    # Reload udev rules
    udevadm control --reload-rules && udevadm trigger

    # Optimize fstab for performance
    if ! grep -q "noatime" /etc/fstab; then
        echo "📝 Adding performance mount options to /etc/fstab..."
        # Add noatime and other performance options to existing mounts
        sed -i 's/\(errors=remount-ro\)/\1,noatime,nodiratime,defaults/' /etc/fstab
    fi

    echo "✅ Storage performance optimized"
}

# Function to optimize system services
optimize_services() {
    echo "🔧 Optimizing system services..."

    # Disable unnecessary services for better performance
    services_to_disable=(
        "bluetooth"  # Will be re-enabled if needed
        "cups"       # Printer service
        "avahi-daemon"  # Network discovery
        "modemmanager"  # Modem manager
    )

    for service in "${services_to_disable[@]}"; do
        if systemctl is-enabled "$service" 2>/dev/null | grep -q "enabled"; then
            systemctl disable "$service" 2>/dev/null || true
            systemctl stop "$service" 2>/dev/null || true
            echo "⏹️  Disabled $service"
        fi
    done

    # Enable performance-oriented services
    services_to_enable=(
        "fstrim.timer"  # SSD optimization
        "systemd-journald"  # Better logging
    )

    for service in "${services_to_enable[@]}"; do
        if systemctl is-enabled "$service" 2>/dev/null | grep -q "disabled"; then
            systemctl enable "$service" 2>/dev/null || true
            systemctl start "$service" 2>/dev/null || true
            echo "▶️  Enabled $service"
        fi
    done

    echo "✅ System services optimized"
}

# Function to create performance monitoring script
create_monitoring_script() {
    echo "📊 Creating performance monitoring script..."

    cat > /usr/local/bin/monitor-performance << 'EOF'
#!/bin/bash
# Performance monitoring script

echo "=== System Performance Report ==="
echo "Timestamp: $(date)"
echo "Uptime: $(uptime -p)"
echo "Load Average: $(uptime | awk -F'load average:' '{print $2}')"
echo ""

echo "=== CPU Information ==="
echo "CPU Governor: $(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null || echo 'N/A')"
echo "Current Frequency: $(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq 2>/dev/null || echo 'N/A') kHz"
echo ""

echo "=== Memory Usage ==="
free -h
echo ""

echo "=== GPU Status ==="
if [ -d /sys/class/drm/card0 ]; then
    echo "GPU Device: $(ls /sys/class/drm/card0/device/ 2>/dev/null | head -1)"
    echo "GPU Power State: $(cat /sys/class/drm/card0/device/power_state 2>/dev/null || echo 'N/A')"
fi
echo ""

echo "=== Storage Performance ==="
echo "NVMe Status:"
for nvme in /sys/block/nvme*; do
    if [ -d "$nvme" ]; then
        echo "Device: $(basename $nvme)"
        echo "Scheduler: $(cat $nvme/queue/scheduler 2>/dev/null || echo 'N/A')"
    fi
done
EOF

    chmod +x /usr/local/bin/monitor-performance

    echo "✅ Performance monitoring script created"
}

# Function to test optimizations
test_optimizations() {
    echo "🧪 Testing optimizations..."

    # Test CPU performance
    echo "Testing CPU performance..."
    sysbench cpu --cpu-max-prime=10000 run | grep "events per second:" || echo "sysbench not available"

    # Test memory performance
    echo "Testing memory performance..."
    sysbench memory --memory-block-size=1K --memory-total-size=10G run | grep "MiB transferred" || echo "sysbench memory test completed"

    # Test storage performance
    echo "Testing storage performance..."
    dd if=/dev/zero of=/tmp/testfile bs=1G count=1 oflag=direct 2>/dev/null && rm /tmp/testfile
    echo "Storage test completed"

    echo "✅ Optimization tests completed"
}

# Main execution
main() {
    check_root
    backup_configs

    optimize_kernel
    optimize_cpu
    optimize_gpu
    optimize_storage
    optimize_services
    create_monitoring_script

    echo ""
    echo "🎉 Performance optimization completed!"
    echo ""
    echo "📋 Summary of changes:"
    echo "  ✅ Kernel parameters optimized for ARM64"
    echo "  ✅ CPU performance mode enabled"
    echo "  ✅ GPU power management optimized"
    echo "  ✅ Storage performance enhanced"
    echo "  ✅ System services optimized"
    echo "  ✅ Performance monitoring script created"
    echo ""
    echo "🔧 To apply all changes, please reboot: sudo reboot"
    echo ""
    echo "📊 To monitor performance: monitor-performance"
    echo ""
    echo "⚠️  Note: Some optimizations may increase power consumption"
}

# Run main function
main "$@"
