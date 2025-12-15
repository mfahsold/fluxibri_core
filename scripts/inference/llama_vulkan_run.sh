#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Run llama.cpp with Vulkan (GGML_VULKAN) on Linux.

Usage:
  scripts/inference/llama_vulkan_run.sh /path/to/model.gguf "Your prompt"

Environment variables:
  LLAMA_CPP_DIR   Path to a llama.cpp checkout (default: ./tmp/llama.cpp)
  LLAMA_BUILD_DIR Build dir (default: $LLAMA_CPP_DIR/build)
  NGL             GPU layers to offload (default: 999)
  CTX             Context size (default: 8192)
  THREADS         CPU threads (default: nproc)
  EXTRA_ARGS      Extra args appended to llama-cli invocation

Examples:
  NGL=999 CTX=8192 THREADS=12 scripts/inference/llama_vulkan_run.sh ~/models/model.gguf "Write a short poem"
EOF
}

if [[ ${1:-} == "-h" || ${1:-} == "--help" ]]; then
  usage
  exit 0
fi

model_path=${1:-}
prompt=${2:-}
if [[ -z ${model_path} || -z ${prompt} ]]; then
  usage
  exit 2
fi
if [[ ! -f ${model_path} ]]; then
  echo "error: model not found: ${model_path}" >&2
  exit 2
fi

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)

LLAMA_CPP_DIR=${LLAMA_CPP_DIR:-"${repo_root}/tmp/llama.cpp"}
LLAMA_BUILD_DIR=${LLAMA_BUILD_DIR:-"${LLAMA_CPP_DIR}/build"}
NGL=${NGL:-999}
CTX=${CTX:-8192}
THREADS=${THREADS:-"$(nproc)"}
EXTRA_ARGS=${EXTRA_ARGS:-}

need_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "error: missing required command: $1" >&2
    return 1
  fi
}

need_cmd git || {
  echo "hint: install with: sudo apt install -y git" >&2
  exit 1
}
need_cmd cmake || {
  echo "hint: install with: sudo apt install -y cmake" >&2
  exit 1
}
need_cmd make || {
  echo "hint: install with: sudo apt install -y build-essential" >&2
  exit 1
}

if ! command -v vulkaninfo >/dev/null 2>&1; then
  echo "warn: vulkaninfo not found (optional). Install with: sudo apt install -y vulkan-tools" >&2
fi

mkdir -p "${repo_root}/tmp"

if [[ ! -d ${LLAMA_CPP_DIR}/.git ]]; then
  echo "== cloning llama.cpp =="
  rm -rf "${LLAMA_CPP_DIR}"
  git clone --depth 1 https://github.com/ggerganov/llama.cpp "${LLAMA_CPP_DIR}"
fi

if [[ -x ${LLAMA_BUILD_DIR}/bin/llama-cli ]]; then
  :
else
  echo "== building llama.cpp (GGML_VULKAN=ON) =="
  cmake -S "${LLAMA_CPP_DIR}" -B "${LLAMA_BUILD_DIR}" \
    -DCMAKE_BUILD_TYPE=Release \
    -DGGML_VULKAN=ON
  cmake --build "${LLAMA_BUILD_DIR}" -j "${THREADS}"
fi

if [[ ! -x ${LLAMA_BUILD_DIR}/bin/llama-cli ]]; then
  echo "error: build produced no llama-cli at: ${LLAMA_BUILD_DIR}/bin/llama-cli" >&2
  exit 1
fi

if command -v vulkaninfo >/dev/null 2>&1; then
  echo "== Vulkan summary (vulkaninfo --summary) =="
  vulkaninfo --summary 2>/dev/null | sed -n '1,120p' || true
fi

echo "== running =="
set -x
"${LLAMA_BUILD_DIR}/bin/llama-cli" \
  -m "${model_path}" \
  -p "${prompt}" \
  -t "${THREADS}" \
  -c "${CTX}" \
  -ngl "${NGL}" \
  ${EXTRA_ARGS}
