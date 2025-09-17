#!/usr/bin/env bash
# Run pre-commit with the lightweight hook set.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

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

flux_require_command pre-commit
exec pre-commit "$@"
