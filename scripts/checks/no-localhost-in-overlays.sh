#!/usr/bin/env bash
set -euo pipefail

# Fail if 'localhost:5000' appears in any deploy/k3s file outside the dev overlay

FILES=("$@")
if [ ${#FILES[@]} -eq 0 ]; then
  # If no files provided (e.g. manual run), scan changed files against main
  mapfile -t FILES < <(git diff --name-only origin/main...HEAD | grep '^deploy/k3s/' || true)
fi

FOUND=0
for f in "${FILES[@]}"; do
  # skip non-deploy/k3s files if passed directly
  if [[ ! "$f" =~ ^deploy/k3s/ ]]; then
    continue
  fi

  # skip dev overlay files
  case "$f" in
    */overlays/dev/*) continue ;;
  esac

  if [ -f "$f" ] && grep -nH "localhost:5000" "$f" >/dev/null 2>&1; then
    echo "Found localhost:5000 in $f"
    FOUND=1
  fi
done

if [ "$FOUND" -eq 1 ]; then
  echo "ERROR: 'localhost:5000' must not be used in non-dev overlays. Use registry.registry.svc.cluster.local:5000 or \
  set REGISTRY in your environment. See docs/2_how-to/dev/Developer_Quickstart.md"
  exit 1
fi

echo "no localhost:5000 usages found in non-dev overlays"
