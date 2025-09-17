#!/usr/bin/env bash
# Fail if staged Markdown files lack required YAML front matter fields.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

files=$(git diff --cached --name-only --diff-filter=ACM \
  | grep '\.md$' \
  | grep -v '^docs/business/nerdtime/' \
  | grep -v '^docs/general/backlog.md$' || true)

[[ -z "$files" ]] && exit 0

missing=0
for f in $files; do
  content=$(git show ":$f" || true)
  if ! printf '%s\n' "$content" | head -n 1 | grep -q '^---'; then
    flux_log_error "$f missing YAML front matter"
    missing=1
    continue
  fi
  header=$(printf '%s\n' "$content" | awk 'NR==1{next} /^---$/{exit} {print}')
  for field in title summary updated; do
    if ! printf '%s\n' "$header" | grep -q "^$field:"; then
      flux_log_error "$f missing '$field'"
      missing=1
    fi
  done
done

for f in $files; do
  content=$(git show ":$f" || true)
  if ! printf '%s\n' "$content" | grep -qi '[A-Za-z]'; then
    flux_log_error "$f appears to lack English text"
    missing=1
  fi
done

if (( missing )); then
  flux_die "front matter checks failed"
fi

flux_log_success "front matter and English text look good"
