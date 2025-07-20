#!/usr/bin/env bash
# Update the llama.cpp submodule to the latest commit and rebuild static libs.
# Usage: scripts/update_llama.sh [commit]
set -euo pipefail
cd "$(dirname "$0")/.."

commit=${1:-}

if [[ -n "$commit" ]]; then
  git -C third_party/llama.cpp fetch origin "$commit"
  git -C third_party/llama.cpp checkout "$commit"
else
  git submodule deinit -f third_party/llama.cpp
  git submodule update --init --depth 1 --remote third_party/llama.cpp
  commit=$(git -C third_party/llama.cpp rev-parse HEAD)
fi

scripts/setup_llama_cpp.sh --force

go mod tidy

cat <<MSG
llama.cpp updated to $commit
You may commit the updated submodule and go.sum.
MSG
