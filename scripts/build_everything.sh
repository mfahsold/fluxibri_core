#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  scripts/build_everything.sh
#
#  Startet lokalen Registry-Container (optional), richtet Buildx-Builder ein,
#  kümmert sich um go-llama.cpp via setup_llama_cpp.sh, cross-kompiliert Go-Binaries
#  für amd64 und arm64 mit ko und baut anschließend alle Docker-Images.
#
#  Usage: ./scripts/build_everything.sh [-b BUILDER] [-n NODES_FILE] [-r]
#    -b BUILDER      Name des Buildx-Builders (default: llmbuilder)
#    -n NODES_FILE   YAML-Datei mit Worker-Nodes (default: infra/nodes.yaml)
#    -r              Registry-Start überspringen
#
#  Environment:
#    REGISTRY_HOST, REGISTRY_PORT, KO_DOCKER_REPO, KO_DEFAULTPLATFORMS, TAG
# -----------------------------------------------------------------------------
set -euo pipefail
trap 'echo "❌ Build failed at line $LINENO: $BASH_COMMAND" >&2' ERR

# Defaults
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
START_REGISTRY=1

# Parse CLI args
while getopts ":hb:n:r" opt; do
  case $opt in
    h) exec sed -n '1,30p' "$0" && exit 0 ;;  # show usage from header
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) START_REGISTRY=0 ;;
    *) echo "Unknown option: -$OPTARG" >&2 ; exit 1 ;;
  esac
done

# Check prerequisites
for cmd in docker docker-compose docker buildx ss sudo; do
  command -v $cmd >/dev/null 2>&1 || { echo "$cmd is required" >&2; exit 1; }
done

# Helper: check if port is in use
port_in_use() {
  nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" >/dev/null 2>&1
}

# Start or reuse local registry
if [[ $START_REGISTRY -eq 1 ]]; then
  if docker ps -q -f name=flux-registry | grep -q .; then
    echo "→ Using existing registry container"
    START_REGISTRY=0
  elif port_in_use; then
    echo "→ Port $REGISTRY_PORT busy, cleaning up…"
    ./scripts/cleanup_registry.sh $REGISTRY_PORT
    if port_in_use; then
      REGISTRY_PORT=$((REGISTRY_PORT+1))
      echo "→ Using alternate port: $REGISTRY_PORT"
    fi
  fi
  if [[ $START_REGISTRY -eq 1 ]]; then
    echo "→ Starting registry on $REGISTRY_HOST:$REGISTRY_PORT"
    REGISTRY_PORT=$REGISTRY_PORT docker compose -f docker-compose.registry.yml up -d
  fi
fi

# Buildx-Builder einrichten
echo "→ Setting up Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE ./scripts/setup_buildx_builder.sh

# Go-llama.cpp vorbereiten
echo "→ Preparing go-llama.cpp"
./scripts/setup_llama_cpp.sh

# Ko-Repository
KO_DOCKER_REPO=${KO_DOCKER_REPO:-${REGISTRY_HOST}:${REGISTRY_PORT}/llm}

# Plattformen erkennen
platforms="${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}"
amd64=0; arm64=0
for p in ${platforms//,/ }; do
  [[ "$p" == linux/amd64 ]] && amd64=1
  [[ "$p" == linux/arm64 ]] && arm64=1
done

# Build Go-Binaries mit ko
if [[ $amd64 -eq 1 ]]; then
  echo "→ Building amd64 binaries…"
  KO_DEFAULTPLATFORMS=linux/amd64 ko build ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
    ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
fi

if [[ $arm64 -eq 1 ]]; then
  echo "→ Building arm64 binaries…"
  if command -v aarch64-linux-gnu-gcc >/dev/null 2>&1; then
    CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ \
      KO_DEFAULTPLATFORMS=linux/arm64 ko build ./cmd/worker_small ./cmd/retriever \
      ./cmd/orchestrator ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
  else
    echo "⚠️ gcc-aarch64-linux-gnu not found, skipping arm64 build" >&2
  fi
fi

# Bake & push Docker-Images
echo "→ Building & pushing Docker images…"
REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT} TAG=${TAG:-dev} \
  docker buildx bake --builder "$BUILDER" --push

echo "✅ All done!"
