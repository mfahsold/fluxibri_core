#!/usr/bin/env bash
# Rebuild go-llama.cpp binding and update to pinned revision
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

echo "▶ Updating submodule to pinned revision"
GO_LLAMA_REV=${GO_LLAMA_REV:-6a8041ef6b46d4712afc3ae791d1c2d73da0ad1c}
git submodule update --init --depth 1 --remote third_party/go-llama.cpp
# ensure we checkout exactly
git -C third_party/go-llama.cpp checkout "$GO_LLAMA_REV"

# rebuild the static library
scripts/setup_llama_cpp.sh --verbose

# format potential patched files
if command -v gofmt >/dev/null; then
  gofmt -w third_party/go-llama.cpp/binding.go 2>/dev/null || true
fi

pre-commit run --files scripts/setup_llama_cpp.sh scripts/rebuild_binding.sh third_party/go-llama.cpp/binding.go || true
