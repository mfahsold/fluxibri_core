#!/bin/bash
#
# Fluxibri OS Optimization Applicator
# Wendet SOTA Best Practices automatisch auf alle Cluster-Nodes an
#
# WARNUNG: Dieses Skript ändert System-Konfigurationen!
# Backup wird automatisch erstellt.
#
# Datum: 2026-01-04
# Version: 1.0
#

set -euo pipefail

# Farben
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
MAGENTA='\033[0;35m'
NC='\033[0m'

# Logging
LOG_FILE="/tmp/os_optimization_apply_$(date +%Y%m%d_%H%M%S).log"
BACKUP_DIR="/tmp/os_optimization_backups_$(date +%Y%m%d_%H%M%S)"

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

log_action() {
    log "${MAGENTA}[ACTION]${NC} ${1}"
}

# Node-Konfiguration
declare -A NODES=(
    ["192.168.1.12"]="raspillm8850:codeai:raspberry-pi5:control-plane"
    ["192.168.1.16"]="codeai-fluxibriserver:codeai:amd-gpu-workstation:worker"
    ["192.168.1.15"]="codeaijetson-desktop:codeaijetson:jetson-orin-nano:worker"
    ["192.168.1.37"]="codeai-worker-amd64:codeai:x86-desktop:worker"
    ["192.168.1.157"]="codeai-esprimo-q958:codeai:x86-desktop:worker"
    ["192.168.1.237"]="codeai-thinkpad-t14s-gen-6:codeai:x86-laptop:worker"
    ["192.168.1.17"]="pi-worker-1:codeai:raspberry-pi5:worker"
)

# Dry-run Mode
DRY_RUN=${DRY_RUN:-0}

# SSH Helper
ssh_exec() {
    local ip=$1
    local user=$(echo "${NODES[$ip]}" | cut -d: -f2)
    shift
    local cmd="$@"
    
    if [ "$DRY_RUN" -eq 1 ]; then
        log_info "[DRY-RUN] ssh ${user}@${ip} '$cmd'"
        return 0
    fi
    
    ssh -o StrictHostKeyChecking=no -o ConnectTimeout=10 "${user}@${ip}" "$cmd" 2>/dev/null
}

# Backup-Funktion
backup_file() {
    local ip=$1
    local file=$2
    local user=$(echo "${NODES[$ip]}" | cut -d: -f2)
    
    local backup_name="${BACKUP_DIR}/${ip}_$(basename $file).backup"
    mkdir -p "$BACKUP_DIR"
    
    log_info "Erstelle Backup von $file auf $ip..."
    scp -o StrictHostKeyChecking=no "${user}@${ip}:${file}" "$backup_name" 2>/dev/null || true
    
    if [ -f "$backup_name" ]; then
        log_success "Backup erstellt: $backup_name"
    else
        log_warning "Backup fehlgeschlagen für $file auf $ip"
    fi
}

# Hardware-Typ Erkennung
detect_hardware_type() {
    local ip=$1
    echo "${NODES[$ip]}" | cut -d: -f3
}

#═══════════════════════════════════════════════════════════════════════════
# RASPBERRY PI 5 OPTIMIERUNGEN
#═══════════════════════════════════════════════════════════════════════════

