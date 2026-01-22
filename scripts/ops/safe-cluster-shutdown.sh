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
# Nodes to KEEP online (control-plane + laptops)
WHITELIST=(raspillm8850 codeai-esprimo-q958 codeai-thinkpad-t14s-gen-6)
LOGDIR=/tmp/safe-cluster-shutdown-logs
mkdir -p "$LOGDIR"

info(){ echo "[INFO] $*"; }
warn(){ echo "[WARN] $*" >&2; }
err(){ echo "[ERROR] $*" >&2; }

# Compute target nodes (use readarray so splitting is robust even with custom IFS)
readarray -t ALL_NODES < <(kubectl get nodes -o jsonpath='{.items[*].metadata.name}' | tr ' ' '\n')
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

info "Whitelist (will remain online): ${WHITELIST[*]}"
info "Targets to shutdown: ${TARGET_NODES[*]}"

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
