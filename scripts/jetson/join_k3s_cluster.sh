#!/bin/bash
# Join Jetson Orin Nano to K3s Cluster
# Run this script ON the Jetson: ssh codeaijetson@192.168.1.155
# Then: bash /tmp/join_k3s_cluster.sh

set -e

echo "=== Joining Jetson Orin Nano to K3s Cluster ==="
echo "Master Node: 192.168.1.13:6443"

# Install K3s agent
curl -sfL https://get.k3s.io | \
  K3S_URL=https://192.168.1.13:6443 \
  K3S_TOKEN="K103907265a2a49343e08f40293e49cc59b051967530824c85e1fde397002100a4c::server:964424c81f0d81db2e33100f0c4d288c" \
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
