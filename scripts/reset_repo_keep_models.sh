#!/usr/bin/env bash
# Reset the repository while preserving models in models/
set -euo pipefail
cd "$(dirname "$0")/.."

VERBOSE=${VERBOSE:-0}
FORCE=0
RUN_SETUP=0
while [[ $# -gt 0 ]]; do
  case $1 in
    -v|--verbose) VERBOSE=1 ;;
    -f|--force) FORCE=1 ;;
    -s|--setup) RUN_SETUP=1 ;;
    *) echo "Unknown option $1" >&2; exit 1 ;;
  esac
  shift
done

[[ $VERBOSE -eq 1 ]] && set -x

echo "Resetting repository. Models/ directory will be kept"

if [[ $FORCE -ne 1 ]]; then
  echo "This will remove all untracked files and reset tracked files." >&2
  read -r -p "Continue? [y/N] " reply
  case $reply in
    y|Y|yes|YES) ;;
    *) echo "Aborted" >&2; exit 1 ;;
  esac
fi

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

# ensure the bundled llama.cpp sources match the pinned commit
LLAMA_CPP_COMMIT=$(grep -m1 '^LLAMA_CPP_COMMIT=' scripts/setup_llama_cpp.sh | cut -d'"' -f2)
if [[ -d third_party/go-llama.cpp/llama.cpp/.git ]]; then
  git -C third_party/go-llama.cpp/llama.cpp fetch --depth=1 origin "$LLAMA_CPP_COMMIT" || true
  git -C third_party/go-llama.cpp/llama.cpp checkout -q "$LLAMA_CPP_COMMIT" || true
  current=$(git -C third_party/go-llama.cpp/llama.cpp rev-parse HEAD 2>/dev/null || true)
  if [[ -n $current && $current != "$LLAMA_CPP_COMMIT" ]]; then
    echo "❌ go-llama.cpp submodule at $current, expected $LLAMA_CPP_COMMIT" >&2
  fi
fi

if [[ -n "$backup_file" && -f "$backup_file" ]]; then
  mv "$backup_file" .env
fi

echo "Repository cleaned. models/ preserved"

if [[ $RUN_SETUP -eq 1 ]]; then
  echo "Rebuilding libbinding.a via setup_llama_cpp.sh"
  bash scripts/setup_llama_cpp.sh
fi
