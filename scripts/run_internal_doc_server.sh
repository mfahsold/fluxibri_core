#!/usr/bin/env bash
# Run the internal docs server with automatic WebAssembly build.
# Usage: ./scripts/run_internal_doc_server.sh [--watch] [server args]
set -euo pipefail

WATCH=0
args=()

while [[ $# -gt 0 ]]; do
  case $1 in
    -w|--watch)
      WATCH=1 ;;
    *)
      args+=("$1") ;;
  esac
  shift
done

cd "$(dirname "$0")/.."

source scripts/check_go_version.sh

# Determine the required Go toolchain version from go.mod
GO_REQUIRED=$(awk '/^go /{print $2}' go.mod)
: "${GOTOOLCHAIN:=go${GO_REQUIRED}}"

build_assets() {
  echo "🔍 Generating docs_index.json"
  if [[ -f third_party/go-llama.cpp/go.mod ]]; then
    GOTOOLCHAIN="$GOTOOLCHAIN" go run ./cmd/gen_doc_index
  else
    echo "ℹ️ go-llama.cpp submodule missing, running with GOWORK=off" >&2
    GOWORK=off GOTOOLCHAIN="$GOTOOLCHAIN" go run ./cmd/gen_doc_index
  fi

  # Build the preview WASM helper
  if command -v tinygo >/dev/null; then
    echo "🛠 Building doc_preview.wasm via TinyGo"
    (
      cd cmd/doc_preview
      GOWORK=off tinygo build -o ../../docs/assets/doc_preview.wasm -target wasm .
    )
  else
    echo "ℹ️ TinyGo not found, falling back to go build" >&2
    (
      cd cmd/doc_preview
      GOOS=js GOARCH=wasm GOWORK=off go build -o ../../docs/assets/doc_preview.wasm .
    )
  fi
  mkdir -p docs/assets
  wasm_exec_path="$(go env GOROOT)/lib/wasm/wasm_exec.js"
  if [[ ! -f "$wasm_exec_path" ]]; then
    wasm_exec_path="$(go env GOROOT)/misc/wasm/wasm_exec.js"
    if [[ ! -f "$wasm_exec_path" ]]; then
      wasm_exec_path="$(go env GOTOOLDIR)/../misc/wasm/wasm_exec.js"
    fi
  fi
  cp "$wasm_exec_path" docs/assets/
}

start_server() {
  echo "🚀 Starting internal doc server"
  if [[ -f third_party/go-llama.cpp/go.mod ]]; then
    go run ./cmd/internal_doc_server "${args[@]}" &
  else
    GOWORK=off go run ./cmd/internal_doc_server "${args[@]}" &
  fi
  srv_pid=$!
}

build_assets

if (( WATCH )); then
  if go list ./cmd/docs_watch >/dev/null 2>&1; then
    echo "🔭 Using Go watcher"
    if [[ -f third_party/go-llama.cpp/go.mod ]]; then
      exec go run ./cmd/docs_watch "${args[@]}"
    else
      GOWORK=off exec go run ./cmd/docs_watch "${args[@]}"
    fi
  else
    start_server
    while inotifywait -e modify,create,delete,move -r docs >/dev/null; do
      kill "$srv_pid" 2>/dev/null || true
      build_assets
      start_server
    done
    wait "$srv_pid"
  fi
else
  if [[ -f third_party/go-llama.cpp/go.mod ]]; then
    exec go run ./cmd/internal_doc_server "${args[@]}"
  else
    GOWORK=off exec go run ./cmd/internal_doc_server "${args[@]}"
  fi
fi