optimize_raspberry_pi5() {
    local ip=$1
    
    log ""
    log "╔════════════════════════════════════════════════════════════════╗"
    log "║  Optimiere Raspberry Pi 5: $ip                          ║"
    log "╚════════════════════════════════════════════════════════════════╝"
    log ""
    
    local config_file="/boot/firmware/config.txt"
    
    # Backup
    backup_file "$ip" "$config_file"
    
    # config.txt Optimierungen
    log_action "Aktualisiere $config_file..."
    
    local optimizations="
# ═══════════════════════════════════════════════════════════════
# Fluxibri Performance Optimizations (Applied $(date +%Y-%m-%d))
# ═══════════════════════════════════════════════════════════════

# CPU Performance
arm_boost=1              # Enable 1.8GHz boost (Pi 5)
over_voltage=6           # Moderate overvoltage for stability
arm_freq_min=1000        # Min CPU freq (reduce idle power)

# GPU Memory (for K3s workloads)
gpu_mem=256              # Increase GPU memory

# PCIe (Pi 5)
dtparam=pciex1_gen=3     # Enable PCIe Gen 3

# Power Management
over_voltage_delta=50000 # DVFS voltage offset (50mV)

# I/O Performance
dtparam=sd_poll_once=on
dtoverlay=sdtweak,poll_once=on

# Disable unnecessary features (if not needed)
dtparam=audio=off
camera_auto_detect=0

# Temperature Management
temp_limit=85            # Throttle at 85°C
temp_soft_limit=80       # Soft limit at 80°C

# ═══════════════════════════════════════════════════════════════
"
    
    if [ "$DRY_RUN" -eq 1 ]; then
        log_info "[DRY-RUN] Würde folgende Zeilen zu $config_file hinzufügen:"
        echo "$optimizations"
    else
        # Prüfe ob Optimierungen schon vorhanden
        if ssh_exec "$ip" "grep -q 'Fluxibri Performance Optimizations' $config_file 2>/dev/null"; then
            log_warning "Optimierungen bereits vorhanden, überspringe..."
        else
            ssh_exec "$ip" "echo '$optimizations' | sudo tee -a $config_file > /dev/null"
            log_success "$config_file aktualisiert"
        fi
    fi
    
    # CPU Governor auf performance
    log_action "Setze CPU Governor auf performance..."
    ssh_exec "$ip" "echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor > /dev/null"
    
    # Permanente Governor-Änderung via cpufrequtils
    log_action "Installiere cpufrequtils für persistenten Governor..."
    ssh_exec "$ip" "sudo apt-get install -y cpufrequtils" || log_warning "cpufrequtils Installation fehlgeschlagen"
    
    ssh_exec "$ip" "echo 'GOVERNOR=\"performance\"' | sudo tee /etc/default/cpufrequtils > /dev/null"
    ssh_exec "$ip" "sudo systemctl enable cpufrequtils 2>/dev/null" || true
    
    log_success "Raspberry Pi 5 Optimierungen angewendet"
    log_warning "REBOOT erforderlich für config.txt Änderungen!"
}

#═══════════════════════════════════════════════════════════════════════════
# AMD GPU WORKSTATION OPTIMIERUNGEN
#═══════════════════════════════════════════════════════════════════════════

optimize_amd_gpu_workstation() {
    local ip=$1
    
    log ""
    log "╔════════════════════════════════════════════════════════════════╗"
    log "║  Optimiere AMD GPU Workstation: $ip                    ║"
    log "╚════════════════════════════════════════════════════════════════╝"
    log ""
    
    # GRUB cmdline
    local grub_file="/etc/default/grub"
    backup_file "$ip" "$grub_file"
    
    log_action "Aktualisiere GRUB Kernel-Parameter..."
    
    local grub_params="amdgpu.ppfeaturemask=0xffffffff amdgpu.dpm=1 amdgpu.dc=1 amdgpu.gpu_recovery=1 iommu=pt amd_pstate=active transparent_hugepage=madvise mitigations=off"
    
    if [ "$DRY_RUN" -eq 1 ]; then
        log_info "[DRY-RUN] Würde GRUB_CMDLINE_LINUX_DEFAULT mit folgenden Parametern erweitern: $grub_params"
    else
        # Prüfe ob Parameter schon vorhanden
        if ssh_exec "$ip" "grep -q 'amd_pstate=active' $grub_file 2>/dev/null"; then
            log_warning "GRUB Parameter teilweise vorhanden, überspringe..."
        else
            # Füge Parameter hinzu (nicht ersetzen!)
            ssh_exec "$ip" "sudo sed -i 's/^GRUB_CMDLINE_LINUX_DEFAULT=\"\\(.*\\)\"/GRUB_CMDLINE_LINUX_DEFAULT=\"\\1 $grub_params\"/' $grub_file"
            ssh_exec "$ip" "sudo update-grub"
            log_success "GRUB aktualisiert"
        fi
    fi
    
    # AMDGPU modprobe config
    log_action "Konfiguriere AMDGPU Kernel-Modul..."
    ssh_exec "$ip" "echo 'options amdgpu ppfeaturemask=0xffffffff' | sudo tee /etc/modprobe.d/amdgpu.conf > /dev/null"
    
    # CPU Governor
    log_action "Setze CPU Governor auf performance..."
    ssh_exec "$ip" "echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor > /dev/null"
    
    # I/O Scheduler für NVMe
    log_action "Setze I/O Scheduler für NVMe auf 'none'..."
    ssh_exec "$ip" "echo none | sudo tee /sys/block/nvme*/queue/scheduler > /dev/null" || true
    
    # GPU Power Profile auf COMPUTE
    log_action "Setze GPU Power Profile auf COMPUTE..."
    ssh_exec "$ip" "echo 4 | sudo tee /sys/class/drm/card0/device/pp_power_profile_mode > /dev/null" || log_warning "GPU Power Profile konnte nicht gesetzt werden"
    
    log_success "AMD GPU Workstation Optimierungen angewendet"
    log_warning "REBOOT erforderlich für GRUB/Kernel-Parameter Änderungen!"
}

