#!/usr/bin/env bash
# Helper to ensure Docker Buildx is installed and meets the minimum version.
# Usage: source scripts/check_buildx_version.sh [--strict]
set -euo pipefail

STRICT=0
if [[ ${1:-} == --strict ]]; then
  STRICT=1
fi

REQUIRED_BUILDX=${REQUIRED_BUILDX:-0.11}

if ! docker buildx version >/dev/null 2>&1; then
  echo "✗ 'docker buildx' not found. Install the docker-buildx-plugin." >&2
  exit 1
fi

BUILDX_VERSION=$(docker buildx version | awk 'NR==1{print $2}')

if [[ $(printf '%s\n%s' "${BUILDX_VERSION}" "${REQUIRED_BUILDX}" | sort -V | head -n1) != "${REQUIRED_BUILDX}" ]]; then
  if (( STRICT )); then
    echo "✗ Buildx ${REQUIRED_BUILDX}+ required, found ${BUILDX_VERSION}" >&2
    exit 1
  else
    echo "⚠️ Buildx ${REQUIRED_BUILDX}+ recommended (found ${BUILDX_VERSION})" >&2
  fi
fi
