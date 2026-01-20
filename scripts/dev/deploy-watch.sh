#!/usr/bin/env bash
# deploy-watch.sh — single-command deploy + observable watch for developers
# - Runs make deploy SERVICE=<svc> (unless --no-deploy)
# - Streams rollout status for the service's common controllers
# - Tails a representative pod's logs (web UI by default)
# - Optionally runs a smoke (make smoke-<svc>) if available
# - Supports --format=json and --dry-run and --pr-status (uses gh if available)

set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../../" && pwd)"
KUBECTL=${KUBECTL:-kubectl}
MAKE=${MAKE:-make}
SERVICE=""
NAMESPACE=""
DRY_RUN=0
NO_DEPLOY=0
TAIL_LINES=200
TIMEOUT=${TIMEOUT:-180s}
FORMAT=pretty
PR_STATUS=0
SMOKE=1

die(){ echo "ERROR: $*" >&2; exit 1; }
usage(){ cat <<USAGE
Usage: $(basename $0) --service <name> [--namespace <ns>] [--dry-run] [--no-deploy]
       $(basename $0) [--format=json] [--pr-status] [--tail-lines N]

Examples:
  ./scripts/dev/deploy-watch.sh --service montage-ai
  ./scripts/dev/deploy-watch.sh --service montage-ai --format=json --pr-status

Options:
  --service NAME      Service name (required)
  --namespace NS      Kubernetes namespace (default: guessed from service)
  --dry-run           Validate flow without running kubectl/apply
  --no-deploy         Skip build/apply; only watch rollout/logs
  --format json       Emit machine-readable JSON summary
  --pr-status         If in a PR and 'gh' is available, post comment with summary
  --tail-lines N      Number of log lines to tail (default: ${TAIL_LINES})
  --no-smoke          Skip smoke test even if available
  -h, --help          Show this help
USAGE
}

while [[ ${#} -gt 0 ]]; do
  case "$1" in
    --service) SERVICE="$2"; shift 2 ;;
    --namespace) NAMESPACE="$2"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    --no-deploy) NO_DEPLOY=1; shift ;;
    --format) FORMAT="$2"; shift 2 ;;
    --format=json) FORMAT=json; shift ;;
    --pr-status) PR_STATUS=1; shift ;;
    --tail-lines) TAIL_LINES="$2"; shift 2 ;;
    --no-smoke) SMOKE=0; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown arg: $1" >&2; usage; exit 1 ;;
  esac
done

# If JSON output requested, make progress/status messages go to stderr so
# stdout stays clean for machine-readable JSON. We override `echo` for the
# script's internal use (final JSON is emitted by a heredoc via cat -> stdout).
if [ "${FORMAT}" = "json" ]; then
  echo() { command echo "$@" >&2; }
fi

[ -n "$SERVICE" ] || die "--service is required"
NAMESPACE=${NAMESPACE:-$(echo "$SERVICE" | tr '[:upper:]' '[:lower:]' | sed 's/_/-/g')}

_summary_start_time() { date +%s; }
_summary_end_time() { date +%s; }
_elapsed() { echo "$(( $1 - $2 ))"; }

start_ts=$(_summary_start_time)
result_js() {
  cat <<JSON
{
  "service": "$SERVICE",
  "namespace": "$NAMESPACE",
  "results": {
    "deploy": "$DEPLOY_RESULT",
    "rollout": "$ROLLOUT_RESULT",
    "smoke": "$SMOKE_RESULT"
  },
  "durations": {
    "total_seconds": $(( $(date +%s) - start_ts ))
  }
}
JSON
}

echo "== deploy-watch: service=$SERVICE namespace=$NAMESPACE"
if [ "$DRY_RUN" -eq 1 ]; then
  echo "DRY-RUN: skipping apply/rollout (validating flow only)"
fi

# Step 1: build & apply (unless NO_DEPLOY)
DEPLOY_RESULT="skipped"
if [ "$NO_DEPLOY" -eq 0 ] && [ "$DRY_RUN" -eq 0 ]; then
  echo "[1/4] Running: ${MAKE} deploy SERVICE=${SERVICE}";
  ${MAKE} deploy SERVICE=${SERVICE} || DEPLOY_RESULT="failed"
  DEPLOY_RESULT="ok"
else
  echo "[1/4] deploy skipped (NO_DEPLOY or DRY_RUN)";
fi

# Step 2: rollout status (prefer Makefile service-specific helper)
ROLLOUT_RESULT="unknown"
if [ "$DRY_RUN" -eq 1 ]; then
  echo "[2/4] rollout watch (dry-run)";
  ROLLOUT_RESULT="skipped"
