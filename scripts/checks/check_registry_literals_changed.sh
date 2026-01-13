#!/usr/bin/env bash
# chmod +x
# Check staged/changed files for hardcoded registry literals (e.g., 192.168.1.12 or :5000/:30500)
# Usage: scripts/checks/check_registry_literals_changed.sh <file> [file...]
set -euo pipefail

if [[ $# -eq 0 ]]; then
  echo "Usage: $0 <file> [file...]. This is intended to be run on changed files only." >&2
  exit 0
fi

PATTERN='192\.168\.1\.12|:5000\b|:30500\b'
FOUND=0
for f in "$@"; do
  # Only check text files
  if [[ -f "$f" ]]; then
    if grep -nE --line-number -- "${PATTERN}" "$f" >/dev/null 2>&1; then
      echo "Found hardcoded registry literal in $f:" >&2
      grep -nE -- "${PATTERN}" "$f" >&2 || true
      FOUND=1
    fi
  fi
done

if [[ $FOUND -eq 1 ]]; then
  echo "\nHardcoded registry literals were found in changed files. Please use placeholders (e.g., \\${REGISTRY_HOST}:${REGISTRY_PORT_NODE}) or parameterize the value." >&2
  exit 1
fi

echo "No newly introduced hardcoded registry literals found in changed files."
exit 0
