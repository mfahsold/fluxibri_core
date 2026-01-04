#!/bin/bash
#
# Setzt CPU Governors persistent via systemd service
# Behebt Problem: CPU Governors wurden nach Reboot zurückgesetzt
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
NC='\033[0m'

# Node-Konfiguration
declare -A NODES=(
    ["192.168.1.12"]="raspillm8850:codeai:raspberry-pi5:control-plane:performance"
    ["192.168.1.16"]="codeai-fluxibriserver:codeai:amd-gpu-workstation:worker:performance"
    ["192.168.1.15"]="codeaijetson-desktop:codeaijetson:jetson-orin-nano:worker:performance"
    ["192.168.1.37"]="codeai-worker-amd64:codeai:x86-desktop:worker:performance"
    ["192.168.1.157"]="codeai-esprimo-q958:codeai:x86-desktop:worker:performance"
    ["192.168.1.237"]="codeai-thinkpad-t14s-gen-6:codeai:x86-laptop:worker:schedutil"
    ["192.168.1.17"]="pi-worker-1:codeai:raspberry-pi5:worker:performance"
)

log_info() {
    echo -e "${BLUE}[INFO]${NC} ${1}"
}

log_success() {
    echo -e "${GREEN}[✓]${NC} ${1}"
}

log_warning() {
    echo -e "${YELLOW}[⚠]${NC} ${1}"
}

log_error() {
    echo -e "${RED}[✗]${NC} ${1}"
}

# SSH Helper
ssh_exec() {
    local ip=$1
    local user=$(echo "${NODES[$ip]}" | cut -d: -f2)
    shift
    local cmd="$@"
    
    ssh -o StrictHostKeyChecking=no -o ConnectTimeout=10 "${user}@${ip}" "$cmd" 2>/dev/null
}

# Erstelle systemd service für CPU Governor
create_cpu_governor_service() {
    local ip=$1
    local governor=$2
    
    local user=$(echo "${NODES[$ip]}" | cut -d: -f2)
    
    log_info "Erstelle systemd service für CPU Governor auf $ip ($governor)..."
    
    # Erstelle service file
    local service_content='[Unit]
Description=Set CPU Governor to '"$governor"'
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
ExecStart=/bin/bash -c '"'"'for cpu in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do echo '"$governor"' > $cpu 2>/dev/null; done'"'"'
RemainAfterExit=yes
StandardOutput=journal

[Install]
WantedBy=multi-user.target'
    
    # Schreibe service file
    ssh_exec "$ip" "cat > /tmp/cpu-governor.service << 'SERVICEOF'
$service_content
SERVICEOF"
    
    # Installiere service
    ssh_exec "$ip" "sudo mv /tmp/cpu-governor.service /etc/systemd/system/"
    ssh_exec "$ip" "sudo systemctl daemon-reload"
    ssh_exec "$ip" "sudo systemctl enable cpu-governor.service"
    ssh_exec "$ip" "sudo systemctl start cpu-governor.service"
    
    # Verifiziere
    local result=$(ssh_exec "$ip" "cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null")
    if [ "$result" = "$governor" ]; then
        log_success "CPU Governor auf $ip gesetzt: $governor"
    else
        log_warning "Verifizierung fehlgeschlagen auf $ip (aktuell: $result)"
    fi
}

main() {
    echo ""
    echo "╔════════════════════════════════════════════════════════════════╗"
    echo "║    Setze CPU Governors persistent via systemd                 ║"
    echo "╚════════════════════════════════════════════════════════════════╝"
    echo ""
    
    # Alle Nodes konfigurieren
    for ip in "${!NODES[@]}"; do
        local governor=$(echo "${NODES[$ip]}" | cut -d: -f5)
        create_cpu_governor_service "$ip" "$governor"
    done
    
    echo ""
    echo "╔════════════════════════════════════════════════════════════════╗"
    echo "║    CPU Governors konfiguriert                                  ║"
    echo "╚════════════════════════════════════════════════════════════════╝"
    echo ""
    log_success "Alle CPU Governors sind jetzt persistent!"
    echo ""
    log_info "Systemd services sind konfiguriert und aktiv."
    log_info "Sie überleben Reboots automatisch."
    echo ""
    
    # Zeige aktuellen Status
    echo "Aktueller Status:"
    echo "────────────────────────────────────────────────────────────────"
    for ip in 192.168.1.{12,16,15,37,157,237,17}; do
        gov=$(ssh -o ConnectTimeout=5 -o BatchMode=yes codeai@$ip 'cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null' 2>/dev/null || echo "ERROR")
        if [ "$gov" = "ERROR" ]; then
            gov=$(ssh -o ConnectTimeout=5 -o BatchMode=yes codeaijetson@$ip 'cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null' 2>/dev/null || echo "N/A")
        fi
        printf "  192.168.1.%-3s: %-15s\n" "$(echo $ip | cut -d. -f4)" "$gov"
    done
    echo ""
}

main "$@"
