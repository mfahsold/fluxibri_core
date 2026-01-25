#!/usr/bin/env bash
# Robustness Watchdog for Fluxibri Nodes
# Targets: Fallback to local services when Control Plane is offline.

set -euo pipefail

# Control Plane IP Configuration
# <CONTROL_PLANE_IP> - Replace with your control plane node IP (e.g., <CONTROL_PLANE_IP>)
# Set via environment variable or replace the placeholder below
MASTER_IP="${CONTROL_PLANE_IP:-<CONTROL_PLANE_IP>}"
NODES_IP_FILE="/etc/fluxibri/cluster_ips.conf"
HOSTS_FILE="/etc/hosts"
TAG="[FLUXIBRI-WATCHDOG]"

# Ensure config dir exists
mkdir -p /etc/fluxibri

# Seed cluster IPs from CLUSTER_STATE if missing
if [[ ! -f "$NODES_IP_FILE" ]]; then
  echo "MASTER=$MASTER_IP" > "$NODES_IP_FILE"
  # Registry typically runs on control plane or dedicated node
  echo "REGISTRY=${REGISTRY_IP:-$MASTER_IP}" >> "$NODES_IP_FILE"
fi

check_master() {
  ping -c 1 -W 2 "$MASTER_IP" > /dev/null 2>&1
}

apply_offline_mode() {
  echo "$TAG Control Plane $MASTER_IP is OFFLINE. Patching $HOSTS_FILE..."
  
  # Remove existing blocks
  sed -i '/# BEGIN FLUXIBRI OFFLINE/,/# END FLUXIBRI OFFLINE/d' "$HOSTS_FILE"
  
  cat >> "$HOSTS_FILE" <<EOF
# BEGIN FLUXIBRI OFFLINE
127.0.0.1 api.fluxibri.lan
127.0.0.1 registry.registry.svc.cluster.local
# Fallback for local inference if running locally
127.0.0.1 exo-api.fluxibri.lan
# END FLUXIBRI OFFLINE
EOF
  
  # Optionally stop k3s-agent if it's spamming too hard
  # systemctl stop k3s-agent
}

apply_online_mode() {
  if grep -q "# BEGIN FLUXIBRI OFFLINE" "$HOSTS_FILE"; then
    echo "$TAG Control Plane $MASTER_IP is ONLINE. Restoring $HOSTS_FILE..."
    sed -i '/# BEGIN FLUXIBRI OFFLINE/,/# END FLUXIBRI OFFLINE/d' "$HOSTS_FILE"
    # systemctl start k3s-agent
  fi
}

# Real-time loop (designed for systemd)
while true; do
  if check_master; then
    apply_online_mode
  else
    # Double check
    sleep 2
    if ! check_master; then
      apply_offline_mode
    fi
  fi
  sleep 30
done
