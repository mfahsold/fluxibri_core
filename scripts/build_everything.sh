#!/usr/bin/env bash
# Wrapper for the Go implementation in cmd/fluxibri
if [[ -z ${FLUXIBRI_BUILD_INTERNAL:-} ]] && command -v fluxibri >/dev/null; then
  fluxibri build "$@"
  exit $?
fi
# =============================================================================
# scripts/build_everything.sh
# End-to-End Build-Pipeline (Registry → Buildx → ko → bake)
#
# Reads variables from `.env` and sets up a local registry when needed.
# The builder caches layers under `${CACHE_DIR:-$HOME/.cache/fluxibri/buildx}`
# to avoid redundant work. When `RUN_TESTS=1` the Go suite runs before container builds.
# Any failure aborts the pipeline early. Buildx requires network access to the
# registry; a stale builder or missing driver is the most common race
# condition. `setup_buildx_builder.sh` handles this and logs the used nodes.
# =============================================================================

set -Eeuo pipefail

# Abort early when submodules are missing
test -d third_party/llama.cpp || {
  echo "llama.cpp missing. Run: git submodule update --init third_party/llama.cpp"
  exit 1
}
echo "▶ synchronising submodules"
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp

# BuildKit warns when HOME is unset. Default to /tmp for ephemeral runs.
: "${HOME:=/tmp}"
export HOME

# 1) Load .env via Go helper
GOTOOLCHAIN=auto go run ./cmd/loadenv >/dev/null

# 2) llama.cpp sources
if [[ ! -d third_party/llama.cpp ]]; then
  echo "✗ llama.cpp submodule missing – run 'git submodule update --init third_party/llama.cpp'" >&2
  exit 1
fi

# 3) Cleanup on exit
cleanup(){
  [[ ${REGISTRY_STARTED:-0} -eq 1 ]] && docker rm -f flux-registry &>/dev/null || true
}
trap cleanup EXIT
trap cleanup EXIT

# 4) Defaults
BUILDER=${BUILDER:-llmbuilder}
PLATFORM=${PLATFORM:-linux/amd64}
RUN_TESTS=${RUN_TESTS:-0}
REBUILD_BINDING=${REBUILD_BINDING:-0}
AUTO_REGISTRY=1
VERBOSE=0

# 5) IPv4 fallback for registry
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
  command -v "$cmd" &>/dev/null || { echo "✗ '$cmd' missing" >&2; exit 1; }
done

# 8) Versionswarnungen
version_ge(){ [ "$(printf '%s\n' "$1" "$2" | sort -V | head -n1)" = "$1" ]; }
ko_ver=$(ko version | sed 's/^v//;q')
bx_ver=$(docker buildx version | awk 'NR==1{print $2}')
version_ge 0.18 "$ko_ver" || echo "⚠️ ko ≥0.18 recommended (found $ko_ver)"
if ! version_ge 0.11 "$bx_ver"; then
  echo "✗ buildx ≥0.11 required (found $bx_ver)" >&2
  exit 1
fi

# 9) Warn when uncommitted changes exist
if ! git diff --quiet || ! git diff --cached --quiet || git ls-files --others --exclude-standard | grep -q .; then
  echo "⚠️ Uncommitted changes detected"
fi

