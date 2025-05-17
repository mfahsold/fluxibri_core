#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MODEL="$ROOT/models/phi3/phi-3-mini-4k-instruct.Q4_K_M.gguf"
PORT="${PHI3_PORT:-8002}"

[[ -f $MODEL ]] || { echo "[phi3] missing model $MODEL" >&2; exit 1; }
if lsof -Pi :"$PORT" -sTCP:LISTEN -t >/dev/null; then
  echo "[phi3] already listening on :$PORT"; exit 0; fi

N_THREADS=${N_THREADS:-$(nproc)}
GPU_LAYERS=${GPU_LAYERS:-$(command -v nvidia-smi &>/dev/null && echo 35 || echo 0)}

echo "[phi3] starting llama_cpp.server :$PORT  gpu_layers=$GPU_LAYERS"
python -m llama_cpp.server \
  --model "$MODEL" \
  --n_ctx "${N_CTX:-4096}" \
  --n_gpu_layers "$GPU_LAYERS" \
  --n_threads "$N_THREADS" \
  --n_batch "${N_BATCH:-64}" \
  --host 0.0.0.0 --port "$PORT" &
sleep 2
nc -z 127.0.0.1 "$PORT" || { echo "[phi3] failed to bind"; exit 1; }
