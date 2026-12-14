#!/bin/sh
# Unified Apple Silicon MLX worker (text + vision): mlx-vlm's OpenAI-compatible
# server on :8090, serving Gemma 4 12B 4-bit for both MODEL_LARGE (text/logic/
# tool-calling) and Mac-side vision. Weights land in the Hugging Face cache on
# first run and never in the repo.
#
# Note: MLX_DRAFT_MODEL defaults to off because mlx-vlm 0.8.1's speculative
# path bypasses logit_bias (needed to enforce Gemma 4's suppress_tokens for
# <image|>/<audio|>). Set MLX_DRAFT_MODEL=mlx-community/gemma-4-12B-it-qat-assistant-4bit
# once upstream applies logits_processors during speculative verification.
#
#   ./start.sh prepare    # create the venv without starting or loading a model
#   ./start.sh            # bring the server up (creates the venv once)
#   ./start.sh stop       # take it down
set -eu

ROOT="$(cd "$(dirname "$0")" && pwd)"
PORT="${MLX_PORT:-${VISION_PORT:-8090}}"
MODEL="${MLX_MODEL:-${VISION_MODEL:-mlx-community/gemma-4-12B-it-4bit}}"
DRAFT_MODEL="${MLX_DRAFT_MODEL:-}"
MAX_KV_SIZE="${MLX_MAX_KV_SIZE:-8192}"

if [ "${1:-}" = "stop" ]; then
    if pkill -f "mlx_vlm server.*--port $PORT"; then
        echo "mlx server stopped (:$PORT)"
    else
        echo "no mlx server was running on :$PORT"
    fi
    exit 0
fi

if [ ! -x "$ROOT/.venv/bin/python" ] ||
   ! "$ROOT/.venv/bin/python" -c 'import mlx_vlm' >/dev/null 2>&1; then
    if ! command -v uv >/dev/null 2>&1; then
        echo "Install uv to prepare the Apple Vision worker." >&2
        exit 1
    fi
    echo "creating the apple-vision venv (mlx-vlm, one time)…"
    if [ ! -x "$ROOT/.venv/bin/python" ]; then
        uv venv "$ROOT/.venv" --python 3.12
    fi
    uv pip install --python "$ROOT/.venv/bin/python" mlx-vlm
fi
if [ "${1:-}" = "prepare" ]; then
    exit 0
fi

if curl -fsS -m 2 "http://127.0.0.1:$PORT/v1/models" >/dev/null 2>&1; then
    echo "mlx server already answering on :$PORT"
    exit 0
fi

set -- -m mlx_vlm server \
    --model "$MODEL" \
    --port "$PORT" \
    --host 127.0.0.1 \
    --max-num-seqs 1 \
    --max-kv-size "$MAX_KV_SIZE"

if [ -n "$DRAFT_MODEL" ] && [ "$DRAFT_MODEL" != "none" ]; then
    set -- "$@" --draft-model "$DRAFT_MODEL" --draft-kind mtp
fi

nohup "$ROOT/.venv/bin/python" "$@" \
    > "$ROOT/vision-server.log" 2>&1 &

for _ in $(seq 1 120); do
    if curl -fsS -m 2 "http://127.0.0.1:$PORT/health" 2>/dev/null | grep -q '"model_ready":true'; then
        echo "mlx server ready: http://127.0.0.1:$PORT/v1 ($MODEL)"
        exit 0
    fi
    sleep 1
done
echo "mlx server did not become ready within 120 s; see $ROOT/vision-server.log" >&2
exit 1
