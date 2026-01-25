#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

set -euo pipefail

# Generate .env.runtime for Docker Compose with container-friendly values
# This ensures workers can connect to orchestrator:9000 instead of localhost:9000

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="$ROOT_DIR/.env"
RUNTIME_ENV_FILE="$ROOT_DIR/deploy/compose/.env.runtime"

echo "🔧 Generating .env.runtime for container networking..."

# Load .env file
if [ ! -f "$ENV_FILE" ]; then
    echo "❌ .env file not found at $ENV_FILE"
    exit 1
fi

# Start with basic values
cat > "$RUNTIME_ENV_FILE" << 'EOF'
# Auto-generated runtime environment for Docker Compose
# DO NOT EDIT - This file is regenerated on every stack start

# Container networking overrides (use service DNS names)
REDIS_URL=redis://redis:6379/0
REDIS_HOST=redis
REDIS_RS_HOST=redis
ORCHESTRATOR_ADDR=orchestrator:9000
RETRIEVER_ADDR=retriever:9001
LATENT_REASONER_ADDR=latentreasoner:9105
LLAMA_SERVER_ENDPOINT=http://llama_server:8080
LOCALAI_ENDPOINT=http://localai:8080
OLLAMA_ENDPOINT=http://ollama:11434
EOF

# Critical vars to propagate from .env
CRITICAL_VARS=(
    "REDIS_PASSWORD"
    "REDIS_PORT"
    "HF_TOKEN"
    "HUGGINGFACE_TOKEN"
    "REGISTRY"
    "TAG"
    "FLUXIBRI_BACKEND"
    "LOCALAI_ENDPOINT"
    "LOCALAI_HTTP_PORT"
    "LOCALAI_API_KEY"
    "LOCALAI_MODEL"
    "LOCALAI_STARTUP_MODEL"
    "OLLAMA_ENDPOINT"
    "OLLAMA_MODELS"
    "WARP_EMBED_ENDPOINT"
    "EXPOSE_RETRIEVER"
    "RETRIEVER_HOST_PORT"
    "LOG_LEVEL"
    "FLUXIBRI_DEBUG"
    "VERBOSE"
    "GRPC_LOGGING"
    "WEB_RESEARCH_ENABLED"
    "WEB_RESEARCH_PROVIDER_PRIORITY"
    "WEB_RESEARCH_ENABLE_PII_FILTER"
    "WEB_RESEARCH_ENABLE_MODERATION"
    "RERANK_PROVIDER"
    "RERANK_ENABLE"
    "CTX_TOP_K"
    "LATENT_REASONING_ENABLE"
    "LATENT_REASONER_ADDR"
    "RETRIEVER_INSECURE"
    "WARP_REFINEMENT_MODE"
    "WARP_Y_INDEX_NPROBE"
    "WARP_REFINEMENT_DIM"
    "WARP_PQ_SUBSPACES"
    "SELF_VERIFY_SYNC_RETRY"
    "PLANNER_COVERAGE_STOP"
    "MODEL_CACHE"
    "LLAMA_SERVER_MODEL"
)

MODEL_PATH_VARS=(
    "MODEL_CACHE"
    "MICRO_PATH"
    "SMALL_MODEL_PATH"
    "MICRO_MODEL_PATH"
    "BIG_MODEL_PATH"
    "MISTRAL_PATH"
    "LLAMA31_PATH"
    "LLAMA31_MODEL_PATH"
    "QWEN25_PATH"
    "QWEN25_MODEL_PATH"
    "CODER_MODEL_PATH"
    "CODER_ALT_MODEL_PATH"
    "GEMMA2_PATH"
    "GEMMA2_MODEL_PATH"
    "DEEPSEEK_CODER_PATH"
    "ONNX_MODEL_PATH"
    "LATENT_MODEL_PATH"
    "WORKER_MICRO_LATENT_MODEL"
    "LATENT_DECODE_MODEL_PATH"
    "PHI3_PATH"
    "LLAMA_SERVER_MODEL"
)

declare -A MODEL_PATH_SET=()
for var in "${MODEL_PATH_VARS[@]}"; do
    MODEL_PATH_SET[$var]=1
done

