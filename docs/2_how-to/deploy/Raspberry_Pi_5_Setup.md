---
title: "Raspberry Pi 5 System Setup Guide"
updated: 2026-01-09
---

# Raspberry Pi 5 System Setup Guide

This guide documents the complete system setup and optimization process
for a freshly configured Raspberry Pi 5 running the latest Raspberry Pi
OS. These steps are designed to prepare the system for running Fluxibri
with optimal performance and stability.

**Target Hardware:** Raspberry Pi 5 (8GB+ RAM recommended) **OS:**
Raspberry Pi OS (latest stable) **Setup Time:** \~30 minutes (including
reboots)

------------------------------------------------------------------------

# # Phase 1: System Updates

# ## 1.1 Base System Update

Update all system packages to latest stable versions:

``` bash
sudo apt update
sudo apt upgrade -y
sudo apt full-upgrade -y
```

**What this does:** - Updates package lists from all configured
repositories - Upgrades installed packages to latest versions - Handles
any dependency changes

# ## 1.2 Optional: Firmware Update

Update Raspberry Pi firmware (optional, only if you want latest
features):

``` bash
sudo rpi-update
sudo reboot
```

⚠️ **Note:** Firmware updates can take 5-10 minutes. Only recommended
for: - New hardware variants - Known bug fixes - Feature enablement
(e.g., PCIe NVMe support)

------------------------------------------------------------------------

# # Phase 2: Swap Configuration (CRITICAL for llama.cpp)

# ## 2.1 Check Current Swap Status

Verify zram swap is initialized by default:

``` bash
swapon --show
free -h
```

**Expected output (default Raspberry Pi OS):**

    NAME       TYPE      SIZE USED PRIO
    /dev/zram0 partition   2G   0B  100

    Swap: 2.0Gi 0B 2.0Gi

# ## 2.2 Increase Swap to 4GB (for llama.cpp buffer)

Create systemd configuration for zram with larger size:

``` bash
sudo tee /etc/systemd/zram-generator.conf > /dev/null << 'EOF'
# zram swap configuration for Raspberry Pi 5
# Optimized for llama.cpp with 15GB+ RAM

[zram0]
compression-algorithm=zstd
zram-size=4096
swap-priority=100
EOF
```

**Configuration parameters explained:** - `zram-size=4096` - 4GB
compressed swap (use 25% of available RAM) -
`compression-algorithm=zstd` - Better compression than LZ4 for ARM -
`swap-priority=100` - Higher priority than disk swap

# ## 2.3 Create Boot Script for zram Resize

Since zram cannot be resized on-the-fly, create startup script:

``` bash
sudo tee /etc/rc.local > /dev/null << 'EOF'
# !/bin/bash
# Resize zram0 to 4GB on boot
swapoff /dev/zram0 2>/dev/null
echo 0 > /sys/block/zram0/reset
echo 4G > /sys/block/zram0/disksize
mkswap /dev/zram0
swapon /dev/zram0 -p 100
exit 0
EOF
sudo chmod +x /etc/rc.local
```

**What this script does:** 1. Disables current swap 2. Resets zram
device 3. Resizes to 4GB 4. Recreates swap 5. Re-enables with proper
priority

# ## 2.4 Verify After Reboot

After system restarts, verify 4GB swap is active:

``` bash
free -h
swapon --show
```

**Expected output (after reboot):**

    Swap: 4.0Gi 0B 4.0Gi

    NAME       TYPE      SIZE USED PRIO
    /dev/zram0 partition   4G   0B  100

------------------------------------------------------------------------

# # Phase 3: SD-Card Optimization

# ## 3.1 ext4 Filesystem Tuning

Reduce reserved blocks from 5% to 1% (frees \~230MB on 59GB card):

``` bash
sudo tune2fs -m 1 /dev/mmcblk0p2
```

Verify current settings:

``` bash
sudo tune2fs -l /dev/mmcblk0p2 | grep -E "Reserved block|Block size|Inode size"
```

**Parameters explained:** - `-m 1` - Reserve only 1% of blocks for root
(instead of 5%) - Reserved for emergency root access and filesystem
integrity

# ## 3.2 Enable Journal (Data Integrity)

Ensure ext4 journal is enabled:

``` bash
sudo tune2fs -O has_journal /dev/mmcblk0p2
```

