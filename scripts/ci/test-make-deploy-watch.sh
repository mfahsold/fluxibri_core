#!/usr/bin/env bash
# CI test: ensure Makefile integration will invoke deploy-watch in dry-run mode
set -euo pipefail
cd "$(dirname "$0")/../.."

# Run the developer automation in dry-run/watch mode (non-destructive)
MAKE_CMD="make -C deploy/k3s -s dev-deploy SERVICE=montage-ai WATCH=1 NO_DEPLOY=1"
echo "Running: $MAKE_CMD"
OUT=$($MAKE_CMD 2>&1) || { echo "Make wrapper failed:"; echo "$OUT"; exit 2; }

# Expect deploy-watch dry-run summary to be present (either JSON or human summary)
echo "$OUT" | grep -q 'deploy-watch summary\|"service": "montage-ai"' || { echo "deploy-watch not invoked via Make wrapper"; echo "$OUT"; exit 3; }

echo "make dev-deploy -> deploy-watch integration (dry-run) OK"
exit 0
