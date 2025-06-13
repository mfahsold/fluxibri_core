#!/usr/bin/env bash
# ---------------------------------------------------------------------------
#   End-to-End-Pipeline  –  Fluxibri  (host: linux/amd64)
# ---------------------------------------------------------------------------
set -Eeuo pipefail
trap 'echo -e "\n❌ build stopped @ ${LINENO}: ${BASH_COMMAND}" >&2' ERR

# ── CLI-Optionen ────────────────────────────────────────────────────────────
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
AUTO_REGISTRY=1       # -r ⇒ keine Registry starten

while getopts ":hb:n:r" o; do
  case $o in
    h) sed -n '1,120p' "$0"; exit 0 ;;
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) AUTO_REGISTRY=0 ;;
    *) echo "Usage: $0 [-b builder] [-n nodes.yaml] [-r]" >&2; exit 1 ;;
  esac
done

# ── Voraussetzungen ─────────────────────────────────────────────────────────
need(){ command -v "$1" &>/dev/null || { echo "❌ '$1' fehlt"; exit 1; }; }
for b in docker nc ko go make gcc g++; do need "$b"; done
docker compose  version >/dev/null
docker buildx   version >/dev/null
go version | grep -Eq "go1\.(2[4-9]|[3-9][0-9])" \
  || echo "ℹ️  Go ≥ 1.24 empfohlen"

# ── Registry-Helper ─────────────────────────────────────────────────────────
ensure_registry() {
  local name=flux-registry port=$REGISTRY_PORT
  if docker ps -q -f name="^/${name}$" | grep -q .; then
      echo "▶ using existing registry container"; return
  fi
  docker rm -f "$name" &>/dev/null || true
  if ! nc -z "$REGISTRY_HOST" "$port" &>/dev/null; then
      echo "▶ starting local registry on :$port"
      REGISTRY_PORT=$port docker compose -f docker-compose.registry.yml up -d
  else
      echo "‼️  Port $port already in use – registry not started"
  fi
}
(( AUTO_REGISTRY )) && ensure_registry
export KO_DOCKER_REPO="${KO_DOCKER_REPO:-$REGISTRY_HOST:$REGISTRY_PORT/llm}"

# ── Buildx-Builder ──────────────────────────────────────────────────────────
echo "▶ preparing Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE source scripts/setup_buildx_builder.sh
echo "🏁 Buildx-Builder '$BUILDER' ready"

# ── go-llama.cpp  (libbinding.a) ­───────────────────────────────────────────
echo "▶ preparing go-llama.cpp (libbinding.a)"
source <(scripts/setup_llama_cpp.sh --export)   # setzt CGO_C*FLAGS

# ── Smoke-Tests ­────────────────────────────────────────────────────────────
echo "▶ running Go test suite"
go test ./...

# ── .ko.yaml schnell prüfen (kein Push) ­────────────────────────────────────
echo "▶ validating .ko.yaml syntax"
if ko resolve --help 2>&1 | grep -q -- '--strict'; then
  # ko ≥0.15
  ko resolve --strict -f . >/dev/null
else
  # ältere Version
  ko resolve -f . >/dev/null
fi || { echo "❌ .ko.yaml contains errors" >&2; exit 1; }
echo "✅ .ko.yaml parsed successfully"

# ── ko-Build pro Plattform ­─────────────────────────────────────────────────
ko_one() {
  local plat=$1 arch=${plat#linux/}
  export CGO_LDFLAGS="-L$(pwd)/third_party/go-llama.cpp/build/${arch} -lbinding -pthread"
  KO_DEFAULTPLATFORMS="$plat" ko build \
    ./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager}
}

platforms=${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}
for p in ${platforms//,/ }; do
  case $p in
    linux/amd64) ko_one $p ;;
    linux/arm64)
      if command -v aarch64-linux-gnu-gcc &>/dev/null; then
        CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ ko_one $p
      else
        echo "⚠️  cross-compiler fehlt – arm64 wird übersprungen"
      fi ;;
    *) echo "‼️  unsupported platform $p" ;;
  esac
done

# ── Buildx bake & Push ­─────────────────────────────────────────────────────
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
echo "▶ docker buildx bake (tag=$TAG)"
REGISTRY="$REGISTRY_HOST:$REGISTRY_PORT" TAG="$TAG" \
  docker buildx bake --builder "$BUILDER" --push

echo "🎉 Build pipeline finished – images tagged '$TAG'"
