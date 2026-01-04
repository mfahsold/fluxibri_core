#!/bin/bash
#
# Fluxibri OS Optimization Checker
# Prüft alle Cluster-Nodes auf SOTA (State-of-the-Art) Best Practices
# Hardware-spezifisch optimiert für:
# - Raspberry Pi 5 (ARM64)
# - AMD RX 7900 XTX GPU Workstation (x86_64)
# - NVIDIA Jetson Orin Nano (ARM64)
# - Intel/AMD Desktop/Server (x86_64)
#
# Datum: 2026-01-04
# Version: 1.0
#

set -euo pipefail

# Farben für Ausgabe
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Logging
LOG_FILE="/tmp/os_optimization_check_$(date +%Y%m%d_%H%M%S).log"

log() {
    echo -e "${1}" | tee -a "$LOG_FILE"
}

log_info() {
    log "${BLUE}[INFO]${NC} ${1}"
}

log_success() {
    log "${GREEN}[✓]${NC} ${1}"
}

log_warning() {
    log "${YELLOW}[⚠]${NC} ${1}"
}

log_error() {
    log "${RED}[✗]${NC} ${1}"
}

# Node-Konfiguration aus CLUSTER_STATE.md
declare -A NODES=(
    ["192.168.1.12"]="raspillm8850:codeai:raspberry-pi5:control-plane"
    ["192.168.1.16"]="codeai-fluxibriserver:codeai:amd-gpu-workstation:worker"
    ["192.168.1.15"]="codeaijetson-desktop:codeaijetson:jetson-orin-nano:worker"
    ["192.168.1.37"]="codeai-worker-amd64:codeai:x86-desktop:worker"
    ["192.168.1.157"]="codeai-esprimo-q958:codeai:x86-desktop:worker"
    ["192.168.1.237"]="codeai-thinkpad-t14s-gen-6:codeai:x86-laptop:worker"
    ["192.168.1.17"]="pi-worker-1:codeai:raspberry-pi5:worker"
)

# Hardware-spezifische Best Practices
declare -A BEST_PRACTICES

# Raspberry Pi 5 Optimierungen
BEST_PRACTICES["raspberry-pi5"]="
# Raspberry Pi 5 SOTA Best Practices (2026)
# Quelle: https://www.raspberrypi.com/documentation/computers/config_txt.html

# Performance Optimizations
arm_boost=1                    # Enable 1.8GHz boost (Pi 5 only)
over_voltage=6                 # Moderate overvoltage for stability
gpu_mem=256                    # GPU memory for K3s workloads
dtparam=pciex1_gen=3          # Enable PCIe Gen 3 (Pi 5)

# Power Management
arm_freq_min=1000             # Min CPU frequency (reduce idle power)
over_voltage_delta=50000      # Voltage offset for DVFS (50mV)

# I/O Performance
dtparam=sd_poll_once=on       # SD card performance
dtoverlay=sdtweak,poll_once=on

# Disable unnecessary features
dtparam=audio=off             # Disable if not needed
camera_auto_detect=0          # Disable if no camera

# Memory
total_mem=8192                # 8GB models
"

# AMD GPU Workstation Optimierungen
BEST_PRACTICES["amd-gpu-workstation"]="
# AMD RX 7900 XTX + Ryzen SOTA Best Practices (2026)
# Quellen: Arch Wiki AMDGPU, Gentoo AMDGPU Wiki

# GRUB cmdline parameters
GRUB_CMDLINE_LINUX_DEFAULT=\"
  amdgpu.ppfeaturemask=0xffffffff   # Enable all PowerPlay features
  amdgpu.dpm=1                       # Enable Dynamic Power Management
  amdgpu.dc=1                        # Enable Display Core (required for Navi)
  amdgpu.gpu_recovery=1              # Enable GPU recovery on hangs
  iommu=pt                           # IOMMU passthrough for better performance
  amd_pstate=active                  # Active P-state driver (Ryzen 6000+)
  transparent_hugepage=madvise       # THP for better memory performance
  mitigations=off                    # Disable CPU mitigations (performance)
\"

# Kernel modules
echo 'options amdgpu ppfeaturemask=0xffffffff' > /etc/modprobe.d/amdgpu.conf

# ROCm optimizations
HSA_OVERRIDE_GFX_VERSION=11.0.0  # For RX 7900 XTX

