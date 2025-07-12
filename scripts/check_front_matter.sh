#!/usr/bin/env bash
# Fail if staged Markdown files lack required YAML front matter fields.
set -euo pipefail

cd "$(dirname "$0")/.."

files=$(git diff --cached --name-only --diff-filter=ACM \
  | grep '\.md$' \
  | grep -v '^docs/business/nerdtime/' \
  | grep -v '^docs/general/backlog.md$' || true)

if [[ -z "$files" ]]; then
  exit 0
fi

missing=0
for f in $files; do
  content=$(git show ":$f" || true)
  if ! printf '%s\n' "$content" | head -n 1 | grep -q '^---'; then
    echo "✗ $f missing YAML front matter" >&2
    missing=1
    continue
  fi
  header=$(printf '%s\n' "$content" | awk 'NR==1{next} /^---$/{exit} {print}')
  for field in title summary updated; do
    if ! printf '%s\n' "$header" | grep -q "^$field:"; then
      echo "✗ $f missing '$field'" >&2
      missing=1
    fi
  done
done

if [[ $missing -eq 1 ]]; then
  exit 1
fi

for f in $files; do
  content=$(git show ":$f" || true)
  if ! printf '%s\n' "$content" | grep -q '[A-Za-z]'; then
    echo "✗ $f appears to lack English text" >&2
    missing=1
  fi
done

if [[ $missing -eq 1 ]]; then
  exit 1
fi

echo "✓ front matter and English text look good"
