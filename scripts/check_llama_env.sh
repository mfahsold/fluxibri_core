#!/usr/bin/env bash
# Shell wrapper around the Go implementation.
set -euo pipefail
cd "$(dirname "$0")/.."

arch=$(go env GOARCH)
dir="${LLAMA_OUT_DIR:-third_party/llama.cpp/build}/$arch"
env_file="local_env/llama_env.sh"
bases=(libllama libggml-cpu libggml libggml-base)

missing=0
for b in "${bases[@]}"; do
  found=""
  for ext in a so; do
    file="$dir/${b}.${ext}"
    [[ -f $file ]] && { found=$file; break; }
  done
  if [[ -z $found ]]; then
    echo "✗ $dir/${b}.{a,so} missing" >&2
    missing=1
  fi
done
if (( missing )); then
  exit 1
fi

if [[ -f $env_file ]]; then
  for b in "${bases[@]}"; do
    for ext in a so; do
      file="$dir/${b}.${ext}"
      if [[ -f $file && $env_file -ot $file ]]; then
        echo "✗ $env_file older than $file" >&2
        exit 1
      fi
    done
  done
  # export CGO flags for pkg-config lookup
  # shellcheck disable=SC1090
  source "$env_file"
else
  echo "✗ $env_file missing" >&2
  exit 1
fi

# verify archives contain no undefined symbols -> handled by check_llama_env

bin="./check_llama_env"
if [[ ! -x $bin ]]; then
  echo "▶ building $bin" >&2
  go build -o check_llama_env ./cmd/check_llama_env
fi

if "$bin" "$@"; then
  exit 0
fi

echo "▶ check failed – rebuilding llama.cpp" >&2
scripts/setup_llama_cpp.sh --force

"$bin" "$@"
exit $?
