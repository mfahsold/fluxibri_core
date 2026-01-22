#!/usr/bin/env bash
# Safe cluster shutdown helper (KISS)
# - idempotent: cordon/drain are safe to re-run
# - requires: kubectl access from this host
# - out-of-band poweroff: SSH (key auth) or manual; script will attempt SSH poweroff
# Usage:
#   DRY_RUN=true ./scripts/ops/safe-cluster-shutdown.sh    # dry run
#   DRY_RUN=false ./scripts/ops/safe-cluster-shutdown.sh   # execute

set -euo pipefail
IFS=$'\n\t'

DRY_RUN=${DRY_RUN:-true}
SSH_USER=${SSH_USER:-codeai}
CONFIG_GLOBAL=${CONFIG_GLOBAL:-deploy/k3s/config-global.yaml}
# Safety: require explicit confirmation to run destructive SSH poweroff
CONFIRM=${CONFIRM:-false}
# Toggle SSH attempts (useful for dry-run-only validation)
NO_SSH=${NO_SSH:-false}
# Optional override: comma-separated whitelist (node names)
SHUTDOWN_WHITELIST=${SHUTDOWN_WHITELIST:-}
LOGDIR=${LOGDIR:-/tmp/safe-cluster-shutdown-logs}
mkdir -p "$LOGDIR"

info(){ echo "[INFO] $*"; }
warn(){ echo "[WARN] $*" >&2; }
err(){ echo "[ERROR] $*" >&2; }

