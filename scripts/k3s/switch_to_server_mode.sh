#!/usr/bin/env bash
set -euo pipefail

# Switch K3s from agent mode to server mode
# This is needed when the laptop should act as a K3s server instead of agent

echo "🔄 Switching K3s from agent mode to server mode..."
echo ""

# Stop K3s agent if running
if systemctl is-active --quiet k3s-agent; then
    echo "Stopping K3s agent..."
    sudo systemctl stop k3s-agent
    sudo systemctl disable k3s-agent
    echo "✅ K3s agent stopped"
fi

# Check if K3s server is already running
if systemctl is-active --quiet k3s; then
    echo "✅ K3s server is already running"
    echo ""
    echo "Testing connection..."
    sudo kubectl get nodes
    exit 0
fi

# Uninstall K3s agent
if [ -f /usr/local/bin/k3s-agent-uninstall.sh ]; then
    echo "Uninstalling K3s agent..."
    sudo /usr/local/bin/k3s-agent-uninstall.sh
    echo "✅ K3s agent uninstalled"
fi

# Install K3s server
echo ""
echo "Installing K3s server..."
curl -sfL https://get.k3s.io | sudo sh -s - server

echo ""
echo "Waiting for K3s server to start..."
sleep 5

# Copy kubeconfig to user directory
echo "Setting up kubeconfig..."
mkdir -p ~/.kube
sudo cp /etc/rancher/k3s/k3s.yaml ~/.kube/config
sudo chown $USER:$USER ~/.kube/config
chmod 600 ~/.kube/config

# Update server address to localhost (since this is local)
sed -i 's|server: https://127.0.0.1:6443|server: https://127.0.0.1:6443|g' ~/.kube/config

echo ""
echo "✅ K3s server installed and configured!"
echo ""
echo "Testing connection..."
kubectl get nodes

echo ""
echo "Next steps:"
echo "  1. Verify cluster: kubectl get pods -A"
echo "  2. Install Tekton: ./scripts/k3s/install_tekton.sh"
