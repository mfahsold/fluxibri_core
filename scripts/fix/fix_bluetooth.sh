#!/bin/bash

# Fluxibri Core - Bluetooth Fix Script for Qualcomm ARM64
# This script addresses Bluetooth connectivity issues on Qualcomm hardware

echo "🔵 Starting Bluetooth fix for Qualcomm ARM64 system..."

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
    cp /etc/bluetooth/main.conf /etc/bluetooth/main.conf.backup.$(date +%Y%m%d_%H%M%S) 2>/dev/null || true
}

# Function to check Bluetooth hardware
check_bluetooth_hardware() {
    echo "🔍 Checking Bluetooth hardware..."

    # Check for Bluetooth controllers
    if hciconfig -a | grep -q "hci"; then
        echo "✅ Bluetooth controller found"
        hciconfig -a
    else
        echo "❌ No Bluetooth controller detected"
        echo "This might be because Bluetooth is integrated into the Wi-Fi chip"
    fi

    # Check for USB Bluetooth adapters
    lsusb | grep -i bluetooth || echo "No USB Bluetooth adapters found"

    # Check kernel modules
    echo "🔍 Checking Bluetooth kernel modules..."
    lsmod | grep -i bluetooth || echo "No Bluetooth modules loaded"
}

# Function to install Bluetooth dependencies
install_bluetooth_deps() {
    echo "📦 Installing Bluetooth dependencies..."

    # Install necessary packages
    apt update
    apt install -y bluetooth bluez bluez-tools rfkill

    echo "✅ Bluetooth dependencies installed"
}

# Function to configure Bluetooth for Qualcomm hardware
configure_bluetooth() {
    echo "⚙️  Configuring Bluetooth for Qualcomm hardware..."

    # Create optimized Bluetooth configuration
    cat > /etc/bluetooth/main.conf << 'EOF'
# Bluetooth configuration optimized for Qualcomm ARM64

[General]
Name = ThinkPad-T14s-Gen-6
Class = 0x000100
DiscoverableTimeout = 0
PairableTimeout = 0
AutoConnectTimeout = 15
PageTimeout = 8192
Pairable = true
Discoverable = true
Discovering = false

# Qualcomm-specific optimizations
[Policy]
AutoEnable = true
ReconnectAttempts = 5
ReconnectIntervals = 1, 2, 4, 8, 16

# Controller configuration
[Controller]
# Enable Fast Connectable for Qualcomm chips
FastConnectable = true
EOF

    # Create udev rules for Bluetooth
    cat > /etc/udev/rules.d/99-bluetooth-qualcomm.rules << 'EOF'
# Bluetooth rules for Qualcomm hardware

# Reset Bluetooth adapter on resume
SUBSYSTEM=="bluetooth", ACTION=="add", RUN+="/usr/bin/hciconfig %k reset"

# Set Bluetooth class for better compatibility
SUBSYSTEM=="bluetooth", ENV{ID_VENDOR_ID}=="0cf3", ENV{ID_MODEL_ID}=="*", RUN+="/usr/bin/hcitool cmd 0x03 0x0024 0x01 0x00"
EOF

    # Reload udev rules
    udevadm control --reload-rules && udevadm trigger

    echo "✅ Bluetooth configuration completed"
}

# Function to enable experimental features for Qualcomm
enable_experimental_features() {
    echo "🔬 Enabling experimental Bluetooth features..."

    # Enable experimental features in Bluetooth service
    mkdir -p /var/lib/bluetooth

    # Create service override for experimental features
    mkdir -p /etc/systemd/system/bluetooth.service.d
    cat > /etc/systemd/system/bluetooth.service.d/10-experimental.conf << 'EOF'
[Service]
ExecStart=
ExecStart=/usr/lib/bluetooth/bluetoothd --experimental --plugin=external-apis
EOF

    systemctl daemon-reload

    echo "✅ Experimental features enabled"
}

