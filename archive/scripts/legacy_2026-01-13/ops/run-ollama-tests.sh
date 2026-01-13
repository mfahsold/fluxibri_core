#!/usr/bin/env bash
set -euo pipefail

NAMESPACE="exo-system"
DEPLOY="ollama-cpu"
PROMPT="Hello, please respond in one concise sentence."
MAX_TOKENS="64"

info() { echo -e "\033[1;34m[info]\033[0m $*"; }
err()  { echo -e "\033[1;31m[err ]\033[0m $*"; }

# Ensure the deployment exists
if ! kubectl get deploy "$DEPLOY" -n "$NAMESPACE" >/dev/null 2>&1; then
  err "Deployment $DEPLOY not found in namespace $NAMESPACE"
  exit 1
fi

POD=$(kubectl get pod -n "$NAMESPACE" -l app=ollama,tier=cpu \
  -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
if [[ -z "${POD}" ]]; then
  info "Waiting for pod to be ready..."
  kubectl rollout status deployment/"$DEPLOY" -n "$NAMESPACE" --timeout=300s
  POD=$(kubectl get pod -n "$NAMESPACE" -l app=ollama,tier=cpu \
    -o jsonpath='{.items[0].metadata.name}')
fi

# Helper to exec inside pod
kexec() {
  kubectl exec -n "$NAMESPACE" "$POD" -- sh -lc "$*"
}

MODELS=$(kexec "ollama list | awk 'NR>1 {print \$1}'" || true)
if [[ -z "${MODELS}" ]]; then
  err "No models loaded. Run scripts/ops/preload-ollama-models.sh first."
  exit 2
fi

info "Testing inference on loaded models:"
while IFS= read -r model; do
  [[ -z "$model" ]] && continue
  info "Model: $model"
  # Run a quick test with small output to validate the pipeline
  if ! kexec "OLLAMA_NUM_PREDICT=$MAX_TOKENS ollama run \"$model\" \"$PROMPT\" --verbose | head -n 8"; then
    err "Inference failed for $model"
  fi
  echo
  sleep 1
done <<< "$MODELS"

info "All tests executed."