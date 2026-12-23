#!/usr/bin/env bash
# Unsloth Core MLX worker (production unified Gemma + text pilot)
#
# The bare-metal, headless runtime behind the standard worker contract. It
# serves text models (optional small Llama pilot on :8099) and MLX vision
# models (production unified Gemma 4 12B on :8090 through on_demand.py).
#
#   ./start.sh prepare   # create the isolated venv, no model download
#   ./start.sh fetch     # explicit operator model download (network)
#   ./start.sh serve     # foreground OpenAI-compatible backend (offline)
#   ./start.sh proxy     # on-demand proxy on :8099 -> backend :8299
#
# Only Unsloth Core (unsloth) is installed. Unsloth Studio/Desktop are neither
# installed nor launched: no UI, no built-in tools, no LAN/remote listener.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$ROOT/../.." && pwd)"
VENV="$ROOT/.venv"
PY="$VENV/bin/python"
UNSLOTH_VERSION="${UNSLOTH_VERSION:-2026.12.14}"
MODEL="${UNSLOTH_MODEL:-mlx-community/Llama-3.2-1B-Instruct-4bit}"
MODEL_NAME="${UNSLOTH_MODEL_NAME:-unsloth-mlx}"
PORT="${UNSLOTH_PORT:-8099}"
BACKEND_PORT="${UNSLOTH_BACKEND_PORT:-8299}"
MAX_SEQ_LENGTH="${UNSLOTH_MAX_SEQ_LENGTH:-4096}"
MAX_KV_SIZE="${UNSLOTH_MAX_KV_SIZE:-${MLX_MAX_KV_SIZE:-8192}}"
PREFILL_STEP_SIZE="${UNSLOTH_PREFILL_STEP_SIZE:-${PREFILL_STEP_SIZE:-512}}"
MAX_REQUEST_BYTES="${UNSLOTH_MAX_REQUEST_BYTES:-8388608}"
MAX_OUTPUT_TOKENS="${UNSLOTH_MAX_OUTPUT_TOKENS:-8192}"
IDLE_SECONDS="${FLUXIBRI_ON_DEMAND_IDLE_SECONDS:-900}"
START_TIMEOUT="${FLUXIBRI_ON_DEMAND_START_TIMEOUT:-300}"

prepare_venv() {
    if [[ -x "$PY" ]] && "$PY" -c 'from importlib.metadata import version; import sys; sys.exit(version("unsloth") != sys.argv[1])' "$UNSLOTH_VERSION" >/dev/null 2>&1; then
        return 0
    fi
    if ! command -v uv >/dev/null 2>&1; then
        echo "Install uv to prepare the Unsloth Core MLX worker: https://docs.astral.sh/uv/" >&2
        exit 1
    fi
    echo "creating the isolated Unsloth Core venv (unsloth==$UNSLOTH_VERSION)…" >&2
    if [[ ! -x "$PY" ]]; then
        uv venv "$VENV" --python 3.12
    fi
    uv pip install --python "$PY" "unsloth==$UNSLOTH_VERSION"
}

ensure_venv() {
    if [[ ! -x "$PY" ]] || ! "$PY" -c 'from importlib.metadata import version; import sys; sys.exit(version("unsloth") != sys.argv[1])' "$UNSLOTH_VERSION" >/dev/null 2>&1; then
        echo "Unsloth Core $UNSLOTH_VERSION is not prepared; run: $0 prepare" >&2
        exit 1
    fi
}

model_is_local() {
    [[ -d "$MODEL" ]]
}

fetch_model() {
    prepare_venv
    if model_is_local; then
        echo "local model directory already present: $MODEL"
        return 0
    fi
    echo "fetching $MODEL into the Hugging Face cache (explicit network step)…" >&2
    HF_HUB_DISABLE_TELEMETRY=1 "$PY" - "$MODEL" <<'PY'
import sys
from huggingface_hub import snapshot_download
path = snapshot_download(sys.argv[1])
print("model snapshot:", path)
PY
}

server_args() {
    printf '%s\n' \
        --host 127.0.0.1 \
        --port "$BACKEND_PORT" \
        --model "$MODEL" \
        --model-name "$MODEL_NAME" \
        --max-seq-length "$MAX_SEQ_LENGTH" \
        --max-kv-size "$MAX_KV_SIZE" \
        --prefill-step-size "$PREFILL_STEP_SIZE" \
        --max-request-bytes "$MAX_REQUEST_BYTES" \
        --max-output-tokens "$MAX_OUTPUT_TOKENS"
}

case "${1:-serve}" in
    prepare)
        prepare_venv
        ;;
    fetch)
        fetch_model
        ;;
    serve)
        ensure_venv
        ARGS=()
        while IFS= read -r line; do ARGS+=("$line"); done < <(server_args)
        export HF_HUB_OFFLINE=1
        export TRANSFORMERS_OFFLINE=1
        export HF_HUB_DISABLE_TELEMETRY=1
        export TOKENIZERS_PARALLELISM=false
        export UNSLOTH_COMPILE_LOCATION="${UNSLOTH_COMPILE_LOCATION:-$HOME/.cache/fluxibri/unsloth-compiled}"
        exec "$PY" "$ROOT/server.py" "${ARGS[@]}"
        ;;
    proxy)
        ensure_venv
        SERVE_ARGS=()
        while IFS= read -r line; do SERVE_ARGS+=("$line"); done < <(server_args)
        # The proxy starts `server.py` directly with the backend port; keep
        # the model offline during the whole lifecycle, including preload.
        export HF_HUB_OFFLINE=1
        export TRANSFORMERS_OFFLINE=1
        export HF_HUB_DISABLE_TELEMETRY=1
        export TOKENIZERS_PARALLELISM=false
        export UNSLOTH_COMPILE_LOCATION="${UNSLOTH_COMPILE_LOCATION:-$HOME/.cache/fluxibri/unsloth-compiled}"
        exec "${FLUXIBRI_PYTHON:-python3}" "$REPO/workers/on_demand.py" \
            --host 127.0.0.1 --port "$PORT" \
            --backend-host 127.0.0.1 --backend-port "$BACKEND_PORT" \
            --idle-seconds "$IDLE_SECONDS" \
            --start-timeout "$START_TIMEOUT" \
            -- "$PY" "$ROOT/server.py" "${SERVE_ARGS[@]}"
        ;;
    *)
        echo "usage: $0 {prepare|fetch|serve|proxy}" >&2
        exit 2
        ;;
esac
