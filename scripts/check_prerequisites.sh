#!/usr/bin/env bash
# check_prerequisites.sh - verify required tools and settings for fluxi up

set -euo pipefail

GOTOOLCHAIN=auto go run ./cmd/loadenv >/dev/null

# Export variables from .env for the checks below. This mirrors the behaviour
# of `fluxi.sh` which loads the file once and passes it to Docker Compose. The
# helper uses `set -a` so nested references like `SMALL_MODEL_PATH=${PHI3_PATH}/phi-1_5-Q4_K_M.gguf`
# are expanded correctly.
if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi


STRICT=0
VERBOSE=0
for arg in "$@"; do
  case $arg in
    --strict)
      STRICT=1
      ;;
    --verbose)
      VERBOSE=1
      ;;
  esac
done

if (( STRICT )); then
  scripts/check_go_version.sh --strict
else
  scripts/check_go_version.sh
fi


missing=0
err(){ echo "❌ $1" >&2; missing=1; }

need(){ command -v "$1" >/dev/null 2>&1 || err "'$1' not found"; }

need ffmpeg
need git
need cmake
need make
need g++
need curl
need git-lfs
need pkg-config

if command -v docker >/dev/null 2>&1; then
  :
else
  err "docker not found"
fi

# environment variables
check_model(){
  local name=$1 path=${!1:-}
  if [[ -z $path ]]; then
    err "$name not set"
  elif [[ ! -f $path ]]; then
    err "$name path '$path' missing"
  fi
}
check_model SMALL_MODEL_PATH
[[ -n ${BIG_MODEL_PATH:-} ]] && check_model BIG_MODEL_PATH

# llama.cpp sources and built library
if [[ ! -d third_party/llama.cpp ]]; then
  echo "▶ Fetching llama.cpp sources"
  scripts/setup_llama_cpp.sh --arch "$(uname -m)" --force >/dev/null 2>&1 || err "failed to fetch llama.cpp"
fi
arch=$(uname -m)
case $arch in
  x86_64) arch=amd64;;
  aarch64|arm64) arch=arm64;;
  *) arch=amd64;;
esac
lib="third_party/llama.cpp/build/$arch/libllama.a"
if [[ ! -f $lib ]]; then
  echo "▶ Building llama library"
  scripts/setup_llama_cpp.sh --arch "$(uname -m)" >/dev/null 2>&1 || err "libllama.a not found"
fi
if ! pkg-config --exists libcurl; then
  err "libcurl development files missing (install libcurl4-openssl-dev)"
fi

if [[ ${AI_OFFLINE_MODE:-0} -eq 0 ]]; then
  if ! curl -fs --head --connect-timeout 5 https://github.com >/dev/null 2>&1; then
    err "network unreachable (github.com)"
  fi
fi

if (( missing )); then
  echo "⚠️  prerequisites missing: $missing" >&2
  if [[ -t 1 ]]; then
    read -rp "Run scripts/install_prerequisites.sh now? [y/N] " ans
    if [[ $ans =~ ^[Yy]$ ]]; then
      if (( VERBOSE )); then
        bash scripts/install_prerequisites.sh --verbose
      else
        bash scripts/install_prerequisites.sh
      fi
    fi
  fi
  [[ $STRICT -eq 1 ]] && exit 1

fi
