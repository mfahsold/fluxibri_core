#!/usr/bin/env bash
set -euo pipefail

# Install k3s (server) on this node if not present.
if command -v k3s >/dev/null 2>&1; then
  echo "k3s already installed"
  exit 0
fi

if [[ $EUID -ne 0 ]]; then
  echo "sudo required to install k3s"
  exec sudo bash "$0" "$@"
fi

echo "Installing k3s (server)…"
curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="server" sh -
echo "k3s installed. Kubeconfig: /etc/rancher/k3s/k3s.yaml"

