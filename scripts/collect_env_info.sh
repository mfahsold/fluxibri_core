#!/usr/bin/env bash
# collect_env_info.sh - print basic system and environment details
set -euo pipefail

cd "$(dirname "$0")/.."

# print go version
printf 'go version: '
if command -v go >/dev/null 2>&1; then
  go version
else
  echo 'go not found'
fi

# print OS release
if command -v lsb_release >/dev/null 2>&1; then
  release=$(lsb_release -ds)
elif [[ -f /etc/os-release ]]; then
  release=$(grep '^PRETTY_NAME=' /etc/os-release | cut -d= -f2- | tr -d '"')
else
  release=$(uname -sr)
fi
printf 'os release: %s\n' "$release"

# CPU model
cpu=$(grep -m1 'model name' /proc/cpuinfo 2>/dev/null | cut -d: -f2- | sed 's/^ //')
printf 'cpu: %s\n' "${cpu:-unknown}"

# Docker version
printf 'docker: '
if command -v docker >/dev/null 2>&1; then
  docker --version
else
  echo 'docker not found'
fi

# key environment variables
vars=(SMALL_MODEL_PATH BIG_MODEL_PATH MICRO_MODEL_PATH MODEL_CACHE)
for v in "${vars[@]}"; do
  printf '%s=%s\n' "$v" "${!v:-}"
done
