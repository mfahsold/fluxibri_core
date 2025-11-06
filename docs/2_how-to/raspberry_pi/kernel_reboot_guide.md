---
title: "Kernel Reboot Guide"
summary: Safe procedure for rebooting after kernel update on Raspberry Pi 5
updated: 2025-11-01
---

# Kernel Reboot Guide

## Current Situation

**Notification Message**: "Pending kernel upgrade"

**What it means**:
- **Running kernel** (in memory): `6.12.47+rpt-rpi-2712`
- **Installed kernel** (on disk): `6.12.47+rpt-rpi-v8`
- Both are the **same base version** (6.12.47) from the same package (1:6.12.47-1+rpt1)
- Only the package **suffix changed**: `rpi-2712` → `rpi-v8`

**Why the change?**
- `rpi-2712`: Specific to BCM2712 SoC (Raspberry Pi 5)
- `rpi-v8`: Generic ARM64v8 kernel (broader compatibility)

This is a **normal package transition**, not a critical security update.

## When to Reboot

### ✅ Safe to Postpone If:
- You're in the middle of important work (NPU testing, development)
- Running long-running processes (model training, inference tests)
- No critical security advisories received

**Recommendation**: Reboot within 24-72 hours when convenient

### ⚠️ Reboot Soon If:
- System has been up for >30 days
- You see instability or crashes
- Security advisory notifications appear

### 🚨 Reboot Immediately If:
- Major kernel version jump (e.g., 6.12 → 6.13)
- Critical CVE fixes announced
- System behaving abnormally

## Safe Reboot Procedure

### Option 1: Automated Safe Reboot (Recommended)

```bash
# Review what will be stopped
cat scripts/safe_reboot.sh

# Reboot with 10-second countdown (default)
sudo ./scripts/safe_reboot.sh

# Or reboot immediately
sudo ./scripts/safe_reboot.sh --now

# Or custom countdown
sudo ./scripts/safe_reboot.sh --countdown 30
```

**What the script does**:
1. Stops AXERA NPU processes (main_axcl_aarch64)
2. Stops Python tokenizer services
3. Stops Docker containers gracefully
4. Shows current/expected kernel versions
5. Creates post-reboot verification script
6. Reboots with countdown

### Option 2: Manual Reboot

```bash
# 1. Stop Fluxibri processes
killall -9 main_axcl_aarch64 python3 2>/dev/null
docker compose -f deploy/compose/docker-compose.yml down

# 2. Check current state
uname -r
dpkg -l | grep linux-image

# 3. Reboot
sudo reboot
```

## After Reboot

### 1. Verify New Kernel Loaded

```bash
# Run verification script
/tmp/verify_kernel_reboot.sh

# Or manually check
uname -r
# Expected output: 6.12.47+rpt-rpi-v8

# Verify both kernels installed
dpkg -l | grep linux-image
```

### 2. Restart Fluxibri Services

```bash
cd ~/fluxibri_core

# Rebuild if needed (usually not required)
./scripts/quickstart.sh

# Start stack
./fluxibri up

# Test NPU
./test_qwen_wrapper
```

### 3. Check for Issues

```bash
# Check system logs for errors
dmesg | tail -50

# Verify NPU devices
ls -la /dev/axcl*

# Test Docker
docker ps
```

## Troubleshooting

### Old Kernel Still Running After Reboot

```bash
# Check what kernels are installed
dpkg -l | grep linux-image

# Check boot configuration
ls -la /boot/

# Update bootloader (if needed)
sudo update-grub
```

### Services Don't Start After Reboot

```bash
# Check Docker daemon
sudo systemctl status docker

# Check logs
journalctl -xe

# Restart services manually
docker compose -f deploy/compose/docker-compose.yml up -d
```

### NPU Not Working After Reboot

```bash
# Check AXCL drivers
lsmod | grep axcl

# Check device nodes
ls -la /dev/axcl*

# Reload drivers (if needed)
sudo modprobe axcl_pcie
```

## Package Details

**Current Package Information**:
```
linux-image-6.12.47+rpt-rpi-2712  1:6.12.47-1+rpt1  (currently running)
linux-image-6.12.47+rpt-rpi-v8    1:6.12.47-1+rpt1  (installed, not active)
linux-image-rpi-2712              1:6.12.47-1+rpt1  (meta-package)
linux-image-rpi-v8                1:6.12.47-1+rpt1  (meta-package)
```

**Source**: http://archive.raspberrypi.com/debian trixie/main arm64

## Why This Happens

1. **Automatic Updates**: System runs `apt upgrade` (manually or via unattended-upgrades)
2. **New Kernel Installed**: Package manager installs new kernel files to `/boot`
3. **Old Kernel Still Running**: Current session uses kernel loaded at last boot
4. **Notification Appears**: System detects mismatch between running/installed kernels
5. **Reboot Required**: New kernel only loads on next boot

## Related Commands

```bash
# Check running kernel
uname -r

# Check installed kernels
dpkg -l | grep linux-image

# Check boot files
ls -la /boot/

# View kernel parameters
cat /proc/cmdline

# Check system uptime
uptime

# See when last kernel was loaded
who -b
```

## References

- Raspberry Pi OS Documentation: https://www.raspberrypi.com/documentation/
- Debian Kernel Handbook: https://kernel-team.pages.debian.net/kernel-handbook/
- needrestart Documentation: https://github.com/liske/needrestart

---

**TL;DR**: Safe to reboot when convenient. Use `sudo ./scripts/safe_reboot.sh` for automated safe reboot.
