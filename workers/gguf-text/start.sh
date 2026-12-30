#!/bin/sh
# llama.cpp GGUF text worker on :8095: serves a GGUF pack for multi-agent
# work (SmolSwarm-9B by default). Powergate routes the `smolswarm-9b` alias
# here as a text channel; Pi's swarm members reach it through the gate, never
# directly. Weights live in models/ and never enter Git.
#
#   ./start.sh            # bring the server up (foreground)
#   ./start.sh stop       # take it down
#
# The default profile is gentle (2 slots) because the workstation must stay
# responsive. A four-member swarm batch profile is opt-in:
#
#   GGUF_SLOTS=4 GGUF_CTX=262144 ./start.sh
#
#   GGUF_MODEL=/path/to/pack.gguf   serve another pack
#   GGUF_ALIAS=name                 advertise another model name
#   GGUF_CTX=65536                  total context across all slots
#   GGUF_SLOTS=2                    parallel slots (one per active member)
#   LLAMA_SERVER=llama-server       llama.cpp binary (Homebrew by default)
set -eu

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
PORT="${GGUF_PORT:-8095}"
BACKEND_PORT="${GGUF_BACKEND_PORT:-8295}"
MODEL="${GGUF_MODEL:-$ROOT/models/smolswarm-9b/SmolSwarm-9B-Mixed-Q4_K_XL.gguf}"
ALIAS="${GGUF_ALIAS:-smolswarm-9b}"
CTX="${GGUF_CTX:-65536}"
SLOTS="${GGUF_SLOTS:-2}"
LLAMA_SERVER="${LLAMA_SERVER:-llama-server}"

if [ "${1:-}" = "stop" ]; then
    if pkill -f "(fluxibri-on-demand|on_demand\.py).*--port[ =]$PORT([^0-9]|\$)"; then
        echo "gguf worker proxy stopped (:$PORT)"
    else
        echo "no gguf worker proxy was running on :$PORT"
    fi
    exit 0
fi

if [ ! -f "$MODEL" ]; then
    echo "model pack not found: $MODEL" >&2
    echo "download it into models/ first (see docs/models.md), or set GGUF_MODEL" >&2
    exit 1
fi

# The sampling and template flags follow the SmolSwarm recipe: jinja chat
# template, no vision projector, flash attention, q8 KV cache. The recipe
# keeps thinking disabled at the request level (enable_thinking=False).
# The on-demand proxy keeps this port listening and starts/stops the engine.
exec "${FLUXIBRI_PYTHON:-python3}" "$ROOT/workers/on_demand.py" \
    --host 127.0.0.1 --port "$PORT" \
    --backend-host 127.0.0.1 --backend-port "$BACKEND_PORT" \
    --idle-seconds "${FLUXIBRI_ON_DEMAND_IDLE_SECONDS:-900}" \
    --start-timeout "${FLUXIBRI_ON_DEMAND_START_TIMEOUT:-300}" \
    -- \
    "$LLAMA_SERVER" -m "$MODEL" \
    --alias "$ALIAS" --jinja --no-mmproj \
    -ngl 999 -fa on -ctk q8_0 -ctv q8_0 \
    -c "$CTX" -np "$SLOTS" --ctx-checkpoints "$SLOTS" \
    --host 127.0.0.1 --port "$BACKEND_PORT"
