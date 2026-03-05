#!/usr/bin/env bash
# Minimal Wake-on-LAN helper (ops convenience). Requires etherwake or wakeonlan binary.
# Usage: SLEEP_INTERVAL=5 ./scripts/ops/wake-on-lan.sh 00:11:22:33:44:55
set -euo pipefail
if [ $# -lt 1 ]; then echo "usage: $0 <MAC> [count]" >&2; exit 2; fi
MAC=$1
COUNT=${2:-3}
if command -v etherwake >/dev/null 2>&1; then
  for i in $(seq 1 $COUNT); do
    sudo etherwake -i any "$MAC" || true
    sleep 1
  done
elif command -v wakeonlan >/dev/null 2>&1; then
  for i in $(seq 1 $COUNT); do
    wakeonlan "$MAC" || true
    sleep 1
  done
else
  echo "Neither etherwake nor wakeonlan found; install one to use this helper" >&2
  exit 3
fi
echo "Sent $COUNT WOL packets to $MAC"