# 10) Start registry
enable_registry(){
  if docker ps -q -f name=flux-registry | grep -q .; then return; fi
  (( AUTO_REGISTRY )) || return
  echo "▶ Starting registry on :$REGISTRY_PORT"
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
trap 'cleanup; rm -f "$BUILDKITD_CONFIG"' EXIT

# 12) Set up Buildx builder
echo "▶ Preparing Buildx builder '$BUILDER'"
BUILDER=$BUILDER NODES_FILE=${NODES_FILE:-infra/nodes.yaml} \
  BUILDKITD_CONFIG="$BUILDKITD_CONFIG" \
  source scripts/setup_buildx_builder.sh ${VERBOSE:+--verbose}
echo "✓ Builder '$BUILDER' ready"

# 13) Llama library
if [[ ${BUILD_WORKER_SMALL:-1} -eq 1 ]]; then
  go run ./cmd/llama_flags > local_env/llama_env.sh
  source local_env/llama_env.sh
  export CGO_ENABLED=1
  arch=${PLATFORM#*/}
  outdir="${LLAMA_OUT_DIR:-third_party/llama.cpp/build}"
  lib="$outdir/$arch/libllama.a"
  if [[ $REBUILD_BINDING -eq 1 || ! -f $lib ]]; then
    echo "▶ Building libllama.a"
    BUILD_TYPE=${BUILD_TYPE:-} scripts/setup_llama_cpp.sh --arch $arch ${VERBOSE:+--verbose}
  fi
  [[ -f $lib ]] || { echo "✗ libllama.a missing" >&2; exit 1; }
  # use the full library name so the linker finds libllama.a
  export CGO_LDFLAGS="-L$(dirname $lib) -l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a -lcurl -lm -pthread -lstdc++"
else
  export CGO_ENABLED=0
fi

# 14) Tests
if [[ $RUN_TESTS -eq 1 ]]; then
  echo "▶ Running 'go vet'"
  GOTOOLCHAIN=local go vet ./... || {
    echo "✗ go vet reported issues" >&2
    exit 1
  }
  echo "▶ Running 'staticcheck'"
  staticcheck ./... || {
    echo "✗ staticcheck reported issues" >&2
    exit 1
  }
  echo "▶ Running Go tests"
  GOTOOLCHAIN=local go test ./...
else
  echo "▶ Skipping static analysis and Go tests"
fi

# 15) .ko.yaml Lint
echo "▶ Validating .ko.yaml"
ko build --push=false --sbom=none ./cmd/fluxibri && echo "✓ .ko.yaml OK"

# 16) Bake + Push
# BuildKit 0.22+ rejects empty indexes. Provide a tiny stub with a dummy digest
# so the cache directory is valid on first use.
export CACHE_DIR=${CACHE_DIR:-$HOME/.cache/fluxibri/buildx}
mkdir -p "$CACHE_DIR" "$CACHE_DIR/ingest"
cache_stub='{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"mediaType":"application/vnd.oci.image.manifest.v1+json","size":2,"digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000","annotations":{"org.opencontainers.image.ref.name":"latest"}}]}'

ensure_index(){
  local file=$1
  if [[ ! -f $file ]]; then
    echo "$cache_stub" >"$file"
  elif ! grep -q "ref.name" "$file" 2>/dev/null; then
    echo "$cache_stub" >"$file"
  fi
}

ensure_index "$CACHE_DIR/index.json"

# Pre-create per-target cache directories to avoid buildx race conditions
for t in base orchestrator api_server retriever worker_small worker_micro worker_big context_builder energy_manager llama-build; do
  dir="$CACHE_DIR/$t"
  mkdir -p "$dir/ingest"
  ensure_index "$dir/index.json"
done
# Fix stale index.json files before baking
bash scripts/repair_buildx_cache.sh
# Keep llama.cpp up to date before building
echo "▶ updating llama.cpp submodule"
git submodule update --init third_party/llama.cpp
# Buildx occasionally fails when these directories are created concurrently by
# multiple invocations. Pre-creating them serially avoids "failed to create LLB"
# errors when `fluxi build` runs in parallel shells.
TAG=${TAG:-$(git rev-parse --short HEAD)}
echo "▶ docker buildx bake (tag=$TAG)"
export BUILDX_BAKE_ENTITLEMENTS_FS=${BUILDX_BAKE_ENTITLEMENTS_FS:-0}
cache_args=()
if [[ -n ${CACHE_REGISTRY:-} && -n ${CACHE_TAG:-} ]]; then
  cache_args+=(--set "*.cache-from=type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG}")
  cache_args+=(--set "*.cache-to=type=registry,ref=${CACHE_REGISTRY}/buildcache:${CACHE_TAG},mode=max")
fi
allow_args=()
cache_dir_real=$(cd "$CACHE_DIR" 2>/dev/null && pwd -P || echo "$CACHE_DIR")
allow_args+=("--allow=fs.read=$cache_dir_real")
allow_args+=("--allow=fs=$cache_dir_real")
cache_dir_parent=$(cd "$CACHE_DIR/.." 2>/dev/null && pwd -P || echo "$CACHE_DIR/..")
allow_args+=("--allow=fs.read=$cache_dir_parent")
allow_args+=("--allow=fs=$cache_dir_parent")
if rel_cache_dir=$(python3 - <<'PY'
import os
root = os.getcwd()
cache = os.path.abspath(os.environ.get('CACHE_DIR', root))
rel = os.path.relpath(cache, root)
print(rel)
PY
); then
  allow_args+=("--allow=fs.read=$rel_cache_dir")
  allow_args+=("--allow=fs=$rel_cache_dir")
  allow_args+=("--allow=fs.read=$(dirname "$rel_cache_dir")")
  allow_args+=("--allow=fs=$(dirname "$rel_cache_dir")")
fi
for allow_dir in base orchestrator api_server retriever worker_small worker_micro worker_big context_builder energy_manager llama-build; do
  allow_args+=("--allow=fs.read=$cache_dir_real/$allow_dir")
  allow_args+=("--allow=fs=$cache_dir_real/$allow_dir")
  if [[ -n ${rel_cache_dir:-} ]]; then
    allow_args+=("--allow=fs.read=$rel_cache_dir/$allow_dir")
    allow_args+=("--allow=fs=$rel_cache_dir/$allow_dir")
  fi
done
HOME="$HOME" TAG=$TAG docker buildx bake --builder "$BUILDER" --push \
  --file docker-bake.hcl \
  --set "*.platform=$PLATFORM" \
  "${cache_args[@]}" \
  "${allow_args[@]}"

echo "🎉 Build pipeline completed – images tagged with '$TAG'"
