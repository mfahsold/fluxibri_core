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

mapfile -t pkgs < <("$script_dir/go_pkgs_from_files.sh" "$@" | sort -u)
if [[ ${#pkgs[@]} -eq 0 ]]; then pkgs=("./..."); fi

if [[ -n "$exclude" ]]; then
  staticcheck -checks=inherit,-"$exclude" "${pkgs[@]}"
else
  staticcheck "${pkgs[@]}"
fi
