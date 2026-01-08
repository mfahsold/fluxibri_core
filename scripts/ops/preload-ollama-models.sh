#!/usr/bin/env bash
set -euo pipefail

NAMESPACE="exo-system"
DEPLOY="ollama-cpu"
# Curated set of larger models to stage locally (safe, commonly used)
MODELS=(
  "llama3.2:3b-instruct"
  "llama3.1:8b-instruct"
  "qwen2.5:7b-instruct"
  "mistral:7b-instruct-v0.2"
  "phi3:mini-4k-instruct"
)

info() { echo -e "\033[1;34m[info]\033[0m $*"; }
warn() { echo -e "\033[1;33m[warn]\033[0m $*"; }
err()  { echo -e "\033[1;31m[err ]\033[0m $*"; }

# Ensure the deployment exists
if ! kubectl get deploy "$DEPLOY" -n "$NAMESPACE" >/dev/null 2>&1; then
  err "Deployment $DEPLOY not found in namespace $NAMESPACE"
  echo "Deploy with: kubectl apply -f deploy/k3s/exo/ollama-cpu-deployment.yaml"
  exit 1
fi

POD=$(kubectl get pod -n "$NAMESPACE" -l app=ollama,tier=cpu \
  -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
if [[ -z "${POD}" ]]; then
  warn "No running pod yet. Waiting for rollout..."
  kubectl rollout status deployment/"$DEPLOY" -n "$NAMESPACE" --timeout=300s
  POD=$(kubectl get pod -n "$NAMESPACE" -l app=ollama,tier=cpu \
    -o jsonpath='{.items[0].metadata.name}')
fi

info "Using pod: $POD"

# Helper to exec inside pod
kexec() {
  kubectl exec -n "$NAMESPACE" "$POD" -- sh -lc "$*"
}

# Prepare tooling if needed (curl may be absent in base image)
if ! kexec "command -v curl >/dev/null 2>&1"; then
  info "Installing curl inside pod (one-time)..."
  kexec "apt-get update && apt-get install -y curl ca-certificates && rm -rf /var/lib/apt/lists/*" || true
fi

# Ensure model directory exists
kexec "mkdir -p /models/blobs && ls -lh /models || true"

for model in "${MODELS[@]}"; do
  info "Pulling: $model"
  if kexec "OLLAMA_NOPRUNE=1 OLLAMA_MODELS=/models ollama pull \"$model\""; then
    info "✓ Pulled: $model"
    continue
  fi

  warn "Pull failed for $model. Retrying once..."
  if kexec "OLLAMA_NOPRUNE=1 OLLAMA_MODELS=/models ollama pull \"$model\""; then
    info "✓ Pulled on retry: $model"
    continue
  fi

  warn "Still failing for $model. Skipping (check logs)."
  # Print last 20 lines of stdout from pull attempt for debugging
  kexec "tail -n 50 /root/.ollama/logs 2>/dev/null || true" || true
 done

info "Listing staged models:"
kexec "ollama list || true"

info "Done preloading models."