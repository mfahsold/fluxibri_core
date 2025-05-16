#!/usr/bin/env bash
# Startet Phi‑3 Mini (GGUF) als llama‑cpp‑HTTP‑Server
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MODEL="$ROOT/models/phi3/phi-3-mini-4k-instruct.Q4_K_M.gguf"

python -m llama_cpp.server \
  --model "$MODEL" \
  --n_ctx 4096 \
  --n_threads "$(nproc)" \
  --host 0.0.0.0 \
  --port 8002 \
  --timeout-keep-alive 60 \
  --timeout-graceful-shutdown 120
