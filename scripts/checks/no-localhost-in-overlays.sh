#!/usr/bin/env bash
set -euo pipefail

# Fail if 'localhost:5000' appears in any deploy/k3s file outside the dev overlay
ROOT=deploy/k3s
FOUND=0
while IFS= read -r f; do
  # skip dev overlay files
  case "$f" in
    */overlays/dev/*) continue ;;
  esac
  if grep -nH "localhost:5000" "$f" >/dev/null 2>&1; then
    echo "Found localhost:5000 in $f"
    FOUND=1
  fi
done < <(git diff --name-only origin/main...HEAD | grep '^deploy/k3s/' || true)

if [ "$FOUND" -eq 1 ]; then
  echo "ERROR: 'localhost:5000' must not be used in non-dev overlays. Use registry.registry.svc.cluster.local:5000 or \
  set REGISTRY in your environment. See docs/2_how-to/deploy/montage-developer-quickstart.md"
  exit 1
fi

echo "no localhost:5000 usages found in non-dev overlays"
