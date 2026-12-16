#!/usr/bin/env bash
# Start the opt-in loopback image worker on the workstation.
set -euo pipefail

repo=$(cd -- "$(dirname -- "$0")/../../.." && pwd)
worker="$repo/workers/apple-image"
model="${FLUXIBRI_IMAGE_MODEL_DIR:-$repo/models/flux2-klein-4b-q4}"
if [[ ! -x "$worker/.venv/bin/python" || ! -d "$model" ]]; then
    printf '%s\n' 'Install the optional MFLUX environment and local model pack first.' >&2
    exit 1
fi
exec "$worker/.venv/bin/python" "$worker/server.py" \
    --model "$model" --port "${FLUXIBRI_IMAGE_PORT:-8094}" \
    --max-edge "${FLUXIBRI_IMAGE_RENDER_EDGE:-1536}"
