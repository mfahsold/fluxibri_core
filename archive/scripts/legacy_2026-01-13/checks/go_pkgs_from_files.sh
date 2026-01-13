#!/usr/bin/env bash
# chmod: +x
set -euo pipefail

# Derive unique Go package import paths from a list of files/dirs.
# Falls back to ./... when no paths are provided.

mapfile -t inputs < <(printf '%s\n' "$@")

if [[ ${#inputs[@]} -eq 0 ]]; then
  echo "./..."
  exit 0
fi

declare -A seen
pkgs=()

for p in "${inputs[@]}"; do
  # Only consider Go files and directories inside the repo
  if [[ -d "$p" ]]; then
    # list package for dir
    if ipath=$(go list -f '{{.ImportPath}}' "$p" 2>/dev/null); then
      if [[ -n "${seen[$ipath]:-}" ]]; then continue; fi
      seen[$ipath]=1; pkgs+=("$ipath")
    fi
  elif [[ "$p" == *.go && -f "$p" ]]; then
    dir=$(dirname "$p")
    if ipath=$(go list -f '{{.ImportPath}}' "$dir" 2>/dev/null); then
      if [[ -n "${seen[$ipath]:-}" ]]; then continue; fi
      seen[$ipath]=1; pkgs+=("$ipath")
    fi
  fi
done

if [[ ${#pkgs[@]} -eq 0 ]]; then
  echo "./..."
else
  printf '%s\n' "${pkgs[@]}"
fi
