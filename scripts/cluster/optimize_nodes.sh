#!/bin/bash
set -e

# Source inventory
INVENTORY_FILE="$(dirname "$0")/inventory.csv"

if [ ! -f "$INVENTORY_FILE" ]; then
    echo "Error: Inventory file not found at $INVENTORY_FILE"
    exit 1
fi

# Function to optimize a node
optimize_node() {
    local ip=$1
    local user=$2
    local role=$3
    local hostname=$4
    local labels=$5

    echo "---------------------------------------------------"
    echo "Optimizing Node: $hostname ($ip)"
    echo "Type: $labels"
    echo "---------------------------------------------------"

    # Extract device type from labels
    local device_type=""
    if [[ "$labels" == *"device=pi5"* ]]; then
        device_type="pi5"
    elif [[ "$labels" == *"device=jetson"* ]]; then
        device_type="jetson"
    elif [[ "$labels" == *"device=laptop"* ]] || [[ "$labels" == *"device=server"* ]]; then
        device_type="amd64"
    fi

    # Create a temporary optimization script for this node
    cat <<EOF > /tmp/optimize_remote_$ip.sh
#!/bin/bash
set -e

echo ">> Starting optimization on \$(hostname)..."

# --- Common Optimizations ---

# 1. Disable Swap (Immediate and Persistent)
echo ">> Disabling Swap..."
sudo swapoff -a || true
# Comment out swap lines in fstab
sudo sed -i '/swap/s/^/#/' /etc/fstab

# 2. Set CPU Governor to Performance (if available)
echo ">> Setting CPU Governor..."
if command -v cpupower &> /dev/null; then
    sudo cpupower frequency-set -g performance || true
elif [ -d /sys/devices/system/cpu/cpu0/cpufreq ]; then
    for cpu in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do
        echo performance | sudo tee \$cpu > /dev/null || true
    done
fi

# 3. Sysctl Tuning for K8s
echo ">> Applying Sysctl Tuning..."
cat <<SYSCTL | sudo tee /etc/sysctl.d/99-k8s-performance.conf
fs.inotify.max_user_watches = 524288
fs.inotify.max_user_instances = 512
vm.swappiness = 1
vm.overcommit_memory = 1
kernel.panic = 10
kernel.panic_on_oops = 1
SYSCTL
sudo sysctl --system > /dev/null

# 4. Disable GUI (Boot to CLI) to save RAM
echo ">> Setting default target to multi-user (CLI)..."
sudo systemctl set-default multi-user.target

# --- Device Specific Optimizations ---

if [ "$device_type" == "pi5" ]; then
    echo ">> Applying Raspberry Pi 5 Optimizations..."
    
    # Minimize GPU Memory (Headless)
    CONFIG_FILE="/boot/firmware/config.txt"
    [ ! -f "\$CONFIG_FILE" ] && CONFIG_FILE="/boot/config.txt"
    
    if [ -f "\$CONFIG_FILE" ]; then
        if grep -q "gpu_mem" "\$CONFIG_FILE"; then
            sudo sed -i 's/^gpu_mem=.*/gpu_mem=16/' "\$CONFIG_FILE"
        else
            echo "gpu_mem=16" | sudo tee -a "\$CONFIG_FILE"
        fi
    fi

    # Enable Cgroups (cmdline.txt)
    CMDLINE_FILE="/boot/firmware/cmdline.txt"
    [ ! -f "\$CMDLINE_FILE" ] && CMDLINE_FILE="/boot/cmdline.txt"
    
    if [ -f "\$CMDLINE_FILE" ]; then
        CURRENT_CMDLINE=\$(cat "\$CMDLINE_FILE")
        if [[ "\$CURRENT_CMDLINE" != *"cgroup_enable=cpuset"* ]]; then
            echo "Adding cgroup settings to cmdline.txt..."
            sudo sed -i 's/$/ cgroup_enable=cpuset cgroup_enable=memory cgroup_memory=1/' "\$CMDLINE_FILE"
        fi
    fi

elif [ "$device_type" == "jetson" ]; then
    echo ">> Applying Jetson Optimizations..."
    
    # Max Power Mode (0 = MAXN usually, check model)
    # For Orin Nano, 0 is usually 15W or MAX. 
    if command -v nvpmodel &> /dev/null; then
        echo "Setting NVPModel to 0 (Max Performance)..."
        sudo nvpmodel -m 0
    fi

    # Jetson Clocks (Max Frequency)
    if command -v jetson_clocks &> /dev/null; then
        echo "Enabling Jetson Clocks..."
        sudo jetson_clocks
        # Make persistent
        sudo jetson_clocks --store
        
        # Create a service to restore on boot if not exists
        if [ ! -f /etc/systemd/system/jetson_clocks.service ]; then
            echo "Creating jetson_clocks systemd service..."
            cat <<SERVICE | sudo tee /etc/systemd/system/jetson_clocks.service
[Unit]
Description=Maximize Jetson Performance
After=nvpmodel.service

[Service]
Type=oneshot
ExecStart=/usr/bin/jetson_clocks --restore
ExecStart=/usr/bin/jetson_clocks

[Install]
WantedBy=multi-user.target
SERVICE
            sudo systemctl enable jetson_clocks
        fi
    fi

    # Disable ZRAM (Jetson default swap)
    if systemctl is-active --quiet nvzramconfig; then
        echo "Disabling nvzramconfig..."
        sudo systemctl disable --now nvzramconfig || true
    fi
fi

echo ">> Optimization Complete. A reboot is recommended."
EOF

    # Copy and execute script
    scp -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -q /tmp/optimize_remote_$ip.sh $user@$ip:/tmp/optimize_node.sh
    ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -t $user@$ip "chmod +x /tmp/optimize_node.sh && sudo /tmp/optimize_node.sh"
    
    # Cleanup
    rm /tmp/optimize_remote_$ip.sh
}

# Main loop
# Use FD 3 to avoid ssh breaking the while loop
while IFS=, read -r ip user role hostname_hint labels <&3; do
    # Skip header
    if [[ "$ip" == "ip" ]]; then continue; fi
    
    # Trim whitespace
    ip=$(echo "$ip" | xargs)
    user=$(echo "$user" | xargs)
    labels=$(echo "$labels" | xargs)
    hostname_hint=$(echo "$hostname_hint" | xargs)

    if [ -n "$ip" ]; then
        optimize_node "$ip" "$user" "$role" "$hostname_hint" "$labels"
    fi
done 3< "$INVENTORY_FILE"

echo "All nodes optimized."
