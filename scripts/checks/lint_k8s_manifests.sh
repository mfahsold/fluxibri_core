#!/usr/bin/env bash
# Thin wrapper for the K8s manifest linter.
# Ensures python3 and PyYAML are available, then delegates to the Python script.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if ! command -v python3 &>/dev/null; then
  echo "ERROR: python3 is required but not found" >&2
  exit 2
fi

if ! python3 -c "import yaml" &>/dev/null; then
  echo "ERROR: PyYAML is required. Install with: pip install pyyaml" >&2
  exit 2
fi

exec python3 "${SCRIPT_DIR}/lint_k8s_manifests.py" "$@"