# Helper: expand ~ and strip trailing slash without resolving symlinks.
expand_path() {
    local path="${1:-}"
    if [[ -z "$path" ]]; then
        return
    fi
    path="${path/#\~/$HOME}"
    path="${path%/}"
    printf '%s' "$path"
}

# Helper: convert host model paths into /models container paths
containerize_path() {
    local raw="${1:-}"
    if [[ -z "$raw" ]]; then
        return
    fi
    local expanded
    expanded="$(expand_path "$raw")"
    if [[ -n "$MODEL_CACHE_ABS" && -n "$expanded" && "$expanded" == "$MODEL_CACHE_ABS"* ]]; then
        local rel="${expanded#$MODEL_CACHE_ABS}"
        rel="${rel#/}"
        if [[ -n "$rel" ]]; then
            printf '/models/%s' "$rel"
        else
            printf '/models'
        fi
    else
        printf '%s' "$raw"
    fi
}

# Source .env and append critical vars
set -a
source "$ENV_FILE"
set +a

# Derive absolute model cache path (if configured)
MODEL_CACHE_EXPANDED="$(expand_path "${MODEL_CACHE:-}")"
if [[ -n "$MODEL_CACHE_EXPANDED" ]]; then
    MODEL_CACHE_ABS="$(realpath -m "$MODEL_CACHE_EXPANDED" 2>/dev/null || printf '%s' "$MODEL_CACHE_EXPANDED")"
else
    MODEL_CACHE_ABS=""
fi

echo "# Critical environment variables from .env" >> "$RUNTIME_ENV_FILE"
for var in "${CRITICAL_VARS[@]}"; do
    if [ -n "${!var:-}" ]; then
        value="${!var}"
        if [[ -n "${MODEL_PATH_SET[$var]:-}" ]]; then
            value="$(containerize_path "$value")"
        fi
        echo "$var=$value" >> "$RUNTIME_ENV_FILE"
    fi
done

echo "# Container model path overrides" >> "$RUNTIME_ENV_FILE"
for var in "${MODEL_PATH_VARS[@]}"; do
    value="${!var:-}"
    if [[ -n "$value" ]]; then
        converted="$(containerize_path "$value")"
        echo "$var=$converted" >> "$RUNTIME_ENV_FILE"
    fi
done

# Map TLS-related paths into the container cert volume.
declare -A TLS_VARS=(
    ["GRPC_CERT_FILE"]="orchestrator.crt"
    ["GRPC_KEY_FILE"]="orchestrator.key"
    ["GRPC_CA_FILE"]="ca.crt"
    ["TLS_CERT"]="worker.crt"
    ["TLS_KEY"]="worker.key"
    ["CA_CERT"]="ca.crt"
)

have_tls=0
for var in "${!TLS_VARS[@]}"; do
    value="${!var:-}"
    if [ -n "$value" ]; then
        have_tls=1
        base="$(basename "${value/#\~/$HOME}")"
        if [ -z "$base" ] || [ "$base" = "." ]; then
            base="${TLS_VARS[$var]}"
        fi
        echo "$var=/app/certs/$base" >> "$RUNTIME_ENV_FILE"
    fi
done

if [ "$have_tls" -eq 0 ]; then
    echo "# WORKER_INSECURE fallback enabled (no TLS bundle detected)" >> "$RUNTIME_ENV_FILE"
    echo "WORKER_INSECURE=1" >> "$RUNTIME_ENV_FILE"
    echo "EMBED_INSECURE=1" >> "$RUNTIME_ENV_FILE"
else
    echo "EMBED_CA_FILE=/app/certs/ca.crt" >> "$RUNTIME_ENV_FILE"
    echo "EMBED_TLS_CERT=/app/certs/worker.crt" >> "$RUNTIME_ENV_FILE"
    echo "EMBED_TLS_KEY=/app/certs/worker.key" >> "$RUNTIME_ENV_FILE"
fi

echo "✅ Generated $RUNTIME_ENV_FILE ($(wc -l < "$RUNTIME_ENV_FILE") lines)"
echo ""
echo "Key values:"
grep -E "^(REDIS_PASSWORD|ORCHESTRATOR_ADDR|WEB_RESEARCH_ENABLED|RERANK_PROVIDER)" "$RUNTIME_ENV_FILE" || true
