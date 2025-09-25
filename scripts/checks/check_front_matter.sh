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
  | grep -v '^docs/general/backlog.md$' \
  | grep -v '^docs/technical/reference/generated/' || true)

[[ -z "$files" ]] && exit 0

missing=0
for f in $files; do
  tmpfile=$(mktemp)
  if ! git show ":$f" >"$tmpfile" 2>/dev/null; then
    flux_log_error "$f missing YAML front matter"
    missing=1
    rm -f "$tmpfile"
    continue
  fi

  first_line=$(head -n 1 "$tmpfile" 2>/dev/null || true)
  if [[ "$first_line" != '---' ]]; then
    flux_log_error "$f missing YAML front matter"
    missing=1
    rm -f "$tmpfile"
    continue
  fi

  header=$(awk 'NR==1{next} /^---$/{exit} {print}' "$tmpfile")
  for field in title summary updated; do
    if [[ "$header" != $field:* && "$header" != *$'\n'$field:* ]]; then
      flux_log_error "$f missing '$field'"
      missing=1
    fi
  done

  rm -f "$tmpfile"
done

for f in $files; do
  tmpfile=$(mktemp)
  if ! git show ":$f" >"$tmpfile" 2>/dev/null; then
    flux_log_error "$f appears to lack English text"
    missing=1
    rm -f "$tmpfile"
    continue
  fi

  if ! grep -qi '[A-Za-z]' "$tmpfile"; then
    flux_log_error "$f appears to lack English text"
    missing=1
  fi

  rm -f "$tmpfile"
done

if (( missing )); then
  flux_die "front matter checks failed"
fi

flux_log_success "front matter and English text look good"