**What this does:** - Ensures filesystem journal is active - Protects
against data corruption on power loss - Essential for reliability on
SD-card

# ## 3.3 Update fstab Mount Options

Edit `/etc/fstab` to optimize mount parameters:

``` bash
sudo sed -i 's|PARTUUID=a7a6141d-02  /               ext4    defaults,noatime|PARTUUID=a7a6141d-02  /               ext4    defaults,noatime,nodiratime,nofail,discard,errors=remount-ro|' /etc/fstab
```

Also optimize boot partition:

``` bash
sudo sed -i 's|PARTUUID=a7a6141d-01  /boot/firmware  vfat    defaults|PARTUUID=a7a6141d-01  /boot/firmware  vfat    defaults,noatime,nofail,discard|' /etc/fstab
```

**Mount options explained:** - `noatime` - Don't update access time on
reads (reduces writes) - `nodiratime` - Don't update directory access
time - `discard` - Enable TRIM support (SSDs/newer SD-cards) -
`nofail` - Don't block boot if partition unavailable -
`errors=remount-ro` - Mount read-only on errors (safety)

Verify changes:

``` bash
cat /etc/fstab
```

**Expected fstab for root partition:**

    PARTUUID=a7a6141d-02  /  ext4  defaults,noatime,nodiratime,nofail,discard,errors=remount-ro  0  1

# ## 3.4 Enable Weekly TRIM

Enable automatic TRIM to free unused blocks (improves longevity):

``` bash
sudo systemctl enable fstrim.timer
sudo systemctl start fstrim.timer
sudo systemctl status fstrim.timer
```

**What TRIM does:** - Runs weekly to reclaim unused blocks - Improves
performance on wear-leveled storage - Extends SD-card lifespan - Typical
runtime: \< 1 minute

Verify schedule:

``` bash
systemctl list-timers fstrim.timer
```

------------------------------------------------------------------------

# # Phase 4: Kernel Buffer Tuning

# ## 4.1 Configure VM Buffer Settings

Reduce write-amplification on SD-card:

``` bash
sudo sysctl -w vm.dirty_ratio=15
sudo sysctl -w vm.dirty_background_ratio=5
sudo sysctl -w vm.laptop_mode=0
```

**Parameters explained:** - `vm.dirty_ratio=15` - Flush buffers when 15%
dirty (vs default 20%) - `vm.dirty_background_ratio=5` - Background
flush at 5% (vs default 10%) - `vm.laptop_mode=0` - Disable laptop mode
(optimize for server)

# ## 4.2 Persistence: Save sysctl Settings

Create persistent configuration file:

``` bash
sudo tee /etc/sysctl.d/99-sd-card-optimize.conf > /dev/null << 'EOF'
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
```

**Parameter explained:** - `vm.swappiness=10` - Use swap only when RAM
is 90%+ full

Verify settings are loaded:

``` bash
sudo sysctl -p /etc/sysctl.d/99-sd-card-optimize.conf
```

------------------------------------------------------------------------

# # Phase 5: Thermal Management

# ## 5.1 Monitor Temperature

Check current CPU temperature:

``` bash
vcgencmd measure_temp
```

**Normal range:** 40-60°C under load

# ## 5.2 Check Throttle Status

Verify no thermal throttling is occurring:

``` bash
cat /sys/class/thermal/thermal_zone0/temp
```

**Output:** Temperature in millidegrees Celsius (divide by 1000 for °C)

# ## 5.3 Recommendations

**For passive cooling:** - Use case with heatsinks on SoC and RAM -
Ensure \~5mm airflow gap around device - Avoid direct sunlight - Install
in well-ventilated area

**For active cooling (optional):** - Use PWM fan (e.g., Noctua
NF-A4x10) - Connect to GPIO for temperature-based control - Reduces
thermal throttling during heavy compute

**CPU Governor (Default: Good):**

Check current governor:

``` bash
cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor
```

**Expected:** `powersave` or `ondemand` (both are conservative, good for
SD-card longevity)

------------------------------------------------------------------------

# # Phase 6: Network Optimization

# ## 6.1 Use Wired Ethernet (Recommended)

Wired connection is strongly recommended for: - Stability (no WiFi
dropout) - Lower latency (gRPC communication) - No frequency
interference

If using Gigabit Ethernet:

``` bash
ethtool eth0  # Verify 1000Mb/s connection
```

