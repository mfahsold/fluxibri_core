#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  High-level Build Pipeline ❚ Fluxibri
# -----------------------------------------------------------------------------
set -Eeuo pipefail
trap 'echo "❌ Build stopped at ${BASH_SOURCE[0]}:${LINENO} → $BASH_COMMAND" >&2' ERR

# --- CLI / Defaults ----------------------------------------------------------
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
START_REGISTRY=1

while getopts ":hb:n:r" o; do
  case $o in
    h) sed -n '1,60p' "$0"; exit 0 ;;
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) START_REGISTRY=0 ;;
  esac
done

# --- Tools check -------------------------------------------------------------
for c in docker nc ko; do
  command -v "$c" >/dev/null || { echo "❌ $c not found"; exit 1; }
done
docker compose version >/dev/null
docker buildx   version >/dev/null

# --- Registry ----------------------------------------------------------------
port_free() { ! nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" &>/dev/null; }

if (( START_REGISTRY )); then
  if ! docker ps -q -f name=flux-registry | grep -q . && port_free; then
    REGISTRY_PORT=$REGISTRY_PORT \
      docker compose -f docker-compose.registry.yml up -d
  else
    echo "→ Using running registry container on $REGISTRY_PORT"
  fi
fi

# --- Buildx-Builder ----------------------------------------------------------
echo "→ Preparing Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE scripts/setup_buildx_builder.sh

# --- go-llama.cpp (liefert CGO-Exports) --------------------------------------
echo "→ Preparing go-llama.cpp"
eval "$(scripts/setup_llama_cpp.sh --export)"

# --- ko Build ----------------------------------------------------------------
KO_DOCKER_REPO=${KO_DOCKER_REPO:-$REGISTRY_HOST:$REGISTRY_PORT/llm}
targets=(
  ./cmd/worker_small
  ./cmd/retriever
  ./cmd/orchestrator
  ./cmd/worker_big
  ./cmd/context_builder
  ./cmd/energy_manager
)

platforms=${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}
ko_build() { KO_DEFAULTPLATFORMS="$1" ko build "${targets[@]}"; }

[[ $platforms == *linux/amd64* ]] && ko_build linux/amd64

if [[ $platforms == *linux/arm64* ]]; then
  if command -v aarch64-linux-gnu-gcc &>/dev/null; then
    CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ ko_build linux/arm64
  else
    echo "⚠️  gcc-aarch64-linux-gnu not found – skipping arm64"
  fi
fi

# --- Docker bake -------------------------------------------------------------
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
echo "→ docker buildx bake --push (tag=$TAG)"
REGISTRY="$REGISTRY_HOST:$REGISTRY_PORT" TAG="$TAG" \
  docker buildx bake --builder "$BUILDER" --push

echo "✅ Build pipeline finished – images tagged '$TAG'"
