#!/usr/bin/env bash
# CI unit smoke for deploy-watch: run in dry-run mode and assert JSON keys.
# This is a lightweight, non-destructive check suitable for CI.
set -euo pipefail
ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
SCRIPT="$ROOT_DIR/scripts/dev/deploy-watch.sh"
[ -x "$SCRIPT" ] || { echo "deploy-watch script not found or not executable: $SCRIPT"; exit 2; }

OUT=$($SCRIPT --service montage-ai --namespace montage-ai --no-deploy --dry-run --format json 2>/dev/null) || { echo "deploy-watch dry-run failed"; echo "--- output ---"; echo "$OUT"; exit 3; }

# basic JSON sanity & required keys
echo "$OUT" | jq -e '.service, .namespace, .results.deploy, .results.rollout, .results.smoke' >/dev/null || { echo "deploy-watch output missing required fields"; echo "$OUT"; exit 4; }

# ensure namespace/service match
svc=$(echo "$OUT" | jq -r .service)
ns=$(echo "$OUT" | jq -r .namespace)
[ "$svc" = "montage-ai" ] && [ "$ns" = "montage-ai" ] || { echo "service/namespace mismatch in output"; echo "$OUT"; exit 5; }

echo "deploy-watch dry-run JSON OK"
exit 0
