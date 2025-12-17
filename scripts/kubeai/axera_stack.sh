#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: axera_stack.sh <command> [args]

Commands:
  deploy             Apply PVC + Axera model manifests (resource profiles via Helm)
  scale-up           Patch the Axera model to replicas=1 and wait for readiness
  scale-down         Patch the Axera model to replicas=0
  restart            Bounce the Axera model (scale down → scale up)
  status             Show Model CR + pod status
  logs               Tail worker logs (passes extra args to kubectl logs)
  benchmark [args]   Run the OpenAI-compatible benchmark helper (args passed through)

Environment overrides:
  KUBECTL            kubectl binary (default: kubectl)
  KUBEAI_NAMESPACE   Namespace for KubeAI resources (default: kubeai-system)
  AXERA_MODEL        Model name to manage (default: qwen3-axera-1-7b)
  AXERA_WAIT_TIMEOUT Seconds to wait for readiness (default: 360)
EOF
}

COMMAND=${1:-}
if [[ -z "$COMMAND" ]]; then
  usage
  exit 1
fi
shift

KUBECTL_BIN=${KUBECTL:-kubectl}
NAMESPACE=${KUBEAI_NAMESPACE:-kubeai-system}
AXERA_MODEL_NAME=${AXERA_MODEL:-qwen3-axera-1-7b}
WAIT_TIMEOUT=${AXERA_WAIT_TIMEOUT:-360}
TAIL_LINES=${AXERA_LOG_TAIL:-200}

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Missing required command: $1" >&2
    exit 1
  fi
}

require_cmd "$KUBECTL_BIN"

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
REPO_ROOT=$(cd "$SCRIPT_DIR/../.." && pwd)
DEPLOY_DIR="$REPO_ROOT/deploy/k3s"

apply_manifest() {
  local path="$1"
  if [[ ! -f "$path" ]]; then
    echo "Manifest not found: $path" >&2
    exit 1
  fi
  echo "▶ kubectl apply -f ${path/$REPO_ROOT\//}"
  "$KUBECTL_BIN" apply -f "$path"
}

apply_manifests() {
  apply_manifest "$DEPLOY_DIR/kubeai/models/pvc-axera-models.yaml"
  apply_manifest "$DEPLOY_DIR/kubeai/kubeai-axera-models.yaml"
  apply_manifest "$DEPLOY_DIR/kubeai/models/qwen3-4b-axera.yaml"
}

patch_model() {
  local replicas="$1"
  echo "▶ Scaling model ${AXERA_MODEL_NAME} to replicas=${replicas}"
  "$KUBECTL_BIN" -n "$NAMESPACE" patch model "$AXERA_MODEL_NAME" \
    --type merge -p "{\"spec\":{\"replicas\":${replicas}}}"
}

wait_for_readiness() {
  echo "▶ Waiting for deployments with kubeai.org/model=${AXERA_MODEL_NAME}"
  local -a deployments=()
  local start_ts=$(date +%s)
  local deadline=$((start_ts + WAIT_TIMEOUT))

  while true; do
    mapfile -t deployments < <("$KUBECTL_BIN" -n "$NAMESPACE" get deployment -l "kubeai.org/model=${AXERA_MODEL_NAME}" -o name || true)
    if [[ ${#deployments[@]} -gt 0 ]]; then
      break
    fi
    local now_ts=$(date +%s)
    if (( now_ts >= deadline )); then
      echo "Timed out waiting for the controller to create deployments for ${AXERA_MODEL_NAME}" >&2
      echo "┌─ Model status snapshot" >&2
      print_status >&2 || true
      echo "└─ (See controller logs: kubectl -n ${NAMESPACE} logs -l app=kubeai-controller)" >&2
      return 1
    fi
    echo "… deployment not created yet (controller still reconciling). Rechecking in 5s."
    sleep 5
  done

  for dep in "${deployments[@]}"; do
    "$KUBECTL_BIN" -n "$NAMESPACE" rollout status "$dep" --timeout="${WAIT_TIMEOUT}s"
  done
}

print_status() {
  echo "▶ Model"
  "$KUBECTL_BIN" -n "$NAMESPACE" get model "$AXERA_MODEL_NAME"
  echo
  echo "▶ Pods"
  "$KUBECTL_BIN" -n "$NAMESPACE" get pods -l "kubeai.org/model=${AXERA_MODEL_NAME}" -o wide || true
}

stream_logs() {
  echo "▶ kubectl logs -n ${NAMESPACE} -l kubeai.org/model=${AXERA_MODEL_NAME} --tail=${TAIL_LINES} $*"
  "$KUBECTL_BIN" -n "$NAMESPACE" logs -l "kubeai.org/model=${AXERA_MODEL_NAME}" --tail "$TAIL_LINES" "$@"
}

run_benchmark() {
  python3 "$SCRIPT_DIR/axera_benchmark.py" --model "$AXERA_MODEL_NAME" "$@"
}

case "$COMMAND" in
  deploy)
    apply_manifests
    ;;
  scale-up)
    patch_model 1
    wait_for_readiness
    ;;
  scale-down)
    patch_model 0
    ;;
  restart)
    patch_model 0
    sleep 5
    patch_model 1
    wait_for_readiness
    ;;
  status)
    print_status
    ;;
  logs)
    stream_logs "$@"
    ;;
  benchmark)
    run_benchmark "$@"
    ;;
  *)
    usage
    exit 1
    ;;
esac
