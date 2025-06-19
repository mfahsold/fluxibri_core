#!/usr/bin/env bash
# ──────────────────────────────────────────────────────────────
#  End-to-End Build-Pipeline  (Registry → Buildx → ko → bake)
# ──────────────────────────────────────────────────────────────
set -Eeuo pipefail

# cleanup helper for early aborts
cleanup(){
  if [[ ${REGISTRY_STARTED:-0} -eq 1 ]]; then
    docker rm -f flux-registry >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT
# Source .env to preserve variable expansions
if [[ -f .env ]]; then
  while IFS='=' read -r k v; do
    [[ -z $k || $k == \#* ]] && continue
    v=${v//\#/§}
    v=${v%%#*}
    v=${v//§/#}
    v=$(printf '%s' "$v" | sed 's/[[:space:]]*$//')
    if [[ -z ${!k+x} ]]; then
      export "$k"="$v"
    fi
  done < .env
fi
if [[ ${FLUXIBRI_BACKEND:-llama.cpp} == "llama.cpp" ]]; then
  echo "ℹ️  FLUXIBRI_BACKEND=llama-server skips building go-llama.cpp and avoids the CUDA patch"
fi
VERBOSE=0
trap 'echo -e "\n❌ build stopped @ $LINENO: $BASH_COMMAND" >&2' ERR

# Download models if paths are missing but repos are defined
need_download=0
if [[ -n ${SMALL_MODEL_REPO:-} ]] && [[ -z ${SMALL_MODEL_PATH:-} || ! -f $SMALL_MODEL_PATH ]]; then
  need_download=1
fi
if [[ -n ${BIG_MODEL_REPO:-} ]] && [[ -n ${BIG_MODEL_PATH:-} && ! -f $BIG_MODEL_PATH ]]; then
  need_download=1
fi
if [[ $need_download -eq 1 ]]; then
  echo "▶ downloading models via download_models_env"
  GOTOOLCHAIN=local go run ./cmd/download_models_env || true
fi

# ── CLI-Parameter ─────────────────────────────────────────────
BUILDER=${BUILDER:-llmbuilder}
NODES_FILE=${NODES_FILE:-infra/nodes.yaml}
REGISTRY_HOST=${REGISTRY_HOST:-localhost}
REGISTRY_PORT=${REGISTRY_PORT:-5000}
DEFAULT_KO_REPO="${REGISTRY_HOST}:${REGISTRY_PORT}/llm"
AUTO_REGISTRY=1            # -r ⇒ do not auto-start the registry
case $(uname -m) in
  x86_64) DEFAULT_PLATFORM=linux/amd64 ;;
  aarch64|arm64) DEFAULT_PLATFORM=linux/arm64 ;;
  *) echo "‼️ unsupported host $(uname -m)" >&2; exit 1 ;;
esac
PLATFORM=${PLATFORM:-$DEFAULT_PLATFORM}

# When localhost resolves to ::1 but the registry only listens on IPv4, Buildx
# may fail with "connection refused". Fall back to 127.0.0.1 if IPv6 is
# unavailable.
if [[ $REGISTRY_HOST == "localhost" ]]; then
  if ! nc -6 -z localhost "$REGISTRY_PORT" 2>/dev/null; then
    REGISTRY_HOST=127.0.0.1
  fi
fi

while getopts ":hb:n:r:p:v" opt; do
  case $opt in
    h) sed -n '1,120p' "$0"; exit 0 ;;
    b) BUILDER=$OPTARG ;;
    n) NODES_FILE=$OPTARG ;;
    r) AUTO_REGISTRY=0 ;;
    p) PLATFORM=$OPTARG ;;
    v) VERBOSE=1 ;;
    *) echo "Usage: $0 [-b builder] [-n nodes.yaml] [-r] [-v]" >&2; exit 1 ;;
  esac
done
shift $((OPTIND - 1))

[[ $VERBOSE -eq 1 ]] && set -x
if [[ $VERBOSE -eq 1 ]]; then
  echo "debug: PLATFORM=$PLATFORM, BUILDER=$BUILDER, REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT}"
fi

# ── Tool checks ───────────────────────────────────────────────
need(){ command -v "$1" &>/dev/null || { echo "❌ '$1' missing"; exit 1; }; }
for bin in docker nc ko go make gcc g++; do need "$bin"; done
docker compose version  >/dev/null
docker buildx   version >/dev/null

# ensure Docker daemon is reachable
if ! docker info >/dev/null 2>&1; then
  echo "❌ Docker daemon not running" >&2
  exit 1
fi

# minimum tool versions
version_ge(){ [ "$(printf '%s\n' "$1" "$2" | sort -V | head -n1)" = "$1" ]; }
ko_ver=$(ko version | head -n1 | awk '{print $NF}' | sed 's/^v//')
if ! version_ge 0.18 "$ko_ver"; then
  echo "⚠️  ko 0.18+ recommended, found $ko_ver" >&2
fi
bx_ver=$(docker buildx version | awk '{print $2}')
if ! version_ge 0.11 "$bx_ver"; then
  echo "⚠️  buildx 0.11+ recommended, found $bx_ver" >&2
fi

# warn if git workspace has modifications
if ! git diff --quiet || ! git diff --cached --quiet || \
   [ -n "$(git ls-files --others --exclude-standard)" ]; then
  echo "⚠️  uncommitted changes detected" >&2
fi

