#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  run_everything.sh – start dev stack with helpful pre-flight checks
# -----------------------------------------------------------------------------
set -euo pipefail
cd "$(dirname "$0")/.."

# Ensure the correct Go toolchain is available before building or running
source scripts/check_go_version.sh

BUILD_IMAGES=0
args=()
for arg in "$@"; do
  case $arg in
    --build-images|--build)
      BUILD_IMAGES=1 ;;
    *)
      args+=("$arg") ;;
  esac
done

if (( BUILD_IMAGES )); then
  bash scripts/build_everything.sh -v
fi

exec bash scripts/dev_startup.sh "${args[@]}"
