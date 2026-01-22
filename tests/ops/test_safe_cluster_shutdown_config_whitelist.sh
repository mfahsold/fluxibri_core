#!/usr/bin/env bash
# Verify the shutdown automation reads maintenance.shutdown_whitelist from config
set -euo pipefail
IFS=$'\n\t'

TMPDIR=$(mktemp -d)
trap 'rm -rf "$TMPDIR"' EXIT
CFG="$TMPDIR/config-global.yaml"
cat > "$CFG" <<EOF
cluster:
  nodes:
    - name: "raspillm8850"
      role: "control-plane"
    - name: "codeai-esprimo-q958"
      role: "worker"
    - name: "codeai-thinkpad-t14s-gen-6"
      role: "worker"
    - name: "worker-a"
      role: "worker"
    - name: "worker-b"
      role: "worker"
maintenance:
  shutdown:
    shutdown_whitelist:
      - "codeai-esprimo-q958"
      - "codeai-thinkpad-t14s-gen-6"
EOF

# Run the script against the temporary config
PATH="$TMPDIR:$PATH" CONFIG_GLOBAL="$CFG" LOGDIR="$TMPDIR/logs" DRY_RUN=true PLAN_ONLY=true ./scripts/ops/safe-cluster-shutdown.sh >/dev/null 2>&1
PLAN=$(ls "$TMPDIR/logs"/shutdown-plan-*.json | tail -n1)
if [ -z "$PLAN" ]; then
  echo "FAIL: plan not emitted" >&2; exit 2
fi

jq -e '.whitelist | index("raspillm8850")' "$PLAN" >/dev/null || (echo "FAIL: control-plane not in whitelist" >&2; jq . "$PLAN" >&2; exit 3)
jq -e '.whitelist | index("codeai-esprimo-q958")' "$PLAN" >/dev/null || (echo "FAIL: laptop1 not in whitelist" >&2; jq . "$PLAN" >&2; exit 4)
jq -e '.whitelist | index("codeai-thinkpad-t14s-gen-6")' "$PLAN" >/dev/null || (echo "FAIL: laptop2 not in whitelist" >&2; jq . "$PLAN" >&2; exit 5)

# Ensure targets do NOT include the whitelisted nodes
for n in codeai-esprimo-q958 codeai-thinkpad-t14s-gen-6 raspillm8850; do
  if jq -e ".targets | index(\"$n\")" "$PLAN" >/dev/null; then
    echo "FAIL: whitelisted node $n present in targets" >&2; jq . "$PLAN" >&2; exit 6
  fi
done

echo "OK: config-based whitelist respected; whitelisted nodes preserved and not targeted"
exit 0
