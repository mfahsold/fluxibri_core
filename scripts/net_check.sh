#!/usr/bin/env bash
# ------------------------------------------------------------------------------
#  net_check.sh - quick connectivity test for router and NFS server
# ------------------------------------------------------------------------------
set -euo pipefail

ROUTER_IP=${ROUTER_IP:-192.168.2.1}
NFS_SERVER_IP=${NFS_SERVER_IP:-192.168.2.22}

for host in "$ROUTER_IP" "$NFS_SERVER_IP"; do
    echo "-- Ping $host --"
    ping -c4 "$host" || true
    echo
done