#═══════════════════════════════════════════════════════════════════════════
# JETSON OPTIMIERUNGEN
#═══════════════════════════════════════════════════════════════════════════

optimize_jetson() {
    local ip=$1
    
    log ""
    log "╔════════════════════════════════════════════════════════════════╗"
    log "║  Optimiere Jetson: $ip                                  ║"
    log "╚════════════════════════════════════════════════════════════════╝"
    log ""
    
    # nvpmodel auf MAXN
    log_action "Setze nvpmodel auf MAXN (maximale Performance)..."
    ssh_exec "$ip" "sudo nvpmodel -m 0" || log_error "nvpmodel fehlgeschlagen"
    
    # jetson_clocks aktivieren
    log_action "Aktiviere jetson_clocks..."
    ssh_exec "$ip" "sudo jetson_clocks" || log_error "jetson_clocks fehlgeschlagen"
    
    # CPU Governor auf performance
    log_action "Setze CPU Governor auf performance..."
    ssh_exec "$ip" "echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor > /dev/null"
    
    # Fan auf cool mode
    log_action "Setze Fan-Profil auf 'cool'..."
    ssh_exec "$ip" "echo cool | sudo tee /sys/devices/pwm-fan/target_pwm > /dev/null" || log_warning "Fan-Profil konnte nicht gesetzt werden"
    
    # USB Autosuspend deaktivieren
    log_action "Deaktiviere USB Autosuspend..."
    ssh_exec "$ip" "for i in /sys/bus/usb/devices/*/power/autosuspend; do echo -1 | sudo tee \$i > /dev/null 2>&1; done"
    
    # Transparent Huge Pages auf madvise
    log_action "Setze THP auf madvise..."
    ssh_exec "$ip" "echo madvise | sudo tee /sys/kernel/mm/transparent_hugepage/enabled > /dev/null"
    
    log_success "Jetson Optimierungen angewendet"
    log_info "nvpmodel und jetson_clocks sind nicht persistent - für Autostart systemd Service erstellen"
}

#═══════════════════════════════════════════════════════════════════════════
# x86 DESKTOP OPTIMIERUNGEN
#═══════════════════════════════════════════════════════════════════════════

