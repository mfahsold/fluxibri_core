#!/bin/sh
set -eu

ROOT="$(cd "$(dirname "$0")" && pwd)"
PORT="${PIXELART_PORT:-8096}"
BACKEND_PORT="${PIXELART_BACKEND_PORT:-8296}"
PYTHON="$ROOT/.venv/bin/python"
PROXY="${FLUXIBRI_PYTHON:-python3} $ROOT/../../workers/on_demand.py"
PIDFILE="$ROOT/pixelart-proxy.pid"

if [ "${1:-}" = "prepare" ]; then
  uv venv "$ROOT/.venv" --python 3.12
  uv pip install --python "$PYTHON" \
    "git+https://github.com/rhinoc/xpixel-flux2.git[mlx]" Pillow
  exit 0
fi

if [ "${1:-}" = "stop" ]; then
  if [ -f "$PIDFILE" ]; then
    kill "$(cat "$PIDFILE")" 2>/dev/null || true
    rm -f "$PIDFILE"
  fi
  exit 0
fi

if [ ! -x "$PYTHON" ] || ! "$PYTHON" -c 'import xpixel' >/dev/null 2>&1; then
  echo "Pixel-art renderer is not installed. Run: workers/pixelart/start.sh prepare" >&2
  exit 1
fi

if ! curl -fsS -m 2 "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1; then
  nohup sh -c "exec $PROXY --host 127.0.0.1 --port $PORT \
    --backend-host 127.0.0.1 --backend-port $BACKEND_PORT \
    --idle-seconds ${FLUXIBRI_ON_DEMAND_IDLE_SECONDS:-900} \
    --start-timeout ${FLUXIBRI_ON_DEMAND_START_TIMEOUT:-300} \
    -- $PYTHON $ROOT/server.py --port $BACKEND_PORT --gradient-fallback" \
    > "$ROOT/pixelart-server.log" 2>&1 &
  echo $! > "$PIDFILE"
fi

for _ in $(seq 1 30); do
  if curl -fsS -m 2 "http://127.0.0.1:$PORT/healthz" \
    | grep -q '"on_demand"'; then
    echo "pixel-art worker proxy ready: http://127.0.0.1:$PORT/v1"
    exit 0
  fi
  sleep 1
done

echo "pixel-art worker did not become ready; see $ROOT/pixelart-server.log" >&2
exit 1
