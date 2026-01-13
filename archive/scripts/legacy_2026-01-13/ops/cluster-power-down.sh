#!/usr/bin/env bash
set -euo pipefail

# First version: drains worker nodes and optionally scales down deployments before manual power-off.

log() { printf '[%s] %s\n' "$(date +%Y-%m-%dT%H:%M:%S%z)" "$*"; }

WORKER_NODES=${WORKER_NODES:-"codeai-worker-amd64 codeai-esprimo-q958 codeai-thinkpad-t14s-gen-6 codeaijetson-desktop pi-worker-1 codeai-fluxibriserver"}
# Space-separated list of deployments to scale down, format: namespace/name (default namespace if omitted)
SCALE_DEPLOYS=${SCALE_DEPLOYS:-""}

scale_down() {
  local item ns name
  for item in $SCALE_DEPLOYS; do
    if [[ "$item" == */* ]]; then
      ns=${item%%/*}; name=${item##*/}
    else
      ns=default; name=$item
    fi
    log "scale down deployment/$name in namespace $ns"
    kubectl scale deployment "$name" -n "$ns" --replicas=0
  done
}

drain_nodes() {
  local n
  for n in $WORKER_NODES; do
    log "drain node $n"
    kubectl drain "$n" --ignore-daemonsets --delete-emptydir-data --grace-period=30
  done
}

main() {
  if [[ -n "$SCALE_DEPLOYS" ]]; then
    scale_down
  else
    log "skip scale-down (SCALE_DEPLOYS not set)"
  fi
  drain_nodes
  log "Workers drained. Safe to power off worker hardware. Control-plane stays up."
}

main "$@"