optimize_x86_desktop() {
    local ip=$1
    
    log ""
    log "╔════════════════════════════════════════════════════════════════╗"
    log "║  Optimiere x86 Desktop: $ip                             ║"
    log "╚════════════════════════════════════════════════════════════════╝"
    log ""
    
    # GRUB cmdline
    local grub_file="/etc/default/grub"
    backup_file "$ip" "$grub_file"
    
    log_action "Aktualisiere GRUB Kernel-Parameter..."
    
    # Erkenne CPU Typ (Intel oder AMD)
    local cpu_vendor=$(ssh_exec "$ip" "lscpu | grep 'Vendor ID' | awk '{print \$3}'")
    local pstate_param=""
    
    if [[ "$cpu_vendor" == "GenuineIntel" ]]; then
        pstate_param="intel_pstate=active"
    elif [[ "$cpu_vendor" == "AuthenticAMD" ]]; then
        pstate_param="amd_pstate=active"
    fi
    
    local grub_params="$pstate_param transparent_hugepage=madvise mitigations=off"
    
    if [ "$DRY_RUN" -eq 1 ]; then
        log_info "[DRY-RUN] Würde GRUB mit folgenden Parametern aktualisieren: $grub_params"
    else
        if ssh_exec "$ip" "grep -q '$pstate_param' $grub_file 2>/dev/null"; then
            log_warning "GRUB Parameter bereits vorhanden"
        else
            ssh_exec "$ip" "sudo sed -i 's/^GRUB_CMDLINE_LINUX_DEFAULT=\"\\(.*\\)\"/GRUB_CMDLINE_LINUX_DEFAULT=\"\\1 $grub_params\"/' $grub_file"
            ssh_exec "$ip" "sudo update-grub"
            log_success "GRUB aktualisiert"
        fi
    fi
    
    # CPU Governor
    log_action "Setze CPU Governor auf performance..."
    ssh_exec "$ip" "echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor > /dev/null"
    
    # I/O Scheduler
    log_action "Optimiere I/O Scheduler..."
    ssh_exec "$ip" "echo none | sudo tee /sys/block/nvme*/queue/scheduler > /dev/null 2>&1" || true
    ssh_exec "$ip" "echo mq-deadline | sudo tee /sys/block/sd*/queue/scheduler > /dev/null 2>&1" || true
    
    log_success "x86 Desktop Optimierungen angewendet"
    log_warning "REBOOT erforderlich für GRUB Änderungen!"
}

#═══════════════════════════════════════════════════════════════════════════
# x86 LAPTOP OPTIMIERUNGEN (Balance)
#═══════════════════════════════════════════════════════════════════════════

optimize_x86_laptop() {
    local ip=$1
    
    log ""
    log "╔════════════════════════════════════════════════════════════════╗"
    log "║  Optimiere x86 Laptop: $ip                              ║"
    log "╚════════════════════════════════════════════════════════════════╝"
    log ""
    
    # GRUB cmdline (weniger aggressiv als Desktop)
    local grub_file="/etc/default/grub"
    backup_file "$ip" "$grub_file"
    
    log_action "Aktualisiere GRUB Kernel-Parameter (Laptop-optimiert)..."
    
    local cpu_vendor=$(ssh_exec "$ip" "lscpu | grep 'Vendor ID' | awk '{print \$3}'")
    local pstate_param=""
    
    if [[ "$cpu_vendor" == "GenuineIntel" ]]; then
        pstate_param="intel_pstate=active"
    elif [[ "$cpu_vendor" == "AuthenticAMD" ]]; then
        pstate_param="amd_pstate=active"
    fi
    
    local grub_params="$pstate_param pcie_aspm=force transparent_hugepage=madvise"
    
    if [ "$DRY_RUN" -eq 1 ]; then
        log_info "[DRY-RUN] Würde GRUB mit folgenden Parametern aktualisieren: $grub_params"
    else
        if ssh_exec "$ip" "grep -q '$pstate_param' $grub_file 2>/dev/null"; then
            log_warning "GRUB Parameter bereits vorhanden"
        else
            ssh_exec "$ip" "sudo sed -i 's/^GRUB_CMDLINE_LINUX_DEFAULT=\"\\(.*\\)\"/GRUB_CMDLINE_LINUX_DEFAULT=\"\\1 $grub_params\"/' $grub_file"
            ssh_exec "$ip" "sudo update-grub"
            log_success "GRUB aktualisiert"
        fi
    fi
    
    # CPU Governor bleibt auf schedutil (gut für Laptop)
    log_info "CPU Governor auf schedutil belassen (optimal für Laptop)"
    
    # TLP installieren für Power Management
    log_action "Installiere TLP für Power Management..."
    ssh_exec "$ip" "sudo apt-get install -y tlp tlp-rdw" || log_warning "TLP Installation fehlgeschlagen"
    ssh_exec "$ip" "sudo systemctl enable --now tlp"
    
    log_success "x86 Laptop Optimierungen angewendet"
    log_warning "REBOOT erforderlich für GRUB Änderungen!"
}

#═══════════════════════════════════════════════════════════════════════════
# ALLGEMEINE SYSTEM-OPTIMIERUNGEN (Alle Nodes)
#═══════════════════════════════════════════════════════════════════════════

