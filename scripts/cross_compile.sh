#!/usr/bin/env bash
# Cross-compile all binaries to linux/arm64.
# Requires the `gcc-aarch64-linux-gnu` package to be installed.
set -euo pipefail
trap 'echo "Cross compile failed at line $LINENO: $BASH_COMMAND" >&2' ERR

check_cmd() {
    local cmd=$1 hint=${2:-}
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "$cmd not found. $hint" >&2
        return 1
    fi
}

missing=0
check_cmd go "Install Go and ensure it is in your PATH." || missing=1
check_cmd aarch64-linux-gnu-gcc "Install gcc-aarch64-linux-gnu." || missing=1
check_cmd aarch64-linux-gnu-as "Install binutils-aarch64-linux-gnu." || missing=1
check_cmd aarch64-linux-gnu-ld "Install binutils-aarch64-linux-gnu." || missing=1

if (( missing )); then
    exit 1
fi

if [ ! -f third_party/llama.cpp/build/libllama.a ]; then
    echo "Building llama.cpp library..."
    bash scripts/setup_llama_cpp.sh --arch arm64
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
        go build -o "$OUTPUT_DIR/$bin" "./cmd/$bin"
done

echo "Cross-compiled binaries written to $OUTPUT_DIR"
