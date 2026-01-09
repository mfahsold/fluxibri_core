#!/bin/bash
# Node labeling wrapper for Fluxibri cluster (config-global.yaml driven).

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../../../" && pwd)"
CONFIG_PATH="$REPO_ROOT/deploy/k3s/config-global.yaml"
LABEL_SCRIPT="$REPO_ROOT/scripts/ops/apply_node_labels_from_config.sh"

if [[ ! -x "$LABEL_SCRIPT" ]]; then
    echo "ERROR: label script not found at $LABEL_SCRIPT" >&2
    exit 1
fi

exec "$LABEL_SCRIPT" --config "$CONFIG_PATH" "$@"
