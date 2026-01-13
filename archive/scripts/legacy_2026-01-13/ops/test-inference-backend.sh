#!/usr/bin/env bash
# Generalized inference test framework
# Backend-agnostic smoke tests for distributed inference
set -euo pipefail

NAMESPACE="${INFERENCE_NAMESPACE:-exo-system}"
BACKEND="${INFERENCE_BACKEND:-ollama}"
DEPLOYMENT="${INFERENCE_DEPLOYMENT:-ollama-cpu}"
PROMPT="${TEST_PROMPT:-Hello, please respond in one concise sentence.}"
MAX_TOKENS="${MAX_TOKENS:-64}"

info() { echo -e "\033[1;34m[info]\033[0m $*"; }
warn() { echo -e "\033[1;33m[warn]\033[0m $*"; }
err()  { echo -e "\033[1;31m[err ]\033[0m $*"; }

usage() {
  cat <<EOF
Usage: $0 [OPTIONS]

Run smoke tests against inference backend.

OPTIONS:
  -n, --namespace NAMESPACE    Kubernetes namespace (default: exo-system)
  -b, --backend BACKEND        Backend type: ollama, vllm, exo (default: ollama)
  -d, --deployment NAME        Deployment name (default: ollama-cpu)
  -p, --prompt TEXT            Test prompt (default: "Hello...")
  -t, --tokens NUM             Max tokens to generate (default: 64)
  -h, --help                   Show this help
EOF
  exit 0
}

while [[ $# -gt 0 ]]; do
  case $1 in
    -n|--namespace) NAMESPACE="$2"; shift 2 ;;
    -b|--backend) BACKEND="$2"; shift 2 ;;
    -d|--deployment) DEPLOYMENT="$2"; shift 2 ;;
    -p|--prompt) PROMPT="$2"; shift 2 ;;
    -t|--tokens) MAX_TOKENS="$2"; shift 2 ;;
    -h|--help) usage ;;
    *) err "Unknown option: $1"; usage ;;
  esac
done

info "Testing backend: $BACKEND in $NAMESPACE/$DEPLOYMENT"

# Get pod
POD=$(kubectl get pod -n "$NAMESPACE" -l app=inference \
  -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
if [[ -z "${POD}" ]]; then
  POD=$(kubectl get pod -n "$NAMESPACE" -l app="$BACKEND" \
    -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
fi
if [[ -z "${POD}" ]]; then
  err "No running pod found for $DEPLOYMENT"
  exit 1
fi

kexec() {
  kubectl exec -n "$NAMESPACE" "$POD" -- sh -lc "$*"
}

# Backend-specific test logic
case "$BACKEND" in
  ollama)
    info "Listing available models..."
    MODELS=$(kexec "ollama list | awk 'NR>1 {print \$1}'" || true)
    if [[ -z "${MODELS}" ]]; then
      err "No models loaded. Run preload script first."
      exit 2
    fi
    
    info "Testing inference on each model:"
    passed=0
    failed=0
    while IFS= read -r model; do
      [[ -z "$model" ]] && continue
      info "Model: $model"
      if kexec "OLLAMA_NUM_PREDICT=$MAX_TOKENS ollama run '$model' '$PROMPT' --verbose | head -n 8"; then
        ((passed++))
        info "✓ Test passed"
      else
        ((failed++))
        warn "✗ Test failed"
      fi
      echo
    done <<< "$MODELS"
    
    info "Results: $passed passed, $failed failed"
    [[ $failed -eq 0 ]] && exit 0 || exit 1
    ;;
  
  vllm)
    info "Testing vLLM API endpoint..."
    SERVICE_URL=$(kubectl get svc -n "$NAMESPACE" "$DEPLOYMENT" \
      -o jsonpath='{.spec.clusterIP}'):8000
    
    info "Sending test request to $SERVICE_URL..."
    kubectl run -i --rm --restart=Never test-client --image=curlimages/curl \
      -n "$NAMESPACE" -- curl -X POST "http://$SERVICE_URL/v1/chat/completions" \
      -H "Content-Type: application/json" \
      -d "{\"model\":\"auto\",\"messages\":[{\"role\":\"user\",\"content\":\"$PROMPT\"}],\"max_tokens\":$MAX_TOKENS}"
    ;;
  
  *)
    err "Backend $BACKEND not yet supported for testing"
    exit 1
    ;;
esac
