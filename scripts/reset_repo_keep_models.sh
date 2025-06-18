#!/usr/bin/env bash
# Reset the repository while preserving models in models/
set -euo pipefail
cd "$(dirname "$0")/.."

VERBOSE=${VERBOSE:-0}
while [[ $# -gt 0 ]]; do
	case $1 in
	-v | --verbose) VERBOSE=1 ;;
	*)
		echo "Unknown option $1" >&2
		exit 1
		;;
	esac
	shift
done

[[ $VERBOSE -eq 1 ]] && set -x

echo "Resetting repository. Models/ directory will be kept"

backup_file=""
if [[ -f .env ]]; then
	backup_file=$(mktemp)
	cp .env "$backup_file"
fi

git reset --hard
# Exclude the models directory so downloaded weights remain
git clean -xfd -e models/
# Reinitializing go-llama.cpp via submodule is no longer required.
# Delete the directory and run scripts/setup_llama_cpp.sh if a fresh
# clone is needed.

if [[ -n "$backup_file" && -f "$backup_file" ]]; then
	mv "$backup_file" .env
fi

echo "Repository cleaned. models/ preserved"
