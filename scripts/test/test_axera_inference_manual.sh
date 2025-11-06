#!/usr/bin/env bash
set -euo pipefail

# Manual inference test for Axera NPU
# Tests HTTP API availability and falls back to CPU if needed

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
MODEL_PATH="$HOME/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf"
AXERA_API="http://127.0.0.1:8000"
AXERA_TOKENIZER="http://127.0.0.1:12345"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

info() { printf "${BLUE}[INFO]${NC} %s\n" "$*"; }
success() { printf "${GREEN}[✓]${NC} %s\n" "$*"; }
warn() { printf "${YELLOW}[⚠]${NC} %s\n" "$*"; }
err() { printf "${RED}[✗]${NC} %s\n" "$*" >&2; }

# ============================================================================
# STEP 1: Check Axera API Availability
# ============================================================================

info "Checking Axera API availability on port 8000..."
AXERA_AVAILABLE=false

if curl -sS -X POST "${AXERA_API}/health" >/dev/null 2>&1; then
    success "Axera API responding on ${AXERA_API}"
    AXERA_AVAILABLE=true
    
    # Try to get tokenizer
    info "Checking tokenizer service on port 12345..."
    if curl -sS "${AXERA_TOKENIZER}/get_uid" >/dev/null 2>&1; then
        success "Tokenizer available"
    else
        warn "Tokenizer not responding (may not affect generation)"
    fi
else
    warn "Axera API not available on port 8000"
    info "Will fall back to CPU inference"
fi

# ============================================================================
# STEP 2: Test Inference
# ============================================================================

PROMPT="What is machine learning? Answer in 2-3 sentences."

if [ "$AXERA_AVAILABLE" = "true" ]; then
    info "Testing Axera NPU inference..."
    echo ""
    
    RESPONSE=$(curl -sS -X POST "${AXERA_API}/api/generate" \
        -H "Content-Type: application/json" \
        -d "{
            \"prompt\": \"$PROMPT\",
            \"max_tokens\": 100,
            \"temperature\": 0.7,
            \"top-p\": 0.8,
            \"top-k\": 10
        }" 2>&1 || echo "FAILED")
    
    if [ "$RESPONSE" != "FAILED" ]; then
        echo "$RESPONSE" | jq . 2>/dev/null || echo "$RESPONSE"
        success "Axera NPU inference completed"
    else
        err "Axera inference failed"
        warn "Falling back to CPU..."
        AXERA_AVAILABLE=false
    fi
else
    warn "Axera not available, using CPU fallback"
fi

echo ""

# ============================================================================
# STEP 3: CPU Fallback (if needed)
# ============================================================================

if [ "$AXERA_AVAILABLE" = "false" ]; then
    info "Testing CPU inference as fallback..."
    
    if [ ! -f "$MODEL_PATH" ]; then
        err "Model not found: $MODEL_PATH"
        exit 1
    fi
    
    info "Model: $(basename $MODEL_PATH)"
    info "Running CPU inference (this may take 10-30 seconds)..."
    echo ""
    
    # Create a Python test script inline
    python3 << 'PYSCRIPT'
from pathlib import Path
from llama_cpp import Llama
import sys

model_path = Path.home() / "fluxibri_models" / "qwen2.5-1.5b.gguf"

try:
    llm = Llama(
        model_path=str(model_path),
        n_ctx=2048,
        n_threads=4,
        verbose=False,
        n_gpu_layers=0,  # CPU only
    )
    
    prompt = "What is machine learning? Answer in 2-3 sentences."
    
    response = llm(
        prompt,
        max_tokens=100,
        temperature=0.7,
        top_p=0.8,
        top_k=10,
        echo=False
    )
    
    print("=" * 70)
    print("CPU INFERENCE RESULT:")
    print("=" * 70)
    print(f"Prompt: {prompt}")
    print()
    print("Response:")
    print(response['choices'][0]['text'].strip())
    print()
    print("=" * 70)
    print(f"Tokens: {response['usage']['completion_tokens']} completion")
    print("=" * 70)
    
except Exception as e:
    print(f"Error: {e}", file=sys.stderr)
    sys.exit(1)
PYSCRIPT
fi

echo ""
success "Test complete!"
