#!/usr/bin/env bash
# Minimal NetworkManager profile setup for known networks.
# Usage: sudo ./network_profiles.sh /path/to/profiles.env
set -euo pipefail
PROFILE_FILE=${1:-$HOME/.config/fluxibri/network_profiles.env}
if [[ ! -f "$PROFILE_FILE" ]]; then
  cat > "$PROFILE_FILE" <<'EOF'
# Example network profile variables
# Format: NAME|SSID|PRIORITY|DNS1|DNS2
# e.g. HOME|MyHomeSSID|1|8.8.8.8|1.1.1.1
HOME|MyHomeSSID|1|8.8.8.8|1.1.1.1
HOTSPOT|MyHotspotSSID|5|8.8.8.8|1.1.1.1
EOF
  echo "Created example $PROFILE_FILE - edit with your SSIDs and run again as root." >&2
  exit 1
fi
while IFS='|' read -r NAME SSID PRIORITY DNS1 DNS2; do
  # Skip comments/empty
  [[ "$NAME" =~ ^# ]] && continue
  [[ -z "$NAME" ]] && continue
  CONN_NAME="fluxibri-$NAME"
  echo "Configuring NM connection $CONN_NAME (SSID=$SSID)"
  # Create or modify
  if nmcli -t -f NAME connection show | grep -qx "$CONN_NAME"; then
    nmcli connection modify "$CONN_NAME" 802-11-wireless.ssid "$SSID" ipv4.dns "$DNS1 $DNS2" connection.autoconnect yes
  else
    nmcli connection add type wifi ifname '*' con-name "$CONN_NAME" ssid "$SSID" -- wifi-sec.key-mgmt wpa-psk
    nmcli connection modify "$CONN_NAME" connection.autoconnect yes ipv4.dns "$DNS1 $DNS2" connection.priority "$PRIORITY"
  fi
done < "$PROFILE_FILE"
# Ensure NetworkManager has high priority for managed devices
nmcli networking on
echo "Done. Use 'nmcli connection show' to verify."
