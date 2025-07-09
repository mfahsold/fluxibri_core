#!/usr/bin/env bash
# ==============================================================================
#  fluxi.sh – orchestration helper for local dev setups
#  * Loads `.env` to obtain model paths and backend settings
#  * Generates persistent CGO exports under `local_env/`
#  * Invokes the build pipeline and starts containers via docker compose
#  * Logs to `logs/fluxi.log` when run with `--trace`
#  The script expects Docker with the compose plugin and Go 1.24+.
#  It modifies no tracked files unless `--reset-repo` is passed.
#  Race conditions may appear when multiple `fluxi` commands run concurrently
#  because generated environment files are overwritten. Run one instance at a
#  time to avoid clobbering `local_env/`.
# ==============================================================================
set -euo pipefail
# Resolve this script's absolute path reliably, even when invoked via symlink or
# from another directory.
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SELF="$SELF_DIR/$(basename "${BASH_SOURCE[0]}")"
cd "$SELF_DIR/.."

# Default log location for usage text and helpers
LOG_FILE=${LOG_FILE:-logs/fluxi.log}

# 1) Ensure libllama.a exists before loading .env
case "$(uname -m)" in
  x86_64)   _arch=amd64 ;;
  aarch64|arm64) _arch=arm64 ;;
  *)        _arch=amd64 ;;
esac
if [[ ! -f "third_party/llama.cpp/build/${_arch}/libllama.a" ]]; then
  echo "▶ Building libllama.a for ${_arch}"
  scripts/setup_llama_cpp.sh --arch "$(uname -m)"
fi

# 2) Load .env via Go helper
GOTOOLCHAIN=auto go run ./cmd/loadenv >/dev/null

# Default TAG to the current commit so compose uses freshly built images
: "${TAG:=$(git rev-parse --short HEAD)}"
export TAG

# 3) Detect Compose command
if command -v docker &>/dev/null && docker compose version &>/dev/null; then
  DC="docker compose"
else
  echo "❌ 'docker compose' plugin not found. Bitte Docker ≥ 20.10 und das Compose-Plugin installieren." >&2
  exit 1
fi

usage() {
  cat <<EOF
Usage: $(basename "$0") up|build|down|deinstall|env-info [options]

  up         Start services (no build)
  build      Build images, then start
  down       Stop services and clean up
  deinstall  Remove caches & reset Docker
  env-info   Print environment information

Options:
  -v, --verbose      Enable debug output
  --trace            Log every command and save to ${LOG_FILE:-logs/fluxi.log}
  --prune-builder    (down/deinstall) Drop BuildKit cache layers
  --prune-volumes    (down/deinstall) Remove orphaned volumes
  --reset-repo       (down/deinstall) Reset repo tracked files
  --rebuild-binding  Force rebuild of libllama.a
  -h, --help         Show this help
EOF
  exit 1
}

cmd=${1:-}
case "$cmd" in
  up|build|down|deinstall|env-info)
    shift ;;
  model)
    if [[ ${2:-} == "setup" ]]; then
      echo "❌ 'fluxi model setup' is not supported. Did you mean './fluxibri model setup --download'?" >&2
      exit 1
    else
      usage
    fi ;;
  *) usage ;;
esac

VERBOSE=0  # 0=info, 1=debug, 2=trace
RESET_REPO=0
REBUILD_BINDING=0
extra_args=()

# 3) Parse flags
while [[ $# -gt 0 ]]; do
  case "$1" in
    -v|--verbose)
      VERBOSE=1 ;;
    --trace)
      VERBOSE=2 ;;
    --prune-builder|--prune-volumes)
      extra_args+=("$1") ;;
    --reset-repo)
      RESET_REPO=1
      extra_args+=("$1") ;;
    --rebuild-binding)
      REBUILD_BINDING=1 ;;
    -h|--help)
      usage ;;
    *)
      extra_args+=("$1") ;;
  esac
  shift
done

