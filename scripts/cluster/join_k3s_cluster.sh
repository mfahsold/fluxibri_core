#!/bin/bash
set -e
#
# Idempotent script to join a k3s cluster as an agent.
# It ensures a clean state by uninstalling any previous agent installations
# before attempting to join.
#
# This script must be run with sudo or as root.
#
# Usage:
# sudo ./join_k3s_cluster.sh <K3S_URL> <K3S_TOKEN>
#
# Example:
# sudo ./join_k3s_cluster.sh https://192.168.1.12:6443 "K10...abc"
#

# --- Configuration ---
K3S_URL="${1}"
K3S_TOKEN="${2}"

# --- Pre-flight checks ---
if [ -z "$K3S_URL" ] || [ -z "$K3S_TOKEN" ]; then
    echo "Error: K3s URL and Token must be provided as arguments." >&2
    echo "Usage: $0 <K3S_URL> <K3S_TOKEN>" >&2
    exit 1
fi

if [ "$(id -u)" -ne 0 ]; then
  echo "Error: This script must be run as root or with sudo." >&2
  exit 1
fi

echo "--- Preparing to join k3s cluster at ${K3S_URL} ---"

# --- Idempotency: Cleanup previous installations ---
echo "[1/3] Checking for and cleaning up previous k3s agent installations..."

# Stop and disable the service if it exists
if systemctl list-units --type=service | grep -q 'k3s-agent.service'; then
    echo "  -> Found existing k3s-agent service. Stopping and disabling..."
    systemctl stop k3s-agent.service || true
    systemctl disable k3s-agent.service || true
    systemctl daemon-reload
fi

# Run the official uninstaller if it exists
if [ -f /usr/local/bin/k3s-agent-uninstall.sh ]; then
    echo "  -> Running official k3s-agent-uninstall.sh script..."
    /usr/local/bin/k3s-agent-uninstall.sh > /dev/null 2>&1 || true
fi

# Forcefully remove the data directory to solve token conflicts
if [ -d /var/lib/rancher/k3s ]; then
    echo "  -> Removing data directory /var/lib/rancher/k3s to ensure a clean join..."
    rm -rf /var/lib/rancher/k3s
fi

# Remove any lingering service files that the uninstaller might miss
rm -f /etc/systemd/system/k3s-agent.service
rm -f /etc/systemd/system/k3s-agent.service.env

echo "[2/3] Cleanup complete. Attempting to join the cluster..."

# --- Join the cluster ---
# The INSTALL_K3S_EXEC variable is used to pass arguments to the k3s agent
export INSTALL_K3S_EXEC="agent"
curl -sfL https://get.k3s.io | K3S_URL="${K3S_URL}" K3S_TOKEN="${K3S_TOKEN}" sh -

echo "[3/3] K3s agent installation script finished."
echo "--- Verifying agent status ---"

# --- Verification ---
# Give the agent a moment to start up
sleep 10
systemctl status k3s-agent.service

echo "---"
echo "✅ Script finished. Please check the status output above."
echo "If the agent is 'active (running)', the node has successfully joined the cluster."
echo "If it failed, please check the logs with 'journalctl -xeu k3s-agent.service'."
