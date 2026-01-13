#!/bin/bash
# scripts/cluster/diagnose_worker_connection.sh
# Purpose: structured and transparent view of a worker node's status and logs.

TARGET_IP="${1:-192.168.1.16}"
USER="${2:-codeai}"

echo "🔍 DIAGNOSTIC REPORT FOR WORKER: $TARGET_IP"
echo "=========================================="

echo "1. [NETWORK] Pinging..."
if ping -c 2 -W 2 "$TARGET_IP" > /dev/null; then
    echo "   ✅ Ping successful."
else
    echo "   ❌ Ping failed. Host unreachable."
    exit 1
fi

echo "2. [SSH] Checking SSH connectivity..."
# We use -v to capture debug info if it fails, but suppress it if it succeeds
if ssh -o BatchMode=yes -o ConnectTimeout=5 "$USER@$TARGET_IP" "exit" 2>/dev/null; then
    echo "   ✅ SSH connection successful (Key-based auth)."
else
    echo "   ⚠️ SSH Key-based auth failed. You will likely be prompted for a password."
fi

echo "3. [CONFIG] Checking K3s Server URL configuration..."
# We look for the IP address currently configured
ssh -t "$USER@$TARGET_IP" "grep -H 'K3S_URL' /etc/systemd/system/k3s-agent.service.env 2>/dev/null || echo 'Checking systemd unit...'; grep 'server' /etc/systemd/system/k3s-agent.service 2>/dev/null"

echo "4. [LOGS] Fetching recent K3s Agent logs (Last 20 lines)..."
# We use sudo, so this might prompt for password
ssh -t "$USER@$TARGET_IP" "sudo journalctl -u k3s-agent --no-pager -n 20"

echo "=========================================="
echo "End of Report"
