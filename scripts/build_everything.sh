#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  End-to-End-Build-Pipeline  (Host: Linux amd64)
#
#  • baut/aktualisiert  go-llama.cpp  (CGO-Stub   → libbinding.a)
#  • richtet einen lokalen Docker-Registry-Container ein (registry:2)
#  • erstellt/konfiguriert den Buildx-Builder  + optionale Remote-Worker
#  • baut alle Go-Binaries mit   ko build   ( pro Arch setzt es CGO_LDFLAGS )
#  • schiebt resultierende Images via  docker buildx bake  in die Registry
#
#  Aufruf-Beispiele
#  ----------------
#    scripts/build_everything.sh                 # normaler Build
#    scripts/build_everything.sh -r              # nutzt vorhandene Registry
#    TAG=pr-42  scripts/build_everything.sh      # eigenen Tag pushen
# -----------------------------------------------------------------------------

set -Eeuo pipefail
trap 'echo -e "\n❌ build stopped @ $LINENO: $BASH_COMMAND" >&2' ERR

# ── CLI-Optionen ───────────────────────────────────────────────────────
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
AUTO_REGISTRY=1   # -r  →  Registry *nicht* automatisch starten

while getopts ":hb:n:r" opt; do
  case $opt in
    h) sed -n '1,120p' "$0"; exit 0 ;;
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) AUTO_REGISTRY=0 ;;
    *) echo "Usage: $0 [-b builder] [-n nodes.yaml] [-r]" >&2; exit 1 ;;
  esac
done

# ── Grund-Werkzeuge prüfen ─────────────────────────────────────────────
need() { command -v "$1" &>/dev/null || { echo "❌ '$1' fehlt"; exit 1; }; }
for bin in docker nc ko go make;       do need "$bin";      done
for bin in gcc g++;                    do need "$bin";      done
docker compose      version >/dev/null              # Compose-Plugin
docker buildx       version >/dev/null              # Buildx-Plugin
go version | grep -q "go1.24" || echo "ℹ️  Go ≥1.24 empfohlen"  # Warnung

# ── Registry starten / finden ──────────────────────────────────────────
port_free(){ ! nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" &>/dev/null; }
if (( AUTO_REGISTRY )); then
  if docker ps -q -f name=flux-registry | grep -q .; then
    echo "▶ using existing registry container"
  elif port_free; then
    echo "▶ starting local registry on :$REGISTRY_PORT"
    REGISTRY_PORT=$REGISTRY_PORT \
      docker compose -f docker-compose.registry.yml up -d
  else
    echo "‼️  Port $REGISTRY_PORT belegt – Registry-Autostart übersprungen"
  fi
fi
export KO_DOCKER_REPO="${KO_DOCKER_REPO:-$REGISTRY_HOST:$REGISTRY_PORT/llm}"

# ── Buildx-Builder vorbereiten ─────────────────────────────────────────
echo "▶ preparing Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE \
  source scripts/setup_buildx_builder.sh
echo "▶ Buildx builder ready"

# ── go-llama.cpp → libbinding.a (amd64) ────────────────────────────────
echo "▶ preparing go-llama.cpp (libbinding.a)"
source <(scripts/setup_llama_cpp.sh --export)           # setzt CGO_C*FLAGS

# ── Tests vor dem Build ausführen ─────────────────────────────────────────
echo "▶ running Go tests"
go test ./...

# ── Helper: ko build pro Plattform ─────────────────────────────────────
ko_one() {
  local plat=$1 arch=${plat#linux/}
  export CGO_LDFLAGS="-L$(pwd)/third_party/go-llama.cpp/build/$arch -lbinding"
  KO_DEFAULTPLATFORMS="$plat" \
    ko build ./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager}
}

# ── Plattformen iterieren (nur amd64 wenn kein Cross-Compiler) ─────────
platforms=${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}
for plat in ${platforms//,/ }; do
  case $plat in
    linux/amd64) ko_one $plat ;;
    linux/arm64)
      if command -v aarch64-linux-gnu-gcc &>/dev/null; then
        CC=aarch64-linux-gnu-gcc  CXX=aarch64-linux-gnu-g++  ko_one $plat
      else
        echo "⚠️  cross-compiler aarch64-linux-gnu-gcc fehlt – überspringe arm64"
      fi ;;
    *) echo "‼️  unsupported platform $plat" ;;
  esac
done

# ── Tags & Push ────────────────────────────────────────────────────────
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
echo "▶ docker buildx bake (tag=$TAG)"
REGISTRY="$REGISTRY_HOST:$REGISTRY_PORT" TAG="$TAG" \
  docker buildx bake --builder "$BUILDER" --push

echo "🎉 Build pipeline finished – images tagged '$TAG'"
