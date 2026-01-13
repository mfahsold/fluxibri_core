#!/usr/bin/env bash
set -euo pipefail

# Fluxibri worker rejoin helper
# - Refreshes server CA and K3S_TOKEN
# - Ensures pause binary/symlink and CNI symlink
# - Restarts k3s-agent

if [[ ${EUID:-$(id -u)} -ne 0 ]]; then
  echo "Please run as root (sudo)." >&2
  exit 1
fi

CONTROL_PLANE_IP=${CONTROL_PLANE_IP:-"192.168.1.12"}
K3S_URL=${K3S_URL:-"https://${CONTROL_PLANE_IP}:6443"}
# Retrieve current node token on control-plane and paste here, or export before running
K3S_TOKEN=${K3S_TOKEN:-""}

if [[ -z "$K3S_TOKEN" ]]; then
  echo "K3S_TOKEN is empty. On the control-plane, run: sudo cat /var/lib/rancher/k3s/server/node-token" >&2
  echo "Then export K3S_TOKEN=... and rerun this script." >&2
  exit 2
fi

echo "[worker-rejoin] Using K3S_URL=$K3S_URL"

# 1) Refresh server CA (optional if already up to date)
AGENT_TLS_DIR="/var/lib/rancher/k3s/agent/client-ca"
mkdir -p "$AGENT_TLS_DIR"
echo "[worker-rejoin] Place the control-plane server-ca.crt at $AGENT_TLS_DIR/server-ca.crt if needed."

# 2) Ensure pause binary and symlink
K3S_DATA_PAUSE="/var/lib/rancher/k3s/data/current/bin/pause"
if [[ ! -e "/pause" && -f "$K3S_DATA_PAUSE" ]]; then
  ln -sf "$K3S_DATA_PAUSE" /pause
  echo "[worker-rejoin] Linked /pause -> $K3S_DATA_PAUSE"
fi

# 3) Ensure CNI symlink points to k3s agent dir
K3S_CNI_DIR="/var/lib/rancher/k3s/agent/etc/cni/net.d"
if [[ -d "/etc/cni/net.d" && -z "$(ls -A /etc/cni/net.d 2>/dev/null || true)" ]]; then
  rmdir /etc/cni/net.d || true
fi
if [[ ! -L "/etc/cni/net.d" && -d "$K3S_CNI_DIR" ]]; then
  ln -s "$K3S_CNI_DIR" /etc/cni/net.d
  echo "[worker-rejoin] Linked /etc/cni/net.d -> $K3S_CNI_DIR"
fi

# 4) Configure systemd env and restart k3s-agent
cat >/etc/systemd/system/k3s-agent.service.env <<EOF
K3S_URL=${K3S_URL}
K3S_TOKEN=${K3S_TOKEN}
K3S_KUBELET_ARGS=--pod-infra-container-image=registry.k8s.io/pause:3.9
EOF

systemctl daemon-reload
systemctl restart k3s-agent || true
sleep 3
systemctl status --no-pager k3s-agent || true

echo "[worker-rejoin] Done. On control-plane, run: kubectl get nodes"
