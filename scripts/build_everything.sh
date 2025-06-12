#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  scripts/build_everything.sh
#
#  High-level Build-Pipeline für Fluxibri:
#    1.  (Optional) lokalen Docker-Registry-Container starten/weiter­verwenden
#    2.  Buildx-Builder mit allen Nodes initialisieren
#    3.  go-llama.cpp via setup_llama_cpp.sh vorbereiten
#    4.  Go-Binaries für alle gewünschten Plattformen mit »ko« kompilieren
#    5.  Docker-Images via »docker buildx bake --push« veröffentlichen
#
#  Aufruf:
#    ./scripts/build_everything.sh [-b BUILDER] [-n NODES_FILE] [-r]
#       -b BUILDER     Name des Buildx-Builders   (default: llmbuilder)
#       -n NODES_FILE  YAML mit Worker-Nodes      (default: infra/nodes.yaml)
#       -r             Registry-Start überspringen (use existing / remote)
#
#  Relevante Umgebungsvariablen:
#       REGISTRY_HOST      default: localhost
#       REGISTRY_PORT      default: 5000
#       KO_DOCKER_REPO     default: ${REGISTRY_HOST}:${REGISTRY_PORT}/llm
#       KO_DEFAULTPLATFORMS default: linux/amd64,linux/arm64
#       TAG                Image-Tag (default: dev  bzw. Git-SHA, s.u.)
# -----------------------------------------------------------------------------
set -euo pipefail
trap 'echo "❌ Build failed in line $LINENO: $BASH_COMMAND" >&2' ERR

# -----------------------------------------------------------------------------#
# 0) Defaults & CLI-Parsing
# -----------------------------------------------------------------------------#
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
START_REGISTRY=1

while getopts ":hb:n:r" opt; do
  case $opt in
    h) sed -n '1,40p' "$0"; exit 0 ;;
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) START_REGISTRY=0 ;;
    *) echo "Unknown option: -$OPTARG" >&2; exit 1 ;;
  esac
done

# -----------------------------------------------------------------------------#
# 1) Grundvoraussetzungen prüfen
# -----------------------------------------------------------------------------#
# --- neue, plugin-kompatible Variante ---
for cmd in docker ss sudo; do
  command -v "$cmd" >/dev/null 2>&1 || { echo "❌ Missing CLI tool: '$cmd'" >&2; exit 1; }
done
# Compose V2 check – akzeptiert Binary **oder** Plugin
if ! docker compose version >/dev/null 2>&1; then
  echo "❌ Docker Compose (v2) plugin not found – install 'docker-compose-plugin'" >&2
  exit 1
 fi
# Buildx ist ein Docker-Unterbefehl – wir testen deshalb so:
docker buildx version >/dev/null 2>&1 \
  || { echo "❌ Docker Buildx plugin not found – install 'docker-buildx-plugin'" >&2; exit 1; }

# -----------------------------------------------------------------------------#
# 2) Registry-Handling
# -----------------------------------------------------------------------------#
port_in_use() { nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" >/dev/null 2>&1; }

if [[ $START_REGISTRY -eq 1 ]]; then
  if docker ps -q -f name=flux-registry | grep -q .; then
    echo "→ Re-using running registry container"
    START_REGISTRY=0
  elif port_in_use; then
    echo "→ Port $REGISTRY_PORT busy – versuche Cleanup"
    scripts/cleanup_registry.sh "$REGISTRY_PORT"
    if port_in_use; then
      REGISTRY_PORT=$((REGISTRY_PORT + 1))
      echo "→ Switched to free port $REGISTRY_PORT"
    fi
  fi

  if [[ $START_REGISTRY -eq 1 ]]; then
    echo "→ Starting local registry on $REGISTRY_HOST:$REGISTRY_PORT"
    REGISTRY_PORT=$REGISTRY_PORT \
      docker compose -f docker-compose.registry.yml up -d
  fi
fi

# -----------------------------------------------------------------------------#
# 3) Buildx-Builder einrichten
# -----------------------------------------------------------------------------#
echo "→ Ensuring Buildx builder '$BUILDER' exists"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE scripts/setup_buildx_builder.sh

# -----------------------------------------------------------------------------#
# 4) go-llama.cpp vorbereiten (inkl. statischer libbinding.a)
# -----------------------------------------------------------------------------#
echo "→ Preparing go-llama.cpp submodule"
scripts/setup_llama_cpp.sh

# -----------------------------------------------------------------------------#
# 5) Ko-Build-Wrapper-Funktion
# -----------------------------------------------------------------------------#
ko_build() {
  local plats=$1; shift
  KO_DEFAULTPLATFORMS="$plats" ko build "$@" || {
    echo "💥 ko build failed – check \$KOCACHE for broken layers" >&2
    exit 1
  }
}

KO_DOCKER_REPO=${KO_DOCKER_REPO:-${REGISTRY_HOST}:${REGISTRY_PORT}/llm}
platforms="${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}"
needs_amd64=0; needs_arm64=0
for p in ${platforms//,/ }; do
  [[ $p == linux/amd64 ]] && needs_amd64=1
  [[ $p == linux/arm64 ]] && needs_arm64=1
done

# -----------------------------------------------------------------------------#
# 6) Go-Binaries mit ko bauen
# -----------------------------------------------------------------------------#
targets=(./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
         ./cmd/worker_big  ./cmd/context_builder ./cmd/energy_manager)

if [[ $needs_amd64 -eq 1 ]]; then
  echo "→ Building amd64 ko-artifacts …"
  ko_build linux/amd64 "${targets[@]}"
fi

if [[ $needs_arm64 -eq 1 ]]; then
  if command -v aarch64-linux-gnu-gcc >/dev/null 2>&1; then
    echo "→ Building arm64 ko-artifacts …"
    CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ \
      ko_build linux/arm64 "${targets[@]}"
  else
    echo "⚠️  Cross-compiler aarch64-linux-gnu-gcc not found – skipping arm64" >&2
  fi
fi

# -----------------------------------------------------------------------------#
# 7) Docker-Images backen & pushen
# -----------------------------------------------------------------------------#
echo "→ docker buildx bake (push)"
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT} \
  TAG=$TAG \
  docker buildx bake --builder "$BUILDER" --push

echo "✅ Build pipeline completed – images tagged '$TAG' 🎉"
