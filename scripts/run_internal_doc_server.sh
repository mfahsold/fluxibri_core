#!/usr/bin/env bash
# Run the internal docs server and regenerate the docs index.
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


generate_index() {
  if [[ -d third_party/llama.cpp ]]; then
    go run ./cmd/gen_doc_index
  else
    GOWORK=off go run ./cmd/gen_doc_index
  fi
}

start_server() {
  echo "🚀 Starting internal doc server"
  generate_index
  if [[ -d third_party/llama.cpp ]]; then
    go run ./cmd/internal_doc_server "${args[@]}" &
  else
    GOWORK=off go run ./cmd/internal_doc_server "${args[@]}" &
  fi
  srv_pid=$!
}

if (( WATCH )); then
  if go list ./cmd/docs_watch >/dev/null 2>&1; then
    echo "🔭 Using Go watcher"
    if [[ -d third_party/llama.cpp ]]; then
      exec go run ./cmd/docs_watch "${args[@]}"
    else
      GOWORK=off exec go run ./cmd/docs_watch "${args[@]}"
    fi
  else
    start_server
    while inotifywait -e modify,create,delete,move -r docs >/dev/null; do
      kill "$srv_pid" 2>/dev/null || true
      start_server
    done
    wait "$srv_pid"
  fi
else
  generate_index
  if [[ -d third_party/llama.cpp ]]; then
    exec go run ./cmd/internal_doc_server "${args[@]}"
  else
    GOWORK=off exec go run ./cmd/internal_doc_server "${args[@]}"
  fi
fi
