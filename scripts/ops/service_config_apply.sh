#!/usr/bin/env bash
# Automates configuration rollout for KubeAI, n8n, and ComfyUI without relying on GitHub Actions.
# Usage examples:
#   scripts/ops/service_config_apply.sh --validate
#   scripts/ops/service_config_apply.sh --skip-build

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}" )/../.." && pwd)"
MODE="k3s"
SKIP_BUILD=0
RUN_VALIDATE=0

function usage() {
  cat <<'EOF'
Service configuration automation

Usage: service_config_apply.sh [options]

Options:
  --mode <k3s|compose>   Target environment (default: k3s)
  --skip-build           Skip ./scripts/quickstart.sh (manual build already done)
  --validate             Run smoke tests after applying manifests
  -h, --help             Show this help text

The script expects kubectl context pointing at the Fluxibri K3s cluster and
env files (.env, .env.local) populated per AGENTS.md.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --mode)
      MODE="$2"
      shift 2
      ;;
    --skip-build)
      SKIP_BUILD=1
      shift
      ;;
    --validate)
      RUN_VALIDATE=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage
      exit 1
      ;;
  esac
done

function run() {
  echo "▶ $*"
  "$@"
}

if [[ "$MODE" != "k3s" ]]; then
  echo "Only k3s mode is supported right now" >&2
  exit 1
fi

if [[ $SKIP_BUILD -ne 1 ]]; then
  run "$ROOT_DIR/scripts/quickstart.sh"
fi

K3S_MANIFESTS=(
  "deploy/k3s/n8n-config.yaml"
  "deploy/k3s/n8n.yaml"
  "deploy/k3s/comfyui-keda-deployment.yaml"
  "deploy/k3s/keda-comfyui-scaler.yaml"
  "deploy/k3s/keda-comfyui-cpu-scaler.yaml"
)

for manifest in "${K3S_MANIFESTS[@]}"; do
  FILE_PATH="$ROOT_DIR/$manifest"
  if [[ ! -f "$FILE_PATH" ]]; then
    echo "Missing manifest: $manifest" >&2
    exit 1
  fi
  run kubectl apply -f "$FILE_PATH"
  sleep 1
fi

run kubectl rollout status deployment/n8n -n kubeai-system --timeout=180s || true

if [[ $RUN_VALIDATE -eq 1 ]]; then
  if [[ -x "$ROOT_DIR/fluxibri" ]]; then
    run "$ROOT_DIR/fluxibri" ask "ping"
  else
    echo "⚠️  fluxibri binary not found; skipping API validation" >&2
  fi

  if [[ -x "$ROOT_DIR/scripts/check-comfyui-availability.sh" ]]; then
    run "$ROOT_DIR/scripts/check-comfyui-availability.sh"
  else
    echo "⚠️  ComfyUI health script missing; skipping GPU validation" >&2
  fi
fi

echo "✅ Service configuration updated (${MODE} mode)."