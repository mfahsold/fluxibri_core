#!/usr/bin/env bash
# start_phi3_server.sh – startet den lokalen Phi-3-Mini-Server  ©2025 – v1.3
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# --- YAML-Konfig laden → PHI3_* Variablen ---------------------------------
eval "$("$ROOT/scripts/_read_server_cfg.sh" phi3)"

MODEL="$ROOT/$PHI3_FILE"
PORT="$PHI3_PORT"

[[ -r $MODEL ]] || { echo "[phi3] model not found: $MODEL" >&2; exit 1; }
lsof -Pi :"$PORT" -sTCP:LISTEN -t &>/dev/null && {
  echo "[phi3] already listening on :$PORT"; exit 0; }

echo "[phi3] llama_cpp.server → :$PORT   threads=$PHI3_N_THREADS  batch=$PHI3_N_BATCH"

LLAMA_CPP_DISABLE_MLOCK="$PHI3_DISABLE_MLOCK" \
python -m llama_cpp.server \
    --model        "$MODEL" \
    --n_ctx        "$PHI3_N_CTX" \
    --n_gpu_layers "$PHI3_N_GPU_LAYERS" \
    --n_threads    "$PHI3_N_THREADS" \
    --n_batch      "$PHI3_N_BATCH" \
    --host 0.0.0.0 --port "$PORT" &

sleep 3
nc -z 127.0.0.1 "$PORT" || { echo "[phi3] bind failed"; exit 1; }
