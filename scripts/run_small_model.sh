#!/usr/bin/env bash
# Minimal llama-cli wrapper
set -euo pipefail
cd "$(dirname "$0")/.."
: "${MODEL_PATH:?MODEL_PATH must point to a GGUF file}"
THREADS=${THREADS:-$(nproc)}
arch=$(go env GOARCH)
BIN=third_party/llama.cpp/build/$arch/bin/llama-cli
if [[ ! -x $BIN ]]; then
  echo "llama-cli not found; run scripts/build_llama_examples.sh" >&2
  exit 1
fi
"$BIN" -m "$MODEL_PATH" -t "$THREADS" -p "Hello" -n 32