else
  echo "[2/4] Watching rollout status (using Makefile helper if available)";
  MF="$(pwd)/deploy/k3s/Makefile"
  if grep -qE "^${SERVICE}-status:" "$$MF" 2>/dev/null; then
    echo "-> invoking Makefile target: ${SERVICE}-status";
    ${MAKE} ${SERVICE}-status || ROLLOUT_RESULT="timeout-or-failed"
    ROLLOUT_RESULT=${ROLLOUT_RESULT:-success}
  else
    echo "-> fallback: kubectl rollout status deployment/${SERVICE}-web -n ${NAMESPACE} --timeout=${TIMEOUT}";
    set +e
    ${KUBECTL} -n ${NAMESPACE} rollout status deployment/${SERVICE}-web --timeout=${TIMEOUT}
    rc=$?
    set -e
    if [ $rc -eq 0 ]; then ROLLOUT_RESULT="success"; else ROLLOUT_RESULT="timeout-or-failed"; fi
  fi
fi

# Step 3: tail a representative pod log (prefer existing Makefile log helper)
LOG_OUTPUT_FILE="/tmp/deploy-watch-${SERVICE}-logs.txt"
SMOKE_RESULT="skipped"
if [ "$DRY_RUN" -eq 1 ]; then
  echo "[3/4] log tail (dry-run)";
else
  echo "[3/4] Tailing logs from representative pod (last ${TAIL_LINES} lines)";
  MF="$(pwd)/deploy/k3s/Makefile"
  if grep -qE "^${SERVICE}-logs:" "$$MF" 2>/dev/null; then
    echo "-> invoking Makefile target: ${SERVICE}-logs";
    ${MAKE} ${SERVICE}-logs || true
  elif grep -qE "^logs-service:" "$$MF" 2>/dev/null; then
    echo "-> invoking generic Makefile wrapper: logs-service";
    ${MAKE} logs-service SERVICE=${SERVICE} || true
  else
    pod=$(${KUBECTL} -n ${NAMESPACE} get pod -l app.kubernetes.io/name=${SERVICE},app.kubernetes.io/component=web-ui -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
    if [ -z "$pod" ]; then
      pod=$(${KUBECTL} -n ${NAMESPACE} get pod -l app.kubernetes.io/name=${SERVICE} -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
    fi
    if [ -n "$pod" ]; then
      echo "-- pod: $pod";
      ${KUBECTL} -n ${NAMESPACE} logs "$pod" --tail=${TAIL_LINES} > "$LOG_OUTPUT_FILE" 2>&1 || true
      tail -n 80 "$LOG_OUTPUT_FILE" || true
    else
      echo "No representative pod found to tail logs";
    fi
  fi
fi

# Step 4: run smoke (if available)
if [ "$SMOKE" -eq 1 ] && [ "$DRY_RUN" -eq 0 ]; then
  if ${MAKE} -n smoke-${SERVICE} >/dev/null 2>&1; then
    echo "[4/4] Running smoke-${SERVICE}...";
    set +e; ${MAKE} smoke-${SERVICE}; rc=$?; set -e
    SMOKE_RESULT=$([ $rc -eq 0 ] && echo "pass" || echo "fail")
  else
    echo "[4/4] No smoke-${SERVICE} target found; skipping";
    SMOKE_RESULT="not-found"
  fi
else
  echo "[4/4] smoke skipped (DRY_RUN or disabled)";
fi

# Summary output
if [ "$FORMAT" = "json" ]; then
  DEPLOY_RESULT=${DEPLOY_RESULT:-"skipped"}
  ROLLOUT_RESULT=${ROLLOUT_RESULT:-"unknown"}
  SMOKE_RESULT=${SMOKE_RESULT:-"skipped"}
  result_js
else
  echo ""
  echo "═══════════════════════════════════════"
  echo "deploy-watch summary for ${SERVICE} @ ${NAMESPACE}"
  echo "  deploy:   ${DEPLOY_RESULT}"
  echo "  rollout:  ${ROLLOUT_RESULT}"
  echo "  smoke:    ${SMOKE_RESULT}"
  echo "  logs:     ${LOG_OUTPUT_FILE:-none}"
  echo "═══════════════════════════════════════"
fi

# Optional: post PR status (best-effort)
if [ "$PR_STATUS" -eq 1 ] && command -v gh >/dev/null 2>&1; then
  pr_url=$(gh pr view --json url --jq .url 2>/dev/null || true)
  if [ -n "$pr_url" ]; then
    body="deploy-watch: ${SERVICE} — deploy=${DEPLOY_RESULT}, rollout=${ROLLOUT_RESULT}, smoke=${SMOKE_RESULT}"
    if [ "$FORMAT" = "json" ]; then body+=$"\n\n$(result_js)"; fi
    gh pr comment --body "$body" >/dev/null 2>&1 || true
    echo "Posted PR comment to: $pr_url"
  else
    echo "gh found but no PR detected for current branch; skipping PR comment"
  fi
fi

# Exit non‑zero on failure states (but allow DRY_RUN to exit 0)
if [ "$DRY_RUN" -eq 0 ] && ( [ "${ROLLOUT_RESULT}" != "success" ] || [ "${SMOKE_RESULT}" = "fail" ] ); then
  exit 2
fi

exit 0
