#!/usr/bin/env bash
# chmod: +x
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

exclude=""
args=("$@")
if [[ ${#args[@]} -ge 2 && ${args[0]} == "--exclude" ]]; then
  exclude="${args[1]}"
  args=("${args[@]:2}")
fi

# Filter out archive files before processing
filtered_files=()
for file in "${args[@]}"; do
  if [[ ! "$file" =~ ^(archive/|scripts/archive/) ]]; then
    filtered_files+=("$file")
  else
    echo "DEBUG: Filtering out archive file: $file" >&2
  fi
done

# If all files were filtered out, skip processing
if [[ ${#filtered_files[@]} -eq 0 ]]; then
  echo "All files were archive files, skipping staticcheck" >&2
  exit 0
fi

# Get packages from filtered files
mapfile -t pkgs < <("$script_dir/go_pkgs_from_files.sh" "${filtered_files[@]}" | sort -u)
if [[ ${#pkgs[@]} -eq 0 ]]; then 
  # If package discovery fails, try running on files directly
  if [[ -n "$exclude" ]]; then
    staticcheck -checks=inherit,-"$exclude" "${filtered_files[@]}"
  else
    staticcheck "${filtered_files[@]}"
  fi
else
  if [[ -n "$exclude" ]]; then
    staticcheck -checks=inherit,-"$exclude" "${pkgs[@]}"
  else
    staticcheck "${pkgs[@]}"
  fi
fi