# CPU Governor
cpupower frequency-set -g performance

# Huge pages
echo 2048 > /proc/sys/vm/nr_hugepages  # 4GB huge pages

# I/O Scheduler
echo none > /sys/block/nvme0n1/queue/scheduler  # NVMe: none
"

# Jetson Orin Nano Optimierungen
BEST_PRACTICES["jetson-orin-nano"]="
# NVIDIA Jetson Orin Nano SOTA Best Practices (2026)
# Quelle: NVIDIA Jetson Linux Developer Guide R36.4

# nvpmodel (Power Mode)
nvpmodel -m 0  # MAXN mode (maximum performance)

# Jetson Clocks
jetson_clocks  # Lock clocks to maximum

# CPU Governor
echo performance > /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor

# EMC (Memory) Frequency
echo 3199000000 > /sys/kernel/debug/bpmp/debug/clk/emc/rate  # Max EMC

# GPU Frequency
echo 1 > /sys/devices/17000000.ga10b/devfreq/17000000.ga10b/userspace/set_freq
cat /sys/devices/17000000.ga10b/devfreq/17000000.ga10b/available_frequencies

# Fan Profile
echo cool > /sys/devices/pwm-fan/target_pwm

# Disable USB autosuspend
for i in /sys/bus/usb/devices/*/power/autosuspend; do echo -1 > \$i; done
"

# x86 Desktop/Server Optimierungen
BEST_PRACTICES["x86-desktop"]="
# x86_64 Desktop/Server SOTA Best Practices (2026)

# GRUB cmdline
GRUB_CMDLINE_LINUX_DEFAULT=\"
  intel_pstate=active           # Intel P-state driver (or amd_pstate=active)
  processor.max_cstate=1        # Limit C-states for latency
  intel_idle.max_cstate=0       # Disable deep idle states
  transparent_hugepage=madvise
  mitigations=off               # Performance over security
  nohz_full=1-$(nproc --ignore=1)  # Tickless for non-boot CPUs
  rcu_nocbs=1-$(nproc --ignore=1)
  isolcpus=1-$(nproc --ignore=1)   # Isolate CPUs for real-time
\"

# CPU Governor
cpupower frequency-set -g performance

# IRQ Affinity
# Pin IRQs to CPU 0, leave others for workloads
for irq in /proc/irq/*/smp_affinity; do echo 1 > \$irq; done

# Huge Pages
echo 2048 > /proc/sys/vm/nr_hugepages

# I/O Scheduler
echo mq-deadline > /sys/block/sda/queue/scheduler  # SATA
echo none > /sys/block/nvme0n1/queue/scheduler     # NVMe

# Network tuning
sysctl -w net.core.rmem_max=268435456
sysctl -w net.core.wmem_max=268435456
"

# Laptop-spezifische Optimierungen
BEST_PRACTICES["x86-laptop"]="
# x86_64 Laptop SOTA Best Practices (Balance Performance/Power)

# GRUB cmdline
GRUB_CMDLINE_LINUX_DEFAULT=\"
  intel_pstate=active
  pcie_aspm=force              # Enable PCIe ASPM for power saving
  i915.enable_guc=3            # Intel GPU GuC/HuC firmware
  i915.enable_fbc=1            # Framebuffer compression
  transparent_hugepage=madvise
\"

# CPU Governor: ondemand or schedutil
cpupower frequency-set -g schedutil

# TLP for power management
systemctl enable --now tlp

# Disable unused devices
echo '1-1.2' > /sys/bus/usb/drivers/usb/unbind  # Example: unused USB port

# Laptop Mode
echo 5 > /proc/sys/vm/laptop_mode
"

