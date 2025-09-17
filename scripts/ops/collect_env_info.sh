#!/usr/bin/env bash
# collect_env_info.sh - print basic system and environment details
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

printf 'go version: '
if command -v go >/dev/null 2>&1; then
  go version
else
  echo 'go not found'
fi

if command -v lsb_release >/dev/null 2>&1; then
  release=$(lsb_release -ds)
elif [[ -f /etc/os-release ]]; then
  release=$(grep '^PRETTY_NAME=' /etc/os-release | cut -d= -f2- | tr -d '"')
else
  release=$(uname -sr)
fi
printf 'os release: %s\n' "$release"

cpu=$(grep -m1 'model name' /proc/cpuinfo 2>/dev/null | cut -d: -f2- | sed 's/^ //')
printf 'cpu: %s\n' "${cpu:-unknown}"

printf 'docker: '
if command -v docker >/dev/null 2>&1; then
  docker --version
else
  echo 'docker not found'
fi

vars=(SMALL_MODEL_PATH BIG_MODEL_PATH MICRO_MODEL_PATH MODEL_CACHE)
for v in "${vars[@]}"; do
  printf '%s=%s\n' "$v" "${!v:-}"
done
