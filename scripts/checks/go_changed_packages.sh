#!/usr/bin/env bash
set -euo pipefail

repo_root=$(git rev-parse --show-toplevel 2>/dev/null || true)
if [[ -z "$repo_root" ]]; then
  exit 1
fi
cd "$repo_root"

collect_files() {
  git status --porcelain --untracked-files=no | awk '$1 != "D" {print $2}'
  local base_ref=${GO_CHANGED_BASE:-origin/main}
  local merge_base
  merge_base=$(git merge-base HEAD "$base_ref" 2>/dev/null || true)
  if [[ -n "$merge_base" ]]; then
    git diff --name-only --diff-filter=AMRT "$merge_base"..HEAD
  fi
}

mapfile -t files < <(collect_files | sort -u)

if (( ${#files[@]} == 0 )); then
  exit 1
fi

declare -A dirs=()
for file in "${files[@]}"; do
  [[ ${file} == *.go ]] || continue
  case "$file" in
    cmd/*|pkg/*|tests/*)
      dir=$(dirname "$file")
      dirs["$dir"]=1
      ;;
  esac
done

if (( ${#dirs[@]} == 0 )); then
  exit 1
fi

packages=$(go list $(printf ' ./%s' "${!dirs[@]}"))
packages=$(echo "$packages" | tr '\n' ' ' | xargs)

if [[ -z "$packages" ]]; then
  exit 1
fi

echo "$packages"
