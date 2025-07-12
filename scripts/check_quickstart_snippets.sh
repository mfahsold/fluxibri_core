#!/usr/bin/env bash
# Verify that README.md and CLI_Quickstart use the same quickstart snippet.
set -euo pipefail
cd "$(dirname "$0")/.."

file="docs/snippets/quickstart_commands.md"
if [[ ! -f "$file" ]]; then
  echo "✗ $file missing" >&2
  exit 1
fi

# Extract snippet from file, remove code fences
expected=$(sed -n '/^```bash$/,/^```$/p' "$file" | sed '1d;$d')
trim() { sed 's/[[:space:]]*$//' ; }
expected=$(printf '%s\n' "$expected" | trim)

# Compare README snippet
readme_snippet=$(awk '/```bash/{flag=1;next} flag && /^```/{exit} flag' README.md | trim)
if [[ "$readme_snippet" != "$expected" ]]; then
  echo "✗ README.md quickstart snippet out of sync" >&2
  diff -u <(printf '%s\n' "$expected") <(printf '%s\n' "$readme_snippet") >&2 || true
  exit 1
fi

# Extract snippet from CLI_Quickstart after the sync comment
cli_file="docs/technical/guides/CLI_Quickstart.md"
start=$(grep -n "mirrors the \[Quickstart section" "$cli_file" | cut -d: -f1)
cli_snippet=$(tail -n +$((start)) "$cli_file" \
  | awk '/```bash/{flag=1;next} flag && /^```/{exit} flag' | trim)
if [[ "$cli_snippet" != "$expected" ]]; then
  echo "✗ CLI_Quickstart.md quickstart snippet out of sync" >&2
  diff -u <(printf '%s\n' "$expected") <(printf '%s\n' "$cli_snippet") >&2 || true
  exit 1
fi

echo "✓ quickstart snippets match"
