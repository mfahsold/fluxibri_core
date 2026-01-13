#!/usr/bin/env bash
set -euo pipefail

# Wrapper for CI (Tekton) to check only files changed in the current commit/PR
# Compares against origin/main and calls the existing changed-file checker.

# Ensure we have a git remote ref to compare against; fetch main if possible
git fetch origin main || true

# Try to compute changed files between origin/main and HEAD; fallback to HEAD^..HEAD
CHANGED=$(git diff --name-only origin/main...HEAD || git diff --name-only HEAD^..HEAD || true)

if [[ -z "$CHANGED" ]]; then
  echo "No changed files detected vs origin/main. Skipping registry-literal check."
  exit 0
fi

# Build a list of regular files to check
files=()
for f in $CHANGED; do
  if [[ -f "$f" ]]; then
    files+=("$f")
  fi
done

if [[ ${#files[@]} -eq 0 ]]; then
  echo "No regular files to check."
  exit 0
fi

# Run the existing checker on the changed files (it already implements skip patterns)
./scripts/checks/check_registry_literals_changed.sh "${files[@]}"

exit 0
