#!/bin/bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# safe_reboot.sh - Gracefully stop Fluxibri services and reboot system
# Usage: ./scripts/safe_reboot.sh [--now|--countdown SECONDS]

set -euo pipefail

COUNTDOWN=10
IMMEDIATE=false

# Parse arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        --now)
            IMMEDIATE=true
            shift
            ;;
        --countdown)
            COUNTDOWN="$2"
            shift 2
            ;;
        -h|--help)
            echo "Usage: $0 [--now|--countdown SECONDS]"
            echo ""
            echo "Safely stops Fluxibri services and reboots the system."
            echo ""
            echo "Options:"
            echo "  --now              Reboot immediately without countdown"
            echo "  --countdown N      Reboot after N seconds (default: 10)"
            echo "  -h, --help         Show this help message"
            exit 0
            ;;
        *)
            echo "Unknown option: $1"
            echo "Use --help for usage information"
            exit 1
            ;;
    esac
done

echo "=== Fluxibri Safe Reboot Script ==="
echo ""

# Check if running as root (needed for reboot)
if [[ $EUID -ne 0 ]]; then
    echo "⚠️  This script requires sudo to reboot the system."
    echo "Restarting with sudo..."
    exec sudo "$0" "$@"
fi

echo "[1/4] Stopping Fluxibri processes..."

# Stop AXERA NPU processes
if pgrep -f "main_axcl_aarch64" > /dev/null; then
    echo "  ✓ Stopping Qwen AXERA binaries..."
    killall -9 main_axcl_aarch64 2>/dev/null || true
fi

# Stop Python tokenizer services
if pgrep -f "qwen.*tokenizer.*py" > /dev/null; then
    echo "  ✓ Stopping tokenizer services..."
    killall -9 python3 2>/dev/null || true
fi

# Stop Docker containers if running
if command -v docker &> /dev/null; then
    if docker ps -q | grep -q .; then
        echo "  ✓ Stopping Docker containers..."
        docker compose -f deploy/compose/docker-compose.yml down 2>/dev/null || true
        docker ps -q | xargs -r docker stop 2>/dev/null || true
    fi
fi

echo "  ✅ All Fluxibri processes stopped"
echo ""

echo "[2/4] Current system state:"
echo "  Running kernel: $(uname -r)"
echo "  Installed kernels:"
dpkg -l | grep 'linux-image-6\.12' | awk '{print "    " $2 " (" $3 ")"}'
echo ""

echo "[3/4] After reboot verification:"
cat > /tmp/verify_kernel_reboot.sh << 'EOF'
#!/bin/bash
# This script will help verify the kernel after reboot
echo "=== Post-Reboot Kernel Verification ==="
echo ""
echo "Current kernel: $(uname -r)"
echo "Expected: 6.12.47+rpt-rpi-v8"
echo ""
if [[ "$(uname -r)" == "6.12.47+rpt-rpi-v8" ]]; then
    echo "✅ New kernel loaded successfully!"
else
    echo "⚠️  Unexpected kernel version"
    echo "Installed kernels:"
    dpkg -l | grep linux-image
fi
echo ""
echo "To restart Fluxibri services:"
echo "  cd ~/fluxibri_core"
echo "  ./scripts/quickstart.sh"
echo "  ./fluxibri up"
EOF
chmod +x /tmp/verify_kernel_reboot.sh
echo "  ✓ Created verification script: /tmp/verify_kernel_reboot.sh"
echo "  Run it after reboot to verify the kernel loaded correctly"
echo ""

# Countdown or immediate reboot
if [[ "$IMMEDIATE" == "true" ]]; then
    echo "[4/4] Rebooting NOW..."
    sync
    reboot
else
    echo "[4/4] Rebooting in ${COUNTDOWN} seconds..."
    echo "  Press Ctrl+C to cancel"
    echo ""
    
    for ((i=COUNTDOWN; i>0; i--)); do
        printf "\r  Reboot in %2d seconds..." "$i"
        sleep 1
    done
    echo ""
    echo ""
    echo "🔄 Rebooting now..."
    sync
    reboot
fi
