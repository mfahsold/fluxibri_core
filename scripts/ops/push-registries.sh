#!/usr/bin/env bash
set -euo pipefail

# Push the canonical registries.yaml to all cluster nodes and restart k3s services.
# Defaults target the local Fluxibri cluster; override via env vars if needed.

REG_FILE="${REG_FILE:-$(dirname "$0")/../../deploy/k3s/core/system/registries.yaml}"
CONTROL_PLANE_HOSTS=(${CONTROL_PLANE_HOSTS:-"codeai@192.168.1.12"})
WORKER_HOSTS=(${WORKER_HOSTS:-"codeai@192.168.1.16" "codeai@192.168.1.17" "codeai@192.168.1.37" "codeai@192.168.1.157" "codeai@192.168.1.237" "codeai@192.168.1.240"})
JETSON_HOSTS=(${JETSON_HOSTS:-"codeaijetson@192.168.1.15"})

if [[ ! -f "$REG_FILE" ]]; then
  echo "[ERR] registries file not found: $REG_FILE" >&2
  exit 1
fi

sync_host() {
  local host=$1
  local service=$2
  echo "[INFO] Updating $host (service=$service)"
  scp -q "$REG_FILE" "$host:/tmp/registries.yaml"
  ssh -q "$host" "sudo install -D -m 0644 /tmp/registries.yaml /etc/rancher/k3s/registries.yaml && sudo systemctl restart $service"
  
  # Also update Docker daemon.json for buildx, if Docker is installed
  if ssh -q "$host" "command -v docker >/dev/null 2>&1"; then
    ssh -q "$host" "sudo bash -c 'mkdir -p /etc/docker && cat > /etc/docker/daemon.json << EOF
{
  \"insecure-registries\": [
    \"192.168.1.12:5000\",
    \"192.168.1.12:30500\",
    \"192.168.1.16:30500\"
  ]
}
EOF'"
    ssh -q "$host" "sudo systemctl restart docker 2>/dev/null || echo '[WARN] Failed to restart docker on $host'"
  else
    echo "[INFO] Docker not found on $host, skipping daemon.json update"
  fi
}

for host in "${CONTROL_PLANE_HOSTS[@]}"; do
  sync_host "$host" "k3s"
done

for host in "${WORKER_HOSTS[@]}"; do
  sync_host "$host" "k3s-agent"
done

for host in "${JETSON_HOSTS[@]}"; do
  sync_host "$host" "k3s-agent"
done

echo "[OK] registries.yaml pushed and services restarted on all targets"
