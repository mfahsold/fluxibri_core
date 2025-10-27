#!/bin/bash
# scripts/deploy/start_ax_llm_server.sh
# Start ax-llm API server for Fluxibri

set -euo pipefail

AX_LLM_BIN="${AX_LLM_BIN:-/opt/ax-llm/build/install/bin/main_api}"
MODEL_PATH="${1:-/models/ax_llm/qwen2.5-1.5b.onnx}"
PORT="${2:-8000}"
CONTEXT_SIZE="${3:-2048}"

if [ ! -f "${AX_LLM_BIN}" ]; then
    echo "Error: ax-llm binary not found at ${AX_LLM_BIN}"
    exit 1
fi

if [ ! -f "${MODEL_PATH}" ]; then
    echo "Error: Model not found at ${MODEL_PATH}"
    echo "Download an ONNX model from: https://huggingface.co/models?search=onnx"
    exit 1
fi

echo "Starting ax-llm API server..."
echo "  Binary: ${AX_LLM_BIN}"
echo "  Model: ${MODEL_PATH}"
echo "  Port: ${PORT}"
echo "  Context: ${CONTEXT_SIZE}"

exec "${AX_LLM_BIN}" \
    --model "${MODEL_PATH}" \
    --port "${PORT}" \
    --context "${CONTEXT_SIZE}"
