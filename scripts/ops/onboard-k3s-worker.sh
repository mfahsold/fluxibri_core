#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# shellcheck source=/dev/null
source "${script_dir}/lib/config_global.sh"
# shellcheck source=/dev/null
source "${script_dir}/lib/node_ssh.sh"

SSH_OPTS=(
  -o BatchMode=yes
  -o ConnectTimeout=10
  -o StrictHostKeyChecking=accept-new
  -o ServerAliveInterval=15
  -o ServerAliveCountMax=2
)

NODE_REF=""
CONTROL_PLANE_REF=""
NODE_USER_OVERRIDE=""
CONFIG_PATH="$(config_global_default_path)"
DRY_RUN=0
SKIP_VERIFY=0

usage() {
  cat <<'EOF'
Usage:
  onboard-k3s-worker.sh --node <name|ip> [options]

Options:
  --node <name|ip>          Target worker node (required)
  --user <ssh-user>         Override SSH user for target node
  --control-plane <name|ip> Control plane node ref (default: first control-plane from config)
  --config <path>           Path to config-global.yaml
  --dry-run                 Print resolved actions without executing
  --skip-verify             Skip kubectl-based Ready verification
  -h, --help                Show this help

Examples:
  bash scripts/ops/onboard-k3s-worker.sh --node codeai-thinkpad-t14s-gen-6
  bash scripts/ops/onboard-k3s-worker.sh --node 192.168.1.250 --user codeai --control-plane raspillm8850
EOF
}

require_cmd() {
  local cmd="$1"
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "ERROR: missing required command: $cmd" >&2
    exit 1
  fi
}

run_ssh() {
  local target="$1"
  shift
  if [[ "$DRY_RUN" -eq 1 ]]; then
    echo "DRY-RUN: ssh ${SSH_OPTS[*]} ${target} $*"
    return 0
  fi
  ssh "${SSH_OPTS[@]}" "$target" "$@"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --node)
      NODE_REF="${2:-}"
      shift 2
      ;;
    --user)
      NODE_USER_OVERRIDE="${2:-}"
      shift 2
      ;;
    --control-plane)
      CONTROL_PLANE_REF="${2:-}"
      shift 2
      ;;
    --config)
      CONFIG_PATH="${2:-}"
      shift 2
      ;;
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    --skip-verify)
      SKIP_VERIFY=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "ERROR: unknown argument: $1" >&2
      usage
      exit 1
      ;;
  esac
done

if [[ -z "$NODE_REF" ]]; then
  echo "ERROR: --node is required" >&2
  usage
  exit 1
fi

if [[ ! -f "$CONFIG_PATH" ]]; then
  echo "ERROR: config file not found: $CONFIG_PATH" >&2
  exit 1
fi

require_cmd ssh
require_cmd curl

if [[ -z "$CONTROL_PLANE_REF" ]]; then
  CONTROL_PLANE_REF="$(node_ssh_control_planes "$CONFIG_PATH" | head -n1 || true)"
fi
if [[ -z "$CONTROL_PLANE_REF" ]]; then
  eval "$(config_global_export "$CONFIG_PATH")"
  CONTROL_PLANE_REF="${CONTROL_PLANE_HOST:-}"
fi
if [[ -z "$CONTROL_PLANE_REF" ]]; then
  echo "ERROR: could not resolve control plane from $CONFIG_PATH" >&2
  exit 1
fi

NODE_IP="$(node_ssh_ip "$NODE_REF" "$CONFIG_PATH")"
if [[ -n "$NODE_USER_OVERRIDE" ]]; then
  NODE_USER="$NODE_USER_OVERRIDE"
else
  NODE_USER="$(node_ssh_user "$NODE_REF" "$CONFIG_PATH")"
fi
NODE_TARGET="${NODE_USER}@${NODE_IP}"

CONTROL_PLANE_TARGET="$(node_ssh_target "$CONTROL_PLANE_REF" "$CONFIG_PATH")"
CONTROL_PLANE_IP="$(node_ssh_ip "$CONTROL_PLANE_REF" "$CONFIG_PATH")"
K3S_URL="https://${CONTROL_PLANE_IP}:6443"

echo "[INFO] Config: $CONFIG_PATH"
echo "[INFO] Control plane: $CONTROL_PLANE_TARGET"
echo "[INFO] Worker target: $NODE_TARGET"
echo "[INFO] K3S_URL: $K3S_URL"

echo "[STEP] SSH connectivity checks"
run_ssh "$CONTROL_PLANE_TARGET" "echo '[OK] control-plane reachable'"
run_ssh "$NODE_TARGET" "echo '[OK] worker reachable'"

echo "[STEP] Remote sudo preflight"
if [[ "$DRY_RUN" -eq 0 ]]; then
  if ! ssh "${SSH_OPTS[@]}" "$CONTROL_PLANE_TARGET" "sudo -n true" >/dev/null 2>&1; then
    echo "ERROR: remote sudo requires password on control-plane ($CONTROL_PLANE_TARGET)." >&2
    echo "Hint: configure NOPASSWD or run token fetch manually." >&2
    exit 1
  fi
  if ! ssh "${SSH_OPTS[@]}" "$NODE_TARGET" "sudo -n true" >/dev/null 2>&1; then
    echo "ERROR: remote sudo requires password on worker ($NODE_TARGET)." >&2
    echo "Hint: configure NOPASSWD for onboarding automation." >&2
    exit 1
  fi
