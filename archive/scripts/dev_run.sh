#!/usr/bin/env bash
# scripts/dev_run.sh
# Starte Redis, beide LLM-Server, beide Worker und den Orchestrator im Vordergrund.

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

export PYTHONPATH="$ROOT"
export REDIS_URL="redis://127.0.0.1:6379"

echo "▶ Redis (in foreground)"
redis-server redis.conf --save "" --appendonly no &

sleep 1  # kurz warten, bis Redis ready ist

echo "▶ Mistral-7B Server"
python -m llama_cpp.server \
  --model models/mistral7b/mistral-7b-instruct-v0.2.Q4_K_M.gguf \
  --host 0.0.0.0 --port 8001 --n_ctx 4096 --mlock 0 &

echo "▶ Phi-3-Mini Server"
python -m llama_cpp.server \
  --model models/phi3/phi-3-mini-4k-instruct.Q4_K_M.gguf \
  --host 0.0.0.0 --port 8002 --n_ctx 4096 --mlock 0 &

sleep 2  # LLM-Server brauchen einen Moment zum Hochfahren

echo "▶ worker.small_llm"
python -m worker.small_llm.worker &

echo "▶ worker.big_llm"
python -m worker.big_llm.worker &

echo "▶ orchestrator"
python -m orchestrator.main

# orchestrator läuft im Vordergrund – Strg-C beendet alles
