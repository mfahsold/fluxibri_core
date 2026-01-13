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
  echo "All files were archive files, skipping go vet" >&2
  exit 0
fi

# Group files by directory (package) and run go vet on each group
declare -A file_groups
for file in "${filtered_files[@]}"; do
  if [[ "$file" == *.go && -f "$file" ]]; then
    dir=$(dirname "$file")
    file_groups["$dir"]+="$file "
  fi
done

# Run go vet on each group of files from the same package
for dir in "${!file_groups[@]}"; do
  # Skip any directory containing "archive" in the path
  if [[ "$dir" =~ archive ]]; then
    echo "DEBUG: Skipping archive package: $dir" >&2
    continue
  fi
  files_in_dir=(${file_groups["$dir"]})
  # Skip the nested fluxibri-dashboard module (it is a separate Go module)
  if [[ "$dir" =~ (^|/)(cmd/fluxibri-dashboard)(/|$) ]]; then
    echo "DEBUG: Skipping nested module for vet: $dir" >&2
    continue
  fi
  echo "Running go vet on package: $dir" >&2
  go vet "./$dir"
done