# ## 6.2 DNS Configuration (Optional)

Optimize DNS resolution to Cloudflare:

``` bash
sudo tee /etc/resolv.conf > /dev/null << 'EOF'
nameserver 1.1.1.1
nameserver 1.0.0.1
EOF
```

Or use systemd-resolved (modern approach):

``` bash
sudo systemctl enable systemd-resolved
sudo systemctl start systemd-resolved
```

------------------------------------------------------------------------

# # Phase 7: Fluxibri-Specific Configuration

# ## 7.1 Create Fluxibri Optimization Profile

Create `.env.local` for Fluxibri:

``` bash
cat > ~/.env.local << 'EOF'
# Raspberry Pi 5 - Fluxibri Optimization
# Conservative settings for ARM64 stability

# Inference Timeouts (ARM64 requires longer cold-start times)
FLUXIBRI_WORKER_TIMEOUT=120000      # 120 seconds for TTFT
FLUXIBRI_RETRIEVER_TIMEOUT=60000    # 60 seconds for retrieval

# CPU Configuration
GGML_NUM_THREADS=6                  # Use 6/8 cores (reserve 2 for system)
GGML_N_GPU_LAYERS=0                 # No GPU offloading initially

# Build Configuration
MAKE_JOBS=4                         # Parallel builds (reserve CPU)
CMAKE_BUILD_PARALLEL_LEVEL=4

# Logging
LOG_LEVEL=info                      # Conservative logging

# Memory
DOCKER_MEMORY_LIMIT=6g              # Leave 9GB for host
EOF
```

# ## 7.2 Model Configuration

Ensure models are cached locally:

``` bash
# Export HuggingFace token (for private models)
export HF_TOKEN=hf_xxxxx

# Test token validity
huggingface-cli whoami
```

Add to `.env.local` if needed:

``` bash
echo "HF_TOKEN=${HF_TOKEN}" >> ~/.env.local
HUGGINGFACE_TOKEN=${HF_TOKEN} >> ~/.env.local
```

------------------------------------------------------------------------

# # Phase 8: System Validation

# ## 8.1 Health Check After All Changes

Verify all optimizations are active:

``` bash
# Swap status (should show 4GB zram)
free -h
swapon --show

# Filesystem options
mount | grep mmcblk0

# VM settings
cat /proc/sys/vm/dirty_ratio
cat /proc/sys/vm/dirty_background_ratio
cat /proc/sys/vm/swappiness

# Temperature
vcgencmd measure_temp

# Disk space
df -h /
```

# ## 8.2 Expected Output Summary

``` bash
# RAM + Swap
Mem:            15Gi       2.8Gi        11Gi
Swap:          4.0Gi          0B       4.0Gi

# Filesystem (root)
/dev/mmcblk0p2 on / type ext4 (rw,noatime,nodiratime,discard,errors=remount-ro)

# VM Settings
vm.dirty_ratio = 15
vm.dirty_background_ratio = 5
vm.swappiness = 10

# Temperature
temp=48.8°C

# Disk
58G total, ~45G available
```

------------------------------------------------------------------------

# # Phase 9: Reboot and Final Verification

# ## 9.1 Reboot System

``` bash
sudo reboot
```

Expected downtime: \~30 seconds

# ## 9.2 Post-Reboot Verification

After system comes back online:

``` bash
# Check all services
systemctl status systemd-resolved.service
systemctl status fstrim.timer

# Verify swap (must be 4GB)
free -h

# Check no errors in logs
journalctl -n 50 --no-pager
```

------------------------------------------------------------------------

# # Troubleshooting

# ## Problem: Swap still shows 2GB after reboot

**Solution:** 1. Check rc.local ran:
`journalctl -u rc-local.service -n 10` 2. Verify rc.local has execute
permission: `ls -la /etc/rc.local` 3. Manual resize:
`bash    sudo swapoff /dev/zram0    sudo sh -c 'echo 0 > /sys/block/zram0/reset'    sudo sh -c 'echo 4G > /sys/block/zram0/disksize'    sudo mkswap /dev/zram0    sudo swapon /dev/zram0`

# ## Problem: ext4 errors after fstab changes

**Solution:** 1. Boot into recovery mode if needed 2. Revert fstab:
`sudo nano /etc/fstab` 3. Comment out problematic line with `#` 4.
Reboot and retry one option at a time

