#!/usr/bin/env bash
# Applies Open WebUI, n8n, ComfyUI, and KubeAI model manifests without touching
# the broader cluster automation. Keeps day-to-day config rollouts lightweight.
# Usage examples:
#   scripts/ops/service_config_apply.sh --validate

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}" )/../.." && pwd)"
RUN_VALIDATE=0
OVERLAY="prod"

function usage() {
  cat <<'EOF'
Service configuration automation

Usage: service_config_apply.sh [options]

Options:
  --overlay <dev|prod>  Target Kustomize overlay (default: prod)
  --validate            Run smoke tests after applying manifests
  -h, --help   Show this help text

The script expects kubectl context pointing at the Fluxibri K3s cluster and env
files (.env, .env.local) populated per AGENTS.md.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --overlay)
      OVERLAY="$2"
      shift 2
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

function apply_group() {
  local label="$1"
  shift
  local manifests=("$@")

  echo "==> Applying ${label} manifests"
  for manifest in "${manifests[@]}"; do
    local file_path="$ROOT_DIR/$manifest"
    if [[ ! -f "$file_path" ]]; then
      echo "Missing manifest: $manifest" >&2
      exit 1
    fi
    run kubectl apply -f "$file_path"
    sleep 1
  done
}

OVERLAY_DIR="$ROOT_DIR/deploy/k3s/overlays/$OVERLAY"
if [[ ! -d "$OVERLAY_DIR" ]]; then
  echo "Unknown overlay: $OVERLAY" >&2
  exit 1
fi

echo "==> Applying overlay: $OVERLAY"
run kubectl apply -k "$OVERLAY_DIR"

run kubectl rollout status deployment/open-webui -n kubeai-system --timeout=180s || true
run kubectl rollout status deployment/n8n -n kubeai-system --timeout=180s || true
run kubectl rollout status deployment/comfyui -n kubeai-system --timeout=180s || true
run kubectl rollout status deployment/orchestrator -n kubeai-system --timeout=180s || true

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

echo "✅ Service configuration updated (Open WebUI + n8n + ComfyUI + KubeAI models)."