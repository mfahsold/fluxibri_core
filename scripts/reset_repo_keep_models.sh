#!/usr/bin/env bash
# Reset the repository while preserving models in models/
set -euo pipefail
cd "$(dirname "$0")/.."

echo "Resetting repository. Models/ directory will be kept"

git reset --hard
# Exclude the models directory so downloaded weights remain
git clean -xfd -e models/

echo "Repository cleaned. models/ preserved"
