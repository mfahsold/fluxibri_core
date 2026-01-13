#!/usr/bin/env bash
# Helper to list Go packages that have changed since a given timestamp file.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

stamp_file="$1"
shift

if [[ ! -f "$stamp_file" ]]; then
  # If no stamp, assume all packages in the specified dirs need checking
  go list "$@"
  exit 0
fi

# Find all Go files changed since the stamp
changed_files=$(find "$@" -type f -name '*.go' -newer "$stamp_file")

if [[ -z "$changed_files" ]]; then
  exit 0
fi

# For each changed file, find its package and then find all dependents
# within the repo. This is slow but thorough.
# A map to store packages we've already processed
declare -A seen_pkgs

# Initial packages containing changed files
pkgs=$(go list -f '{{.ImportPath}}' $(for f in $changed_files; do dirname "$f"; done) | sort -u)

# All packages in the repo for reverse dependency lookup
all_pkgs=$(go list ./...)

for pkg in $pkgs; do
  if [[ -n "${seen_pkgs[$pkg]:-}" ]]; then
    continue
  fi
  echo "$pkg"
  seen_pkgs["$pkg"]=1
  
  # Find packages that import this one
  # This is a simplified approach. A full reverse dependency graph would be more accurate
  # but much slower. We grep for the import path.
  for dep in $all_pkgs; do
    if [[ -n "${seen_pkgs[$dep]:-}" ]]; then
      continue
    fi
    # Skip checking files in the vendor directory
    if go list -f '{{range .GoFiles}}{{.}}\n{{end}}' "$dep" | xargs -I{} grep -q "import (.*\"$pkg\"|import \"$pkg\")" {} 2>/dev/null; then
      echo "$dep"
      seen_pkgs["$dep"]=1
    fi
  done
done
