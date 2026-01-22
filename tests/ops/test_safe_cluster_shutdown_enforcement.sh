#!/usr/bin/env bash
# Tests: plan contains plan_hash and execution refuses when EXEC_PLAN_HASH mismatches
set -euo pipefail
IFS=$'\n\t'

TMPDIR=$(mktemp -d)
trap 'rm -rf "$TMPDIR"' EXIT

# stub kubectl to avoid touching a real cluster
cat > "$TMPDIR/kubectl" <<'KB'
#!/usr/bin/env bash
case "$*" in
  "get nodes -o jsonpath='{.items[*].metadata.name}'")
    echo "control-plane worker-a" ;;
  get)
    echo ;;
  *)
    echo ;;
esac
KB
chmod +x "$TMPDIR/kubectl"

PATH="$TMPDIR:$PATH" DRY_RUN=true PLAN_ONLY=true LOGDIR="$TMPDIR/logs" ./scripts/ops/safe-cluster-shutdown.sh >/dev/null 2>&1
plan=$(ls "$TMPDIR/logs"/shutdown-plan-*.json | tail -n1)
if [ -z "$plan" ]; then echo "FAIL: plan not created" >&2; exit 2; fi

# assert plan has plan_hash
if ! jq -e '.plan_hash' "$plan" >/dev/null; then
  echo "FAIL: plan_hash missing from plan" >&2; jq . "$plan" >&2; exit 3
fi

# try to execute with wrong hash (script should abort before destructive actions)
WRONG=deadbeef
set +e
PATH="$TMPDIR:$PATH" EXEC_PLAN_HASH="$WRONG" CONFIRM=true DRY_RUN=false LOGDIR="$TMPDIR/logs" ./scripts/ops/safe-cluster-shutdown.sh >/dev/null 2>&1
rc=$?
set -e
if [ $rc -eq 0 ]; then
  echo "FAIL: script allowed execution with mismatched EXEC_PLAN_HASH" >&2
  exit 4
fi

echo "OK: plan_hash present and EXEC_PLAN_HASH enforcement works"
exit 0
