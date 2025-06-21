### scripts/build_everything.sh
```bash
#!/usr/bin/env bash
# End-to-End Build-Pipeline (Registry → Buildx → ko → bake)
set -Eeuo pipefail

# 1) Load .env
if [[ -f .env ]]; then
  set -o allexport; source .env; set +o allexport
fi

# 2) Init go-llama.cpp submodule
if [[ ! -f third_party/go-llama.cpp/go.mod ]]; then
  echo "▶ Initializing go-llama.cpp submodule..."
  git submodule update --init --depth=1 third_party/go-llama.cpp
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
AUTO_REGISTRY=1
VERBOSE=0

# 5) IPv4 fallback
if [[ $REGISTRY_HOST == localhost ]] && ! nc -6 -z localhost $REGISTRY_PORT &>/dev/null; then
  REGISTRY_HOST=127.0.0.1
fi

# 6) CLI flags
while getopts ":b:r:p:vh" opt; do
  case $opt in
    b) BUILDER=$OPTARG ;; r) AUTO_REGISTRY=0 ;; p) PLATFORM=$OPTARG ;;
    v) VERBOSE=1 ;; h) sed -n '1,50p' "$0"; exit 0 ;;
    *) echo "Usage: $0 [-b builder] [-r] [-p platform] [-v]" >&2; exit 1 ;;
  esac
done
shift $((OPTIND-1))
[[ $VERBOSE -eq 1 ]] && set -x

# 7) Tool checks
for cmd in docker docker-compose nc ko go make gcc g++; do
  command -v "$cmd" &>/dev/null || { echo "❌ '$cmd' missing" >&2; exit 1; }
done

# 8) Version warnings
t():
  version_ge() { [ "$(printf '%s\n' "$1" "$2" | sort -V | head -n1)" = "$1" ]; }
ko_ver=$(ko version | sed 's/^v//;q')
bx_ver=$(docker buildx version | awk 'NR==1{print $2}')
version_ge 0.18 $ko_ver || echo "⚠️ ko ≥0.18 recommended (found $ko_ver)"
version_ge 0.11 $bx_ver || echo "⚠️ buildx ≥0.11 recommended (found $bx_ver)"

# 9) Git status
if ! git diff --quiet || ! git diff --cached --quiet || git ls-files --others --exclude-standard | grep -q .; then
  echo "⚠️ uncommitted changes detected"
fi

# 10) Registry
enable_registry(){
  if docker ps -q -f name=flux-registry | grep -q .; then return; fi
  (( AUTO_REGISTRY )) || return
  echo "▶ starting registry on :$REGISTRY_PORT"
  docker compose -f docker-compose.registry.yml up -d
  REGISTRY_STARTED=1
  for i in {1..60}; do nc -z $REGISTRY_HOST $REGISTRY_PORT && break; sleep 1; done
}
enable_registry

# 11) KO repo
export KO_DOCKER_REPO=${KO_DOCKER_REPO:-$REGISTRY_HOST:$REGISTRY_PORT/llm}

# 12) Buildx builder
echo "▶ preparing Buildx builder $BUILDER"
BUILDER=$BUILDER NODES_FILE=${NODES_FILE:-infra/nodes.yaml} source scripts/setup_buildx_builder.sh ${VERBOSE:+--verbose}
echo "🏁 Builder $BUILDER ready"

# 13) Llama bindings
if [[ ${BUILD_WORKER_SMALL:-1} -eq 1 ]]; then
  source <(scripts/setup_llama_cpp.sh --export)
  export CGO_ENABLED=1
  arch=${PLATFORM#*/}
  lib=third_party/go-llama.cpp/build/$arch/libbinding.a
  [[ -f $lib ]] || { echo "▶ building libbinding for $arch"; scripts/setup_llama_cpp.sh --arch $arch --verbose; }
  [[ -f $lib ]] || { echo "❌ libbinding missing" >&2; exit 1; }
  export CGO_LDFLAGS="-L$(dirname $lib) -lbinding -pthread"
else
  export CGO_ENABLED=0
fi

# 14) Tests
if [[ $RUN_TESTS -eq 1 ]]; then
  echo "▶ running Go tests"
  GOTOOLCHAIN=local go test ./...
else
  echo "▶ skipping Go tests"
fi

# 15) .ko.yaml lint
echo "▶ validating .ko.yaml"
ko build --push=false --sbom=none ./cmd/fluxibri &>/dev/null && echo "✅ .ko.yaml OK"

# 16) Ko build
echo "▶ ko building services"
ko build ./cmd/{worker_small,retriever,orchestrator,worker_big,context_builder,energy_manager} --platform="$PLATFORM"

# 17) Bake + push
mkdir -p ${CACHE_DIR:-.buildx-cache}
TAG=${TAG:-$(git rev-parse --short HEAD)}
echo "▶ docker buildx bake (tag=$TAG)"
docker buildx bake --builder $BUILDER --push --set "*.platform=$PLATFORM" --file docker-bake.hcl --set "*.*.tags=$TAG"

echo "🎉 Build pipeline finished – images tagged $TAG"
```  
