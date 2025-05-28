#!/usr/bin/env bash
# start_mistral_server.sh – startet den lokalen Mistral-7B-Server  ©2025 – v1.3
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
eval "$("$ROOT/scripts/_read_server_cfg.sh" mistral)"   # → MISTRAL_*

MODEL="$ROOT/$MISTRAL_FILE"
PORT="$MISTRAL_PORT"

[[ -r $MODEL ]] || { echo "[mistral] model not found: $MODEL" >&2; exit 1; }
lsof -Pi :"$PORT" -sTCP:LISTEN -t &>/dev/null && {
  echo "[mistral] already listening on :$PORT"; exit 0; }

echo "[mistral] llama_cpp.server → :$PORT  threads=$MISTRAL_N_THREADS  batch=$MISTRAL_N_BATCH"

LLAMA_CPP_DISABLE_MLOCK="$MISTRAL_DISABLE_MLOCK" \
python -m llama_cpp.server \
    --model        "$MODEL" \
    --n_ctx        "$MISTRAL_N_CTX" \
    --n_gpu_layers "$MISTRAL_N_GPU_LAYERS" \
    --n_threads    "$MISTRAL_N_THREADS" \
    --n_batch      "$MISTRAL_N_BATCH" \
    --host 0.0.0.0 --port "$PORT" &

sleep 5
nc -z 127.0.0.1 "$PORT" || { echo "[mistral] bind failed"; exit 1; }