(( VERBOSE == 2 )) && set -x

# Prepare environment exports for local builds
ensure_env(){
  # $dir holds per-machine exports so CGO flags survive across shells.
  # Each call updates the files when missing but keeps previous values.
  local dir=${ENV_DIR:-local_env}
  mkdir -p "$dir"
  GOTOOLCHAIN=auto go run ./cmd/loadenv >/dev/null

  # shellcheck source=/dev/null
  source "$dir/llama_env.sh"
  case ${arch:-$(uname -m)} in
    x86_64)   _arch=amd64 ;;
    aarch64|arm64) _arch=arm64 ;;
    *)        _arch=amd64 ;;
  esac
  if [[ ! -f "third_party/llama.cpp/build/${_arch}/libllama.a" ]]; then
    echo "⚠️  third_party/llama.cpp/build/${_arch}/libllama.a not found." >&2
    echo "   Run 'scripts/setup_llama_cpp.sh --force' to rebuild the library." >&2
    echo "   See docs/technical/guides/Troubleshooting.md#cgo-binding-issues" >&2
  fi

  if [[ ${FLUXIBRI_BACKEND:-onnx} == "onnx" ]]; then
    local onnx_env="$dir/onnx_env.sh"
    if [[ ! -f $onnx_env ]]; then
      echo "▶ Generating ONNX env to $onnx_env"
      scripts/onnx_env.sh | grep '^export ' > "$onnx_env"
    fi
    # shellcheck source=/dev/null
    source "$onnx_env"
  fi
}

# Wrapper for 'docker compose up' that logs llama_server output on failure
compose_up(){
  if ! $DC --env-file .env -f deploy/compose/docker-compose.yml up -d orchestrator api_server worker_small; then
    mkdir -p "$(dirname "$LOG_FILE")"
    echo "✖ docker compose up failed. Capturing llama_server logs to $LOG_FILE" >&2
    $DC logs llama_server >> "$LOG_FILE"
    return 1
  fi
}

# Selects the proper llama server image.
select_llama_image(){
  if ! command -v nvidia-smi >/dev/null 2>&1 && [[ -z ${LLAMA_SERVER_IMAGE:-} ]]; then
    LLAMA_SERVER_IMAGE=ghcr.io/ggml-org/llama.cpp:server
    echo "▶ nvidia-smi not found – using $LLAMA_SERVER_IMAGE"
  else
    echo "▶ Using LLAMA_SERVER_IMAGE=${LLAMA_SERVER_IMAGE:-ghcr.io/ggml-org/llama.cpp:server-cuda}"
  fi
  export LLAMA_SERVER_IMAGE
}