# ── Ensure registry container ─────────────────────────────────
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
  echo "▶ starting local registry on :$REGISTRY_PORT (image pull may take a moment)"
  REGISTRY_PORT=$REGISTRY_PORT docker compose -f docker-compose.registry.yml up -d
  REGISTRY_STARTED=1
  printf '⏳ waiting for registry '
  for i in {1..60}; do
    if nc -z "$REGISTRY_HOST" "$REGISTRY_PORT" 2>/dev/null; then
      echo '✔'
      return
    fi
    sleep 1
    printf '.'
  done
  echo "⚠️ registry still unreachable after 60s" >&2
}
ensure_registry

# ensure KO_DOCKER_REPO always includes host and port
if [[ -z ${KO_DOCKER_REPO:-} || "$KO_DOCKER_REPO" != */* ]]; then
  KO_DOCKER_REPO="$DEFAULT_KO_REPO"
fi
# abort when the value still contains an unresolved placeholder such as
# "${REGISTRY_HOST}:${REGISTRY_PORT}/llm". Users often miss the
# surrounding `export` command when sourcing `.env`.
if [[ $KO_DOCKER_REPO =~ \$\{[^}]+\} ]]; then
  echo "❌ KO_DOCKER_REPO has unresolved placeholders: '$KO_DOCKER_REPO'" >&2
  echo "   Source your environment with \"set -a; source .env; set +a\"" >&2
  exit 1
fi
export KO_DOCKER_REPO
[[ $VERBOSE -eq 1 ]] && echo "debug: KO_DOCKER_REPO=$KO_DOCKER_REPO"


# ── Initialize Buildx builder ─────────────────────────────────
echo "▶ preparing Buildx builder '$BUILDER'"
if [[ $VERBOSE -eq 1 ]]; then
  BUILDER=$BUILDER NODES_FILE=$NODES_FILE source scripts/setup_buildx_builder.sh --verbose
else
  BUILDER=$BUILDER NODES_FILE=$NODES_FILE source scripts/setup_buildx_builder.sh
fi
echo "🏁 Buildx-Builder '$BUILDER' ready"

# ── Export CGO header flags ───────────────────────────────────
# BUILD_WORKER_SMALL controls whether the small worker is compiled. When set to
# 1 (default) CGO must be enabled for the local llama.cpp bindings even when
# FLUXIBRI_BACKEND points to an external server.
BUILD_WORKER_SMALL=${BUILD_WORKER_SMALL:-1}
if [[ $BUILD_WORKER_SMALL -eq 1 || ${FLUXIBRI_BACKEND:-llama.cpp} != "llama-server" ]]; then
  if [[ $VERBOSE -eq 1 ]]; then
    source <(scripts/setup_llama_cpp.sh --export --verbose)
  else
    source <(scripts/setup_llama_cpp.sh --export)
  fi
  export CGO_ENABLED=1   # ko would otherwise override this

  # ── Ensure libbinding.a ───────────────────────────────────────
  platform=$PLATFORM
  arch=${platform#linux/}
  libpath="third_party/go-llama.cpp/build/${arch}/libbinding.a"
  if [[ ! -f $libpath ]]; then
    echo "▶ building ${arch} libbinding.a"
    if [[ $VERBOSE -eq 1 ]]; then
      scripts/setup_llama_cpp.sh --arch "$arch" --verbose
    else
      scripts/setup_llama_cpp.sh --arch "$arch"
    fi
  fi

  # ── Smoke tests ───────────────────────────────────────────────
  libbinding="third_party/go-llama.cpp/build/${arch}/libbinding.a"
  if [[ ! -f $libbinding ]]; then
    echo "❌ $libbinding missing" >&2
    echo "Run scripts/setup_llama_cpp.sh first" >&2
    exit 1
  fi

  libdir=$(realpath "third_party/go-llama.cpp/build/${arch}")
  export CGO_LDFLAGS="-L${libdir} -lbinding -pthread"
else
  export CGO_ENABLED=0   # no worker needs llama.cpp bindings
fi

if [[ ${RUN_TESTS:-1} -eq 1 ]]; then
  echo "▶ running Go test suite"
  GOTOOLCHAIN=local go test ./...
else
  echo "▶ skipping Go tests (set RUN_TESTS=1 to enable)"
fi

# ── .ko.yaml Lint ─────────────────────────────────────────────
echo "▶ validating .ko.yaml syntax"
ko build --push=false --sbom=none ./cmd/fluxibri >/dev/null
echo "✅ .ko.yaml parsed successfully"

# ── Helper: ko build per platform ─────────────────────────────
ko_one() {
  local plat=$1
  local arch=${plat#linux/}
  libdir=$(realpath ./third_party/go-llama.cpp/build/${arch})
  export CGO_LDFLAGS="-L${libdir} -lbinding -pthread"
  KO_DEFAULTPLATFORMS="$plat" \
    ko build ./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager}
}

ko_one "$platform"

# ── docker buildx bake + push ────────────────────────────────
CACHE_DIR=${CACHE_DIR:-.buildx-cache}
mkdir -p "$CACHE_DIR"
TAG=${TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
echo "▶ docker buildx bake (tag=$TAG)"
REGISTRY="$REGISTRY_HOST:$REGISTRY_PORT" TAG="$TAG" \
  docker buildx bake --builder "$BUILDER" --push \
  --set "*.platform=${platform}"

echo "🎉 Build pipeline finished – images tagged '$TAG'"
