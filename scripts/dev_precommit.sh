#!/usr/bin/env bash
# Run pre-commit with heavy checks skipped for a faster local cycle.
set -euo pipefail
cd "$(dirname "$0")/.."

usage() {
  echo "Usage: $0 [pre-commit args...]" >&2
  echo "SKIP defaults to check-llama-env,check-llama-cpp,go-test,check-coverage" >&2
}

for arg in "$@"; do
  case $arg in
    -h|--help)
      usage
      exit 0
      ;;
  esac
done

export SKIP=${SKIP:-check-llama-env,check-llama-cpp,go-test,check-coverage}
if ! command -v pre-commit >/dev/null; then
  echo "pre-commit command not found. Install with 'pipx install pre-commit'" >&2
  exit 1
fi
exec pre-commit "$@"
