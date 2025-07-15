#!/usr/bin/env bash
# Run pre-commit with the lightweight hook set.
set -euo pipefail
cd "$(dirname "$0")/.."

usage() {
  echo "Usage: $0 [pre-commit args...]" >&2
}

for arg in "$@"; do
  case $arg in
    -h|--help)
      usage
      exit 0
      ;;
  esac
done

if ! command -v pre-commit >/dev/null; then
  echo "pre-commit command not found. Install with 'pipx install pre-commit'" >&2
  exit 1
fi
exec pre-commit "$@"
