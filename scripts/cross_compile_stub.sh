#!/usr/bin/env bash
# Cross-compiles all project binaries for linux/arm64 so that they can be
# executed on Apple M-series Macs or other ARM machines. The script assumes the
# host has the `gcc-aarch64-linux-gnu` toolchain installed. Use
# `scripts/install_cross_compiler.sh` or `sudo apt install gcc-aarch64-linux-gnu`
# to install it.

# Fail on errors, uninitialised variables and propagate failures in pipelines
set -euo pipefail

# Verify that the cross compiler is present before attempting any builds.
if ! command -v aarch64-linux-gnu-gcc >/dev/null 2>&1; then
    echo "aarch64-linux-gnu-gcc not found." >&2
    echo "Install it with 'sudo apt install gcc-aarch64-linux-gnu'" >&2
    echo "or run scripts/install_cross_compiler.sh." >&2
    exit 1
fi

# Determine the repository root to ensure the commands work regardless of the
# current working directory when the script is invoked.
project_root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$project_root"

# Output directory for cross-compiled binaries
mkdir -p bin

# List of command binaries to build. Extend this array when new commands are
# added under cmd/.
binaries=(worker_small retriever orchestrator worker_big context_builder energy_manager)
for b in "${binaries[@]}"; do
    echo "Building $b for linux/arm64..."

    # The cross compiler is passed via CC. CGO_ENABLED=1 is required because the
    # workers link against the C-based llama.cpp library. GOOS and GOARCH select
    # the target platform.
    CC=aarch64-linux-gnu-gcc CGO_ENABLED=1 GOOS=linux GOARCH=arm64 \
        go build -o "bin/${b}_linux_arm64" "./cmd/$b"
done

# Notify user of the output location so they can copy the binaries to their
# target machine or incorporate them into Docker images.
echo "Arm64 binaries written to ./bin"
