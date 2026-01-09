---
title: "# Raspberry Pi 5 Quick Setup Cheat Sheet"
updated: 2026-01-09
---

# # Raspberry Pi 5 Quick Setup Cheat Sheet

**One-liner deployment script for fresh Raspberry Pi 5 OS
installations.**

------------------------------------------------------------------------

# # ⚡ Ultra-Fast Setup (Copy & Paste)

``` bash
# !/bin/bash
set -e

echo "=== Raspberry Pi 5 System Optimization ==="
echo "Phase 1: System Updates"
sudo apt update && sudo apt upgrade -y && sudo apt full-upgrade -y

echo "Phase 2: Swap Configuration"
sudo tee /etc/systemd/zram-generator.conf > /dev/null << 'EOFZRAM'
[zram0]
compression-algorithm=zstd
zram-size=4096
swap-priority=100
EOFZRAM

sudo tee /etc/rc.local > /dev/null << 'EOFRC'
# !/bin/bash
swapoff /dev/zram0 2>/dev/null
echo 0 > /sys/block/zram0/reset
echo 4G > /sys/block/zram0/disksize
mkswap /dev/zram0
swapon /dev/zram0 -p 100
exit 0
EOFRC
sudo chmod +x /etc/rc.local

echo "Phase 3: SD-Card Optimization"
sudo tune2fs -m 1 /dev/mmcblk0p2 2>/dev/null || true
sudo tune2fs -O has_journal /dev/mmcblk0p2 2>/dev/null || true

# Get PARTUUID for generic approach
ROOT_PARTUUID=$(lsblk -o PARTUUID /dev/mmcblk0p2 | tail -1)
BOOT_PARTUUID=$(lsblk -o PARTUUID /dev/mmcblk0p1 | tail -1)

# Backup original
sudo cp /etc/fstab /etc/fstab.backup

# Update root partition
sudo sed -i "s|^PARTUUID=$ROOT_PARTUUID.*ext4.*|PARTUUID=$ROOT_PARTUUID  /  ext4  defaults,noatime,nodiratime,nofail,discard,errors=remount-ro  0  1|" /etc/fstab

# Update boot partition
sudo sed -i "s|^PARTUUID=$BOOT_PARTUUID.*vfat.*|PARTUUID=$BOOT_PARTUUID  /boot/firmware  vfat  defaults,noatime,nofail,discard  0  2|" /etc/fstab

echo "Phase 4: Kernel Buffer Tuning"
sudo sysctl -w vm.dirty_ratio=15
sudo sysctl -w vm.dirty_background_ratio=5
sudo sysctl -w vm.laptop_mode=0

sudo tee /etc/sysctl.d/99-sd-card-optimize.conf > /dev/null << 'EOFSYSCTL'
vm.dirty_ratio=15
vm.dirty_background_ratio=5
vm.laptop_mode=0
vm.swappiness=10
EOFSYSCTL

echo "Phase 5: TRIM Configuration"
sudo systemctl enable fstrim.timer
sudo systemctl start fstrim.timer

echo ""
echo "=== Setup Complete ==="
echo "✅ Next: sudo reboot"
echo ""
echo "After reboot, verify:"
echo "  free -h              # Check 4GB swap"
echo "  mount | grep mmcblk0 # Verify mount options"
```

Save as `~/raspi-setup.sh`:

``` bash
curl -fsSL https://your-repo/scripts/raspi5-setup.sh -o ~/raspi-setup.sh
chmod +x ~/raspi-setup.sh
~/raspi-setup.sh
sudo reboot
```

------------------------------------------------------------------------

# # 📋 Manual Setup (Command by Command)

# ## Step 1: Update System

``` bash
sudo apt update && sudo apt upgrade -y && sudo apt full-upgrade -y
```

# ## Step 2: Configure zram Swap

``` bash
sudo tee /etc/systemd/zram-generator.conf > /dev/null << 'EOF'
[zram0]
compression-algorithm=zstd
zram-size=4096
swap-priority=100
EOF

sudo tee /etc/rc.local > /dev/null << 'EOF'
# !/bin/bash
swapoff /dev/zram0 2>/dev/null
echo 0 > /sys/block/zram0/reset
echo 4G > /sys/block/zram0/disksize
mkswap /dev/zram0
swapon /dev/zram0 -p 100
exit 0
EOF
sudo chmod +x /etc/rc.local
```

# ## Step 3: Optimize Filesystem