else
  echo "DRY-RUN: verify sudo -n true on both hosts"
fi

echo "[STEP] Fetch join token"
if [[ "$DRY_RUN" -eq 1 ]]; then
  K3S_TOKEN="<redacted>"
  echo "DRY-RUN: ssh ${CONTROL_PLANE_TARGET} 'sudo cat /var/lib/rancher/k3s/server/node-token'"
else
  K3S_TOKEN="$(ssh "${SSH_OPTS[@]}" "$CONTROL_PLANE_TARGET" "sudo cat /var/lib/rancher/k3s/server/node-token")"
fi

echo "[STEP] Re-onboarding cleanup (node-passwd + stale node object)"
NODE_NAME_REMOTE="$(ssh "${SSH_OPTS[@]}" "$NODE_TARGET" 'hostnamectl --static 2>/dev/null || hostname')"
if [[ "$DRY_RUN" -eq 1 ]]; then
  echo "DRY-RUN: remove node-passwd entry for ${NODE_NAME_REMOTE} from control-plane"
  echo "DRY-RUN: kubectl delete node ${NODE_NAME_REMOTE} --ignore-not-found"
else
  # Remove stale node-passwd entry (k3s >= v1.29 uses a Kubernetes Secret)
  ssh "${SSH_OPTS[@]}" "$CONTROL_PLANE_TARGET" \
    "kubectl -n kube-system delete secret \"node-password.k3s-\$(echo '${NODE_NAME_REMOTE}' | tr '[:upper:]' '[:lower:]')\" --ignore-not-found 2>/dev/null || true; \
     sudo sed -i '/$(echo "${NODE_NAME_REMOTE}" | sed 's/[.\[\*^$]/\\&/g')/Id' /var/lib/rancher/k3s/server/cred/node-passwd 2>/dev/null || true; \
     kubectl delete node '${NODE_NAME_REMOTE}' --ignore-not-found 2>/dev/null || true"
  # Remove stale local node password so k3s generates a fresh one
  ssh "${SSH_OPTS[@]}" "$NODE_TARGET" "sudo rm -f /etc/rancher/node/password"
fi

echo "[STEP] Ensure curl is available on worker"
if [[ "$DRY_RUN" -eq 1 ]]; then
  echo "DRY-RUN: install curl on ${NODE_TARGET} if missing"
else
  ssh "${SSH_OPTS[@]}" "$NODE_TARGET" \
    'command -v curl >/dev/null 2>&1 || sudo apt-get install -y curl'
fi

echo "[STEP] Install/join k3s-agent on worker"
# Use 'sudo env' (not 'sudo -E') for compatibility with sudo-rs and restricted sudoers
JOIN_CMD="curl -sfL https://get.k3s.io | sudo env K3S_URL='${K3S_URL}' K3S_TOKEN='${K3S_TOKEN}' sh -s - agent"
if [[ "$DRY_RUN" -eq 1 ]]; then
  echo "DRY-RUN: ssh ${NODE_TARGET} \"curl -sfL https://get.k3s.io | sudo env K3S_URL='${K3S_URL}' K3S_TOKEN='<redacted>' sh -s - agent\""
else
  ssh "${SSH_OPTS[@]}" "$NODE_TARGET" "$JOIN_CMD"
fi

if [[ "$SKIP_VERIFY" -eq 1 ]]; then
  echo "[DONE] Join command executed (verification skipped)."
  exit 0
fi

if ! command -v kubectl >/dev/null 2>&1; then
  echo "[WARN] kubectl not found locally. Join executed, but no cluster verification performed."
  exit 0
fi

echo "[STEP] Verify node Ready status"
if [[ "$DRY_RUN" -eq 1 ]]; then
  echo "DRY-RUN: resolve remote hostname and check kubectl get node <hostname>"
  echo "[DONE] Dry-run completed"
  exit 0
fi

NODE_NAME="$NODE_NAME_REMOTE"
echo "[INFO] Expected Kubernetes node name: $NODE_NAME"

attempt=0
max_attempts=18
while [[ $attempt -lt $max_attempts ]]; do
  if kubectl get node "$NODE_NAME" >/dev/null 2>&1; then
    ready="$(kubectl get node "$NODE_NAME" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || true)"
    if [[ "$ready" == "True" ]]; then
      echo "[DONE] Node joined successfully and is Ready: $NODE_NAME"
      kubectl get node "$NODE_NAME" -o wide
      exit 0
    fi
  fi

  attempt=$((attempt + 1))
  sleep 5
done

echo "[WARN] Node join command ran, but Ready status not observed within timeout."
echo "[NEXT] Check worker logs: ssh ${NODE_TARGET} 'sudo journalctl -u k3s-agent -n 100 --no-pager'"
echo "[NEXT] Check cluster: kubectl get nodes -o wide"
exit 1