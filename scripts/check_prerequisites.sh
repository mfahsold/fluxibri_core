#!/usr/bin/env bash
# check_prerequisites.sh - verify required tools and settings for fluxi up
set -euo pipefail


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
if [[ ! -d third_party/go-llama.cpp ]]; then
  err "third_party/go-llama.cpp missing (run scripts/setup_llama_cpp.sh)"
fi
arch=$(uname -m)
case $arch in
  x86_64) arch=amd64;;
  aarch64|arm64) arch=arm64;;
  *) arch=amd64;;
esac
lib="third_party/go-llama.cpp/build/${arch}/libbinding.a"
if [[ ! -f $lib ]]; then
  err "libbinding.a not found for $arch (run scripts/setup_llama_cpp.sh)"
fi

if (( missing )); then
  echo "⚠️  prerequisites missing: $missing" >&2

  [[ $STRICT -eq 1 ]] && exit 1

fi
