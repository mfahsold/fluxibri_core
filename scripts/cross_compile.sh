#!/usr/bin/env bash
# Cross-compile all binaries to linux/arm64.
# Requires the `gcc-aarch64-linux-gnu` package to be installed.
set -euo pipefail
GO_BIN=${GO_BINARY:-go}
trap 'echo "Cross compile failed at line $LINENO: $BASH_COMMAND" >&2' ERR

check_cmd() {
    local cmd=$1 hint=${2:-}
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "$cmd not found. $hint" >&2
        return 1
    fi
}

missing=0
check_cmd "$GO_BIN" "Install Go and ensure it is in your PATH." || missing=1
check_cmd aarch64-linux-gnu-gcc "Install gcc-aarch64-linux-gnu." || missing=1
check_cmd aarch64-linux-gnu-as "Install binutils-aarch64-linux-gnu." || missing=1
check_cmd aarch64-linux-gnu-ld "Install binutils-aarch64-linux-gnu." || missing=1

if (( missing )); then
    exit 1
fi

if [ ! -d third_party/llama.cpp ]; then
    echo "llama.cpp submodule missing – run 'git submodule update --init third_party/llama.cpp'" >&2
    exit 1
fi

echo "Using cross compiler $(aarch64-linux-gnu-gcc -dumpmachine) $(aarch64-linux-gnu-gcc -dumpversion)"

OUTPUT_DIR=${OUTPUT_DIR:-bin/arm64}
mkdir -p "$OUTPUT_DIR"

binaries=(
    worker_small
    retriever
    orchestrator
    worker_big
    context_builder
    energy_manager
    fluxibri
)

for bin in "${binaries[@]}"; do
    if [ ! -d "./cmd/$bin" ]; then
        echo "Skipping $bin: ./cmd/$bin not found" >&2
        continue
    fi
    echo "Building $bin..."
    CGO_ENABLED=1 GOOS=linux GOARCH=arm64 CC=aarch64-linux-gnu-gcc \
        "$GO_BIN" build -ldflags "-s -w" -o "$OUTPUT_DIR/$bin" "./cmd/$bin"
done

echo "Cross-compiled binaries written to $OUTPUT_DIR"