``` bash
# Reduce reserved blocks (5% → 1%)
sudo tune2fs -m 1 /dev/mmcblk0p2

# Enable journal
sudo tune2fs -O has_journal /dev/mmcblk0p2

# Update mount options
sudo sed -i 's|defaults,noatime|defaults,noatime,nodiratime,nofail,discard,errors=remount-ro|' /etc/fstab
```

# ## Step 4: Tune Kernel

``` bash
# Apply immediately
sudo sysctl -w vm.dirty_ratio=15
sudo sysctl -w vm.dirty_background_ratio=5
sudo sysctl -w vm.laptop_mode=0

# Save permanently
sudo tee /etc/sysctl.d/99-sd-card-optimize.conf > /dev/null << 'EOF'
vm.dirty_ratio=15
vm.dirty_background_ratio=5
vm.laptop_mode=0
vm.swappiness=10
EOF
```

# ## Step 5: Enable TRIM

``` bash
sudo systemctl enable fstrim.timer
sudo systemctl start fstrim.timer
```

# ## Step 6: Reboot

``` bash
sudo reboot
```

# ## Step 7: Verify

``` bash
# After reboot
free -h              # Should show 4GB Swap
swapon --show        # Verify zram0 size
mount | grep root    # Verify mount options
cat /proc/sys/vm/dirty_ratio  # Should be 15
```

------------------------------------------------------------------------

# # ✅ Verification Checklist

After setup is complete:

``` bash
# Swap: Should show 4GB
free -h
Swap: 4.0Gi 0B 4.0Gi  ✅

# Filesystem: Should have noatime, discard
mount | grep /dev/mmcblk0p2
(...noatime,nodiratime,discard...)  ✅

# TRIM: Should be enabled
sudo systemctl list-timers fstrim.timer
(...active...)  ✅

# Reserved blocks: Should be ~1%
sudo tune2fs -l /dev/mmcblk0p2 | grep "Reserved"
(should show ~150k blocks, not 600k)  ✅

# VM settings
cat /proc/sys/vm/dirty_ratio
15  ✅
```

------------------------------------------------------------------------

# # 🔧 Adjustments for Different Scenarios

# ## Scenario: 4GB Raspberry Pi 5

``` bash
# Reduce swap to 2GB (50% of RAM)
# Edit /etc/rc.local, change:
echo 2G > /sys/block/zram0/disksize
```

# ## Scenario: Network-Only Device (No Display)

``` bash
# Disable unnecessary services
sudo systemctl disable bluetooth.service
sudo systemctl disable avahi-daemon.service
```

# ## Scenario: Heatsink Not Available

``` bash
# More conservative settings
sudo sysctl -w vm.dirty_ratio=10
sudo sysctl -w vm.dirty_background_ratio=3
```

# ## Scenario: Using NVMe Instead of SD-Card

``` bash
# Adjust /etc/fstab for /dev/nvme0n1p2:
PARTUUID=xxxx  /  ext4  defaults,noatime,nodiratime,discard  0  1
# (remove errors=remount-ro for NVMe, add it only for SD-card)
```

------------------------------------------------------------------------

# # 🆘 Troubleshooting Quick Fixes

  -----------------------------------------------------------------------
  Issue                         Solution
  ----------------------------- -----------------------------------------
  Swap still 2GB                `sudo reboot` (rc.local runs on boot)

  fstab syntax error            `sudo cp /etc/fstab.backup /etc/fstab`

  Can't boot after changes      Recovery: Mount rootfs on another device,
                                edit `/etc/fstab`

  High I/O wait                 Reduce `vm.dirty_ratio` to 10

  Temperature throttling        Add heatsink or fan, reduce `MAKE_JOBS`
  -----------------------------------------------------------------------

------------------------------------------------------------------------

# # 📊 Expected Results

  Parameter            Before                    After
  -------------------- ------------------------- -------------------------
  Swap                 2GB                       4GB
  Free Disk            58GB - 3.1GB (reserved)   58GB - 0.6GB (reserved)
  Write I/O            Higher amplification      30-40% reduction
  Temperature (load)   Can throttle              65-75°C normal
  Boot Time            \~20s                     \~22s (minimal impact)

------------------------------------------------------------------------

# # 📚 More Information

-   Full guide: See `Raspberry_Pi_5_Setup.md`
-   Fluxibri docs: See `docs/2_how-to/deploy/`
-   Linux kernel tuning: `man sysctl`
-   ext4 tuning: `man tune2fs`

------------------------------------------------------------------------

**Last Updated:** 2025-10-26 **Tested On:** Raspberry Pi 5 (8GB) with
Raspberry Pi OS (latest)
