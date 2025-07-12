#!/usr/bin/env bash
# Verify that Markdown links in docs/ point to existing files.
set -euo pipefail

cd "$(dirname "$0")/.."

missing=0

while IFS= read -r -d '' file; do
  dir=$(dirname "$file")
  while IFS= read -r match; do
    link=${match##*(}
    link=${link%%)}
    path=${link%%#*}
    if [[ "$path" =~ ^https?:// ]]; then
      continue
    fi
    if [[ "$path" == /* ]]; then
      continue
    fi
    if [[ ! -e "$dir/$path" ]]; then
      echo "✗ $file references missing path: $path" >&2
      missing=1
    fi
  done < <(grep -oE '\[[^]]+\]\([^)]+\)' "$file")
done < <(find docs -name '*.md' -type f -print0)

if [[ $missing -eq 1 ]]; then
  exit 1
fi

echo "✓ links look good"
