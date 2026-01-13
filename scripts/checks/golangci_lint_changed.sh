#!/usr/bin/env bash
# chmod: +x
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# Pre-commit passes changed files as arguments; convert to package list

# Filter out archive files before processing
filtered_files=()
for file in "$@"; do
  if [[ ! "$file" =~ ^(archive/|scripts/archive/) ]]; then
    filtered_files+=("$file")
  else
    echo "DEBUG: Filtering out archive file: $file" >&2
  fi
done

# If all files were filtered out, skip processing
if [[ ${#filtered_files[@]} -eq 0 ]]; then
  echo "All files were archive files, skipping golangci-lint" >&2
  exit 0
fi

# Group files by directory (package) and run golangci-lint on each group
declare -A file_groups
for file in "${filtered_files[@]}"; do
  if [[ "$file" == *.go && -f "$file" ]]; then
    dir=$(dirname "$file")
    file_groups["$dir"]+="$file "
  fi
done

# Run golangci-lint on each package directory
for dir in "${!file_groups[@]}"; do
  # Skip nested Go modules (they have their own go.mod and cannot be typechecked from the root module)
  if [[ -f "$dir/go.mod" ]]; then
    echo "DEBUG: Skipping nested module for golangci-lint: $dir" >&2
    continue
  fi
  # Special-case: also skip cmd/fluxibri-dashboard which is maintained separately
  if [[ "$dir" =~ (^|/)cmd/fluxibri-dashboard($|/) ]]; then
    echo "DEBUG: Skipping cmd/fluxibri-dashboard for golangci-lint" >&2
    continue
  fi
  echo "Running golangci-lint on package: $dir" >&2
  golangci-lint run --new "./$dir"
done