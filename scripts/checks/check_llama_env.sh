#!/usr/bin/env bash
# Shell wrapper around the Go implementation.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

GO_BIN=${GO_BINARY:-go}

arch="$($GO_BIN env GOARCH)"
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
    flux_log_error "$dir/${b}.{a,so} missing"
    missing=1
  fi
done
if (( missing )); then
  exit 1
fi

mkdir -p "$(dirname "$env_file")"
"$GO_BIN" run ./cmd/llama_flags > "$env_file"

if [[ -f $env_file ]]; then
  for b in "${bases[@]}"; do
    for ext in a so; do
      file="$dir/${b}.${ext}"
      if [[ -f $file && $env_file -ot $file ]]; then
        flux_log_error "$env_file older than $file"
        exit 1
      fi
    done
  done
  # shellcheck disable=SC1090
  source "$env_file"
else
  flux_die "$env_file missing"
fi

bin="./check_llama_env"
if [[ ! -x $bin ]]; then
  flux_log_info "building $bin"
  "$GO_BIN" build -o check_llama_env ./cmd/check_llama_env
fi

if "$bin" "$@"; then
  exit 0
fi

flux_log_warn "check failed – rebuilding llama.cpp"
scripts/setup/setup_gpu_auto.sh --force

"$bin" "$@"
