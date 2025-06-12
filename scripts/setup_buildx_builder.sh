#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  scripts/build_everything.sh – one‑shot builder for the whole Fluxibri stack
# -----------------------------------------------------------------------------
#  Pipeline‑Steps
#    1.  (optional) start or re‑use a local registry container on $REGISTRY_PORT
#    2.  ensure a working Buildx builder (multi‑node if desired)
#    3.  prepare the go‑llama.cpp sub‑module (static libbinding.a)
#    4.  compile Go binaries for the requested platforms via **ko**
#    5.  bake & push all Docker images via **docker buildx bake**
#
#  Usage
#    ./scripts/build_everything.sh [-b BUILDER] [-n NODES_FILE] [-r]
#       -b BUILDER     name of the Buildx builder   (default: llmbuilder)
#       -n NODES_FILE  YAML with worker nodes       (default: infra/nodes.yaml)
#       -r             skip starting the local registry (use existing/remote)
#
#  Relevant env‑vars (all have sane defaults)
#       REGISTRY_HOST       default: localhost
#       REGISTRY_PORT       default: 5000
#       KO_DOCKER_REPO      default: ${REGISTRY_HOST}:${REGISTRY_PORT}/llm
#       KO_DEFAULTPLATFORMS default: linux/amd64,linux/arm64
#       TAG                 image tag (default: git‑sha || dev)
# -----------------------------------------------------------------------------
set -euo pipefail
trap 'echo "❌  Build failed at line $LINENO: $BASH_COMMAND" >&2' ERR

# -----------------------------------------------------------------------------
# 0) Defaults & CLI arguments
# -----------------------------------------------------------------------------
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
START_REGISTRY=1

while getopts ":hb:n:r" opt; do
  case $opt in
    h) sed -n '1,60p' "$0"; exit 0 ;;
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) START_REGISTRY=0 ;;
    *) echo "Unknown option: -$OPTARG" >&2; exit 1 ;;
  esac
done

# -----------------------------------------------------------------------------
# 1) Prerequisite checks (docker CLI family)
# -----------------------------------------------------------------------------
for cmd in docker sudo ss; do
  command -v "$cmd" >/dev/null 2>&1 || { echo "❌  Missing CLI tool: '$cmd'" >&2; exit 1; }
done

if ! docker compose version >/dev/null 2>&1; then
  echo "❌  Docker *Compose* plugin (v2) not found – install package 'docker-compose-plugin'" >&2
  exit 1
fi

if ! docker buildx version >/dev/null 2>&1; then
  echo "❌  Docker *Buildx* plugin not found – install package 'docker-buildx-plugin'" >&2
  exit 1
fi

# -----------------------------------------------------------------------------
# 2) Local registry helper (only if requested)
# -----------------------------------------------------------------------------
port_free() { ! ss -tln | grep -q ":$REGISTRY_PORT " ; }

if [[ $START_REGISTRY -eq 1 ]]; then
  if docker ps -q -f name=flux-registry | grep -q .; then
    echo "→ Re‑using existing registry container on $REGISTRY_PORT"
    START_REGISTRY=0
  elif ! port_free; then
    echo "→ Port $REGISTRY_PORT already in use – attempt cleanup"
    scripts/cleanup_registry.sh "$REGISTRY_PORT" || true
    if ! port_free; then
      REGISTRY_PORT=$((REGISTRY_PORT+1))
      echo "→ Switching to free port $REGISTRY_PORT"
    fi
  fi

  if [[ $START_REGISTRY -eq 1 ]]; then
    echo "→ Starting registry container on $REGISTRY_HOST:$REGISTRY_PORT"
    REGISTRY_PORT=$REGISTRY_PORT docker compose -f docker-compose.registry.yml up -d
  fi
fi

# -----------------------------------------------------------------------------
# 3) Ensure a working Buildx builder with optional remote nodes
# -----------------------------------------------------------------------------
BUILDER=$BUILDER NODES_FILE=$NODES_FILE scripts/setup_buildx_builder.sh

# -----------------------------------------------------------------------------
# 4) Prepare go‑llama.cpp (libbinding.a, headers, go.mod replace)
# -----------------------------------------------------------------------------
./scripts/setup_llama_cpp.sh

# -----------------------------------------------------------------------------
# 5) Helper – run *ko build* with proper platform list
# -----------------------------------------------------------------------------
ko_build() {
  local plats=$1; shift
  KO_DEFAULTPLATFORMS="$plats" ko build "$@" || {
    echo "💥  ko build failed (platform $plats)" >&2
    exit 1
  }
}

KO_DOCKER_REPO=${KO_DOCKER_REPO:-${REGISTRY_HOST}:${REGISTRY_PORT}/llm}
PLATFORMS="${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}"

# split platform list into flags
needs_amd64=0; needs_arm64=0
for p in ${PLATFORMS//,/ }; do
  [[ $p == linux/amd64 ]] && needs_amd64=1
  [[ $p == linux/arm64 ]] && needs_arm64=1
done

TARGETS=(
  ./cmd/worker_small
  ./cmd/retriever
  ./cmd/orchestrator
  ./cmd/worker_big
  ./cmd/context_builder
  ./cmd/energy_manager
)

if [[ $needs_amd64 -eq 1 ]]; then
  echo "→ Building ko artifacts for linux/amd64"
  ko_build linux/amd64 "${TARGETS[@]}"
fi

if [[ $needs_arm64 -eq 1 ]]; then
  if command -v aarch64-linux-gnu-gcc >/dev/null 2>&1; then
    echo "→ Building ko artifacts for linux/arm64 (cross‑compile)"
    CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ \
      ko_build linux/arm64 "${TARGETS[@]}"
  else
    echo "⚠️  Cross‑compiler 'aarch64-linux-gnu-gcc' not found – skipping arm64 build" >&2
  fi
fi

# -----------------------------------------------------------------------------
# 6) Final bake – build & push all images described in docker‑bake.hcl
# -----------------------------------------------------------------------------
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
REGISTRY="${REGISTRY_HOST}:${REGISTRY_PORT}"

echo "→ docker buildx bake --push (tag: $TAG)"
docker buildx bake --builder "$BUILDER" --push \
  --set *.tags="$REGISTRY/fluxibri:${TAG}"

echo "✅  Build pipeline finished – images are available under $REGISTRY (tag=$TAG)"
