#!/usr/bin/env bash
# Fail if docs_index.json is older than the latest Markdown file under docs/.
set -euo pipefail

cd "$(dirname "$0")/.."

INDEX=docs_index.json

if [[ ! -f "$INDEX" ]]; then
  echo "❌ $INDEX not found. Run 'go run ./cmd/gen_doc_index'." >&2
  exit 1
fi

latest_doc=$(find docs -name '*.md' -type f -print0 | \
  xargs -0 stat -c '%Y %n' | sort -n | tail -1 | cut -d' ' -f2-)

if [[ -z "$latest_doc" ]]; then
  echo "⚠️ No Markdown files found under docs/" >&2
  exit 0
fi

if [[ "$INDEX" -ot "$latest_doc" ]]; then
  echo "❌ $INDEX is older than $latest_doc" >&2
  exit 1
fi

echo "✅ $INDEX is up to date"
