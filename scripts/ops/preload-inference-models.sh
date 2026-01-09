#!/usr/bin/env bash
# Generalized inference model preloader
# Backend-agnostic: works with Ollama, vLLM, or any HTTP model API
set -euo pipefail

# Configuration (can be overridden via env or args)
NAMESPACE="${INFERENCE_NAMESPACE:-exo-system}"
BACKEND="${INFERENCE_BACKEND:-ollama}"  # ollama, vllm, exo
DEPLOYMENT="${INFERENCE_DEPLOYMENT:-ollama-cpu}"
MODEL_CONFIG="${MODEL_CONFIG:-}"  # Path to model list config file

info() { echo -e "\033[1;34m[info]\033[0m $*"; }
warn() { echo -e "\033[1;33m[warn]\033[0m $*"; }
err()  { echo -e "\033[1;31m[err ]\033[0m $*"; }

usage() {
  cat <<EOF
Usage: $0 [OPTIONS]

Generalized model preloader for distributed inference backends.

OPTIONS:
  -n, --namespace NAMESPACE    Kubernetes namespace (default: exo-system)
  -b, --backend BACKEND        Backend type: ollama, vllm, exo (default: ollama)
  -d, --deployment NAME        Deployment name (default: ollama-cpu)
  -c, --config FILE            Path to model list config file
  -m, --models MODEL1,MODEL2   Comma-separated model list (overrides config)
  -h, --help                   Show this help

EXAMPLES:
  # Ollama with default models
  $0 --backend ollama --deployment ollama-cpu

  # vLLM with custom models
  $0 --backend vllm --deployment vllm-gpu --models "meta-llama/Llama-3.1-8B,mistralai/Mistral-7B"

  # Ollama with config file
  $0 --backend ollama --config /path/to/models.txt
EOF
  exit 0
}

# Parse arguments
MODELS_ARG=""
while [[ $# -gt 0 ]]; do
  case $1 in
    -n|--namespace) NAMESPACE="$2"; shift 2 ;;
    -b|--backend) BACKEND="$2"; shift 2 ;;
    -d|--deployment) DEPLOYMENT="$2"; shift 2 ;;
    -c|--config) MODEL_CONFIG="$2"; shift 2 ;;
    -m|--models) MODELS_ARG="$2"; shift 2 ;;
    -h|--help) usage ;;
    *) err "Unknown option: $1"; usage ;;
  esac
done

# Determine model list
if [[ -n "${MODELS_ARG}" ]]; then
  IFS=',' read -ra MODELS <<< "$MODELS_ARG"
elif [[ -n "${MODEL_CONFIG}" ]] && [[ -f "${MODEL_CONFIG}" ]]; then
  mapfile -t MODELS < "$MODEL_CONFIG"
else
  # Default models per backend
  case "$BACKEND" in
    ollama)
      MODELS=(
        "qwen2.5:0.5b"
        "qwen2.5:7b-instruct"
        "mistral:7b-instruct"
      )
      ;;
    vllm)
      MODELS=(
        "meta-llama/Llama-3.1-8B-Instruct"
        "mistralai/Mistral-7B-Instruct-v0.2"
      )
      ;;
    *)
      err "Unknown backend: $BACKEND"
      exit 1
      ;;
  esac
fi

info "Backend: $BACKEND | Namespace: $NAMESPACE | Deployment: $DEPLOYMENT"
info "Models to preload: ${#MODELS[@]}"

# Ensure deployment exists
if ! kubectl get deploy "$DEPLOYMENT" -n "$NAMESPACE" >/dev/null 2>&1; then
  err "Deployment $DEPLOYMENT not found in namespace $NAMESPACE"
  exit 1
fi

POD=$(kubectl get pod -n "$NAMESPACE" -l app=inference \
  -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
if [[ -z "${POD}" ]]; then
  # Fallback: try backend-specific label
  POD=$(kubectl get pod -n "$NAMESPACE" -l app="$BACKEND" \
    -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
fi
if [[ -z "${POD}" ]]; then
  info "Waiting for pod to be ready..."
  kubectl rollout status deployment/"$DEPLOYMENT" -n "$NAMESPACE" --timeout=300s
  POD=$(kubectl get pod -n "$NAMESPACE" -l app=inference \
    -o jsonpath='{.items[0].metadata.name}')
fi

info "Using pod: $POD"

kexec() {
  kubectl exec -n "$NAMESPACE" "$POD" -- sh -lc "$*"
}

# Backend-specific preload logic
case "$BACKEND" in
  ollama)
    info "Preloading models via Ollama API..."
    for model in "${MODELS[@]}"; do
      [[ -z "$model" ]] && continue
      info "Pulling: $model"
      if kexec "OLLAMA_NOPRUNE=1 OLLAMA_MODELS=/models ollama pull '$model'"; then
        info "✓ Pulled: $model"
      else
        warn "Failed to pull: $model (will retry once)"
        kexec "OLLAMA_NOPRUNE=1 OLLAMA_MODELS=/models ollama pull '$model'" || \
          warn "Still failing for $model. Skipping."
      fi
    done
    info "Listing loaded models:"
    kexec "ollama list" || true
    ;;
  
  vllm)
    info "Preloading models via vLLM (HuggingFace cache)..."
    for model in "${MODELS[@]}"; do
      [[ -z "$model" ]] && continue
      info "Downloading: $model"
      kexec "python -c \"from transformers import AutoTokenizer, AutoModelForCausalLM; \
        AutoTokenizer.from_pretrained('$model'); \
        AutoModelForCausalLM.from_pretrained('$model', torch_dtype='auto')\"" || \
        warn "Failed to download: $model"
    done
    ;;
  
  *)
    err "Backend $BACKEND not yet supported for preload"
    exit 1
    ;;
esac

info "Preload complete."
