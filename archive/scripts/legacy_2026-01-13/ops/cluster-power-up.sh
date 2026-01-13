#!/usr/bin/env bash
set -euo pipefail

# First version: waits for worker nodes to be Ready, uncordons them, and optionally scales deployments up.

log() { printf '[%s] %s\n' "$(date +%Y-%m-%dT%H:%M:%S%z)" "$*"; }

WORKER_NODES=${WORKER_NODES:-"codeai-worker-amd64 codeai-esprimo-q958 codeai-thinkpad-t14s-gen-6 codeaijetson-desktop pi-worker-1 codeai-fluxibriserver"}
# Space-separated list of deployments to scale up, format: namespace/name (default namespace if omitted)
SCALE_DEPLOYS=${SCALE_DEPLOYS:-""}

wait_ready_nodes() {
  local n
  for n in $WORKER_NODES; do
    log "waiting for node $n to be Ready"
    kubectl wait --for=condition=Ready "node/$n" --timeout=180s || {
      log "node $n not Ready in time"; exit 1; }
  done
}

uncordon_nodes() {
  local n
  for n in $WORKER_NODES; do
    log "uncordon node $n"
    kubectl uncordon "$n"
  done
}

scale_up() {
  local item ns name
  for item in $SCALE_DEPLOYS; do
    if [[ "$item" == */* ]]; then
      ns=${item%%/*}; name=${item##*/}
    else
      ns=default; name=$item
    fi
    log "scale up deployment/$name in namespace $ns"
    kubectl scale deployment "$name" -n "$ns" --replicas=1
  done
}

main() {
  wait_ready_nodes
  uncordon_nodes
  if [[ -n "$SCALE_DEPLOYS" ]]; then
    scale_up
  else
    log "skip scale-up (SCALE_DEPLOYS not set)"
  fi
  log "Workers ready and uncordoned."
}

main "$@"
