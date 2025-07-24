#!/usr/bin/env bash
# Silences mise idiomatic version file warnings
set -euo pipefail

if command -v mise >/dev/null; then
  mise settings add idiomatic_version_file_enable_tools python >/dev/null 2>&1
fi