# 4) Command dispatch
case "$cmd" in

  env-info)
    GOTOOLCHAIN=auto go run ./cmd/envinfo
    ;;

  down|deinstall)
    GOTOOLCHAIN=local go run ./cmd/cleanup_env --force --skip-prune "${extra_args[@]}"
    (( RESET_REPO )) && bash scripts/reset_repo_keep_models.sh "${extra_args[@]}"
    if [[ "$cmd" == deinstall ]]; then
      rm -rf logs registry-data redis_data .buildx-cache
    fi
    ;;

  up)
    select_llama_image
    ensure_env
    # Load model paths from .env for early checks
    if [[ -f .env ]]; then
      set -a
      # shellcheck disable=SC1091
      source .env
      set +a
    fi

    for var in SMALL_MODEL_PATH MICRO_MODEL_PATH ONNX_MODEL_PATH BIG_MODEL_PATH; do
      path=${!var:-}
      if [[ -n $path && ! -f $path ]]; then
        echo "❌ $var path '$path' missing" >&2
        echo "   Run './fluxibri model env --download' to fetch the weights." >&2
        exit 1
      fi
    done

    if ! docker info 2>/dev/null | grep -iq nvidia; then
      echo "⚠️  NVIDIA runtime not detected; using CPU llama-server image" >&2
      : "${LLAMA_SERVER_IMAGE:=ghcr.io/ggml-org/llama.cpp:server}"
    fi

    img_missing=0
    if ! docker image inspect "${REGISTRY:-localhost:5000}/fluxibri-base:${TAG}" >/dev/null 2>&1; then
      img_missing=1
    fi
    if ! docker image inspect "${REGISTRY:-localhost:5000}/fluxibri-orchestrator:${TAG}" >/dev/null 2>&1; then
      img_missing=1
    fi
    if ! docker image inspect "${REGISTRY:-localhost:5000}/fluxibri-worker_small:${TAG}" >/dev/null 2>&1; then
      img_missing=1
    fi
    if (( img_missing )); then
      echo "▶ Building required images"
      REBUILD_BINDING=$REBUILD_BINDING bash scripts/build_everything.sh
    fi
    trap 'bash "$0" down -v "${extra_args[@]}"' ERR INT
    # Enable redis and llama_server profiles unless already set
    profiles=${COMPOSE_PROFILES:-}
    case ",$profiles," in
      *,redis,*) ;;
      *) profiles="${profiles:+$profiles,}redis";;
    esac
    case ",$profiles," in
      *,llama_server,*) ;;
      *) profiles="${profiles:+$profiles,}llama_server";;
    esac
    case ",$profiles," in
      *,retriever,*) ;;
      *) profiles="${profiles:+$profiles,}retriever";;
    esac
    export COMPOSE_PROFILES="$profiles"
    compose_up
    ;;

  build)
    select_llama_image
    echo "▶ Ensuring the llama library"
    scripts/setup_llama_cpp.sh --arch "$(uname -m)"
    echo "▶ Downloading models if missing"
    if ! go run ./cmd/verify_models --check-architecture >/dev/null 2>&1; then
      fluxibri model setup --download
      go run ./cmd/verify_models --check-architecture
    fi
    if ! scripts/check_prerequisites.sh --strict; then
      echo "⚠️  missing prerequisites detected" >&2
      if [[ -t 1 ]]; then
        read -rp "Run scripts/install_prerequisites.sh now? [y/N] " ans
        if [[ $ans =~ ^[Yy]$ ]]; then
          bash scripts/install_prerequisites.sh --yes
          scripts/check_prerequisites.sh --strict || exit 1
        else
          echo "Please run scripts/install_prerequisites.sh and retry" >&2
          exit 1
        fi
      else
        echo "Run 'scripts/install_prerequisites.sh' to install them" >&2
        exit 1
      fi
    fi
    source scripts/llama_env.sh
    case ${arch:-$(uname -m)} in
      x86_64)   _arch=amd64 ;;
      aarch64|arm64) _arch=arm64 ;;
      *)        _arch=amd64 ;;
    esac
    if [[ ! -f "third_party/llama.cpp/build/${_arch}/libllama.a" ]]; then
      echo "⚠️  third_party/llama.cpp/build/${_arch}/libllama.a not found." >&2
      echo "   Run 'scripts/setup_llama_cpp.sh --force' to rebuild the library." >&2
      echo "   See docs/technical/guides/Troubleshooting.md#cgo-binding-issues" >&2
    fi
    echo "▶ Building the CLI"
    GOTOOLCHAIN=auto go build -o fluxibri ./cmd/fluxibri
    ensure_env
    REBUILD_BINDING=$REBUILD_BINDING bash scripts/build_everything.sh
    profiles=${COMPOSE_PROFILES:-}
    case ",$profiles," in
      *,redis,*) ;;
      *) profiles="${profiles:+$profiles,}redis";;
    esac
    case ",$profiles," in
      *,llama_server,*) ;;
      *) profiles="${profiles:+$profiles,}llama_server";;
    esac
    case ",$profiles," in
      *,retriever,*) ;;
      *) profiles="${profiles:+$profiles,}retriever";;
    esac
    export COMPOSE_PROFILES="$profiles"
    compose_up
    ;;

esac
