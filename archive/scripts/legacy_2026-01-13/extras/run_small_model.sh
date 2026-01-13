#!/usr/bin/env bash
# Runs the curated Phi-3.5 mini model via llama-cli on CPU.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

MODEL_PATH="${SMALL_MODEL_PATH:-$HOME/models/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf}"
THREADS="${OMP_NUM_THREADS:-$(nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo 4)}"

binary="third_party/llama.cpp/build/amd64/bin/llama-cli"
if [[ ! -x $binary ]]; then
  flux_die "llama-cli not built at $binary"
fi

exec "$binary" \
  -m "$MODEL_PATH" \
  -ngl 0 \
  -t "$THREADS" \
  -p "Hello, how are you?" \
  -n 64
