#!/usr/bin/env bash
# Fail if a symlink contains newline characters or points to a missing target.
set -euo pipefail

cd "$(dirname "$0")/.."

fail=0
while IFS= read -r -d '' link; do
  if [[ "$link" == *$'\n'* ]]; then
    echo "✗ symlink path contains newline: $link" >&2
    fail=1
  fi
  target=$(readlink "$link")
  if [[ "$target" == *$'\n'* ]]; then
    echo "✗ symlink '$link' target contains newline characters" >&2
    fail=1
  fi
  if [[ ! -e "$link" ]]; then
    echo "✗ broken symlink: $link -> $target" >&2
    fail=1
  fi
done < <(find . -type l -print0)

if [[ $fail -eq 1 ]]; then
  exit 1
fi

echo "✓ symlinks look good"