# Funktion: Hardware-Typ erkennen
detect_hardware_type() {
    local ip=$1
    local hw_type=""
    
    # Aus CLUSTER_STATE extrahieren
    if [[ -n "${NODES[$ip]:-}" ]]; then
        hw_type=$(echo "${NODES[$ip]}" | cut -d: -f3)
    else
        # Fallback: SSH-basiert erkennen
        log_info "Hardware-Typ für $ip nicht in Config, versuche automatische Erkennung..."
        local model=$(ssh_exec "$ip" "cat /proc/device-tree/model 2>/dev/null || lscpu | grep 'Model name' || uname -m")
        
        if [[ "$model" == *"Raspberry Pi 5"* ]]; then
            hw_type="raspberry-pi5"
        elif [[ "$model" == *"Jetson"* ]]; then
            hw_type="jetson-orin-nano"
        elif lspci | grep -qi "AMD.*Radeon.*7900"; then
            hw_type="amd-gpu-workstation"
        elif [[ "$model" == *"x86_64"* ]]; then
            # Check if laptop or desktop
            if [ -f /sys/class/power_supply/BAT0 ]; then
                hw_type="x86-laptop"
            else
                hw_type="x86-desktop"
            fi
        fi
    fi
    
    echo "$hw_type"
}

# SSH-Helper
ssh_exec() {
    local ip=$1
    local user=$(echo "${NODES[$ip]}" | cut -d: -f2)
    shift
    local cmd="$@"
    
    ssh -o StrictHostKeyChecking=no -o ConnectTimeout=10 "${user}@${ip}" "$cmd" 2>/dev/null
}

# Check: Kernel-Parameter
check_kernel_params() {
    local ip=$1
    local hw_type=$2
    
    log_info "Prüfe Kernel-Parameter auf $ip ($hw_type)..."
    
    local cmdline=$(ssh_exec "$ip" "cat /proc/cmdline")
    
    case "$hw_type" in
        raspberry-pi5)
            # Pi 5 nutzt config.txt statt GRUB
            local config=$(ssh_exec "$ip" "cat /boot/firmware/config.txt 2>/dev/null || cat /boot/config.txt")
            
            if echo "$config" | grep -q "arm_boost=1"; then
                log_success "arm_boost aktiviert"
            else
                log_warning "arm_boost=1 fehlt in config.txt (empfohlen für Pi 5)"
            fi
            
            if echo "$config" | grep -q "gpu_mem="; then
                local gpu_mem=$(echo "$config" | grep "gpu_mem=" | cut -d= -f2)
                if [ "$gpu_mem" -ge 256 ]; then
                    log_success "gpu_mem=$gpu_mem (ausreichend)"
                else
                    log_warning "gpu_mem=$gpu_mem zu niedrig, empfohlen: 256"
                fi
            fi
            ;;
            
        amd-gpu-workstation|x86-*)
            # GRUB cmdline checks
            if echo "$cmdline" | grep -q "amd_pstate=active\|intel_pstate=active"; then
                log_success "P-state driver aktiv"
            else
                log_warning "P-state driver nicht aktiv (empfohlen: amd_pstate=active oder intel_pstate=active)"
            fi
            
            if echo "$cmdline" | grep -q "mitigations=off"; then
                log_warning "mitigations=off aktiv (Performance, aber Sicherheitsrisiko)"
            fi
            
            if echo "$cmdline" | grep -q "transparent_hugepage=madvise"; then
                log_success "THP auf madvise gesetzt"
            else
                log_warning "transparent_hugepage nicht auf madvise"
            fi
            ;;
            
        jetson-orin-nano)
            # Jetson-spezifische Checks
            local nvpmodel=$(ssh_exec "$ip" "nvpmodel -q 2>/dev/null" || echo "nvpmodel nicht verfügbar")
            log_info "nvpmodel Status: $nvpmodel"
            ;;
    esac
}

# Check: CPU Governor
check_cpu_governor() {
    local ip=$1
    local hw_type=$2
    
    log_info "Prüfe CPU Governor auf $ip..."
    
    local governor=$(ssh_exec "$ip" "cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null" || echo "nicht verfügbar")
    
    case "$hw_type" in
        raspberry-pi5|amd-gpu-workstation|jetson-orin-nano|x86-desktop)
            if [ "$governor" == "performance" ]; then
                log_success "Governor: performance (optimal für Server/Desktop)"
            else
                log_warning "Governor: $governor (empfohlen: performance für maximale Performance)"
            fi
            ;;
        x86-laptop)
            if [[ "$governor" == "schedutil" || "$governor" == "ondemand" ]]; then
                log_success "Governor: $governor (gut für Laptop)"
            else
                log_warning "Governor: $governor (empfohlen: schedutil oder ondemand für Laptop)"
            fi
            ;;
    esac
}

