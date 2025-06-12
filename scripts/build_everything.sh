#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  High-level Build-Pipeline für Fluxibri
#
#  1.  (optional) lokalen Registry-Container starten bzw. weiterverwenden
#  2.  Buildx-Builder inkl. Worker-Nodes initialisieren
#  3.  go-llama.cpp vorbereiten (statische libbinding.a)
#  4.  Go-Binaries plattform­übergreifend mit »ko« bauen
#  5.  Docker-Images via »docker buildx bake --push« veröffentlichen
# -----------------------------------------------------------------------------
set -Eeuo pipefail
trap 'echo "❌ Build stopped in ${BASH_SOURCE[0]}:${LINENO} → $BASH_COMMAND" >&2; exit 1' ERR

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
    r) START_REGISTRY=0 ;;          # Registry-Start bewusst überspringen
    *) echo "Unknown option: -$OPTARG" >&2; exit 1 ;;
  esac
done

# --- Prerequisites -----------------------------------------------------------
need() { command -v "$1" &>/dev/null || { echo "❌ Missing: $1" >&2; exit 1; }; }
for c in docker nc ko; do need "$c"; done

docker compose version &>/dev/null || \
  { echo "❌ Compose v2 plugin fehlt → sudo apt install docker-compose-plugin" >&2; exit 1; }
docker buildx version  &>/dev/null || \
  { echo "❌ Buildx plugin fehlt   → sudo apt install docker-buildx-plugin" >&2; exit 1; }

# --- Local registry ----------------------------------------------------------
port_free() { ! nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" &>/dev/null; }

if (( START_REGISTRY )); then
  if docker ps --format '{{.Names}}' | grep -q '^flux-registry$'; then
      echo "→ Using running registry container on $REGISTRY_PORT"
  elif port_free; then
      echo "→ Starting local registry on $REGISTRY_PORT"
      REGISTRY_PORT=$REGISTRY_PORT \
        docker compose -f docker-compose.registry.yml up -d
  else
      echo "→ Port $REGISTRY_PORT busy – using existing process"
  fi
fi

# --- Buildx builder ----------------------------------------------------------
echo "→ Preparing Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE scripts/setup_buildx_builder.sh

# --- go-llama.cpp ------------------------------------------------------------
echo "→ Preparing go-llama.cpp"
scripts/setup_llama_cpp.sh   # <-- hier NUR aufrufen, nicht auswerten
# export flags for all subsequent ko builds
[[ -f third_party/go-llama.cpp/libbinding.a ]] || {
    echo "💥 libbinding.a missing – run setup_llama_cpp.sh first" >&2; exit 1;
}
export CGO_CFLAGS="-I${PWD}/third_party/go-llama.cpp/llama.cpp"
export CGO_LDFLAGS="-L${PWD}/third_party/go-llama.cpp -lbinding"

# --- ko build wrapper --------------------------------------------------------
ko_wrap() { KO_DEFAULTPLATFORMS="$1" ko build "${@:2}"; }

KO_DOCKER_REPO=${KO_DOCKER_REPO:-$REGISTRY_HOST:$REGISTRY_PORT/llm}
platforms=${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}
targets=(./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager})

[[ $platforms == *linux/amd64* ]] && ko_wrap linux/amd64 "${targets[@]}"

if [[ $platforms == *linux/arm64* ]]; then
  if command -v aarch64-linux-gnu-gcc &>/dev/null; then
    CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ \
      ko_wrap linux/arm64 "${targets[@]}"
  else
    echo "⚠️  ARM64 Cross-Compiler fehlt → sudo apt install gcc-aarch64-linux-gnu" >&2
  fi
fi

# --- docker buildx bake ------------------------------------------------------
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
echo "→ docker buildx bake --push (tag=$TAG)"
REGISTRY="$REGISTRY_HOST:$REGISTRY_PORT" TAG="$TAG" \
  docker buildx bake --builder "$BUILDER" --push

echo "✅ Build pipeline finished – images tagged '$TAG'"
