#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MODEL="$ROOT/models/mistral7b/mistral-7b-instruct-v0.2.Q4_K_M.gguf"
PORT="${MISTRAL_PORT:-8001}"

[[ -f $MODEL ]] || { echo "[mistral] missing $MODEL" >&2; exit 1; }
lsof -Pi :"$PORT" -sTCP:LISTEN -t >/dev/null && \
  { echo "[mistral] already on :$PORT"; exit 0; }

N_THREADS=${N_THREADS:-$(nproc)}
GPU_LAYERS=${GPU_LAYERS:-$(command -v nvidia-smi &>/dev/null && echo 60 || echo 0)}

echo "[mistral] starting llama_cpp.server :$PORT gpu_layers=$GPU_LAYERS"
python -m llama_cpp.server \
  --model "$MODEL" \
  --n_ctx "${N_CTX:-8192}" \
  --n_gpu_layers "$GPU_LAYERS" \
  --n_threads "$N_THREADS" \
  --n_batch "${N_BATCH:-64}" \
  --host 0.0.0.0 --port "$PORT" &
sleep 3
nc -z 127.0.0.1 "$PORT" || { echo "[mistral] bind failed"; exit 1; }
