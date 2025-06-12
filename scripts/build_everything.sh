#!/usr/bin/env bash
# ---------------------------------------------------------------------------
#  Fluxibri CI: builds all images locally OR verteilt (Buildx)
# ---------------------------------------------------------------------------
set -Eeuo pipefail
trap 'echo "❌ Build stopped at ${BASH_SOURCE[0]}:${LINENO} → $BASH_COMMAND" >&2' ERR

# ── CLI / Defaults ──────────────────────────────────────────────────────────
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
START_REGISTRY=1
while getopts ":hb:n:r" o; do
  case $o in
    h) sed -n '1,100p' "$0"; exit 0 ;;
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) START_REGISTRY=0 ;;
  esac
done

# ── prerequisite checks ─────────────────────────────────────────────────────
for c in docker nc ko; do command -v "$c" >/dev/null; done
docker compose version >/dev/null
docker buildx   version >/dev/null

# ── local registry (optional) ───────────────────────────────────────────────
port_free(){ ! nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" &>/dev/null; }
if (( START_REGISTRY )); then
  if ! docker ps -q -f name=flux-registry | grep -q . && port_free; then
    echo "→ starting local registry on port $REGISTRY_PORT"
    REGISTRY_PORT=$REGISTRY_PORT docker compose -f docker-compose.registry.yml up -d
  else
    echo "→ using running registry container on $REGISTRY_PORT"
  fi
fi
[[ -z ${KO_DOCKER_REPO:-} ]] && \ export KO_DOCKER_REPO="$REGISTRY_HOST:$REGISTRY_PORT/llm"

# ── buildx builder ──────────────────────────────────────────────────────────
echo "→ preparing Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE source scripts/setup_buildx_builder.sh
echo "→ Buildx builder ready"

# ── go-llama.cpp (build + env export) ───────────────────────────────────────
echo "→ preparing go-llama.cpp"
scripts/setup_llama_cpp.sh                 # mit Log-Ausgabe
source <(scripts/setup_llama_cpp.sh --export)

# ── ko build (multi-arch) ───────────────────────────────────────────────────
KO_DOCKER_REPO=${KO_DOCKER_REPO:-$REGISTRY_HOST:$REGISTRY_PORT/llm}
targets=(./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager})
platforms=${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}

ko_build() {
  local plat=$1
  echo "→ ko build ($plat)"
  KO_DEFAULTPLATFORMS="$plat" ko build "${targets[@]}"
}

[[ $platforms == *linux/amd64* ]] && ko_build linux/amd64

if [[ $platforms == *linux/arm64* ]]; then
  if command -v aarch64-linux-gnu-gcc &>/dev/null; then
    CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ ko_build linux/arm64
  else
    echo "⚠️  cross-compiler gcc-aarch64-linux-gnu not installed – skipping arm64"
  fi
fi

# ── docker buildx bake (final images) ───────────────────────────────────────
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
echo "→ docker buildx bake (tag=$TAG)"
REGISTRY="$REGISTRY_HOST:$REGISTRY_PORT" TAG="$TAG" \
  docker buildx bake --builder "$BUILDER" --push
echo "✅ Build pipeline finished – images tagged '$TAG'"
