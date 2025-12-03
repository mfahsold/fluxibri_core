#!/bin/bash
# Join Jetson Orin Nano to K3s Cluster
# Run this script ON the Jetson: ssh codeaijetson@192.168.1.155
# Then: bash /tmp/join_k3s_cluster.sh

set -e

# DNS-first pattern: Use K3S_CONTROL_PLANE_IP from environment
# Expected to be set when script is copied/executed on target node
K3S_CONTROL_PLANE_IP="${K3S_CONTROL_PLANE_IP:-192.168.1.12}"
K3S_CONTROL_PLANE_PORT="${K3S_CONTROL_PLANE_PORT:-6443}"
K3S_TOKEN="${K3S_TOKEN:-}"

echo "=== Joining Jetson Orin Nano to K3s Cluster ==="
echo "Master Node: ${K3S_CONTROL_PLANE_IP}:${K3S_CONTROL_PLANE_PORT}"

if [ -z "$K3S_TOKEN" ]; then
  echo "ERROR: K3S_TOKEN environment variable not set"
  echo "Get token from control plane: sudo cat /var/lib/rancher/k3s/server/node-token"
  echo "Then run: K3S_TOKEN=<token> K3S_CONTROL_PLANE_IP=${K3S_CONTROL_PLANE_IP} bash $0"
  exit 1
fi

# Install K3s agent
curl -sfL https://get.k3s.io | \
  K3S_URL=https://${K3S_CONTROL_PLANE_IP}:${K3S_CONTROL_PLANE_PORT} \
  K3S_TOKEN="$K3S_TOKEN" \
  sh -

echo ""
echo "=== Waiting for K3s agent to start ==="
sleep 10

echo ""
echo "=== Checking K3s agent status ==="
sudo systemctl status k3s-agent --no-pager || true

echo ""
echo "=== Labeling node for edge workloads ==="
echo "Run this from control node:"
echo "kubectl label node codeaijetson-desktop node.fluxibri.dev/type=edge"
echo "kubectl label node codeaijetson-desktop nvidia.com/gpu=tegra"

echo ""
echo "✅ Jetson should now appear in: kubectl get nodes"