apply_general_optimizations() {
    local ip=$1
    local hw_type=$2
    
    log_action "Wende allgemeine System-Optimierungen an auf $ip..."
    
    # Swappiness
    log_action "Setze vm.swappiness auf 10..."
    ssh_exec "$ip" "echo 10 | sudo tee /proc/sys/vm/swappiness > /dev/null"
    ssh_exec "$ip" "echo 'vm.swappiness=10' | sudo tee -a /etc/sysctl.conf > /dev/null" || true
    
    # Network tuning
    log_action "Optimiere Netzwerk-Buffer..."
    ssh_exec "$ip" "sudo sysctl -w net.core.rmem_max=268435456"
    ssh_exec "$ip" "sudo sysctl -w net.core.wmem_max=268435456"
    ssh_exec "$ip" "sudo sysctl -w net.core.rmem_default=67108864"
    ssh_exec "$ip" "sudo sysctl -w net.core.wmem_default=67108864"
    
    # Persistent machen
    ssh_exec "$ip" "echo 'net.core.rmem_max=268435456' | sudo tee -a /etc/sysctl.conf > /dev/null" || true
    ssh_exec "$ip" "echo 'net.core.wmem_max=268435456' | sudo tee -a /etc/sysctl.conf > /dev/null" || true
    
    # Huge Pages (außer Raspberry Pi - wenig RAM)
    if [[ "$hw_type" != "raspberry-pi5" ]]; then
        log_action "Konfiguriere Huge Pages..."
        ssh_exec "$ip" "echo 1024 | sudo tee /proc/sys/vm/nr_hugepages > /dev/null" || true
        ssh_exec "$ip" "echo 'vm.nr_hugepages=1024' | sudo tee -a /etc/sysctl.conf > /dev/null" || true
    fi
    
    # File descriptor limits
    log_action "Erhöhe File Descriptor Limits..."
    ssh_exec "$ip" "echo '* soft nofile 1048576' | sudo tee -a /etc/security/limits.conf > /dev/null" || true
    ssh_exec "$ip" "echo '* hard nofile 1048576' | sudo tee -a /etc/security/limits.conf > /dev/null" || true
    
    log_success "Allgemeine Optimierungen angewendet"
}

#═══════════════════════════════════════════════════════════════════════════
# REBOOT HELPER
#═══════════════════════════════════════════════════════════════════════════

reboot_all_nodes() {
    log ""
    log "╔════════════════════════════════════════════════════════════════╗"
    log "║    Reboot aller Nodes (mit korrekten Usernames)               ║"
    log "╚════════════════════════════════════════════════════════════════╝"
    log ""
    
    read -p "WARNUNG: Alle Nodes werden neu gestartet! Fortfahren? [y/N] " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Yy]$ ]]; then
        log_warning "Reboot abgebrochen."
        return 0
    fi
    
    log_info "Sende Reboot-Befehle an alle Nodes..."
    log ""
    
    for ip in "${!NODES[@]}"; do
        local user=$(echo "${NODES[$ip]}" | cut -d: -f2)
        local hostname=$(echo "${NODES[$ip]}" | cut -d: -f1)
        log_action "Reboote $hostname ($ip) als User: $user"
        ssh -o StrictHostKeyChecking=no "${user}@${ip}" 'sudo reboot' 2>/dev/null &
    done
    
    wait
    
    log ""
    log_success "Reboot-Befehle an alle Nodes gesendet!"
    log_info "Warte 60 Sekunden, dann prüfe Cluster-Status mit: kubectl get nodes"
}

#═══════════════════════════════════════════════════════════════════════════
# MAIN
#═══════════════════════════════════════════════════════════════════════════

