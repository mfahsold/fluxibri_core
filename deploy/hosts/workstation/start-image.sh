#!/usr/bin/env bash
# Start the opt-in loopback image worker on the workstation.
set -euo pipefail

repo=$(cd -- "$(dirname -- "$0")/../../.." && pwd)
worker="$repo/workers/apple-image"
model="${FLUXIBRI_IMAGE_MODEL_DIR:-$repo/models/flux2-klein-4b-q4}"
port="${FLUXIBRI_IMAGE_PORT:-8094}"
backend_port="${FLUXIBRI_IMAGE_BACKEND_PORT:-8294}"
if [[ ! -x "$worker/.venv/bin/python" || ! -d "$model" ]]; then
    printf '%s\n' 'Install the optional MFLUX environment and local model pack first.' >&2
    exit 1
fi
release_args=(
    --release-url "http://127.0.0.1:8090/_fluxibri/unload"
    --release-url "http://127.0.0.1:8095/_fluxibri/unload"
    --release-url "http://127.0.0.1:8096/_fluxibri/unload"
    --release-url "http://127.0.0.1:8099/_fluxibri/unload"
)
worker_args=(
    --model "$model"
    --model-name "${FLUXIBRI_IMAGE_MODEL_NAME:-flux2-klein-4b}"
    --port "$backend_port"
    --max-edge "${FLUXIBRI_IMAGE_RENDER_EDGE:-4096}"
    --steps "${FLUXIBRI_IMAGE_STEPS:-4}"
    --max-reference-edge "${FLUXIBRI_IMAGE_MAX_REFERENCE_EDGE:-4096}"
    "${release_args[@]}"
)
if [[ -n "${FLUXIBRI_IMAGE_GUIDANCE:-}" ]]; then
    worker_args+=(--guidance "$FLUXIBRI_IMAGE_GUIDANCE")
fi
if [[ "${FLUXIBRI_IMAGE_LOW_RAM:-1}" = "0" ]]; then
    worker_args+=(--no-low-ram)
fi
proxy_bin="$repo/build/cargo.noindex/release/fluxibri-on-demand"
proxy_args=(
    --host 127.0.0.1 --port "$port"
    --backend-host 127.0.0.1 --backend-port "$backend_port"
    --idle-seconds "${FLUXIBRI_ON_DEMAND_IDLE_SECONDS:-900}"
    --start-timeout "${FLUXIBRI_ON_DEMAND_START_TIMEOUT:-300}"
    "${release_args[@]}"
    --
    "$worker/.venv/bin/python" "$worker/server.py" "${worker_args[@]}"
)
if [[ -x "$proxy_bin" && "${FLUXIBRI_ON_DEMAND_PYTHON:-0}" != "1" ]]; then
    exec "$proxy_bin" "${proxy_args[@]}"
fi
exec "${FLUXIBRI_PYTHON:-python3}" "$repo/workers/on_demand.py" "${proxy_args[@]}"
