#!/usr/bin/env bash
set -euo pipefail

# Batch rejoin all workers to K3s using the local worker_rejoin.sh script.
# Requirements:
# - SSH access to each node (passwordless or will prompt)
# - sudo on remote hosts
# - kubectl configured locally to verify results (optional)
#
# Usage:
#   bash scripts/ops/batch_rejoin_all.sh
#   CONTROL_PLANE_IP=192.168.1.12 CP_USER=codeai bash scripts/ops/batch_rejoin_all.sh
#
# Optional env vars:
#   CONTROL_PLANE_IP (default: 192.168.1.12)
#   CP_USER          (default: codeai)
#   NODES            (space-separated list like user@ip user@ip ...)

CONTROL_PLANE_IP=${CONTROL_PLANE_IP:-192.168.1.12}
CP_USER=${CP_USER:-codeai}

# Default nodes (user@ip)
NODES_DEFAULT=(
  "codeai@192.168.1.16"   # codeai-fluxibriserver (AMD64)
  "codeai@192.168.1.37"   # codeai-worker-amd64 (AMD64)
  "codeai@192.168.1.157"  # codeai-esprimo-q958 (AMD64)
  "codeai@192.168.1.17"   # pi-worker-1 (ARM64)
  "codeai@192.168.1.237"  # codeai-thinkpad-t14s-gen-6 (ARM64)
  "codeaijetson@192.168.1.15" # codeaijetson-desktop (ARM64 Jetson)
)

read -r -a NODES <<<"${NODES:-${NODES_DEFAULT[*]}}"

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
REPO_ROOT=$(cd "$SCRIPT_DIR/.." && pwd)
REJOIN_SCRIPT="$REPO_ROOT/scripts/ops/worker_rejoin.sh"

if [[ ! -f "$REJOIN_SCRIPT" ]]; then
  echo "ERROR: worker_rejoin.sh not found at $REJOIN_SCRIPT" >&2
  exit 1
fi

echo "[INFO] Fetching node-token from control plane $CP_USER@$CONTROL_PLANE_IP ..."
K3S_TOKEN=$(ssh -o StrictHostKeyChecking=no "$CP_USER@$CONTROL_PLANE_IP" 'sudo cat /var/lib/rancher/k3s/server/node-token')
if [[ -z "$K3S_TOKEN" ]]; then
  echo "ERROR: Failed to retrieve node-token from control plane" >&2
  exit 1
fi
echo "[OK] Retrieved node-token (length: ${#K3S_TOKEN})"

for NODE in "${NODES[@]}"; do
  echo "\n[INFO] Rejoining $NODE to control plane $CONTROL_PLANE_IP ..."
  set +e
  ssh -o StrictHostKeyChecking=no "$NODE" \
    "sudo env CONTROL_PLANE_IP=$CONTROL_PLANE_IP K3S_TOKEN='$K3S_TOKEN' bash -s" < "$REJOIN_SCRIPT"
  rc=$?
  set -e
  if [[ $rc -ne 0 ]]; then
    echo "[WARN] Rejoin attempt failed for $NODE (rc=$rc). Continuing..."
  else
    echo "[OK] Rejoin completed for $NODE"
  fi
done

echo "\n[INFO] Verifying cluster node status (kubectl) ..."
set +e
kubectl get nodes -o wide 2>/dev/null || echo "[WARN] kubectl not available or not configured; skip status view"
kubectl -n kube-system get ds/host-baseline -o jsonpath='{.status.numberReady}/{.status.desiredNumberScheduled}\n' 2>/dev/null || true
set -e

echo "\n[INFO] Done. If some nodes are still NotReady, check SSH connectivity and rerun for those nodes."