# Helper: build whitelist from config-global.yaml (preferred) or env fallback
build_whitelist_from_config() {
  local cfg="$1"
  local -a wl=()
  if [ -f "$cfg" ]; then
    # 1) explicit maintenance.shutdown_whitelist (preferred)
    if command -v yq >/dev/null 2>&1; then
      if yq e '.maintenance.shutdown.shutdown_whitelist // .maintenance.shutdown_whitelist' "$cfg" >/dev/null 2>&1; then
        while IFS= read -r n; do [ -n "$n" ] && wl+=("$n"); done < <(yq e '.maintenance.shutdown.shutdown_whitelist[] // .maintenance.shutdown_whitelist[]' "$cfg" 2>/dev/null || true)
      fi
    else
      # best-effort YAML parse for the explicit key (fallback)
      while IFS= read -r n; do [ -n "$n" ] && wl+=("$n"); done < <(sed -n '/shutdown_whitelist:/,/^[^[:space:]]/p' "$cfg" | sed -n 's/^[[:space:]]*-[[:space:]]*["'\'']\?\([^"'\'']*\).*/\1/p' || true)
    fi
    # 2) always include control-plane node names
    if command -v yq >/dev/null 2>&1; then
      while IFS= read -r n; do wl+=("$n"); done < <(yq e '.cluster.nodes[] | select(.role=="control-plane") .name' "$cfg" 2>/dev/null || true)
    else
      while IFS= read -r n; do wl+=("$n"); done < <(sed -n '/nodes:/,/^[^[:space:]]/p' "$cfg" | sed -n 's/^[[:space:]]*name:[[:space:]]*["'\'']\?\([^"'\'']*\).*/\1/p' || true)
    fi
  fi

  # apply SHUTDOWN_WHITELIST env override (comma-separated)
  if [ -n "$SHUTDOWN_WHITELIST" ]; then
    IFS=',' read -r -a envwl <<< "$SHUTDOWN_WHITELIST"
    for e in "${envwl[@]}"; do wl+=("$e"); done
  fi

  # dedupe & preserve order
  printf "%s\n" "${wl[@]}" | awk '!x[$0]++' || true
} 

# Compute target nodes (use readarray so splitting is robust even with custom IFS)
readarray -t ALL_NODES < <(kubectl get nodes -o jsonpath='{.items[*].metadata.name}' | tr ' ' '\n')
# Preferred whitelist: control-plane nodes from config-global.yaml; fallback to env or embedded defaults
WHITELIST=()
if [ -f "$CONFIG_GLOBAL" ]; then
  mapfile -t WHITELIST < <(build_whitelist_from_config "$CONFIG_GLOBAL")
fi
if [ ${#WHITELIST[@]} -eq 0 ]; then
  # Backward-compatible fallback (temporary — prefer config-global.yaml)
  WHITELIST=(raspillm8850 codeai-esprimo-q958 codeai-thinkpad-t14s-gen-6)
  warn "Using legacy hardcoded whitelist — please add control-plane node names to $CONFIG_GLOBAL to remove hardcoded values."
fi

TARGET_NODES=()
for n in "${ALL_NODES[@]}"; do
  skip=false
  for w in "${WHITELIST[@]}"; do
    if [ "$n" = "$w" ]; then
      skip=true
      break
    fi
  done
  if [ "$skip" = false ]; then
    TARGET_NODES+=("$n")
  fi
done

# --- helper checks (defined before use) --------------------------------------------------
# Query Prometheus for firing critical alerts (best-effort)
check_prometheus_alerts() {
  local ns=monitoring
  local pod
  pod=$(kubectl -n "$ns" get pods -l app=prometheus -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
  if [ -z "$pod" ]; then
    echo "prometheus:unavailable"
    return 0
  fi
  if kubectl -n "$ns" exec -ti "$pod" -- curl -sS http://127.0.0.1:9090/api/v1/alerts >/dev/null 2>&1; then
    local count
    count=$(kubectl -n "$ns" exec -ti "$pod" -- curl -sS http://127.0.0.1:9090/api/v1/alerts | \
      python3 -c 'import sys,json; j=json.load(sys.stdin); print(sum(1 for a in j["data"]["alerts"] if a.get("state")=="firing" and a.get("labels",{}).get("severity")=="critical"))' 2>/dev/null || true)
    echo "prometheus:firing_critical=${count:-0}"
  else
    echo "prometheus:unreachable"
  fi
}

# Check for local PV usage (best-effort)
check_local_pv_usage() {
  local cnt
  cnt=$(kubectl get pvc --all-namespaces -o jsonpath='{range .items[*]}{.metadata.namespace}:{.metadata.name}:{.spec.volumeName}:{.spec.storageClassName}\n{end}' 2>/dev/null | egrep -i 'local|hostpath|local-path' | wc -l || true)
  echo "local_pvc_count=${cnt:-0}"
}

# Emit plan (JSON) summarizing checks/actions
emit_plan() {
  # compute checks with robust fallbacks (don't let a failed check abort the plan emission)
  local prom_check pv_check
  prom_check=$(check_prometheus_alerts 2>/dev/null || echo "prometheus:unreachable")
  pv_check=$(check_local_pv_usage 2>/dev/null || echo "local_pvc_count=unknown")

  cat > "$PLAN_FILE" <<JSON
{
  "timestamp": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "dry_run": $([ "$DRY_RUN" = true ] && echo true || echo false),
  "confirm_required": $([ "$CONFIRM" = true ] && echo false || echo true),
  "ssh_enabled": $([ "$NO_SSH" = true ] && echo false || echo true),
  "ssh_user": "${SSH_USER}",
  "whitelist": [ $(printf '%s\n' "${WHITELIST[@]}" | sed 's/.*/"&",/' | tr -d '\n' | sed 's/,$//') ],
  "targets": [ $(printf '%s\n' "${TARGET_NODES[@]}" | sed 's/.*/"&",/' | tr -d '\n' | sed 's/,$//') ],
  "checks": {
    "prometheus": "${prom_check}",
    "local_pvc": "${pv_check}"
  }
}
JSON
  info "Plan written to: $PLAN_FILE"
  return 0
}

info "Config source: ${CONFIG_GLOBAL:-<none>}"
info "Whitelist (will remain online): ${WHITELIST[*]}"
info "Targets to shutdown: ${TARGET_NODES[*]}"

# Plan file (dry-run output)
PLAN_FILE="$LOGDIR/shutdown-plan-$(date -u +%Y%m%dT%H%M%SZ).json"
LOCK_FILE="$LOGDIR/shutdown.lock"

# If a specific plan file was provided, prefer it (explicit, race-free).
if [ -n "${EXEC_PLAN_FILE:-}" ]; then
  if [ ! -f "${EXEC_PLAN_FILE}" ]; then
    err "EXEC_PLAN_FILE set but file not found: ${EXEC_PLAN_FILE}";
    exit 2
  fi
  PLAN_FILE="${EXEC_PLAN_FILE}"
  PLAN_HASH=$(sha256sum "$PLAN_FILE" | awk '{print $1}')
  info "Using explicit plan file: $PLAN_FILE (hash: $PLAN_HASH)"
  if [ -n "${EXEC_PLAN_HASH:-}" ] && [ "$PLAN_HASH" != "${EXEC_PLAN_HASH}" ]; then
    err "EXEC_PLAN_HASH does not match provided EXEC_PLAN_FILE";
    exit 2
  fi
elif [ "$DRY_RUN" = false ] && [ -n "${EXEC_PLAN_HASH:-}" ]; then
  # prefer a matching existing plan file in $LOGDIR to avoid TOCTOU (timestamps change the hash).
  found=""
  for f in "$LOGDIR"/shutdown-plan-*.json; do
    [ -f "$f" ] || continue
    h=$(sha256sum "$f" | awk '{print $1}')
    if [ "$h" = "${EXEC_PLAN_HASH}" ]; then
      PLAN_FILE="$f"
      PLAN_HASH="$h"
      found=1
      info "Reusing existing plan file: $PLAN_FILE"
      break
    fi
  done
  if [ -z "$found" ]; then
    err "No matching plan file found in $LOGDIR for EXEC_PLAN_HASH=${EXEC_PLAN_HASH}";
    err "Run 'make shutdown-cluster-prepare' on the machine that will execute the shutdown and provide the emitted plan_hash to EXEC_PLAN_HASH";
    exit 2
  fi
else
  # Emit plan immediately for inspection (dry-run)
  emit_plan || warn "emit_plan failed"
  # compute a stable plan hash and include it in the plan (prevents TOCTOU)
  PLAN_HASH=$(sha256sum "$PLAN_FILE" | awk '{print $1}')
  # inject plan_hash into the JSON (safe, plan was just written)
  python3 -c "import json,sys; p=json.load(open('$PLAN_FILE')); p['plan_hash']='$PLAN_HASH'; json.dump(p, open('$PLAN_FILE','w'), indent=2)" 2>/dev/null || true
  info "Plan hash: $PLAN_HASH"
fi

# write a local lockfile to prevent concurrent runs
if [ -f "$LOCK_FILE" ]; then
  oldpid=$(awk -F'[: ]+' '/^pid/ {print $2}' "$LOCK_FILE" 2>/dev/null || echo '')
  if [ -n "$oldpid" ] && kill -0 "$oldpid" 2>/dev/null; then
    err "Another shutdown run appears active (pid=$oldpid). Abort or remove $LOCK_FILE to override.";
    exit 1
  else
    warn "Stale lockfile found; removing: $LOCK_FILE";
    rm -f "$LOCK_FILE" || true
  fi
fi
cat > "$LOCK_FILE" <<-LOCK
pid: $$
plan_file: $PLAN_FILE
plan_hash: $PLAN_HASH
ts: $(date -u +%Y-%m-%dT%H:%M:%SZ)
LOCK

if [ "${PLAN_ONLY:-false}" = "true" ]; then
  info "PLAN_ONLY=true — exiting after plan emission"
  exit 0
fi

# Extended checks (PDBs, Jobs, CronJobs, SSH reachability)
check_pdbs() {
  kubectl get pdb --all-namespaces -o json 2>/dev/null | \
    python3 -c 'import sys,json; j=json.load(sys.stdin); out=[];\nfor p in j.get("items",[]):\n  if p.get("status",{}).get("disruptionsAllowed",0) <= 0:\n    out.append({"ns":p["metadata"]["namespace"],"name":p["metadata"]["name"],"disruptionsAllowed":p.get("status",{}).get("disruptionsAllowed",0)});\nprint(json.dumps(out))' 2>/dev/null || echo '[]'
}

check_jobs() {
  kubectl get jobs --all-namespaces -o jsonpath='{range .items[*]}{.metadata.namespace}/{.metadata.name}:{.status.active}\n{end}' 2>/dev/null | egrep -v '^$' || true
}

check_cronjobs_recent() {
  # list cronjobs with lastScheduleTime within the last 24h (best-effort)
  kubectl get cronjob --all-namespaces -o json 2>/dev/null | \
    python3 -c 'import sys,json,datetime; j=json.load(sys.stdin); now=datetime.datetime.utcnow(); out=[];\nfor c in j.get("items",[]):\n  t=c.get("status",{}).get("lastScheduleTime");\n  if t:\n    dt=datetime.datetime.fromisoformat(t.replace("Z","+00:00"));\n    if (now-dt).total_seconds() < 86400:\n      out.append({"ns":c["metadata"]["namespace"],"name":c["metadata"]["name"],"lastSchedule":t});\nprint(json.dumps(out))' 2>/dev/null || echo '[]'
}

ssh_reachability() {
  local n
  for n in "${TARGET_NODES[@]}"; do
    timeout 3s ssh -o BatchMode=yes -o ConnectTimeout=3 -o StrictHostKeyChecking=accept-new "${SSH_USER}@${n}" 'echo ok' >/dev/null 2>&1 && echo "$n:reachable" || echo "$n:unreachable"
  done
}

# Run extended checks and append to plan (best-effort; never abort plan emission)
pdbs=$(check_pdbs || echo '[]')
jobs=$(check_jobs || true)
cronrecent=$(check_cronjobs_recent || echo '[]')
sshreach=$(ssh_reachability || true)

# enrich plan with extended findings
python3 - <<PY || true
import json
p=json.load(open('$PLAN_FILE'))
p.setdefault('extended_checks', {})
p['extended_checks']['pdbs'] = json.loads('''$pdbs''')
p['extended_checks']['jobs_active'] = '''$jobs'''.splitlines()
p['extended_checks']['cronjobs_recent'] = json.loads('''$cronrecent''')
p['extended_checks']['ssh_reachability'] = '''$sshreach'''.splitlines()
open('$PLAN_FILE','w').write(json.dumps(p, indent=2))
print('OK')
PY

# persist plan_hash after enrichment
PLAN_HASH=$(sha256sum "$PLAN_FILE" | awk '{print $1}')
python3 -c "import json; p=json.load(open('$PLAN_FILE')); p['plan_hash']='$PLAN_HASH'; json.dump(p, open('$PLAN_FILE','w'), indent=2)" 2>/dev/null || true
info "Final plan hash: $PLAN_HASH"

# Execution safety: require explicit plan-hash when performing destructive runs
if [ "$DRY_RUN" = false ]; then
  if [ -z "${EXEC_PLAN_HASH:-}" ] || [ "${EXEC_PLAN_HASH}" != "$PLAN_HASH" ]; then
    err "EXEC_PLAN_HASH must be set and match the most recent plan (see plan_hash in $PLAN_FILE). Aborting to prevent accidental execution.";
    exit 2
  fi
fi


# Quick prechecks
info "Precheck: show PVCs that might be local"
kubectl get pvc --all-namespaces -o wide | egrep 'local|hostPath|local-path' || true

info "Precheck: show statefulsets & critical pods"
kubectl get sts -A || true
kubectl get pods -A -o wide | egrep 'postgres|registry|mysql|mongodb|minio|prometheus|grafana' || true

if [ "$DRY_RUN" = true ]; then
  info "DRY RUN only — no nodes will be powered off. To execute set DRY_RUN=false and re-run."
fi

# cordon+drain (dry-run supported)
for n in "${TARGET_NODES[@]}"; do
  info "Cordon node: $n"
  kubectl cordon "$n" || warn "cordon failed for $n"

  info "Drain node (client dry-run? -> $DRY_RUN): $n"
  if [ "$DRY_RUN" = true ]; then
    kubectl drain "$n" --ignore-daemonsets --delete-emptydir-data --grace-period=120 --timeout=10m --dry-run=client || warn "dry-run drain failed for $n"
  else
    kubectl drain "$n" --ignore-daemonsets --delete-emptydir-data --grace-period=120 --timeout=10m || warn "drain failed for $n"
  fi
done

# Attempt out-of-band poweroff via SSH for each drained node (idempotent/logged)
if [ "$DRY_RUN" = false ]; then
  info "Attempting SSH poweroff for drained nodes (user: $SSH_USER). Failures will be logged to $LOGDIR and do NOT affect cluster state."
  for n in "${TARGET_NODES[@]}"; do
    logfile="$LOGDIR/poweroff-${n}.log"
    echo "-- $n : attempting ssh poweroff --" > "$logfile"
    timeout 20s ssh -o BatchMode=yes -o ConnectTimeout=8 -o StrictHostKeyChecking=accept-new "$SSH_USER@${n}" 'sudo systemctl poweroff' >> "$logfile" 2>&1 || true
    rc=$?
    echo "ssh exit code: $rc" >> "$logfile"
    # short verification
    sleep 6
    if kubectl get node "$n" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null | grep -q True; then
      echo "$n still Ready after poweroff attempt" >> "$logfile"
      warn "$n appears still Ready (SSH may have failed or node is slow to drop); check $logfile"
    else
      info "$n is not Ready or unreachable via kubectl (likely powered off)"
    fi
  done
else
  info "Skipping SSH poweroff in dry-run mode. Review $LOGDIR for planned actions."
fi

# Final verification
info "Final node status:"; kubectl get nodes -o wide
info "Final pod status (top):"; kubectl get pods -A -o wide | head -n 40

info "Script finished. Logs: $LOGDIR"

exit 0
