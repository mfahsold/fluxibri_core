#!/usr/bin/env bash
# ──────────────────────────────────────────────────────────────
#  End-to-End Build-Pipeline (Registry → Buildx → ko → bake)
# ──────────────────────────────────────────────────────────────
set -Eeuo pipefail

# ── 1) go-llama.cpp Submodul sicherstellen ──────────────────
if [[ ! -f third_party/go-llama.cpp/go.mod ]]; then
  echo "▶ Initialisiere go-llama.cpp Submodul…"
  git submodule update --init --depth=1 third_party/go-llama.cpp
fi

# ── 2) Cleanup helper ────────────────────────────────────────
cleanup(){
  if [[ ${REGISTRY_STARTED:-0} -eq 1 ]]; then
    docker rm -f flux-registry >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

# ── 3) .env laden ────────────────────────────────────────────
if [[ -f .env ]]; then
  while IFS='=' read -r k v; do
    [[ -z $k || $k == \#* ]] && continue
    v=${v//\#/§}; v=${v%%#*}; v=${v//§/#}
    v=$(printf '%s' "$v" | sed 's/[[:space:]]*$//')
    [[ -z ${!k+x} ]] && export "$k"="$v"
  done < .env
fi

# ── 4) Hinweis für llama-server ─────────────────────────────
if [[ ${FLUXIBRI_BACKEND:-llama.cpp} == "llama.cpp" ]]; then
  echo "ℹ️  FLUXIBRI_BACKEND=llama-server überspringt go-llama.cpp Build"
fi

# ── 5) Defaults & Flags ─────────────────────────────────────
VERBOSE=0
trap 'echo -e "\n❌ build stopped @ $LINENO: $BASH_COMMAND" >&2' ERR

BUILDER=${BUILDER:-llmbuilder}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
DEFAULT_KO_REPO="${REGISTRY_HOST}:${REGISTRY_PORT}/llm"
AUTO_REGISTRY=1

case "$(uname -m)" in
  x86_64) DEFAULT_PLATFORM="linux/amd64" ;;
  aarch64|arm64) DEFAULT_PLATFORM="linux/arm64" ;;
  *) echo "‼️ Unsupported host: $(uname -m)" >&2; exit 1 ;;
esac
PLATFORM=${PLATFORM:-$DEFAULT_PLATFORM}

# Für PoC: zwinge linux/amd64, skip Tests
export PLATFORM="linux/amd64"
export RUN_TESTS=0

# IPv4 fallback für localhost
if [[ $REGISTRY_HOST == "localhost" ]] && ! nc -6 -z localhost "$REGISTRY_PORT" 2>/dev/null; then
  REGISTRY_HOST=127.0.0.1
fi

# ── 6) CLI-Parameter ─────────────────────────────────────────
while getopts ":b:r:p:vh" opt; do
  case $opt in
    b) BUILDER=$OPTARG ;;
    r) AUTO_REGISTRY=0 ;;
    p) PLATFORM=$OPTARG ;;
    v) VERBOSE=1 ;;
    h) sed -n '1,120p' "$0"; exit 0 ;;
    *) echo "Usage: $0 [-b builder] [-r] [-p platform] [-v]" >&2; exit 1 ;;
  esac
done
shift $((OPTIND-1))
[[ $VERBOSE -eq 1 ]] && set -x

# ── 7) Tool Checks ───────────────────────────────────────────
need(){ command -v "$1" &>/dev/null || { echo "❌ '$1' missing"; exit 1; }; }
for bin in docker nc ko go make gcc g++; do need "$bin"; done
docker compose version >/dev/null
docker buildx version >/dev/null
docker info >/dev/null 2>&1 || { echo "❌ Docker daemon not running"; exit 1; }

# ── 8) Version Warnings ───────────────────────────────────────
version_ge(){ [ "$(printf '%s\n' "$1" "$2" | sort -V | head -n1)" = "$1" ]; }
ko_ver=$(ko version | head -n1 | awk '{print $NF}' | sed 's/^v//')
bx_ver=$(docker buildx version | awk '{print $2}')
version_ge 0.18 "$ko_ver" || echo "⚠️  ko ≥0.18 empfohlen (gefunden $ko_ver)"
version_ge 0.11 "$bx_ver" || echo "⚠️  buildx ≥0.11 empfohlen (gefunden $bx_ver)"

