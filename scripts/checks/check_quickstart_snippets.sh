#!/usr/bin/env bash
# Verify that CLI_Quickstart uses the same quickstart snippet as the canonical file.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

file="docs/snippets/quickstart_commands.md"
if [[ ! -f "$file" ]]; then
  flux_die "$file missing"
fi

expected=$(sed -n '/^```bash$/,/^```$/p' "$file" | sed '1d;$d')
trim() { sed 's/[[:space:]]*$//' ; }
expected=$(printf '%s\n' "$expected" | trim)
cli_file="docs/technical/guides/CLI_Quickstart.md"
start=$(grep -n "mirrors the \[Quickstart section" "$cli_file" | cut -d: -f1)
cli_snippet=$(tail -n +$((start)) "$cli_file" \
  | awk '/```bash/{flag=1;next} flag && /^```/{exit} flag' | trim)
if [[ "$cli_snippet" != "$expected" ]]; then
  flux_log_error "CLI_Quickstart.md quickstart snippet out of sync"
  diff -u <(printf '%s\n' "$expected") <(printf '%s\n' "$cli_snippet") >&2 || true
  flux_die "quickstart snippet mismatch"
fi

flux_log_success "quickstart snippets match"
