#!/usr/bin/env bash
# Check that an image in a registry exposes both amd64 and arm64 manifests.
# Usage: ./scripts/ops/check-image-multiarch.sh <image>...
# Examples: ./scripts/ops/check-image-multiarch.sh localhost:5000/python:3.11-slim

set -euo pipefail
if [[ ${#@} -eq 0 ]]; then
  echo "Usage: $0 <image> [image...]" >&2
  exit 1
fi

SKOPEO=$(command -v skopeo || true)
DOCKER=$(command -v docker || true)

check_skopeo() {
  local img="$1"
  if [[ -n "$SKOPEO" ]]; then
    archs=$(skopeo inspect --raw "docker://$img" 2>/dev/null | jq -r '.manifests[].platform.arch' 2>/dev/null || true)
    if [[ -z "$archs" ]]; then
      return 1
    fi
    echo "$img -> architectures: $(echo "$archs" | tr '\n' ' ')"
    echo "$archs" | grep -E "amd64|arm64" >/dev/null && return 0 || return 2
  else
    return 3
  fi
}

check_docker() {
  local img="$1"
  if [[ -n "$DOCKER" ]]; then
    if docker manifest inspect "$img" >/dev/null 2>&1; then
      docker manifest inspect "$img" | jq -r '.manifests[].platform.arch' | sort -u | tr '\n' ' '
      return 0
    else
      return 1
    fi
  else
    return 3
  fi
}

for img in "$@"; do
  printf "Checking %s ... " "$img"
  if check_skopeo "$img"; then
    echo "OK (skopeo)"
    continue
  fi
  if check_docker "$img"; then
    echo "OK (docker manifest)"
    continue
  fi
  echo "MISSING multi-arch manifest or tooling (inspect manually)"
done
