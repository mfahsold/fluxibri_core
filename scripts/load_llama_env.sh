#!/usr/bin/env bash
# Ensure llama.cpp libraries exist and export CGO flags.
set -euo pipefail
cd "$(dirname "$0")/.."

scripts/check_llama_env.sh "$@" >/dev/null
# shellcheck disable=SC1091
source local_env/llama_env.sh