optimize_node() {
    local ip=$1
    
    log ""
    log "════════════════════════════════════════════════════════════════"
    log "${BLUE}Optimiere Node: $ip${NC}"
    log "════════════════════════════════════════════════════════════════"
    
    # Erreichbarkeit prüfen
    if ! ping -c 1 -W 2 "$ip" &>/dev/null; then
        log_error "Node $ip nicht erreichbar, überspringe..."
        return 1
    fi
    
    local hw_type=$(detect_hardware_type "$ip")
    log_info "Hardware-Typ: $hw_type"
    
    # Hardware-spezifische Optimierungen
    case "$hw_type" in
        raspberry-pi5)
            optimize_raspberry_pi5 "$ip"
            ;;
        amd-gpu-workstation)
            optimize_amd_gpu_workstation "$ip"
            ;;
        jetson-orin-nano)
            optimize_jetson "$ip"
            ;;
        x86-desktop)
            optimize_x86_desktop "$ip"
            ;;
        x86-laptop)
            optimize_x86_laptop "$ip"
            ;;
        *)
            log_warning "Unbekannter Hardware-Typ: $hw_type"
            ;;
    esac
    
    # Allgemeine Optimierungen
    apply_general_optimizations "$ip" "$hw_type"
    
    log_success "Node $ip optimiert!"
}

main() {
    log ""
    log "╔════════════════════════════════════════════════════════════════╗"
    log "║    Fluxibri OS Optimization Applicator                        ║"
    log "║    Wendet SOTA Best Practices automatisch an                  ║"
    log "╚════════════════════════════════════════════════════════════════╝"
    log ""
    
    if [ "$DRY_RUN" -eq 1 ]; then
        log_warning "DRY-RUN Mode aktiviert - keine Änderungen werden vorgenommen!"
        log ""
    fi
    
    log_info "Log-Datei: $LOG_FILE"
    log_info "Backup-Verzeichnis: $BACKUP_DIR"
    log ""
    
    # Bestätigung einholen (außer Dry-Run)
    if [ "$DRY_RUN" -eq 0 ]; then
        read -p "WARNUNG: Dieses Skript ändert System-Konfigurationen! Fortfahren? [y/N] " -n 1 -r
        echo
        if [[ ! $REPLY =~ ^[Yy]$ ]]; then
            log_warning "Abgebrochen."
            exit 0
        fi
    fi
    
    # Alle Nodes optimieren
    for ip in "${!NODES[@]}"; do
        optimize_node "$ip" || true
    done
    
    log ""
    log "╔════════════════════════════════════════════════════════════════╗"
    log "║    Zusammenfassung                                             ║"
    log "╚════════════════════════════════════════════════════════════════╝"
    log ""
    log_success "OS Optimierungen auf allen Nodes angewendet!"
    log ""
    log_warning "WICHTIG: Mehrere Nodes benötigen einen REBOOT für volle Wirksamkeit:"
    log "  - Raspberry Pi 5 (192.168.1.12, 192.168.1.17): config.txt Änderungen"
    log "  - AMD/x86 Nodes: GRUB Kernel-Parameter Änderungen"
    log ""
    log_info "Backups wurden gespeichert in: $BACKUP_DIR"
    log_info "Detaillierte Logs: $LOG_FILE"
    log ""
    log_info "Um alle Nodes mit KORREKTEN Usernames neu zu starten:"
    log ""
    log "  # Manuell (node-spezifische Usernames):"
    for ip in "${!NODES[@]}"; do
        local user=$(echo "${NODES[$ip]}" | cut -d: -f2)
        local hostname=$(echo "${NODES[$ip]}" | cut -d: -f1)
        log "  ssh ${user}@${ip} 'sudo reboot'  # $hostname"
    done
    log ""
    log "  # ODER: Automatisch mit diesem Skript:"
    log "  $0 --reboot-all"
    log ""
}

# Zeige Usage
if [[ "${1:-}" == "--help" ]] || [[ "${1:-}" == "-h" ]]; then
    echo "Usage: $0 [OPTIONS]"
    echo ""
    echo "Optionen:"
    echo "  --dry-run       Simuliere Änderungen ohne sie tatsächlich anzuwenden"
    echo "  --reboot-all    Reboote alle Nodes mit korrekten Usernames"
    echo "  -h, --help      Zeige diese Hilfe"
    echo ""
    exit 0
fi

if [[ "${1:-}" == "--dry-run" ]]; then
    DRY_RUN=1
    main "$@"
elif [[ "${1:-}" == "--reboot-all" ]]; then
    reboot_all_nodes
else
    main "$@"
fi
