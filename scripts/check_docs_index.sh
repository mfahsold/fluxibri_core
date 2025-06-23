#!/usr/bin/env bash
# Fail if docs_index.json is older than the latest Markdown file under docs/.
set -euo pipefail

cd "$(dirname "$0")/.."

INDEX=docs_index.json
SEARCH=search_index.json

for f in "$INDEX" "$SEARCH"; do
  if [[ ! -f "$f" ]]; then
    echo "❌ $f not found. Run 'go run ./cmd/gen_doc_index'." >&2
    exit 1
  fi
done

latest_doc=$(find docs -name '*.md' -type f -print0 | \
  xargs -0 stat -c '%Y %n' | sort -n | tail -1 | cut -d' ' -f2-)

if [[ -z "$latest_doc" ]]; then
  echo "⚠️ No Markdown files found under docs/" >&2
  exit 0
fi

for f in "$INDEX" "$SEARCH"; do
  if [[ "$f" -ot "$latest_doc" ]]; then
    echo "❌ $f is older than $latest_doc" >&2
    exit 1
  fi
done

echo "✅ $INDEX and $SEARCH are up to date"
