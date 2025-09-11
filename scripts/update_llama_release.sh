#!/usr/bin/env bash
set -euo pipefail

# Update the llama.cpp submodule to the latest upstream release tag (or a given tag)
# Usage:
#   scripts/update_llama_release.sh [--tag <tag>] [--repo <owner/repo>] [--dir <path>]
# Defaults:
#   repo = ggerganov/llama.cpp
#   dir  = third_party/llama.cpp

repo="ggerganov/llama.cpp"
dir="third_party/llama.cpp"
tag=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --tag)
      tag="$2"; shift 2;;
    --repo)
      repo="$2"; shift 2;;
    --dir)
      dir="$2"; shift 2;;
    *) echo "Unknown arg: $1" >&2; exit 2;;
  esac
done

root=$(git rev-parse --show-toplevel 2>/dev/null || true)
if [[ -z "$root" ]]; then
  echo "Not inside a git repository" >&2; exit 1
fi
cd "$root"

if [[ ! -d "$dir/.git" ]]; then
  echo "Initializing submodule $dir …"
  git submodule update --init "$dir"
fi

if [[ -z "$tag" ]]; then
  echo "Resolving latest release tag for $repo …"
  api="https://api.github.com/repos/$repo/releases/latest"
  if command -v curl >/dev/null 2>&1; then
    tag=$(curl -fsSL "$api" | sed -n 's/.*"tag_name" *: *"\([^"]\+\)".*/\1/p' | head -n1)
  fi
  if [[ -z "$tag" ]]; then
    echo "Falling back to most recent tag via git ls-remote …"
    tag=$(git -C "$dir" ls-remote --tags https://github.com/$repo.git | sed -n 's/.*refs\/tags\/[{}]*//p' | grep -v '{}' | tail -n1)
  fi
fi

if [[ -z "$tag" ]]; then
  echo "Could not determine a release tag" >&2; exit 1
fi

echo "Using tag: $tag"

echo "Fetching tags …"
git -C "$dir" fetch --tags --depth 1 https://github.com/$repo.git
echo "Checking out tag …"
git -C "$dir" checkout --detach "tags/$tag"

echo "Staging submodule pointer …"
git add "$dir"
if git diff --cached --quiet; then
  echo "No changes to commit. Already on $tag."
else
  msg="deps: bump llama.cpp to $tag"
  git commit -m "$msg"
  echo "$msg"
fi

# Export for GitHub Actions
if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
  echo "tag=$tag" >> "$GITHUB_OUTPUT"
fi

