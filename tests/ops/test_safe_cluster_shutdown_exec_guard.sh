#!/usr/bin/env bash
# Positive execution-guard test: script proceeds past plan-hash check when EXEC_PLAN_HASH matches and NO_SSH=true (no destructive SSH)
set -euo pipefail
IFS=$'\n\t'

TMPDIR=$(mktemp -d)
trap 'rm -rf "$TMPDIR"' EXIT

# stub kubectl and ssh to simulate cluster
cat > "$TMPDIR/kubectl" <<'KB'
#!/usr/bin/env bash
case "$*" in
  "get nodes -o jsonpath='{.items[*].metadata.name}'")
    echo "control-plane worker-a worker-b" ;;
  get)
    echo ;;
  cordon*)
    echo "node/$3 already cordoned" ;;
  drain*)
    echo "node/$3 drained (dry run)" ;;
  *)
    echo ;;
esac
KB
chmod +x "$TMPDIR/kubectl"
cat > "$TMPDIR/ssh" <<'KB'
#!/usr/bin/env bash
# should not be invoked (NO_SSH=true) but stubbed to be safe
echo "ssh-stub"; exit 0
KB
chmod +x "$TMPDIR/ssh"

# Run prepare to get a plan_hash
PATH="$TMPDIR:$PATH" DRY_RUN=true PLAN_ONLY=true LOGDIR="$TMPDIR/logs" ./scripts/ops/safe-cluster-shutdown.sh >/dev/null 2>&1
plan=$(ls "$TMPDIR/logs"/shutdown-plan-*.json | tail -n1)
phash=$(jq -r .plan_hash "$plan")
if [ -z "$phash" ]; then echo "FAIL: no plan_hash" >&2; exit 2; fi

# Now execute (non-destructive because NO_SSH=true) using the exact plan file (race-free)
PLANFILE="$plan"
PATH="$TMPDIR:$PATH" EXEC_PLAN_FILE="$PLANFILE" EXEC_PLAN_HASH="$phash" CONFIRM=true NO_SSH=true DRY_RUN=false LOGDIR="$TMPDIR/logs" ./scripts/ops/safe-cluster-shutdown.sh >/dev/null 2>&1
rc=$?
if [ $rc -ne 0 ]; then
  echo "FAIL: expected successful guarded execution with EXEC_PLAN_FILE (rc=$rc)" >&2; exit 3
fi

echo "OK: execution guard allows run with matching EXEC_PLAN_HASH (NO_SSH)"
exit 0
