#!/bin/sh
set -eu

ROOT="$(cd "$(dirname "$0")" && pwd)"
PORT="${PIXELART_PORT:-8096}"
PYTHON="$ROOT/.venv/bin/python"

if [ "${1:-}" = "prepare" ]; then
  uv venv "$ROOT/.venv" --python 3.12
  uv pip install --python "$PYTHON" \
    "git+https://github.com/rhinoc/xpixel-flux2.git[mlx]" Pillow
  exit 0
fi

if [ ! -x "$PYTHON" ] || ! "$PYTHON" -c 'import xpixel' >/dev/null 2>&1; then
  echo "Pixel-art renderer is not installed. Run: workers/pixelart/start.sh prepare" >&2
  exit 1
fi

if ! curl -fsS -m 2 "http://127.0.0.1:$PORT/v1/models" >/dev/null 2>&1; then
  nohup "$PYTHON" "$ROOT/server.py" --port "$PORT" \
    > "$ROOT/pixelart-server.log" 2>&1 &
fi

for _ in $(seq 1 30); do
  if curl -fsS -m 2 "http://127.0.0.1:$PORT/v1/models" \
    | grep -q 'pixelart-xpixel'; then
    echo "pixel-art worker ready: http://127.0.0.1:$PORT/v1"
    exit 0
  fi
  sleep 1
done

echo "pixel-art worker did not become ready; see $ROOT/pixelart-server.log" >&2
exit 1
