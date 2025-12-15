#!/bin/bash
set -euo pipefail

# Configuration
INVENTORY_FILE="$(dirname "$0")/inventory.csv"

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

log_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_err() { echo -e "${RED}[ERROR]${NC} $1"; }

if [ ! -f "$INVENTORY_FILE" ]; then
    log_err "Inventory file not found at $INVENTORY_FILE"
    exit 1
fi

# Ensure tools needed for wake-on-lan are present.
ensure_packages() {
    local IP=$1
    local USER=$2
    local HOST=$3

    log_info "  - Installing required packages (wakeonlan, ethtool)..."
    # NOTE: keep this best-effort; some nodes may not have apt (or may be offline).
    ssh -n -o BatchMode=yes -o ConnectTimeout=10 "$USER@$IP" \
        "if command -v apt-get >/dev/null 2>&1; then \
            sudo -n apt-get update -qq && \
            sudo -n env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq wakeonlan ethtool; \
         else \
            echo 'apt-get not found'; \
         fi" 2>/dev/null || log_warn "    Failed to install packages on $HOST (maybe no sudo -n or no apt?)"
}

# Function to configure a single node
configure_node() {
    local IP=$1
    local USER=$2
    local HOST=$3

    log_info "Configuring power settings for $HOST ($IP)..."

    ensure_packages "$IP" "$USER" "$HOST"

    # 1. Disable Systemd Sleep Targets
    log_info "  - Disabling systemd sleep targets..."
    ssh -n -o BatchMode=yes -o ConnectTimeout=10 "$USER@$IP" \
        "sudo -n systemctl mask sleep.target suspend.target hibernate.target hybrid-sleep.target" \
        2>/dev/null || log_warn "    Failed to mask sleep targets on $HOST"

    # 2. Configure logind.conf (HandleLidSwitch=ignore, IdleAction=ignore)
    log_info "  - Configuring logind.conf..."
    ssh -n -o BatchMode=yes -o ConnectTimeout=10 "$USER@$IP" \
        "sudo -n sed -i 's/^#*HandleLidSwitch=.*/HandleLidSwitch=ignore/' /etc/systemd/logind.conf && \
         sudo -n sed -i 's/^#*IdleAction=.*/IdleAction=ignore/' /etc/systemd/logind.conf && \
         sudo -n systemctl restart systemd-logind" \
        2>/dev/null || log_warn "    Failed to update logind.conf on $HOST"

    # 3. Disable GNOME Power Settings (if applicable)
    log_info "  - Checking for GNOME settings..."
    ssh -n -o BatchMode=yes -o ConnectTimeout=10 "$USER@$IP" \
        "if command -v gsettings >/dev/null 2>&1; then \
            export DISPLAY=:0; \
            gsettings set org.gnome.settings-daemon.plugins.power sleep-inactive-ac-timeout 0 2>/dev/null || true; \
            gsettings set org.gnome.settings-daemon.plugins.power sleep-inactive-battery-timeout 0 2>/dev/null || true; \
            echo '    GNOME power settings updated.'; \
         else \
            echo '    GNOME not found, skipping.'; \
         fi" 2>/dev/null || true

    # 4. Enable Wake-on-LAN (WoL)
    log_info "  - Enabling Wake-on-LAN..."
    # Prefer physical Ethernet interfaces (en*/eth*), even if WiFi is the default route.
    IFACE=$(ssh -n -o BatchMode=yes -o ConnectTimeout=10 "$USER@$IP" \
        "ls -1 /sys/class/net 2>/dev/null | grep -Ei '^(en|eth)' | head -n1 || true")
    if [ -z "$IFACE" ]; then
        # Fallback: use default-route interface if it exists.
        IFACE=$(ssh -n -o BatchMode=yes -o ConnectTimeout=10 "$USER@$IP" \
            "ip -o -4 route show to default 2>/dev/null | awk '{print \$5}' | head -n1 || true")
    fi

    if [ -z "$IFACE" ]; then
        log_warn "    Could not determine a network interface for $HOST"
    else
        log_info "    Primary interface: $IFACE"
        
        # Check for WoL support (look for 'g' in Supports Wake-on)
        # We run grep remotely to handle the output there
        if ssh -n -o BatchMode=yes -o ConnectTimeout=10 "$USER@$IP" \
            "sudo -n ethtool $IFACE 2>/dev/null | grep -q 'Supports Wake-on:.*g'" \
            2>/dev/null; then
            log_info "    Interface $IFACE supports Wake-on-LAN."
            
            # Enable WoL immediately
            ssh -n -o BatchMode=yes -o ConnectTimeout=10 "$USER@$IP" \
                "sudo -n ethtool -s $IFACE wol g" \
                2>/dev/null || log_warn "    Failed to enable WoL on $IFACE"

            # Persist WoL via systemd service
            log_info "    Creating persistent WoL service..."
            ssh -n -o BatchMode=yes -o ConnectTimeout=10 "$USER@$IP" \
                "cat <<SERVICE | sudo -n tee /etc/systemd/system/wol@.service >/dev/null
[Unit]
Description=Wake-on-LAN for %i
Requires=network.target
After=network.target

[Service]
ExecStart=/sbin/ethtool -s %i wol g
Type=oneshot

[Install]
WantedBy=multi-user.target
SERVICE
"

            ssh -n -o BatchMode=yes -o ConnectTimeout=10 "$USER@$IP" \
                "sudo -n systemctl daemon-reload && sudo -n systemctl enable wol@$IFACE && sudo -n systemctl start wol@$IFACE" \
                2>/dev/null || log_warn "    Failed to enable persistent WoL service"

            MAC=$(ssh -n -o BatchMode=yes -o ConnectTimeout=10 "$USER@$IP" "cat /sys/class/net/$IFACE/address 2>/dev/null || true" 2>/dev/null || true)
            if [ -n "${MAC:-}" ]; then
                log_info "    WoL MAC for $HOST ($IFACE): $MAC"
            fi
        else
            log_warn "    Interface $IFACE does not support Wake-on-LAN (likely WiFi or virtual)."
        fi
    fi
    
    log_info "Configuration complete for $HOST"
}

# Process all nodes (Master + Workers)
# We skip the header line if it exists (starts with ip)
while IFS=',' read -r IP USER ROLE HOST LABELS <&3; do
    # Skip header
    [[ "$IP" == "ip" ]] && continue
    # Skip commented lines
    [[ "$IP" =~ ^#.* ]] && continue
    
    # Check connectivity first
    if ! ssh -n -o BatchMode=yes -o ConnectTimeout=5 "$USER@$IP" "exit" 2>/dev/null; then
        log_warn "Cannot connect to $HOST ($IP). Skipping."
        continue
    fi

    configure_node "$IP" "$USER" "$HOST"
done 3< "$INVENTORY_FILE"

log_info "All reachable nodes configured."
