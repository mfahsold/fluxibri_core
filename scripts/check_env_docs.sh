#!/usr/bin/env bash
# Verify that every variable in .env is mentioned in Environment.md
set -euo pipefail
cd "$(dirname "$0")/.."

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
  echo "Variables in $env_file not documented in $doc_file:" >&2
  printf '%s\n' "${missing[@]}" >&2
  exit 1
fi

echo "✓ environment docs in sync"
