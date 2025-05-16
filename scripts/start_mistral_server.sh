#!/usr/bin/env bash
# Startet Mistral‑7B (GGUF) als llama‑cpp‑HTTP‑Server
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MODEL="$ROOT/models/mistral7b/mistral-7b-instruct-v0.2.Q4_K_M.gguf"

python -m llama_cpp.server \
  --model "$MODEL" \
  --n_ctx 4096 \
  --n_threads "$(nproc)" \
  --host 0.0.0.0 \
  --port 8001 \
  --timeout-keep-alive 60 \
  --timeout-graceful-shutdown 120
