#!/usr/bin/env bash
# ------------------------------------------------------------------------------
#  net_watch.sh - log router and NFS connectivity for later inspection
# ------------------------------------------------------------------------------
set -euo pipefail

ROUTER_IP=${ROUTER_IP:-192.168.2.1}
NFS_SERVER_IP=${NFS_SERVER_IP:-192.168.2.22}
LOG_FILE=${LOG_FILE:-logs/net_watch.log}
mkdir -p "$(dirname "$LOG_FILE")"

for host in "$ROUTER_IP" "$NFS_SERVER_IP"; do
    if ping -D -O -c1 "$host" >/dev/null 2>&1; then
        printf '%s|%s|ok\n' "$(date '+%F %T')" "$host" >>"$LOG_FILE"
    else
        printf '%s|%s|fail\n' "$(date '+%F %T')" "$host" >>"$LOG_FILE"
    fi
done
