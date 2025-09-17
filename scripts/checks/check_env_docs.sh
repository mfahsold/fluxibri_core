#!/usr/bin/env bash
# Verify that every variable in .env is mentioned in Environment.md
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

env_file=".env"
doc_file="docs/technical/guides/Environment.md"

env_vars=$(grep -oE '^[[:space:]]*#?[[:space:]]*[A-Z0-9_]+=' "$env_file" | sed -E 's/^\s*#?\s*([A-Z0-9_]+)=.*/\1/' | sort -u)

missing=()
for var in $env_vars; do
  if ! grep -q "\`$var\`" "$doc_file"; then
    missing+=("$var")
  fi
done

if (( ${#missing[@]} )); then
  printf 'Variables in %s not documented in %s:\n' "$env_file" "$doc_file" >&2
  printf '%s\n' "${missing[@]}" >&2
  flux_die "environment docs out of sync"
fi

flux_log_success "environment docs in sync"
