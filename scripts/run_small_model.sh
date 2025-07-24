#!/usr/bin/env bash
# Runs a small Gemma model via llama-cli on CPU.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root_dir="$(dirname "$script_dir")"

MODEL_PATH="${SMALL_MODEL_PATH:-$HOME/models/gemma-3n-E2B-it-Q4_K_M.gguf}"
THREADS="${OMP_NUM_THREADS:-$(nproc)}"

exec "$root_dir/third_party/llama.cpp/build/amd64/bin/llama-cli" \
  -m "$MODEL_PATH" \
  -ngl 0 \
  -t "$THREADS" \
  -p "Hello, how are you?" \
  -n 64