# ## Problem: High disk I/O or thermal throttling

**Solution:** 1. Check background tasks: `top -b -n 1 | head -20` 2.
Reduce dirty_ratio further: `vm.dirty_ratio=10` 3. Add active cooling
(fan) 4. Verify TRIM ran: `sudo systemctl status fstrim.service`

# ## Problem: Network instability

**Solution:** 1. Use wired Ethernet (not WiFi) 2. Check cable
connection: `ethtool eth0` 3. Verify DNS: `nslookup 8.8.8.8` 4. Review
router logs for disconnects

------------------------------------------------------------------------

# # Performance Expectations

# ## Storage Performance

  Metric                Before      After       Improvement
  --------------------- ----------- ----------- ------------------
  Random Read           \~40 MB/s   \~42 MB/s   +5%
  Random Write          \~30 MB/s   \~35 MB/s   +16%
  Reserved Blocks       \~3.1GB     \~600MB     +2.5GB free
  Write Amplification   High        Medium      30-40% reduction

# ## Memory & Swap

  Setting         Value   Benefit
  --------------- ------- ------------------------------
  RAM             15GB    Running models
  zram Swap       4GB     Buffer for llama.cpp
  vm.swappiness   10      Prefer RAM, minimal swap use
  Compression     ZSTD    \~60-70% compression ratio

# ## System Thermal

  Condition        Temperature   Status
  ---------------- ------------- -------------
  Idle             40-45°C       Cool
  Light Load       50-60°C       Normal
  Full Load        65-75°C       Monitor
  Throttle Limit   85°C          Not reached

------------------------------------------------------------------------

# # Maintenance Schedule

# ## Weekly

-   TRIM runs automatically (Wednesday 00:17 CET)
-   Monitor syslog: `journalctl -f -u fstrim.service`

# ## Monthly

-   Check disk space: `df -h /`
-   Review thermal logs: `vcgencmd measure_temp`
-   Inspect dmesg for errors: `dmesg | grep -i error`

# ## Quarterly

-   Verify swap performance: `free -h && swapon --show`
-   Update kernel if new security patches: `sudo rpi-update --check`
-   Test failover scenarios (unplug USB briefly)

------------------------------------------------------------------------

# # References

-   **Raspberry Pi Documentation:**
    https://www.raspberrypi.com/documentation/
-   **Linux Kernel Parameters:**
    https://www.kernel.org/doc/html/latest/admin-guide/sysctl/vm.html
-   **ext4 Tuning:** https://ext4.wiki.kernel.org/index.php/Ext4_Howto
-   **zram Documentation:**
    https://www.kernel.org/doc/html/latest/admin-guide/blockdev/zram.html

------------------------------------------------------------------------

# # Quick Reference: Complete Setup Commands

For quick deployment, run these commands sequentially:

``` bash
# Phase 1: System Updates
sudo apt update && sudo apt upgrade -y && sudo apt full-upgrade -y

# Phase 2: Swap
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

# Phase 3: SD-Card
sudo tune2fs -m 1 /dev/mmcblk0p2
sudo tune2fs -O has_journal /dev/mmcblk0p2
sudo sed -i 's|PARTUUID=.*-02.*ext4.*|PARTUUID=a7a6141d-02  /               ext4    defaults,noatime,nodiratime,nofail,discard,errors=remount-ro  0  1|' /etc/fstab
sudo sed -i 's|PARTUUID=.*-01.*vfat.*|PARTUUID=a7a6141d-01  /boot/firmware  vfat    defaults,noatime,nofail,discard          0  2|' /etc/fstab

# Phase 4: Buffers
sudo sysctl -w vm.dirty_ratio=15
sudo sysctl -w vm.dirty_background_ratio=5
sudo sysctl -w vm.laptop_mode=0
sudo tee /etc/sysctl.d/99-sd-card-optimize.conf > /dev/null << 'EOF'
vm.dirty_ratio=15
vm.dirty_background_ratio=5
vm.laptop_mode=0
vm.swappiness=10
EOF

# Phase 5: TRIM
sudo systemctl enable fstrim.timer
sudo systemctl start fstrim.timer

# Reboot
sudo reboot
```

------------------------------------------------------------------------

**Document Version:** 1.0 **Last Updated:** 2025-10-26 **Tested On:**
Raspberry Pi 5 (8GB), Raspberry Pi OS (latest)
