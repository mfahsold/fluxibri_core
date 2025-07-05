#!/usr/bin/env bash
# =============================================================================
# scripts/build_everything.sh
# End-to-End Build-Pipeline (Registry → Buildx → ko → bake)
#
# Reads variables from `.env` and sets up a local registry when needed.
# The builder caches layers under `${CACHE_DIR:-.buildx-cache}` to avoid
# redundant work. When `RUN_TESTS=1` the Go suite runs before container builds.
# Any failure aborts the pipeline early. Buildx requires network access to the
# registry; a stale builder or missing driver is the most common race
# condition. `setup_buildx_builder.sh` handles this and logs the used nodes.
# =============================================================================

set -Eeuo pipefail

# BuildKit warns when HOME is unset. Default to /tmp for ephemeral runs.
: "${HOME:=/tmp}"

# 1) Load .env
if [[ -f .env ]]; then
  set +u
  set -o allexport
  source .env
  set +o allexport
  set -u
fi

# 2) Ensure llama.cpp submodule exists
if [[ ! -f third_party/llama.cpp/CMakeLists.txt ]]; then
  if [[ ${AI_OFFLINE_MODE:-0} -eq 1 ]]; then
    echo "❌ llama.cpp sources missing but offline mode enabled" >&2
    exit 1
  fi
  echo "▶ Initialisiere llama.cpp Submodul..."
  git submodule update --init --depth=1 third_party/llama.cpp
fi

# 2b) go-llama.cpp Quellen sicherstellen
if [[ ! -f third_party/go-llama.cpp/go.mod ]]; then
  echo "▶ Fetching go-llama.cpp sources"
  bash scripts/fetch_llama_cpp.sh
fi

# 3) Cleanup on exit
cleanup(){
  [[ ${REGISTRY_STARTED:-0} -eq 1 ]] && docker rm -f flux-registry &>/dev/null || true
}
trap cleanup EXIT

# 4) Defaults
BUILDER=${BUILDER:-llmbuilder}
PLATFORM=${PLATFORM:-linux/amd64}
RUN_TESTS=${RUN_TESTS:-0}
REBUILD_BINDING=${REBUILD_BINDING:-0}
AUTO_REGISTRY=1
VERBOSE=0

# 5) IPv4-Fallback für Registry
: "${REGISTRY_HOST:=localhost}"
: "${REGISTRY_PORT:=5000}"
if [[ $REGISTRY_HOST == localhost ]] && ! nc -6 -z localhost $REGISTRY_PORT &>/dev/null; then
  REGISTRY_HOST=127.0.0.1
fi

# 6) CLI-Flags
while getopts ":b:r:p:vh" opt; do
  case $opt in
    b) BUILDER=$OPTARG ;;
    r) AUTO_REGISTRY=0 ;;
    p) PLATFORM=$OPTARG ;;
    v) VERBOSE=1 ;;
    h) sed -n '1,50p' "$0"; exit 0 ;;
    *) echo "Usage: $0 [-b builder] [-r] [-p platform] [-v]" >&2; exit 1 ;;
  esac
done
shift $((OPTIND-1))
(( VERBOSE )) && set -x

# 7) Tool-Checks
for cmd in docker nc ko go make gcc g++ staticcheck; do
  command -v "$cmd" &>/dev/null || { echo "❌ '$cmd' fehlt" >&2; exit 1; }
done

# 8) Versionswarnungen
version_ge(){ [ "$(printf '%s\n' "$1" "$2" | sort -V | head -n1)" = "$1" ]; }
ko_ver=$(ko version | sed 's/^v//;q')
bx_ver=$(docker buildx version | awk 'NR==1{print $2}')
version_ge 0.18 "$ko_ver" || echo "⚠️ ko ≥0.18 empfohlen (gefunden $ko_ver)"
version_ge 0.11 "$bx_ver" || echo "⚠️ buildx ≥0.11 empfohlen (gefunden $bx_ver)"

# 9) Warnung bei uncommitted changes
if ! git diff --quiet || ! git diff --cached --quiet || git ls-files --others --exclude-standard | grep -q .; then
  echo "⚠️ Uncommitted changes erkannt"
fi

# 10) Registry starten
enable_registry(){
  if docker ps -q -f name=flux-registry | grep -q .; then return; fi
  (( AUTO_REGISTRY )) || return
  echo "▶ Starte Registry auf :$REGISTRY_PORT"
  docker compose -f docker-compose.registry.yml up -d
  REGISTRY_STARTED=1
  for i in {1..60}; do nc -z $REGISTRY_HOST $REGISTRY_PORT && break; sleep 1; done
}
enable_registry

