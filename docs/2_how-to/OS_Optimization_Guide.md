---
title: "Fluxibri OS Optimization Guide"
summary: "SOTA Best Practices für Hardware-spezifische OS-Optimierungen im Fluxibri Cluster"
updated: 2026-01-04
---

# Fluxibri OS Optimization Guide

## Übersicht

Dieses Dokument beschreibt die State-of-the-Art (SOTA) Best Practices für OS-Optimierungen im Fluxibri K3s Cluster. Die Optimierungen sind hardware-spezifisch und basieren auf offiziellen Dokumentationen und Community Best Practices (Stand Januar 2026).

## Automatisierte Optimierung

### Quick Start

```bash
# 1. Aktuellen Status prüfen
./scripts/ops/check_os_optimization.sh

# 2. Dry-Run (Simulation ohne Änderungen)
./scripts/ops/apply_os_optimizations.sh --dry-run

# 3. Optimierungen anwenden
./scripts/ops/apply_os_optimizations.sh

# 4. Nodes neu starten (nach Bestätigung)
for ip in 192.168.1.{12,16,15,37,157,237,17}; do 
    ssh codeai@$ip 'sudo reboot'
done
```

## Hardware-spezifische Optimierungen

### Raspberry Pi 5 (Nodes 12, 17)

**Hardware:**
- CPU: Broadcom BCM2712 (4x Cortex-A76 @ 2.4 GHz)
- RAM: 8 GB LPDDR4X
- Storage: microSD + optional NVMe via PCIe

**Optimierungen:**

#### `/boot/firmware/config.txt`

```ini
# CPU Performance
arm_boost=1              # Enable 1.8GHz boost
over_voltage=6           # Moderate overvoltage for stability
arm_freq_min=1000        # Min CPU freq (reduce idle power)

# GPU Memory
gpu_mem=256              # Increase for K3s workloads

# PCIe
dtparam=pciex1_gen=3     # Enable PCIe Gen 3

# Power Management
over_voltage_delta=50000 # DVFS voltage offset (50mV)

# I/O Performance
dtparam=sd_poll_once=on
dtoverlay=sdtweak,poll_once=on

# Disable unnecessary features
dtparam=audio=off
camera_auto_detect=0

# Temperature Management
temp_limit=85            # Throttle at 85°C
temp_soft_limit=80       # Soft limit at 80°C
```

#### CPU Governor

```bash
# Performance Governor (persistent)
sudo apt-get install cpufrequtils
echo 'GOVERNOR="performance"' | sudo tee /etc/default/cpufrequtils
sudo systemctl enable cpufrequtils
```

