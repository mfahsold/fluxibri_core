#!/usr/bin/env bash
# Simple dry-run smoke test for safe-cluster-shutdown.sh
# - creates a fake kubectl (stub) to allow script to run in CI/test env
# - asserts the script exits 0 and emits a plan file

set -euo pipefail
IFS=$'\n\t'

TMPDIR=$(mktemp -d)
trap 'rm -rf "$TMPDIR"' EXIT

# stub kubectl to provide minimal responses used by the script
cat > "$TMPDIR/kubectl" <<'KB'
#!/usr/bin/env bash
case "$*" in
  "get nodes -o jsonpath='{.items[*].metadata.name}'")
    echo "control-plane worker-a worker-b" ;;
  get)
    # fallback for various `kubectl get` invocations used in checks
    if printf "%s" "$*" | grep -q "pvc"; then
      # no local PVCs
      echo
    else
      echo
    fi ;;
  -n*|*exec*)
    # prometheus queries will be treated as unavailable in this stub
    exit 1 ;;
  *)
    # default: benign success
    echo
    ;;
esac
KB
chmod +x "$TMPDIR/kubectl"

# Run dry-run with stubbed kubectl
LOGDIR="$TMPDIR/logs"
mkdir -p "$LOGDIR"
PATH="$TMPDIR:$PATH" DRY_RUN=true LOGDIR="$LOGDIR" ./scripts/ops/safe-cluster-shutdown.sh > "$TMPDIR/out" 2>&1 || (cat "$TMPDIR/out" && false)

# Assert plan written
if ! grep -q "Plan written to:" "$TMPDIR/out"; then
  echo "FAIL: plan not emitted" >&2
  cat "$TMPDIR/out" >&2
  exit 2
fi

# Verify a shutdown-plan-*.json file exists in LOGDIR
if ! ls "$LOGDIR"/shutdown-plan-*.json >/dev/null 2>&1; then
  echo "FAIL: plan file not found in $LOGDIR" >&2
  ls -la "$LOGDIR" || true
  exit 3
fi

echo "OK: dry-run produced plan file"
exit 0