# Check: AMDGPU PowerPlay (nur AMD GPU)
check_amdgpu_powerplay() {
    local ip=$1
    
    log_info "Prüfe AMDGPU PowerPlay Features auf $ip..."
    
    local ppfeaturemask=$(ssh_exec "$ip" "cat /sys/module/amdgpu/parameters/ppfeaturemask 2>/dev/null" || echo "0")
    
    if [ "$ppfeaturemask" == "0xffffffff" ] || [ "$ppfeaturemask" == "-1" ]; then
        log_success "ppfeaturemask=0xffffffff (alle Features enabled)"
    else
        log_warning "ppfeaturemask=$ppfeaturemask (empfohlen: 0xffffffff)"
    fi
    
    # Check current power state
    local perf_level=$(ssh_exec "$ip" "cat /sys/class/drm/card0/device/power_dpm_force_performance_level 2>/dev/null" || echo "nicht verfügbar")
    log_info "GPU Performance Level: $perf_level"
}

# Check: Memory (Huge Pages)
check_memory_config() {
    local ip=$1
    
    log_info "Prüfe Memory-Konfiguration auf $ip..."
    
    local hugepages=$(ssh_exec "$ip" "cat /proc/sys/vm/nr_hugepages")
    if [ "$hugepages" -gt 0 ]; then
        log_success "Huge Pages konfiguriert: $hugepages"
    else
        log_warning "Keine Huge Pages konfiguriert (empfohlen für Performance)"
    fi
    
    local thp=$(ssh_exec "$ip" "cat /sys/kernel/mm/transparent_hugepage/enabled")
    if echo "$thp" | grep -q "\[madvise\]"; then
        log_success "THP auf madvise (optimal)"
    elif echo "$thp" | grep -q "\[always\]"; then
        log_warning "THP auf always (kann zu Latenzspitzen führen)"
    else
        log_info "THP Status: $thp"
    fi
}

# Check: I/O Scheduler
check_io_scheduler() {
    local ip=$1
    
    log_info "Prüfe I/O Scheduler auf $ip..."
    
    # NVMe devices
    local nvme_sched=$(ssh_exec "$ip" "cat /sys/block/nvme0n1/queue/scheduler 2>/dev/null" || echo "")
    if [ -n "$nvme_sched" ]; then
        if echo "$nvme_sched" | grep -q "\[none\]"; then
            log_success "NVMe Scheduler: none (optimal)"
        else
            log_warning "NVMe Scheduler: $nvme_sched (empfohlen: none für NVMe)"
        fi
    fi
    
    # SATA/SSD devices
    local sata_sched=$(ssh_exec "$ip" "cat /sys/block/sda/queue/scheduler 2>/dev/null" || echo "")
    if [ -n "$sata_sched" ]; then
        if echo "$sata_sched" | grep -q "\[mq-deadline\]\|\[bfq\]"; then
            log_success "SATA Scheduler: $(echo $sata_sched | grep -o '\[.*\]')"
        else
            log_info "SATA Scheduler: $sata_sched"
        fi
    fi
}

# Check: Network Tuning
check_network_tuning() {
    local ip=$1
    
    log_info "Prüfe Network Tuning auf $ip..."
    
    local rmem_max=$(ssh_exec "$ip" "sysctl -n net.core.rmem_max")
    local wmem_max=$(ssh_exec "$ip" "sysctl -n net.core.wmem_max")
    
    if [ "$rmem_max" -ge 16777216 ]; then  # 16MB
        log_success "net.core.rmem_max: $rmem_max (gut)"
    else
        log_warning "net.core.rmem_max: $rmem_max (empfohlen: >= 16777216)"
    fi
    
    if [ "$wmem_max" -ge 16777216 ]; then
        log_success "net.core.wmem_max: $wmem_max (gut)"
    else
        log_warning "net.core.wmem_max: $wmem_max (empfohlen: >= 16777216)"
    fi
}

