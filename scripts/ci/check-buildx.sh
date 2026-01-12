#!/usr/bin/env bash
set -euo pipefail

# Check buildx and builder availability for CI runners
OUT=/tmp/buildx-check-$(date +%s).txt
{
  echo "buildx version:"
  docker buildx version || true
  echo "\navailable builders:"
  docker buildx ls || true
  echo "\ninspect default builder:"
  docker buildx inspect --bootstrap || true
} | tee "$OUT"

echo "OUTPUT=$OUT"
