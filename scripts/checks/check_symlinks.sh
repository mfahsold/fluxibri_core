#!/usr/bin/env bash
# Fail if a symlink contains newline characters or points to a missing target.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

fail=0
while IFS= read -r -d '' link; do
  if [[ "$link" == *$'\n'* ]]; then
    flux_log_error "symlink path contains newline: $link"
    fail=1
  fi
  target=$(readlink "$link")
  if [[ "$target" == *$'\n'* ]]; then
    flux_log_error "symlink '$link' target contains newline characters"
    fail=1
  fi
  if [[ ! -e "$link" ]]; then
    flux_log_error "broken symlink: $link -> $target"
    fail=1
  fi
done < <(find . -type l -print0)

if (( fail )); then
  flux_die "symlink check failed"
fi

flux_log_success "symlinks look good"
