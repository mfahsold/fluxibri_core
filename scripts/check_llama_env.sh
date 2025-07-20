#!/usr/bin/env bash
# Shell wrapper around the Go implementation.
set -euo pipefail
cd "$(dirname "$0")/.."

arch=$(go env GOARCH)
dir="${LLAMA_OUT_DIR:-third_party/llama.cpp/build}/$arch"
env_file="local_env/llama_env.sh"
libs=(libllama.a libggml-cpu.a libggml.a libggml-base.a)

missing=0
for l in "${libs[@]}"; do
  file="$dir/$l"
  if [[ ! -f $file ]]; then
    echo "✗ $file missing" >&2
    missing=1
  fi
done
if (( missing )); then
  exit 1
fi

if [[ -f $env_file ]]; then
  for l in "${libs[@]}"; do
    file="$dir/$l"
    if [[ $env_file -ot $file ]]; then
      echo "✗ $env_file older than $file" >&2
      exit 1
    fi
  done
else
  echo "✗ $env_file missing" >&2
  exit 1
fi

# verify archives contain no undefined symbols
nm_raw=$(nm -u "$dir/libllama.a" 2>&1)
nm_status=$?
nm_out=$(printf '%s' "$nm_raw" | grep ' U ' | grep -E '(ggml|gguf|llama)')
if (( nm_status != 0 && nm_status != 1 )); then
  echo "✗ nm failed" >&2
  echo "$nm_out" >&2
  exit 1
fi
if grep -q ' U ' <<<"$nm_out"; then
  echo "✗ undefined symbols in $dir/libllama.a" >&2
  grep ' U ' <<<"$nm_out" >&2
  exit 1
fi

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
