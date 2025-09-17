#!/usr/bin/env bash
# Verify that Markdown links in docs/ point to existing files.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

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
      flux_log_error "$file references missing path: $path"
      missing=1
    fi
  done < <(grep -oE '\[[^]]+\]\([^)]+\)' "$file")
done < <(find docs -name '*.md' -type f -print0)

if (( missing )); then
  flux_die "link check failed"
fi

flux_log_success "links look good"
