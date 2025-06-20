#!/usr/bin/env bash
set -euo pipefail

# minimal dry-run to verify that startup scripts load
DRY=0
if [[ ${1:-} == --dry-run ]]; then
  DRY=1
  shift
fi

# Absolute path to Go binary in case PATH is bypassed
export PATH="/usr/local/go/bin:${PATH:-/usr/bin:/bin:/usr/local/bin}"

cd "$(dirname "$0")/.."

# --- Load .env -------------------------------------------------------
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

# --- Check dependencies ---
source scripts/check_go_version.sh

ffmpeg_cmd=${FFMPEG_BIN:-ffmpeg}
if ! command -v "$ffmpeg_cmd" >/dev/null 2>&1; then
  echo "⚠️  '$ffmpeg_cmd' not found in PATH. Install ffmpeg or set FFMPEG_BIN." >&2
fi

if (( DRY )); then
  echo "(dry-run) dev_startup.sh loaded" >&2
  exit 0
fi


# --- Verify model paths and download if needed ------------------------
need_download=0
if [[ -n ${SMALL_MODEL_REPO:-} ]] && [[ -z ${SMALL_MODEL_PATH:-} || ! -f $SMALL_MODEL_PATH ]]; then
  need_download=1
fi
if [[ -n ${BIG_MODEL_REPO:-} ]] && [[ -z ${BIG_MODEL_PATH:-} || ! -f "$BIG_MODEL_PATH" ]]; then
  need_download=1
fi
if [[ $need_download -eq 1 ]]; then
  echo "🔽 Downloading missing models ..."
  GOTOOLCHAIN=local go run ./cmd/download_models_env || true
fi
if [ -z "${SMALL_MODEL_PATH:-}" ] || [ ! -f "$SMALL_MODEL_PATH" ]; then
  echo "❌ SMALL_MODEL_PATH not set or file missing: '$SMALL_MODEL_PATH'" >&2
  echo "    Please update .env to reference a valid GGUF model." >&2
  exit 1
fi
if [ -n "${BIG_MODEL_PATH:-}" ] && [ ! -f "$BIG_MODEL_PATH" ]; then
  echo "❌ BIG_MODEL_PATH points to a missing file: '$BIG_MODEL_PATH'" >&2
  exit 1
fi

# Read model header and validate architecture
echo "🔎 Checking model architecture"
if ! GOTOOLCHAIN=local go run ./cmd/verify_models --check-architecture >/dev/null; then
  echo "❌ Unknown model architecture. Please update go-llama.cpp." >&2
  exit 1
fi

# --- Ensure libbinding.a -----------------------------------------------
# BUILD_WORKER_SMALL decides whether the small worker runs locally. When
# enabled we need the llama.cpp bindings even with the GPU backend.
BUILD_WORKER_SMALL=${BUILD_WORKER_SMALL:-1}
if [[ $BUILD_WORKER_SMALL -eq 1 || ${FLUXIBRI_BACKEND:-llama.cpp} != "llama-server" ]]; then
  llama_opts=(--verbose)
  source <(scripts/setup_llama_cpp.sh --export "${llama_opts[@]}")
  case $(uname -m) in
    x86_64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) arch=amd64 ;;
  esac
  lib="third_party/go-llama.cpp/build/${arch}/libbinding.a"
  if [[ ! -f $lib ]]; then
    echo "🔨 building libbinding.a for $arch"
    scripts/setup_llama_cpp.sh "${llama_opts[@]}" --arch "$arch"
  fi
  if [[ ! -f $lib ]]; then
    echo "❌ libbinding.a missing despite setup." >&2
    echo "    After fixing network issues, run 'scripts/setup_llama_cpp.sh --verbose'." >&2
    exit 1
  fi
  libdir=$(realpath "third_party/go-llama.cpp/build/${arch}")
  export CGO_LDFLAGS="-L${libdir} -lbinding -pthread"

  # verify vendored libraries for all target architectures
  for a in amd64 arm64; do
    expect="third_party/go-llama.cpp/build/${a}/libbinding.a"
    if [[ ! -f $expect ]]; then
      echo "❌ missing $expect" >&2
      echo "    rerun 'scripts/setup_llama_cpp.sh --verbose' to rebuild" >&2
      exit 1
    fi
  done
else
  export CGO_ENABLED=0   # no worker uses llama.cpp
fi

# --- Generate doc index ---
echo "🔍 Generating docs_index with Go"
GOTOOLCHAIN=local go run ./cmd/gen_doc_index

# --- Start development services ---
if [[ ${RUN_SMOKE_TESTS:-0} -eq 1 ]]; then
  echo "🚀 Starting Fluxibri dev server with smoke tests"
  env GOTOOLCHAIN=local go run ./cmd/fluxibri dev-up "$@" &
  PID=$!
  for _ in {1..10}; do
    [[ -f docs_index.json ]] && break
    sleep 1
  done
  args=(--attach)
  [[ $- == *x* ]] && args+=(--verbose)
  bash scripts/run_smoke_tests.sh "${args[@]}"
  wait $PID
else
  echo "🚀 Starting Fluxibri dev server"
  exec env GOTOOLCHAIN=local go run ./cmd/fluxibri dev-up "$@"
fi
