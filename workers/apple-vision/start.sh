#!/bin/sh
# Compatibility entry point for the unified Apple Silicon MLX worker.
# Since the Unsloth Core migration the production text+vision backend is
# workers/unsloth-text/server.py (bare-metal Unsloth Core MLX). This script
# keeps the old manual commands working and delegates preparation to the
# Unsloth environment. Unsloth Studio/Desktop are not used.
#
#   ./start.sh prepare    # create the isolated Unsloth Core venv
#   ./start.sh            # start :8090 in the background
#   ./start.sh stop       # stop the backend on :8090
set -eu

ROOT="$(cd "$(dirname "$0")" && pwd)"
UNSLOTH_ROOT="$(cd "$ROOT/../unsloth-text" && pwd)"
PORT="${MLX_PORT:-${VISION_PORT:-8090}}"
MODEL="${MLX_MODEL:-${VISION_MODEL:-mlx-community/gemma-4-12B-it-4bit}}"
MODEL_NAME="${MLX_MODEL_NAME:-$MODEL}"
MAX_KV_SIZE="${MLX_MAX_KV_SIZE:-8192}"
PREFILL_STEP_SIZE="${PREFILL_STEP_SIZE:-512}"
MAX_REQUEST_BYTES="${UNSLOTH_MAX_REQUEST_BYTES:-33554432}"
PY="$UNSLOTH_ROOT/.venv/bin/python"

if [ "${1:-}" = "stop" ]; then
    if pkill -f "(unsloth-text/server\.py|fluxibri-on-demand|on_demand\.py).*--port[ =]$PORT([^0-9]|\$)"; then
        echo "unsloth MLX server stopped (:$PORT)"
    else
        echo "no unsloth MLX server was running on :$PORT"
    fi
    exit 0
fi

if [ "${1:-}" = "prepare" ]; then
    exec "$UNSLOTH_ROOT/start.sh" prepare
fi

if [ ! -x "$PY" ]; then
    echo "Unsloth Core MLX environment missing; run: $UNSLOTH_ROOT/start.sh prepare" >&2
    exit 1
fi

if ! curl -fsS -m 2 "http://127.0.0.1:$PORT/health" >/dev/null 2>&1; then
    export HF_HUB_OFFLINE="${HF_HUB_OFFLINE:-1}"
    export TRANSFORMERS_OFFLINE="${TRANSFORMERS_OFFLINE:-1}"
    export HF_HUB_DISABLE_TELEMETRY=1
    export TOKENIZERS_PARALLELISM=false
    export UNSLOTH_COMPILE_LOCATION="${UNSLOTH_COMPILE_LOCATION:-$HOME/.cache/fluxibri/unsloth-compiled}"
    nohup "$PY" "$UNSLOTH_ROOT/server.py" \
        --host 127.0.0.1 --port "$PORT" \
        --model "$MODEL" --model-name "$MODEL_NAME" \
        --max-seq-length "$MAX_KV_SIZE" --max-kv-size "$MAX_KV_SIZE" \
        --prefill-step-size "$PREFILL_STEP_SIZE" \
        --max-request-bytes "$MAX_REQUEST_BYTES" \
        > "$ROOT/vision-server.log" 2>&1 &
fi

for _ in $(seq 1 120); do
    if curl -fsS -m 2 "http://127.0.0.1:$PORT/health" 2>/dev/null | grep -q '"model_ready":true'; then
        echo "unsloth MLX server ready: http://127.0.0.1:$PORT/v1 ($MODEL)"
        exit 0
    fi
    sleep 1
done
echo "unsloth MLX server did not become ready within 120 s; see $ROOT/vision-server.log" >&2
exit 1
