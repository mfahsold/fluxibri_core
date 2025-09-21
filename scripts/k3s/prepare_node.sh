#!/usr/bin/env bash
set -euo pipefail

# Prepare a single-node k3s host for Fluxibri: local storage PVCs and registry config.

# Ensure kubectl is available via k3s
if ! command -v kubectl >/dev/null 2>&1; then
  if command -v k3s >/dev/null 2>&1; then
    alias kubectl='k3s kubectl'
  else
    echo "kubectl/k3s not found; install k3s first (scripts/k3s/install_k3s.sh)" >&2
    exit 1
  fi
fi

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/.."

# Create model/log directories on host for convenience
sudo mkdir -p /mnt/fluxibri-models /mnt/fluxibri-logs || true
sudo chown -R "${SUDO_USER:-$USER}:${SUDO_USER:-$USER}" /mnt/fluxibri-models /mnt/fluxibri-logs || true

# Optionally configure local registry mirrors for k3s
if [[ -f "$repo_root/deploy/k3s/registries.yaml" ]]; then
  if [[ -d /etc/rancher/k3s ]]; then
    if ! cmp -s "$repo_root/deploy/k3s/registries.yaml" /etc/rancher/k3s/registries.yaml; then
      echo "Updating /etc/rancher/k3s/registries.yaml"
      sudo cp "$repo_root/deploy/k3s/registries.yaml" /etc/rancher/k3s/registries.yaml
      if command -v systemctl >/dev/null 2>&1; then
        sudo systemctl restart k3s || true
      fi
    else
      echo "k3s registries.yaml already up to date"
    fi
  fi
fi

# Apply local-path PVCs suitable for single-node clusters
kubectl apply -f "$repo_root/deploy/k3s/storage-local.yaml"
echo "Local PVCs applied. Next: build/push images and apply deployments."

