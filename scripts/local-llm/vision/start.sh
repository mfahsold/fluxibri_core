#!/bin/sh
# The vision channel: mlx-vlm's OpenAI-compatible server on :8081, the door
# the gate routes image-bearing turns to (MODEL_VISION). Weights land in the
# Hugging Face cache on first run and never in the repository.
#
#   ./start.sh            # bring the server up (creates the venv once)
#   ./start.sh stop       # take it down
set -eu

ROOT="$(cd "$(dirname "$0")" && pwd)"
PORT="${VISION_PORT:-8081}"
MODEL="${VISION_MODEL:-mlx-community/Qwen2.5-VL-3B-Instruct-4bit}"

if [ "${1:-}" = "stop" ]; then
    if pkill -f "mlx_vlm server.*--port $PORT"; then
        echo "vision server stopped"
    else
        echo "no vision server was running"
    fi
    exit 0
fi

if [ ! -x "$ROOT/.venv/bin/python" ]; then
    echo "creating the vision venv (mlx-vlm, one time)…"
    uv venv "$ROOT/.venv" --python 3.12
    uv pip install --python "$ROOT/.venv/bin/python" mlx-vlm
fi

if curl -fsS -m 2 "http://127.0.0.1:$PORT/v1/models" >/dev/null 2>&1; then
    echo "vision server already answering on :$PORT"
    exit 0
fi

nohup "$ROOT/.venv/bin/python" -m mlx_vlm server \
    --model "$MODEL" --port "$PORT" --host 127.0.0.1 \
    > "$ROOT/vision-server.log" 2>&1 &

for _ in $(seq 1 60); do
    if curl -fsS -m 2 "http://127.0.0.1:$PORT/v1/models" >/dev/null 2>&1; then
        echo "vision server up: http://127.0.0.1:$PORT/v1 ($MODEL)"
        exit 0
    fi
    sleep 1
done
echo "vision server did not answer within 60 s; see $ROOT/vision-server.log" >&2
exit 1
