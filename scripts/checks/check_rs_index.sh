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
  flux_log_warn "emb_idx not found on $host:$port – attempting to seed via cmd/context_builder"
  if ! command -v go >/dev/null 2>&1; then
    flux_die "Go toolchain missing and emb_idx not present on $host:$port"
  fi
  if ! (cd "$(flux_repo_root)" && go run ./cmd/context_builder -redis >/dev/null 2>&1); then
    flux_die "seeding emb_idx failed and index still missing on $host:$port"
  fi
  indexes=$(redis-cli -h "$host" -p "$port" FT._LIST 2>/dev/null || true)
  if ! printf '%s' "$indexes" | grep -q "emb_idx"; then
    flux_die "emb_idx still missing on $host:$port after automatic seeding"
  fi
fi

flux_log_success "emb_idx ready on $host:$port"
