#!/usr/bin/env bash
# Run the internal docs server with automatic WebAssembly build.
# Usage: ./scripts/run_internal_doc_server.sh [server args]
set -euo pipefail

cd "$(dirname "$0")/.."

source scripts/check_go_version.sh

echo "🔍 Generating docs_index.json"
if [[ -f third_party/go-llama.cpp/go.mod ]]; then
  GOTOOLCHAIN=go1.24.1 go run ./cmd/gen_doc_index
else
  echo "ℹ️ go-llama.cpp submodule missing, running with GOWORK=off" >&2
  GOWORK=off GOTOOLCHAIN=go1.24.1 go run ./cmd/gen_doc_index
fi

# Build the preview WASM helper
if command -v tinygo >/dev/null; then
  echo "🛠 Building doc_preview.wasm via TinyGo"
  tinygo build -o docs/assets/doc_preview.wasm -target wasm ./cmd/doc_preview
else
  echo "ℹ️ TinyGo not found, falling back to go build" >&2
  GOOS=js GOARCH=wasm go build -o docs/assets/doc_preview.wasm ./cmd/doc_preview
fi
cp $(go env GOROOT)/lib/wasm/wasm_exec.js docs/assets/

echo "🚀 Starting internal doc server"
if [[ -f third_party/go-llama.cpp/go.mod ]]; then
  exec go run ./cmd/internal_doc_server "$@"
else
  GOWORK=off exec go run ./cmd/internal_doc_server "$@"
fi
