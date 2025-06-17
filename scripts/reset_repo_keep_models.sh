#!/usr/bin/env bash
# Reset the repository while preserving models in models/
set -euo pipefail
cd "$(dirname "$0")/.."

echo "Resetting repository. Models/ directory will be kept"

backup_file=""
if [[ -f .env ]]; then
  backup_file=$(mktemp)
  cp .env "$backup_file"
fi

git reset --hard
# Exclude the models directory so downloaded weights remain
git clean -xfd -e models/
git submodule update --init third_party/go-llama.cpp || true

if [[ -n "$backup_file" && -f "$backup_file" ]]; then
  mv "$backup_file" .env
fi

echo "Repository cleaned. models/ preserved"
