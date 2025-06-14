#!/usr/bin/env bash
# ──────────────────────────────────────────────────────────────
#  End-to-End Build-Pipeline  (Registry → Buildx → ko → bake)
# ──────────────────────────────────────────────────────────────
set -Eeuo pipefail
trap 'echo -e "\n❌ build stopped @ $LINENO: $BASH_COMMAND" >&2' ERR

# ── CLI-Parameter ─────────────────────────────────────────────
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
AUTO_REGISTRY=1            # -r ⇒ Registry **nicht** auto-starten

while getopts ":hb:n:r" opt; do
  case $opt in
    h) sed -n '1,120p' "$0"; exit 0 ;;
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) AUTO_REGISTRY=0 ;;
    *) echo "Usage: $0 [-b builder] [-n nodes.yaml] [-r]" >&2; exit 1 ;;
  esac
done

# ── Werkzeug-Checks ───────────────────────────────────────────
need(){ command -v "$1" &>/dev/null || { echo "❌ '$1' fehlt"; exit 1; }; }
for bin in docker nc ko go make gcc g++; do need "$bin"; done
docker compose version  >/dev/null
docker buildx   version >/dev/null

# ── Registry-Container sicherstellen ──────────────────────────
ensure_registry() {
  local name=flux-registry
  if docker ps -q -f name="^/${name}$" | grep -q .; then
    echo "▶ using existing registry container"; return
  fi
  if docker ps -a -f name="^/${name}$" -f status=exited | grep -q .; then
    echo "▶ removing stale registry container"; docker rm "$name" >/dev/null
  fi
  if nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" 2>/dev/null; then
    echo "‼️  Port $REGISTRY_PORT busy – skipping autostart"; return
  fi
  (( AUTO_REGISTRY )) || return
  echo "▶ starting local registry on :$REGISTRY_PORT"
  REGISTRY_PORT=$REGISTRY_PORT docker compose -f docker-compose.registry.yml up -d
}
ensure_registry
export KO_DOCKER_REPO="${KO_DOCKER_REPO:-$REGISTRY_HOST:$REGISTRY_PORT/llm}"

# ── Buildx-Builder initialisieren ─────────────────────────────
echo "▶ preparing Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE source scripts/setup_buildx_builder.sh
echo "🏁 Buildx-Builder '$BUILDER' ready"

# ── CGO-Header-Flags exportieren ──────────────────────────────
source <(scripts/setup_llama_cpp.sh --export)
export CGO_ENABLED=1   # ko überschreibt das sonst wieder

# ── libbinding.a für ARM nachziehen (falls nötig) ─────────────
platforms=${KO_DEFAULTPLATFORMS:-linux/amd64,linux/arm64}
if [[ $platforms == *arm64* ]] && \
   [[ ! -f third_party/go-llama.cpp/build/arm64/libbinding.a ]]; then
  echo "▶ building arm64 libbinding.a (cross)"
  scripts/setup_llama_cpp.sh
fi

# ── Smoke-Tests ───────────────────────────────────────────────
libbinding="third_party/go-llama.cpp/build/amd64/libbinding.a"
if [[ ! -f $libbinding ]]; then
  echo "❌ $libbinding missing" >&2
  echo "Run scripts/setup_llama_cpp.sh first" >&2
  exit 1
fi

echo "▶ running Go test suite"
go test ./...

# ── .ko.yaml Lint ─────────────────────────────────────────────
echo "▶ validating .ko.yaml syntax"
ko build --push=false --sbom=none ./cmd/fluxibri >/dev/null
echo "✅ .ko.yaml parsed successfully"

# ── Helper: ko-Build pro Plattform ────────────────────────────
ko_one() {
  local plat=$1 arch=${plat#linux/}
  libdir=$(realpath ./third_party/go-llama.cpp/build/${arch})
  export CGO_LDFLAGS="-L${libdir} -lbinding -pthread"
  KO_DEFAULTPLATFORMS="$plat" \
    ko build ./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager}
}

for plat in ${platforms//,/ }; do
  case $plat in
    linux/amd64) ko_one "$plat" ;;
    linux/arm64)
      if command -v aarch64-linux-gnu-gcc &>/dev/null; then
        CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ ko_one "$plat"
      else
        echo "⚠️  cross-compiler missing – skipping arm64"
      fi ;;
    *) echo "‼️  unsupported platform $plat" ;;
  esac
done

# ── docker buildx bake + Push ────────────────────────────────
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
echo "▶ docker buildx bake (tag=$TAG)"
REGISTRY="$REGISTRY_HOST:$REGISTRY_PORT" TAG="$TAG" \
  docker buildx bake --builder "$BUILDER" --push

echo "🎉 Build pipeline finished – images tagged '$TAG'"
