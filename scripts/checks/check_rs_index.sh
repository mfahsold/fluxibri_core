#!/usr/bin/env bash
# Verify that the emb_idx RediSearch index exists.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

flux_require_command redis-cli

host=${1:-127.0.0.1}
port=${2:-6379}

indexes=$(redis-cli -h "$host" -p "$port" FT._LIST 2>/dev/null || true)
if ! printf '%s' "$indexes" | grep -q "emb_idx"; then
  flux_die "emb_idx not found on $host:$port"
fi

flux_log_success "emb_idx ready on $host:$port"
