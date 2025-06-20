#!/usr/bin/env bash
# Reset the repository while preserving models in models/
set -euo pipefail
cd "$(dirname "$0")/.."

VERBOSE=${VERBOSE:-0}
while [[ $# -gt 0 ]]; do
  case $1 in
    -v|--verbose) VERBOSE=1 ;;
    *) echo "Unknown option $1" >&2; exit 1 ;;
  esac
  shift
done

[[ $VERBOSE -eq 1 ]] && set -x

echo "Resetting repository. Models/ directory will be kept"

backup_file=""
if [[ -f .env ]]; then
  backup_file=$(mktemp)
  cp -a .env "$backup_file"
fi

git reset --hard
# Exclude the models directory so downloaded weights remain
git clean -xfd -e models/ -e third_party/go-llama.cpp/build/ -e logs/
git submodule deinit -f third_party/go-llama.cpp/llama.cpp 2>/dev/null || true
rm -rf third_party/go-llama.cpp/llama.cpp .git/modules/third_party/go-llama.cpp/llama.cpp
git -C third_party/go-llama.cpp submodule update --init --depth=1 llama.cpp || true

if [[ -n "$backup_file" && -f "$backup_file" ]]; then
  mv "$backup_file" .env
fi

echo "Repository cleaned. models/ preserved"
