#!/bin/bash
set -e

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

# Function to configure a single node
configure_node() {
    local IP=$1
    local USER=$2
    local HOST=$3

    log_info "Configuring power settings for $HOST ($IP)..."

    # 1. Disable Systemd Sleep Targets
    log_info "  - Disabling systemd sleep targets..."
    ssh -t "$USER@$IP" "sudo systemctl mask sleep.target suspend.target hibernate.target hybrid-sleep.target" 2>/dev/null || log_warn "    Failed to mask sleep targets on $HOST"

    # 2. Configure logind.conf (HandleLidSwitch=ignore, IdleAction=ignore)
    log_info "  - Configuring logind.conf..."
    ssh -t "$USER@$IP" "sudo sed -i 's/^#*HandleLidSwitch=.*/HandleLidSwitch=ignore/' /etc/systemd/logind.conf && \
                        sudo sed -i 's/^#*IdleAction=.*/IdleAction=ignore/' /etc/systemd/logind.conf && \
                        sudo systemctl restart systemd-logind" 2>/dev/null || log_warn "    Failed to update logind.conf on $HOST"

    # 3. Disable GNOME Power Settings (if applicable)
    log_info "  - Checking for GNOME settings..."
    ssh -t "$USER@$IP" "if command -v gsettings >/dev/null; then \
                        export DISPLAY=:0; \
                        gsettings set org.gnome.settings-daemon.plugins.power sleep-inactive-ac-timeout 0 2>/dev/null; \
                        gsettings set org.gnome.settings-daemon.plugins.power sleep-inactive-battery-timeout 0 2>/dev/null; \
                        echo '    GNOME power settings updated.'; \
                        else echo '    GNOME not found, skipping.'; fi" 2>/dev/null

    # 4. Enable Wake-on-LAN (WoL)
    log_info "  - Enabling Wake-on-LAN..."
    # Find primary interface
    IFACE=$(ssh "$USER@$IP" "ip -o -4 route show to default | awk '{print \$5}' | head -n1")
    if [ -z "$IFACE" ]; then
        log_warn "    Could not determine primary interface for $HOST"
    else
        log_info "    Primary interface: $IFACE"
        
        # Check for WoL support (look for 'g' in Supports Wake-on)
        # We run grep remotely to handle the output there
        if ssh -t "$USER@$IP" "sudo ethtool $IFACE 2>/dev/null | grep -q 'Supports Wake-on:.*g'" 2>/dev/null; then
            log_info "    Interface $IFACE supports Wake-on-LAN."
            
            # Enable WoL immediately
            ssh -t "$USER@$IP" "sudo ethtool -s $IFACE wol g" 2>/dev/null || log_warn "    Failed to enable WoL on $IFACE"

            # Persist WoL via systemd service
            log_info "    Creating persistent WoL service..."
            ssh -t "$USER@$IP" "cat <<SERVICE | sudo tee /etc/systemd/system/wol@.service >/dev/null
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
            ssh -t "$USER@$IP" "sudo systemctl enable wol@$IFACE && sudo systemctl start wol@$IFACE" 2>/dev/null || log_warn "    Failed to enable persistent WoL service"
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