# 11) KO Docker Repo
export KO_DOCKER_REPO=${KO_DOCKER_REPO:-$REGISTRY_HOST:$REGISTRY_PORT/llm}
# docker-bake.hcl expects REGISTRY to be set. Default to the local registry
export REGISTRY=${REGISTRY:-$REGISTRY_HOST:$REGISTRY_PORT}

# Ensure writable ko cache
export KOCACHE=${KOCACHE:-$HOME/.cache/ko}
mkdir -p "$KOCACHE"
chown -R "$(id -u):$(id -g)" "$KOCACHE" 2>/dev/null || true

# BuildKit config for local registry (HTTP)
BUILDKITD_CONFIG=$(mktemp)
cat >"$BUILDKITD_CONFIG" <<EOF
[registry."$REGISTRY_HOST:$REGISTRY_PORT"]
  http = true
  insecure = true
EOF
trap 'rm -f "$BUILDKITD_CONFIG"' EXIT

# 12) Buildx-Builder einrichten
echo "▶ Bereite Buildx-Builder '$BUILDER' vor"
BUILDER=$BUILDER NODES_FILE=${NODES_FILE:-infra/nodes.yaml} \
  BUILDKITD_CONFIG="$BUILDKITD_CONFIG" \
  source scripts/setup_buildx_builder.sh ${VERBOSE:+--verbose}
echo "🏁 Builder '$BUILDER' ready"

# 13) Llama Bindings
if [[ ${BUILD_WORKER_SMALL:-1} -eq 1 ]]; then
  source <(scripts/setup_llama_cpp.sh --export)
  export CGO_ENABLED=1
  arch=${PLATFORM#*/}
  lib="third_party/go-llama.cpp/build/$arch/libbinding.a"
  if [[ $REBUILD_BINDING -eq 1 || ! -f $lib ]]; then
    echo "▶ Baue libbinding.a für $arch"
    BUILD_TYPE=${BUILD_TYPE:-} scripts/setup_llama_cpp.sh --arch $arch ${VERBOSE:+--verbose}
  fi
  [[ -f $lib ]] || { echo "❌ libbinding.a fehlt" >&2; exit 1; }
  export CGO_LDFLAGS="-L$(dirname $lib) -lbinding -pthread"
else
  export CGO_ENABLED=0
fi

# 14) Tests
if [[ $RUN_TESTS -eq 1 ]]; then
  echo "▶ Führe 'go vet' aus"
  GOTOOLCHAIN=local go vet ./... || {
    echo "❌ go vet meldet Probleme" >&2
    exit 1
  }
  echo "▶ Führe 'staticcheck' aus"
  staticcheck ./... || {
    echo "❌ staticcheck meldet Probleme" >&2
    exit 1
  }
  echo "▶ Führe Go-Tests aus"
  GOTOOLCHAIN=local go test ./...
else
  echo "▶ Skippe statische Analyse und Go-Tests"
fi

# 15) .ko.yaml Lint
echo "▶ Validiere .ko.yaml"
ko build --push=false --sbom=none ./cmd/fluxibri &>/dev/null && echo "✅ .ko.yaml OK"

# 16) Ko Build
echo "▶ Baue Services mit ko"
ko build ./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager} \
  --platform="$PLATFORM"

# 17) Bake + Push
CACHE_DIR=${CACHE_DIR:-.buildx-cache}
mkdir -p "$CACHE_DIR" "$CACHE_DIR/ingest"
# Pre-create per-target cache directories to avoid buildx race conditions
for t in base orchestrator api_server webui worker_small worker_big context_builder energy_manager; do
  mkdir -p "$CACHE_DIR/$t/ingest"
done
# Buildx occasionally fails when these directories are created concurrently by
# multiple invocations. Pre-creating them serially avoids "failed to create LLB"
# errors when `fluxi build` runs in parallel shells.
TAG=${TAG:-$(git rev-parse --short HEAD)}
echo "▶ docker buildx bake (tag=$TAG)"
TAG=$TAG docker buildx bake --builder "$BUILDER" --push \
  --file docker-bake.hcl \
  --set "*.platform=$PLATFORM"

echo "🎉 Build pipeline abgeschlossen – Images getaggt mit '$TAG'"
