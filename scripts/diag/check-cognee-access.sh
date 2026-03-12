#!/bin/bash
# Cognee Access Diagnostic Script
# Run this from your laptop to verify connectivity to the cluster.

DOMAIN="cognee.fluxibri.lan"
CLUSTER_IPS=("192.168.1.12" "192.168.1.105" "192.168.1.179" "192.168.1.37" "192.168.1.157" "192.168.1.219" "192.168.1.237")
RETIRED_IP="192.168.1.75"

echo "=== Cognee Access Diagnosis ==="

# 1. DNS Check
echo -n "[1/4] Checking DNS for $DOMAIN... "
RESOLVED_IP=$(getent hosts $DOMAIN | awk '{print $1}')
if [ -z "$RESOLVED_IP" ]; then
    echo "FAILED (Domain not resolved)"
else
    echo "OK ($RESOLVED_IP)"
    if [ "$RESOLVED_IP" == "$RETIRED_IP" ]; then
        echo "CRITICAL: Domain resolves to RETIRED IP ($RETIRED_IP). Update your /etc/hosts!"
    elif [ "$RESOLVED_IP" == "192.168.1.16" ]; then
        echo "WARNING: Domain resolves to .16 (NFS Server). This is WRONG! It must point to a cluster member IP (e.g., 192.168.1.12)."
    fi
fi

# 2. Ping Check
echo -n "[2/4] Pinging $DOMAIN... "
if ping -c 1 -W 2 $DOMAIN > /dev/null 2>&1; then
    echo "OK"
else
    echo "FAILED"
fi

# 3. HTTP Connectivity (Direct via IP)
echo "[3/4] Testing HTTP/HTTPS connectivity to cluster nodes..."
OK_COUNT=0
for IP in "${CLUSTER_IPS[@]}"; do
    echo -n "  Testing $IP:80 (HTTP) ... "
    if curl -s -I -L -H "Host: $DOMAIN" --connect-timeout 2 "http://$IP/" > /dev/null 2>&1; then
        echo "OK"
        OK_COUNT=$((OK_COUNT + 1))
    else
        echo "FAILED"
    fi
done

if [ $OK_COUNT -eq 0 ]; then
    echo "ERROR: No cluster nodes responded on port 80 for $DOMAIN host header."
fi

# 4. Final Verification
echo "[4/4] Final test via Domain Name ($DOMAIN)..."
if [ "$RESOLVED_IP" == "192.168.1.16" ] || [ "$RESOLVED_IP" == "$RETIRED_IP" ]; then
    echo "SKIP: Skipping final test because DNS is known to be pointing to a non-cluster IP ($RESOLVED_IP)."
else
    curl -v -k -L -H "Host: $DOMAIN" "https://$DOMAIN/" 2>&1 | grep -E "Connected to|HTTP/|405|200|307|location"
fi

echo "=== Diagnosis Complete ==="
if [ "$RESOLVED_IP" == "192.168.1.16" ] || [ -z "$RESOLVED_IP" ]; then
    echo "SUGGESTED ACTION: Add the following line to your laptop's /etc/hosts:"
    echo "192.168.1.12    cognee.fluxibri.lan openwebui.fluxibri.lan chat.fluxibri.lan"
fi
