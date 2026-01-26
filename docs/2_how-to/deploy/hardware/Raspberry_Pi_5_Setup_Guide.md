---
title: "Raspberry Pi 5 System Setup Guide"
summary: "Comprehensive system optimization for Raspberry Pi 5 in the Fluxibri cluster"
updated: 2026-01-26
---

# Raspberry Pi 5 System Setup Guide

This guide documents the complete system setup and optimization process for a Raspberry Pi 5. These steps prepare the system for running Fluxibri with optimal performance and stability.

---

## Phase 1: System Updates

### 1.1 Base System Update

Update all system packages to latest stable versions:

```bash
sudo apt update
sudo apt upgrade -y
sudo apt full-upgrade -y
```

### 1.2 Firmware Update (Optional)

Update Raspberry Pi firmware if necessary for feature enablement (e.g., PCIe NVMe support):

```bash
sudo rpi-update
sudo reboot
```

---

## Phase 2: Memory & Swap (Critical)

### 2.1 Increase Swap to 4GB (ZRAM)

Fluxibri requires significant buffer space for inference. We use ZRAM for compressed swap.

```bash
sudo tee /etc/systemd/zram-generator.conf > /dev/null << 'EOF'
[zram0]
compression-algorithm=zstd
zram-size=4096
swap-priority=100
EOF

sudo tee /etc/rc.local > /dev/null << 'EOF'
#!/bin/bash
swapoff /dev/zram0 2>/dev/null
echo 0 > /sys/block/zram0/reset
echo 4G > /sys/block/zram0/disksize
mkswap /dev/zram0
swapon /dev/zram0 -p 100
exit 0
EOF
sudo chmod +x /etc/rc.local
```

---

## Phase 3: Storage Optimization (SD-Card)

### 3.1 ext4 Tuning

Reduce reserved blocks and optimize mount parameters in `/etc/fstab` to minimize writes and improve lifespan.

```bash
sudo tune2fs -m 1 /dev/mmcblk0p2
sudo tune2fs -O has_journal /dev/mmcblk0p2
```

### 3.2 Mount Options

Ensure `/etc/fstab` includes `noatime`, `nodiratime`, and `discard` for the root partition.

---

## Phase 4: Kernel Tuning

Optimizing dirty ratios for SD-card environments:

```bash
sudo tee /etc/sysctl.d/99-fluxibri-optimize.conf > /dev/null << 'EOF'
vm.dirty_ratio=15
vm.dirty_background_ratio=5
vm.laptop_mode=0
vm.swappiness=10
EOF
sudo sysctl --system
```

---

## Quick Reference: Complete Setup Script

For rapid deployment, run these commands sequentially:

```bash
# Update
sudo apt update && sudo apt upgrade -y

# Setup ZRAM (4GB)
sudo apt install -y zram-tools
# [Apply terminal commands from Phase 2 above]

# Tune Kernel & Storage
sudo tune2fs -m 1 /dev/mmcblk0p2
sudo systemctl enable fstrim.timer
sudo systemctl start fstrim.timer

# Reboot
sudo reboot
```
