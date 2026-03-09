#!/usr/bin/env bash
# Robustness Watchdog for Fluxibri Nodes (2026 Edition)
# Targets: Fallback to local services when Control Plane is offline.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
CONFIG_GLOBAL_LIB="$REPO_ROOT/ops/lib/config_global.sh"

if [[ -f "$CONFIG_GLOBAL_LIB" ]]; then
    # shellcheck source=/dev/null
    source "$CONFIG_GLOBAL_LIB"
    eval "$(config_global_export 2>/dev/null || true)"
fi

MASTER_IP="${CONTROL_PLANE_HOST:-${REGISTRY_EXTERNAL_IP:-}}"
API_HOSTNAME="${HOSTNAME_API:-api.fluxibri.lan}"
LLAMA_HOSTNAME="${HOSTNAME_LLAMA_BOX:-llama-box.fluxibri.lan}"

if [[ -z "$MASTER_IP" ]]; then
    echo "[FLUXIBRI-WATCHDOG] Unable to determine control plane IP from config-global.yaml" >&2
    exit 1
fi

NODES_IP_FILE="/etc/fluxibri/cluster_ips.conf"
HOSTS_FILE="/etc/hosts"
TAG="[FLUXIBRI-WATCHDOG]"

# Ensure config dir exists
mkdir -p /etc/fluxibri

# Seed cluster IPs from CLUSTER_STATE if missing
if [[ ! -f "$NODES_IP_FILE" ]]; then
  echo "MASTER=$MASTER_IP" > "$NODES_IP_FILE"
  echo "REGISTRY=$MASTER_IP" >> "$NODES_IP_FILE"
fi

check_master() {
  ping -c 1 -W 2 "$MASTER_IP" > /dev/null 2>&1
}

apply_offline_mode() {
  if ! grep -q "# BEGIN FLUXIBRI OFFLINE" "$HOSTS_FILE"; then
    echo "$TAG Control Plane $MASTER_IP is OFFLINE. Patching $HOSTS_FILE..."

    # Remove existing blocks if any (cleanup)
    sed -i '/# BEGIN FLUXIBRI OFFLINE/,/# END FLUXIBRI OFFLINE/d' "$HOSTS_FILE"

    cat >> "$HOSTS_FILE" <<EOF
# BEGIN FLUXIBRI OFFLINE
127.0.0.1 ${API_HOSTNAME}
127.0.0.1 registry.registry.svc.cluster.local
# Fallback for local inference
127.0.0.1 llama-box-api.llama-box-system.svc.cluster.local
127.0.0.1 ${LLAMA_HOSTNAME}
# END FLUXIBRI OFFLINE
EOF
  fi
}

apply_online_mode() {
  if grep -q "# BEGIN FLUXIBRI OFFLINE" "$HOSTS_FILE"; then
    echo "$TAG Control Plane $MASTER_IP is ONLINE. Restoring $HOSTS_FILE..."
    sed -i '/# BEGIN FLUXIBRI OFFLINE/,/# END FLUXIBRI OFFLINE/d' "$HOSTS_FILE"
  fi
}

# Real-time loop (designed for systemd)
while true; do
  if check_master; then
    apply_online_mode
  else
    # Double check after a short wait
    sleep 2
    if ! check_master; then
      apply_offline_mode
    fi
  fi
  sleep 30
done
