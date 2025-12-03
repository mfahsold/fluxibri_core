#!/usr/bin/env bash
set -euo pipefail

# Switch K3s from server mode to agent mode
# Use this when you want to connect to a remote K3s cluster

# DNS-first pattern: Use K3S_CONTROL_PLANE_IP from .env if available
# Fallback to hardcoded IP only if .env not sourced
if [ -f "$(dirname "$0")/../../.env" ]; then
    source "$(dirname "$0")/../../.env" 2>/dev/null || true
fi

REMOTE_SERVER="${1:-${K3S_CONTROL_PLANE_IP:-192.168.1.12}:${K3S_CONTROL_PLANE_PORT:-6443}}"

echo "🔄 Switching K3s from server mode to agent mode..."
echo "   Remote server: ${REMOTE_SERVER}"
echo ""

# Stop K3s server if running
if systemctl is-active --quiet k3s; then
    echo "Stopping K3s server..."
    sudo systemctl stop k3s
    sudo systemctl disable k3s
    echo "✅ K3s server stopped"
fi

# Check if K3s agent is already running
if systemctl is-active --quiet k3s-agent; then
    echo "✅ K3s agent is already running"
    echo ""
    echo "Current configuration:"
    grep "server:" ~/.kube/config 2>/dev/null || echo "  (kubeconfig not found)"
    exit 0
fi

# Uninstall K3s server
if [ -f /usr/local/bin/k3s-uninstall.sh ]; then
    echo "Uninstalling K3s server..."
    sudo /usr/local/bin/k3s-uninstall.sh
    echo "✅ K3s server uninstalled"
fi

# Get K3s token from remote server (requires SSH access)
echo ""
echo "To connect as agent, you need the K3s token from the remote server."
echo "Options:"
echo "  1. Run on remote server: sudo cat /var/lib/rancher/k3s/server/node-token"
echo "  2. Or press Enter to skip agent installation (just stop server)"
echo ""
read -p "Enter K3s token (or press Enter to skip): " K3S_TOKEN

if [ -n "$K3S_TOKEN" ]; then
    # Install K3s agent
    echo ""
    echo "Installing K3s agent..."
    curl -sfL https://get.k3s.io | K3S_URL="https://${REMOTE_SERVER}" K3S_TOKEN="$K3S_TOKEN" sudo sh -

    echo ""
    echo "Waiting for K3s agent to start..."
    sleep 5

    echo "✅ K3s agent installed and connected to ${REMOTE_SERVER}"
else
    echo ""
    echo "⚠️  K3s server stopped but agent not installed"
    echo "    To install agent later, run:"
    echo "    curl -sfL https://get.k3s.io | K3S_URL=https://${REMOTE_SERVER} K3S_TOKEN=<token> sudo sh -"
fi

# Restore kubeconfig to point to remote server
echo ""
echo "Restoring kubeconfig to point to remote server..."
mkdir -p ~/.kube

cat > ~/.kube/config <<EOF
apiVersion: v1
clusters:
- cluster:
    insecure-skip-tls-verify: true
    server: https://${REMOTE_SERVER}
  name: k3s-remote
contexts:
- context:
    cluster: k3s-remote
    user: k3s-remote
  name: k3s-remote
current-context: k3s-remote
kind: Config
preferences: {}
users:
- name: k3s-remote
  user:
    client-certificate-data: |
      # Add your client cert here if using mTLS
    client-key-data: |
      # Add your client key here if using mTLS
EOF

chmod 600 ~/.kube/config

echo "✅ Kubeconfig updated to point to ${REMOTE_SERVER}"
echo ""
echo "Testing connection to remote server..."
timeout 5 kubectl get nodes 2>&1 || {
    echo "⚠️  Cannot connect to remote server (is it reachable?)"
    echo "    Check: ping ${REMOTE_SERVER%%:*}"
}

echo ""
echo "Current mode: AGENT (connected to ${REMOTE_SERVER})"
echo ""
echo "To switch back to server mode, run:"
echo "  ./scripts/k3s/switch_to_server_mode.sh"
