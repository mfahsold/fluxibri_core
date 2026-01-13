#!/usr/bin/env bash
set -euo pipefail

# Enhanced registry healthcheck
# Usage: scripts/registry-healthcheck.sh [--wait N] [--json] [--timeout S] [--verbose]
# Environment:
#   FLUXIBRI_REGISTRY (default: 192.168.1.12:30500)
#   CLUSTERIP_REGISTRY (default: 10.43.173.243:5000)

FLUXIBRI_REGISTRY=${FLUXIBRI_REGISTRY:-192.168.1.12:30500}
CLUSTERIP_REGISTRY=${CLUSTERIP_REGISTRY:-10.43.173.243:5000}
TIMEOUT=${TIMEOUT:-5}
WAIT=0
JSON_OUT=0
VERBOSE=0
RETRY_INTERVAL=${RETRY_INTERVAL:-2}

print_usage() {
  cat <<EOF
Usage: $0 [--wait N] [--timeout S] [--json] [--verbose]
  --wait N     Retry checks for up to N seconds (poll every $RETRY_INTERVAL s)
  --timeout S  Curl timeout per check (default: $TIMEOUT seconds)
  --json       Output machine-readable JSON status
  --verbose    Verbose output
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --wait) WAIT=${2:-0}; shift 2;;
    --timeout) TIMEOUT=${2:-$TIMEOUT}; shift 2;;
    --json) JSON_OUT=1; shift;;
    --verbose) VERBOSE=1; shift;;
    -h|--help) print_usage; exit 0;;
    *) echo "Unknown arg: $1"; print_usage; exit 1;;
  esac
done

check_endpoint() {
  local url="$1"
  local timeout="$2"
  local http_ok=0
  local https_ok=0

  if curl -s -m "$timeout" -f "http://$url/v2/_catalog" >/dev/null 2>&1; then
    http_ok=1
  fi
  if curl -s -m "$timeout" -f "https://$url/v2/_catalog" >/dev/null 2>&1; then
    https_ok=1
  fi

  local reachable=0
  if [ "$http_ok" -eq 1 ] || [ "$https_ok" -eq 1 ]; then
    reachable=1
  fi

  printf '{"url":"%s","http":%d,"https":%d,"reachable":%d}' "$url" "$http_ok" "$https_ok" "$reachable"
}

start_time=$(date +%s)
end_time=$((start_time + WAIT))

while true; do
  node_json=$(check_endpoint "$FLUXIBRI_REGISTRY" "$TIMEOUT")
  cluster_json=$(check_endpoint "$CLUSTERIP_REGISTRY" "$TIMEOUT")

  # extract 'reachable' field - use jq if available, otherwise parse
  if command -v jq >/dev/null 2>&1; then
    node_reach=$(echo "$node_json" | jq -r '.reachable')
    cluster_reach=$(echo "$cluster_json" | jq -r '.reachable')
  else
    node_reach=$(echo "$node_json" | sed -n 's/.*"reachable":\([0-9]\)\}.*/\1/p')
    cluster_reach=$(echo "$cluster_json" | sed -n 's/.*"reachable":\([0-9]\)\}.*/\1/p')
  fi

  overall_ok=0
  if [ "$node_reach" -eq 1 ] || [ "$cluster_reach" -eq 1 ]; then
    overall_ok=1
  fi

  if [ "$JSON_OUT" -eq 1 ]; then
    echo "{\n  \"nodeport\": $node_json,\n  \"clusterip\": $cluster_json,\n  \"overall\": \"$( [ $overall_ok -eq 1 ] && echo ok || echo fail )\"\n}"
  else
    echo "NodePort: $FLUXIBRI_REGISTRY -> http=$(echo $node_json | jq -r .http) https=$(echo $node_json | jq -r .https) reachable=$(echo $node_json | jq -r .reachable)"
    echo "ClusterIP: $CLUSTERIP_REGISTRY -> http=$(echo $cluster_json | jq -r .http) https=$(echo $cluster_json | jq -r .https) reachable=$(echo $cluster_json | jq -r .reachable)"
    if [ "$overall_ok" -eq 1 ]; then
      echo "✅ At least one registry endpoint is reachable"
    else
      echo "❌ No reachable registry endpoints (checked NodePort and ClusterIP)"
    fi
  fi

  if [ "$overall_ok" -eq 1 ]; then
    exit 0
  fi

  if [ $WAIT -le 0 ]; then
    # no wait requested, return failure
    exit 2
  fi

  now=$(date +%s)
  if [ $now -ge $end_time ]; then
    # timed out
    exit 2
  fi

  [ "$VERBOSE" -eq 1 ] && echo "Retrying in $RETRY_INTERVAL seconds... (deadline $(date -d "@$end_time"))"
  sleep $RETRY_INTERVAL
done