**Quellen:**
- [Raspberry Pi config.txt Documentation](https://www.raspberrypi.com/documentation/computers/config_txt.html)
- [Raspberry Pi Configuration Guide](https://www.raspberrypi.com/documentation/computers/configuration.html)

---

### AMD RX 7900 XTX GPU Workstation (Node 16)

**Hardware:**
- GPU: AMD Radeon RX 7900 XTX (RDNA 3, Navi 31)
- CPU: AMD Ryzen (Zen 4)
- Storage: NVMe SSD

**Optimierungen:**

#### GRUB Kernel Parameters (`/etc/default/grub`)

```bash
GRUB_CMDLINE_LINUX_DEFAULT="quiet splash \
  amdgpu.ppfeaturemask=0xffffffff \
  amdgpu.dpm=1 \
  amdgpu.dc=1 \
  amdgpu.gpu_recovery=1 \
  iommu=pt \
  amd_pstate=active \
  transparent_hugepage=madvise \
  mitigations=off"
```

Nach Änderung: `sudo update-grub`

#### AMDGPU Kernel Module (`/etc/modprobe.d/amdgpu.conf`)

```bash
options amdgpu ppfeaturemask=0xffffffff
```

#### GPU Power Profile

```bash
# COMPUTE profile für bessere GPU-Auslastung
echo 4 | sudo tee /sys/class/drm/card0/device/pp_power_profile_mode

# Permanente Lösung via udev rule
cat > /etc/udev/rules.d/99-amdgpu-compute.rules << 'EOF'
KERNEL=="card0", SUBSYSTEM=="drm", DRIVERS=="amdgpu", \
  ATTR{device/pp_power_profile_mode}="4"
EOF
```

#### CPU Governor

```bash
echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor
```

**⚠️ WARNUNG:** RDNA 3 GPUs haben bekannte Probleme mit falschen GPU-Taktfrequenzen. Vergleiche mit Hersteller-Specs!

**Quellen:**
- [Arch Linux AMDGPU Wiki](https://wiki.archlinux.org/title/AMDGPU)
- [Gentoo AMDGPU Wiki](https://wiki.gentoo.org/wiki/AMDGPU)

---

### NVIDIA Jetson Orin Nano (Node 15)

**Hardware:**
- SoC: NVIDIA Jetson Orin Nano
- CPU: ARM Cortex-A78AE
- GPU: NVIDIA Ampere
- L4T Version: 36.4.7

**Optimierungen:**

#### Power Mode (nvpmodel)

```bash
# MAXN Mode (maximale Performance)
sudo nvpmodel -m 0

# Verfügbare Modi anzeigen
sudo nvpmodel --list

# Aktuellen Modus prüfen
sudo nvpmodel -q
```

#### Jetson Clocks

```bash
# Alle Clocks auf Maximum
sudo jetson_clocks

# Mit Statusausgabe
sudo jetson_clocks --show
```

#### CPU Governor

```bash
echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor
```

#### Fan Control

```bash
# Cool mode für bessere Kühlung
echo cool | sudo tee /sys/devices/pwm-fan/target_pwm
```

#### Systemd Service für Autostart

```ini
# /etc/systemd/system/jetson-maxperf.service
[Unit]
Description=Jetson Maximum Performance Mode
After=nvpmodel.service

[Service]
Type=oneshot
ExecStart=/usr/sbin/nvpmodel -m 0
ExecStart=/usr/bin/jetson_clocks
RemainAfterExit=yes

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl enable jetson-maxperf.service
sudo systemctl start jetson-maxperf.service
```

**Quellen:**
- [NVIDIA Jetson Linux Developer Guide R36.4](https://docs.nvidia.com/jetson/archives/r36.4/DeveloperGuide/index.html)

---

### x86_64 Desktop/Server (Nodes 37, 157)

**Optimierungen:**

#### GRUB Kernel Parameters

```bash
# Intel CPU
GRUB_CMDLINE_LINUX_DEFAULT="quiet splash \
  intel_pstate=active \
  transparent_hugepage=madvise \
  mitigations=off"

# AMD CPU
GRUB_CMDLINE_LINUX_DEFAULT="quiet splash \
  amd_pstate=active \
  transparent_hugepage=madvise \
  mitigations=off"
```

#### CPU Governor

```bash
echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor
```

#### I/O Scheduler

```bash
# NVMe: none
echo none | sudo tee /sys/block/nvme0n1/queue/scheduler

# SATA: mq-deadline
echo mq-deadline | sudo tee /sys/block/sda/queue/scheduler
```

---

### x86_64 Laptop (Node 237)

**Optimierungen (Balance zwischen Performance und Akku):**

#### GRUB Kernel Parameters

```bash
GRUB_CMDLINE_LINUX_DEFAULT="quiet splash \
  amd_pstate=active \
  pcie_aspm=force \
  transparent_hugepage=madvise"
```

#### CPU Governor

```bash
# schedutil für besseres Power Management
echo schedutil | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor
```

#### TLP Power Management

```bash
sudo apt-get install tlp tlp-rdw
sudo systemctl enable --now tlp
```

---

## Allgemeine System-Optimierungen (Alle Nodes)

### Memory Management

```bash
# Swappiness
echo 10 | sudo tee /proc/sys/vm/swappiness
echo 'vm.swappiness=10' | sudo tee -a /etc/sysctl.conf

# Huge Pages (außer Raspberry Pi)
echo 1024 | sudo tee /proc/sys/vm/nr_hugepages
echo 'vm.nr_hugepages=1024' | sudo tee -a /etc/sysctl.conf
```

### Network Tuning

```bash
# Buffer Sizes erhöhen
sudo sysctl -w net.core.rmem_max=268435456
sudo sysctl -w net.core.wmem_max=268435456

# Persistent machen
cat >> /etc/sysctl.conf << EOF
net.core.rmem_max=268435456
net.core.wmem_max=268435456
net.core.rmem_default=67108864
net.core.wmem_default=67108864
EOF

sudo sysctl -p
```

### File Descriptor Limits

```bash
# /etc/security/limits.conf
cat >> /etc/security/limits.conf << EOF
* soft nofile 1048576
* hard nofile 1048576
EOF
```

## Monitoring & Validation

### Performance Monitoring

```bash
# Raspberry Pi: Temperature & Frequency
watch -n 1 'vcgencmd measure_temp && cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq'

# AMD GPU: Utilization & Temperature
watch -n 1 'cat /sys/class/drm/card0/device/gpu_busy_percent && \
            cat /sys/class/drm/card0/device/hwmon/hwmon*/temp1_input'

# Jetson: tegrastats
tegrastats

# CPU Governor Check
cat /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor | sort | uniq
```

### Benchmarking

```bash
# CPU: sysbench
sysbench cpu --cpu-max-prime=20000 --threads=$(nproc) run

# Memory: sysbench
sysbench memory --memory-block-size=1M --memory-total-size=10G run

# I/O: fio
fio --name=seqwrite --rw=write --bs=1M --size=1G --numjobs=1 --runtime=60 --time_based
```

## Troubleshooting

### Raspberry Pi überhitzt

**Symptome:** `throttled=0x50000` in `vcgencmd get_throttled`

**Lösungen:**
1. Reduziere `over_voltage` auf 4 oder 0
2. Installiere aktive Kühlung (Lüfter)
3. Erhöhe `temp_limit` nicht über 85°C

### AMD GPU wird nicht erkannt

**Check:**
```bash
lspci | grep -i vga
dmesg | grep -i amdgpu
```

**Lösungen:**
1. Prüfe Kernel-Version: `uname -r` (mind. 6.9 für RDNA 3)
2. Installiere neuere Mesa: `sudo add-apt-repository ppa:kisak/kisak-mesa`
3. Überprüfe `/sys/module/amdgpu/parameters/ppfeaturemask`

### Jetson: nvpmodel funktioniert nicht

**Check:**
```bash
systemctl status nvpmodel
journalctl -u nvpmodel
```

**Lösung:**
```bash
sudo systemctl restart nvpmodel
sudo nvpmodel -m 0
```

## Sicherheitshinweise

### `mitigations=off` Risiko

Das Deaktivieren von CPU-Mitigations erhöht die Performance, **reduziert aber die Sicherheit** gegen Spectre/Meltdown-Angriffe.

**Empfehlung:**
- Produktionsumgebungen: `mitigations=auto` (Standard)
- Interne/Test-Cluster: `mitigations=off` (Performance)

### Overclocking Risiken

**Raspberry Pi:**
- `over_voltage > 6` kann Garantie ungültig machen
- Monitor Temperatur: `vcgencmd measure_temp`

**AMD GPU:**
- RDNA 3 hat bekannte Stabilitätsprobleme bei OC
- Immer mit Herstellerspezifikationen vergleichen

## Changelog

### 2026-01-04
- Initial Release
- Hardware-spezifische Optimierungen für 7 Cluster-Nodes
- Automatisierte Check- und Apply-Skripte
- SOTA Best Practices aus offiziellen Quellen

## Referenzen

- [Raspberry Pi Documentation](https://www.raspberrypi.com/documentation/)
- [Arch Linux AMDGPU](https://wiki.archlinux.org/title/AMDGPU)
- [NVIDIA Jetson Linux Developer Guide](https://docs.nvidia.com/jetson/)
- [Linux Kernel Power Management](https://www.kernel.org/doc/Documentation/cpu-freq/)
- [K3s Performance Tuning](https://docs.k3s.io/advanced#running-k3s-in-docker)