# Check: Jetson-spezifische Optimierungen
check_jetson_optimizations() {
    local ip=$1
    
    log_info "Prüfe Jetson-spezifische Optimierungen auf $ip..."
    
    # nvpmodel
    local nvpmodel=$(ssh_exec "$ip" "nvpmodel -q 2>/dev/null" || echo "FEHLER")
    if echo "$nvpmodel" | grep -q "NV Power Mode: MAXN"; then
        log_success "nvpmodel: MAXN (maximale Performance)"
    elif [ "$nvpmodel" != "FEHLER" ]; then
        log_warning "nvpmodel nicht auf MAXN: $nvpmodel"
    fi
    
    # jetson_clocks
    local clocks_running=$(ssh_exec "$ip" "pgrep jetson_clocks" || echo "")
    if [ -n "$clocks_running" ]; then
        log_success "jetson_clocks läuft"
    else
        log_warning "jetson_clocks läuft nicht (empfohlen für Performance)"
    fi
}

# Check: Swappiness
check_swappiness() {
    local ip=$1
    
    local swappiness=$(ssh_exec "$ip" "cat /proc/sys/vm/swappiness")
    
    if [ "$swappiness" -le 10 ]; then
        log_success "vm.swappiness: $swappiness (gut für Server)"
    else
        log_warning "vm.swappiness: $swappiness (empfohlen: <= 10 für Server)"
    fi
}

# Main Check Function
check_node() {
    local ip=$1
    
    log ""
    log "════════════════════════════════════════════════════════════════"
    log "${BLUE}Prüfe Node: $ip${NC}"
    log "════════════════════════════════════════════════════════════════"
    
    # Erreichbarkeit prüfen
    if ! ping -c 1 -W 2 "$ip" &>/dev/null; then
        log_error "Node $ip nicht erreichbar, überspringe..."
        return 1
    fi
    
    local hw_type=$(detect_hardware_type "$ip")
    log_info "Erkannter Hardware-Typ: $hw_type"
    
    # Allgemeine Checks
    check_kernel_params "$ip" "$hw_type"
    check_cpu_governor "$ip" "$hw_type"
    check_memory_config "$ip"
    check_io_scheduler "$ip"
    check_network_tuning "$ip"
    check_swappiness "$ip"
    
    # Hardware-spezifische Checks
    case "$hw_type" in
        amd-gpu-workstation)
            check_amdgpu_powerplay "$ip"
            ;;
        jetson-orin-nano)
            check_jetson_optimizations "$ip"
            ;;
    esac
    
    log_success "Check für $ip abgeschlossen"
}

# Main
# Funktion: Alle Nodes mit korrekten Usernames rebooten
reboot_all_nodes() {
    log ""
    log "╔════════════════════════════════════════════════════════════════╗"
    log "║    Reboot aller Nodes (mit korrekten Usernames)               ║"
    log "╚════════════════════════════════════════════════════════════════╝"
    log ""
    
    for ip in "${!NODES[@]}"; do
        local user=$(echo "${NODES[$ip]}" | cut -d: -f2)
        local hostname=$(echo "${NODES[$ip]}" | cut -d: -f1)
        log_info "Reboote $hostname ($ip) als User: $user"
        ssh -o StrictHostKeyChecking=no "${user}@${ip}" 'sudo reboot' 2>/dev/null || log_warning "Reboot fehlgeschlagen für $ip"
    done
    
    log ""
    log_success "Reboot-Befehle an alle Nodes gesendet!"
}

main() {
    log ""
    log "╔════════════════════════════════════════════════════════════════╗"
    log "║    Fluxibri OS Optimization Checker                           ║"
    log "║    Prüft alle Nodes auf SOTA Best Practices                   ║"
    log "╚════════════════════════════════════════════════════════════════╝"
    log ""
    
    log_info "Log-Datei: $LOG_FILE"
    log ""
    
    # Alle Nodes prüfen
    for ip in "${!NODES[@]}"; do
        check_node "$ip" || true
    done
    
    log ""
    log "╔════════════════════════════════════════════════════════════════╗"
    log "║    Zusammenfassung                                             ║"
    log "╚════════════════════════════════════════════════════════════════╝"
    log ""
    log_info "Detaillierte Logs: $LOG_FILE"
    log ""
    log_success "OS Optimization Check abgeschlossen!"
    log ""
    log_info "Um die empfohlenen Optimierungen anzuwenden, siehe:"
    log "  - Raspberry Pi 5: /boot/firmware/config.txt"
    log "  - x86 Systeme: /etc/default/grub (dann update-grub)"
    log "  - Jetson: nvpmodel, jetson_clocks"
    log "  - AMDGPU: /etc/modprobe.d/amdgpu.conf"
    log ""
}

# Script ausführen
main "$@"
