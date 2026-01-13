#!/bin/bash
# Raspberry Pi 5 System Optimization Script
# Usage: sudo bash raspi5-optimize.sh
# 
# This script automates all system optimizations for Raspberry Pi 5
# including swap, filesystem, kernel tuning, and TRIM configuration.

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Check if running as root
if [[ $EUID -ne 0 ]]; then
   echo -e "${RED}This script must be run as root (use sudo)${NC}"
   exit 1
fi

echo -e "${BLUE}"
echo "╔════════════════════════════════════════════════════════════╗"
echo "║  Raspberry Pi 5 System Optimization                        ║"
echo "║  All-in-One Setup Script                                   ║"
echo "╚════════════════════════════════════════════════════════════╝"
echo -e "${NC}"

# Detect hardware
echo -e "${BLUE}[INFO]${NC} Detecting hardware..."
TOTAL_RAM=$(free -h | awk '/^Mem:/ {print $2}')
DISK_SIZE=$(lsblk /dev/mmcblk0 -d -n -o SIZE)
BOOT_PARTUUID=$(lsblk -o PARTUUID /dev/mmcblk0p1 | tail -1)
ROOT_PARTUUID=$(lsblk -o PARTUUID /dev/mmcblk0p2 | tail -1)

echo -e "${GREEN}✓${NC} RAM: $TOTAL_RAM"
echo -e "${GREEN}✓${NC} Disk: $DISK_SIZE"
echo ""

# Phase 1: System Updates
echo -e "${BLUE}[Phase 1/5] System Updates${NC}"
echo "Running: apt update && apt upgrade"
apt update -qq
apt upgrade -y -qq
apt full-upgrade -y -qq
echo -e "${GREEN}✓${NC} System updated"
echo ""

# Phase 2: Swap Configuration
echo -e "${BLUE}[Phase 2/5] Swap Configuration (zram → 4GB)${NC}"

# Create zram-generator config
tee /etc/systemd/zram-generator.conf > /dev/null << 'EOF'
# Raspberry Pi 5 zram configuration
[zram0]
compression-algorithm=zstd
zram-size=4096
swap-priority=100
EOF
echo -e "${GREEN}✓${NC} Created /etc/systemd/zram-generator.conf"

# Create rc.local for boot-time resize
tee /etc/rc.local > /dev/null << 'EOF'
#!/bin/bash
# Resize zram0 to 4GB on boot
swapoff /dev/zram0 2>/dev/null || true
echo 0 > /sys/block/zram0/reset
echo 4G > /sys/block/zram0/disksize
mkswap /dev/zram0
swapon /dev/zram0 -p 100
exit 0
EOF
chmod +x /etc/rc.local
echo -e "${GREEN}✓${NC} Created /etc/rc.local (will execute on boot)"
echo ""

# Phase 3: Filesystem Optimization
echo -e "${BLUE}[Phase 3/5] Filesystem Optimization${NC}"

# Reduce reserved blocks
tune2fs -m 1 /dev/mmcblk0p2 2>/dev/null || true
echo -e "${GREEN}✓${NC} Reduced reserved blocks: 5% → 1%"

# Enable journal
tune2fs -O has_journal /dev/mmcblk0p2 2>/dev/null || true
echo -e "${GREEN}✓${NC} Journal enabled"

# Backup fstab
cp /etc/fstab /etc/fstab.backup.$(date +%Y%m%d_%H%M%S)
echo -e "${GREEN}✓${NC} Backed up /etc/fstab"

# Update fstab with optimized mount options
sed -i "s|^PARTUUID=$ROOT_PARTUUID.*ext4.*|PARTUUID=$ROOT_PARTUUID  /  ext4  defaults,noatime,nodiratime,nofail,discard,errors=remount-ro  0  1|" /etc/fstab
sed -i "s|^PARTUUID=$BOOT_PARTUUID.*vfat.*|PARTUUID=$BOOT_PARTUUID  /boot/firmware  vfat  defaults,noatime,nofail,discard  0  2|" /etc/fstab
echo -e "${GREEN}✓${NC} Updated /etc/fstab with optimized mount options"
echo ""

# Phase 4: Kernel Tuning
echo -e "${BLUE}[Phase 4/5] Kernel Tuning${NC}"

# Apply immediately
sysctl -w vm.dirty_ratio=15 > /dev/null
sysctl -w vm.dirty_background_ratio=5 > /dev/null
sysctl -w vm.laptop_mode=0 > /dev/null
echo -e "${GREEN}✓${NC} Kernel parameters applied (vm.dirty_ratio=15, vm.dirty_background_ratio=5)"

# Save permanently
tee /etc/sysctl.d/99-sd-card-optimize.conf > /dev/null << 'EOF'
# SD-Card Optimizations for Raspberry Pi 5
# Reduce write amplification and improve longevity

# Buffer settings (reduce writes)
vm.dirty_ratio=15
vm.dirty_background_ratio=5

# Disable laptop mode (better for servers)
vm.laptop_mode=0

# Swappiness (prefer RAM, use swap only when necessary)
vm.swappiness=10
EOF
echo -e "${GREEN}✓${NC} Created /etc/sysctl.d/99-sd-card-optimize.conf"
echo ""

# Phase 5: TRIM Configuration
echo -e "${BLUE}[Phase 5/5] TRIM Configuration${NC}"
systemctl enable fstrim.timer > /dev/null 2>&1
systemctl start fstrim.timer > /dev/null 2>&1
echo -e "${GREEN}✓${NC} TRIM enabled (runs weekly)"
echo ""

# Summary
echo -e "${BLUE}╔════════════════════════════════════════════════════════════╗"
echo "║              Setup Complete! ✓                               ║"
echo "╚════════════════════════════════════════════════════════════╝${NC}"
echo ""
echo -e "${YELLOW}Next steps:${NC}"
echo "  1. Reboot: ${BLUE}sudo reboot${NC}"
echo "  2. Verify after reboot:"
echo "     ${BLUE}free -h${NC}              # Check 4GB swap"
echo "     ${BLUE}swapon --show${NC}        # Verify zram0 size"
echo "     ${BLUE}mount | grep mmcblk0${NC} # Verify mount options"
echo ""
echo -e "${YELLOW}Configuration files created:${NC}"
echo "  • /etc/systemd/zram-generator.conf"
echo "  • /etc/rc.local"
echo "  • /etc/sysctl.d/99-sd-card-optimize.conf"
echo "  • /etc/fstab.backup.* (original saved)"
echo ""
echo -e "${YELLOW}Resources:${NC}"
echo "  • Full guide: docs/how-to/deploy/Raspberry_Pi_5_Setup.md"
echo "  • Quick ref:  docs/how-to/deploy/Raspberry_Pi_5_Quick_Setup.md"
echo ""
