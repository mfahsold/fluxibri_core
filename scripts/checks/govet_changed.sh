#!/usr/bin/env bash
# chmod: +x
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# Pre-commit passes changed files as arguments; convert to package list
mapfile -t pkgs < <("$script_dir/go_pkgs_from_files.sh" "$@" | sort -u)
if [[ ${#pkgs[@]} -eq 0 ]]; then pkgs=("./..."); fi
go vet "${pkgs[@]}"
