#!/usr/bin/env bash
# benchmark_tokens.sh - measure per-worker throughput via gRPC
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

GO_BIN=${GO_BINARY:-go}
flux_require_command "$GO_BIN"

"$script_dir/../checks/check_go_version.sh" >/dev/null

cd "$(flux_repo_root)"

PROMPT=${1:-"Benchmark"}

"$GO_BIN" run ./cmd/benchmark_tokens "$PROMPT"
