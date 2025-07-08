#!/usr/bin/env bash
# check_prerequisites.sh - verify required tools and settings for fluxi up

set -euo pipefail

if [[ -f .env ]]; then
  set +u
  set -o allexport
  source .env
  set +o allexport
  set -u
fi


STRICT=0
if [[ ${1:-} == --strict ]]; then
  STRICT=1
fi


missing=0
err(){ echo "❌ $1" >&2; missing=1; }

need(){ command -v "$1" >/dev/null 2>&1 || err "'$1' not found"; }

need go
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
  err "third_party/llama.cpp missing (run scripts/setup_llama_cpp.sh)"
fi
arch=$(uname -m)
case $arch in
  x86_64) arch=amd64;;
  aarch64|arm64) arch=arm64;;
  *) arch=amd64;;
esac
lib="third_party/llama.cpp/build/$arch/libllama.a"
if [[ ! -f $lib ]]; then
  err "libllama.a not found (run scripts/setup_llama_cpp.sh)"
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

  [[ $STRICT -eq 1 ]] && exit 1

fi