# ── 9) Warnung bei uncommitted changes ────────────────────────
if ! git diff --quiet || ! git diff --cached --quiet || \
   [ -n "$(git ls-files --others --exclude-standard)" ]; then
  echo "⚠️  uncommitted changes detected"
fi

# ──10) Registry sicherstellen ─────────────────────────────────
ensure_registry(){
  local name=flux-registry
  if docker ps -q -f "name=^/${name}$" | grep -q .; then
    echo "▶ using existing registry"; return
  fi
  if docker ps -a -f "name=^/${name}$" -f status=exited | grep -q .; then
    echo "▶ removing stale registry container"
    docker rm "$name" >/dev/null 2>&1 || true
  fi
  (( AUTO_REGISTRY )) || return
  echo "▶ starting registry on :$REGISTRY_PORT"
  docker compose -f docker-compose.registry.yml up -d
  REGISTRY_STARTED=1
  for i in {1..60}; do
    nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" && { echo "✔ registry ready"; return; }
    printf .
    sleep 1
  done
  echo "⚠️ registry unreachable after 60s" >&2
}
ensure_registry

# ──11) KO_DOCKER_REPO prüfen ─────────────────────────────────
if [[ -z ${KO_DOCKER_REPO:-} || "$KO_DOCKER_REPO" != */* ]]; then
  KO_DOCKER_REPO="$DEFAULT_KO_REPO"
fi
[[ $KO_DOCKER_REPO =~ \$\{ ]] && { 
  echo "❌ KO_DOCKER_REPO unresolved ($KO_DOCKER_REPO)"; exit 1; 
}
export KO_DOCKER_REPO

# ──12) Buildx-Builder initialisieren ─────────────────────────
echo "▶ preparing Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=$NODES_FILE source scripts/setup_buildx_builder.sh ${VERBOSE:+--verbose}
echo "🏁 Builder '$BUILDER' ready"

# ──13) CGO Flags für go-llama.cpp ─────────────────────────────
BUILD_WORKER_SMALL=${BUILD_WORKER_SMALL:-1}
if (( BUILD_WORKER_SMALL )) || [[ ${FLUXIBRI_BACKEND:-llama.cpp} != "llama-server" ]]; then
  source <(scripts/setup_llama_cpp.sh --export ${VERBOSE:+--verbose})
  export CGO_ENABLED=1
  arch=${PLATFORM#*/linux/}
  lib="third_party/go-llama.cpp/build/$arch/libbinding.a"
  if [[ ! -f $lib ]]; then
    echo "▶ building libbinding.a for $arch"
    scripts/setup_llama_cpp.sh --arch "$arch" ${VERBOSE:+--verbose}
  fi
  [[ -f $lib ]] || { echo "❌ libbinding missing"; exit 1; }
  export CGO_LDFLAGS="-L$(dirname "$lib") -lbinding -pthread"
else
  export CGO_ENABLED=0
fi

# ──14) Go Tests oder Skip ────────────────────────────────────
if [[ ${RUN_TESTS:-1} -eq 1 ]]; then
  echo "▶ running Go test suite"
  GOTOOLCHAIN=local go test ./...
else
  echo "▶ skipping Go tests (RUN_TESTS=1 to enable)"
fi

# ──15) .ko.yaml Lint ─────────────────────────────────────────
echo "▶ validating .ko.yaml"
ko build --push=false --sbom=none ./cmd/fluxibri >/dev/null
echo "✅ .ko.yaml OK"

# ──16) ko build für alle Services ────────────────────────────
KO_DEFAULTPLATFORMS="$PLATFORM" \
  ko build ./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager}

# ──17) bake + push ───────────────────────────────────────────
CACHE_DIR=${CACHE_DIR:-.buildx-cache}
mkdir -p "$CACHE_DIR"
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
echo "▶ docker buildx bake (tag=$TAG)"
docker buildx bake --builder "$BUILDER" --push \
  --set "*.platform=$PLATFORM" \
  --file docker-bake.hcl \
  --set "*.*.tags=$TAG"

echo "🎉 Build pipeline finished – images tagged '$TAG'"
