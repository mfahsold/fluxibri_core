#!/usr/bin/env bash
# benchmark_tokens.sh - measure per-worker throughput via gRPC
# Usage: scripts/benchmark_tokens.sh [prompt]
set -euo pipefail
cd "$(dirname "$0")/.."

# Ensure Go is installed
source scripts/check_go_version.sh

PROMPT=${1:-"Benchmark"}

go run ./cmd/benchmark_tokens "$PROMPT"
