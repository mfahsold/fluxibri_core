#!/usr/bin/env bash
# CI guard to prevent accidental use of localhost:5000 in non-dev overlays
# SOTA Practice for single-dev: simple grep-based linting

set -euo pipefail

TARGET_DIR=${1:-deploy/k3s}

echo "Checking for 'localhost:5000' in non-dev overlays in $TARGET_DIR..."

# Find all kustomization.yaml files not in a 'dev' directory
# and search for localhost:5000
grep -r "localhost:5000" "$TARGET_DIR" \
  --include="*.yaml" \
  --exclude-dir="dev" \
  --exclude-dir="overlays/dev" \
  --exclude-dir="k3s/dev" && {
    echo "ERROR: Found 'localhost:5000' references in non-dev overlays!"
    exit 1
  }

echo "OK: No 'localhost:5000' found in non-dev overlays."
exit 0
