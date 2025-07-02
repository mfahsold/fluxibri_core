#!/usr/bin/env bash
# client-test.sh - measure NFS throughput and network stability
set -euo pipefail
IP="${1:-192.168.2.5}"

echo "=== Softnet drops ==="
awk '{print strtonum("0x"$2)}' /proc/net/softnet_stat | head -n1

echo "=== TCP/Retrans stats ==="
netstat -s | grep -E 'retrans|dropped|overflow'

echo "=== nfsstat client ==="
nfsstat -c
nfsstat -o net

echo "=== nfsiostat (10 intervals) ==="
sudo nfsiostat 1 10 /mnt/fluxshare

echo "=== iperf3 TCP ==="
iperf3 -c "$IP" -P4 -t10

echo "=== iperf3 UDP ==="
iperf3 -u -c "$IP" -b 400M -l1470 -t10