# Function to test Bluetooth functionality
test_bluetooth() {
    echo "🧪 Testing Bluetooth functionality..."

    # Stop Bluetooth service
    systemctl stop bluetooth

    # Unblock Bluetooth
    rfkill unblock bluetooth 2>/dev/null || true

    # Load Bluetooth modules
    modprobe btusb 2>/dev/null || true
    modprobe btintel 2>/dev/null || true
    modprobe btqcomsmd 2>/dev/null || true

    # Start Bluetooth service
    systemctl start bluetooth

    # Wait a moment
    sleep 3

    # Check status
    if systemctl is-active bluetooth >/dev/null 2>&1; then
        echo "✅ Bluetooth service started successfully"

        # Test if controller is available
        if hciconfig hci0 up >/dev/null 2>&1; then
            echo "✅ Bluetooth controller is responding"
            hciconfig -a
        else
            echo "⚠️  Bluetooth controller not responding, may need manual intervention"
        fi
    else
        echo "❌ Bluetooth service failed to start"
        echo "Checking logs..."
        journalctl -u bluetooth --no-pager -n 10
    fi
}

# Function to create Bluetooth troubleshooting script
create_troubleshooting_script() {
    echo "📝 Creating Bluetooth troubleshooting script..."

    cat > /usr/local/bin/fix-bluetooth << 'EOF'
#!/bin/bash
# Bluetooth troubleshooting script

echo "🔧 Bluetooth Troubleshooting"
echo "=========================="

echo "1. Checking Bluetooth status..."
systemctl status bluetooth --no-pager -l

echo ""
echo "2. Checking rfkill status..."
rfkill list

echo ""
echo "3. Checking kernel modules..."
lsmod | grep -i bluetooth

echo ""
echo "4. Checking hardware..."
hciconfig -a

echo ""
echo "5. Checking logs..."
journalctl -u bluetooth --no-pager -n 20

echo ""
echo "6. Quick fix attempt..."
rfkill unblock bluetooth 2>/dev/null || true
systemctl restart bluetooth
sleep 2
systemctl status bluetooth --no-pager

echo ""
echo "If Bluetooth still doesn't work:"
echo "- Try: sudo modprobe btqcomsmd"
echo "- Try: sudo hciconfig hci0 reset"
echo "- Check if Bluetooth is integrated into Wi-Fi chip"
EOF

    chmod +x /usr/local/bin/fix-bluetooth

    echo "✅ Troubleshooting script created"
}

# Function to create Bluetooth monitoring script
create_monitoring_script() {
    echo "📊 Creating Bluetooth monitoring script..."

    cat > /usr/local/bin/monitor-bluetooth << 'EOF'
#!/bin/bash
# Bluetooth monitoring script

echo "=== Bluetooth Status Report ==="
echo "Timestamp: $(date)"
echo ""

echo "Service Status:"
systemctl is-active bluetooth && echo "✅ Running" || echo "❌ Stopped"
echo ""

echo "Hardware Status:"
hciconfig -a 2>/dev/null | head -10 || echo "No Bluetooth hardware detected"
echo ""

echo "Connected Devices:"
bluetoothctl devices Connected 2>/dev/null || echo "No connected devices"
echo ""

echo "Recent Logs:"
journalctl -u bluetooth --no-pager -n 5
EOF

    chmod +x /usr/local/bin/monitor-bluetooth

    echo "✅ Monitoring script created"
}

# Main execution
main() {
    check_root
    backup_configs

    check_bluetooth_hardware
    install_bluetooth_deps
    configure_bluetooth
    enable_experimental_features
    test_bluetooth
    create_troubleshooting_script
    create_monitoring_script

    echo ""
    echo "🎉 Bluetooth fix completed!"
    echo ""
    echo "📋 Summary of changes:"
    echo "  ✅ Bluetooth dependencies installed"
    echo "  ✅ Qualcomm-optimized configuration applied"
    echo "  ✅ Experimental features enabled"
    echo "  ✅ Udev rules created for better hardware support"
    echo "  ✅ Troubleshooting and monitoring scripts created"
    echo ""
    echo "🔧 Troubleshooting commands:"
    echo "  - fix-bluetooth     : Run automated troubleshooting"
    echo "  - monitor-bluetooth : Check Bluetooth status"
    echo "  - sudo hciconfig hci0 reset : Reset Bluetooth adapter"
    echo ""
    echo "🔄 A reboot may be required for all changes to take effect"
}

# Run main function
main "$@"
