#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  End-to-End-Build-Pipeline  (Host: Linux amd64)
#
#  • baut/aktualisiert  go-llama.cpp  (→ libbinding.a)
#  • stellt Registry-Container bereit oder nutzt vorhandenen
#  • richtet Buildx-Builder + optionale Remote-Worker ein
#  • baut alle Go-Binaries via  ko build  (setzt CGO_LDFLAGS pro Arch)
#  • pusht Images mit  docker buildx bake
# -----------------------------------------------------------------------------

set -Eeuo pipefail
trap 'echo -e "\n❌ build stopped @ $LINENO: $BASH_COMMAND" >&2' ERR

# ── CLI-Optionen ────────────────────────────────────────────────────────
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
AUTO_REGISTRY=1         # -r  ⇒ vorhandene Registry benutzen

while getopts ":hb:n:r" opt; do
  case $opt in
    h) sed -n '1,120p' "$0"; exit 0 ;;
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) AUTO_REGISTRY=0 ;;
    *) echo "Usage: $0 [-b builder] [-n nodes.yaml] [-r]" >&2; exit 1 ;;
  esac
done

# ── Grund-Werkzeuge prüfen ──────────────────────────────────────────────
need(){ command -v "$1" &>/dev/null || { echo "❌ '$1' fehlt"; exit 1; }; }
for bin in docker nc ko go make gcc g++; do need "$bin"; done        # gcc/g++ wegen CGO
docker compose  version >/dev/null
docker buildx   version >/dev/null
go version | grep -q "go1.[2-9][4-9]" || echo "ℹ️  Go ≥ 1.24 empfohlen"   # Warnung

# ── Registry-Helper ­─────────────────────────────────────────────────────
ensure_registry() {
  local name=flux-registry img=registry:2  host=$REGISTRY_HOST port=$REGISTRY_PORT
  local running stopped
  running=$(docker ps   --filter "name=^/${name}$" --format '{{.Names}}')
  stopped=$(docker ps -a --filter "name=^/${name}$" --filter "status=exited" \
                     --format '{{.Names}}')

  if [[ -n $running ]]; then                        # bereits aktiv → nutzen
    echo "▶ using existing registry container"
    return
  fi
  if [[ -n $stopped ]]; then                       # gestoppt → clean restart
    echo "▶ removing stale registry container"
    docker rm "$name" >/dev/null
  fi
  if ! nc -z "$host" "$port" &>/dev/null; then     # Port frei → starten
    echo "▶ starting local registry on :$port"
    REGISTRY_PORT=$port docker compose -f docker-compose.registry.yml up -d
  else
    echo "‼️  Port $port belegt – Registry-Autostart übersprungen"
  fi
}

if (( AUTO_REGISTRY )); then ensure_registry; fi
export KO_DOCKER_REPO="${KO_DOCKER_REPO:-$REGISTRY_HOST:$REGISTRY_PORT/llm}"

# ── Buildx-Builder vorbereiten ──────────────────────────────────────────
echo "▶ preparing Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE source scripts/setup_buildx_builder.sh
echo "▶ Buildx builder ready"

# ── go-llama.cpp → libbinding.a (amd64) ­────────────────────────────────
echo "▶ preparing go-llama.cpp (libbinding.a)"
source <(scripts/setup_llama_cpp.sh --export)     # setzt CGO_C*FLAGS

# ── Unit-Tests als Smoke-Test ­──────────────────────────────────────────
echo "▶ running Go test suite"
go test ./...

# ── ko-Build pro Plattform ­─────────────────────────────────────────────
# … nach "running Go tests"
echo "▶ validating .ko.yaml syntax"
ko resolve -h >/dev/null 2>&1 || true   # lädt ko CLI-Help (Warm-up)
ko build --dry-run=true ./cmd/fluxibri >/dev/null
echo "✅ .ko.yaml parsed successfully"
ko_one() {
  local plat=$1 arch=${plat#linux/}
  export CGO_LDFLAGS="-L$(pwd)/third_party/go-llama.cpp/build/$arch -lbinding -pthread"
  KO_DEFAULTPLATFORMS="$plat" \
    ko build ./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager}
}

platforms=${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}
for plat in ${platforms//,/ }; do
  case $plat in
    linux/amd64) ko_one $plat ;;
    linux/arm64)
      if command -v aarch64-linux-gnu-gcc &>/dev/null; then
        CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ ko_one $plat
      else
        echo "⚠️  cross-compiler fehlt – überspringe arm64"
      fi ;;
    *) echo "‼️  unsupported platform $plat" ;;
  esac
done

# ── Buildx bake + Push ­─────────────────────────────────────────────────
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
echo "▶ docker buildx bake (tag=$TAG)"
REGISTRY="$REGISTRY_HOST:$REGISTRY_PORT" TAG="$TAG" \
  docker buildx bake --builder "$BUILDER" --push

echo "🎉 Build pipeline finished – images tagged '$TAG'"
