#!/bin/bash
# Storage Health Check Script
# Überprüft alle Storage-Komponenten auf Funktionalität

set -e

echo "=== Fluxibri Storage Health Check ==="
echo "Timestamp: $(date)"
echo ""

# 1. Storage Classes überprüfen
echo "[1/6] Checking Storage Classes..."
kubectl get storageclass | grep -E "(nfs-|local-)" | while read line; do
    echo "✓ $line"
done
echo ""

# 2. PVC Status überprüfen
echo "[2/6] Checking PVC Status..."
pending_pvcs=$(kubectl get pvc -A --no-headers | grep Pending | wc -l)
if [ "$pending_pvcs" -gt 0 ]; then
    echo "⚠️  Found $pending_pvcs pending PVCs:"
    kubectl get pvc -A | grep Pending
else
    echo "✓ All PVCs are bound"
fi
echo ""

# 3. NFS Server Erreichbarkeit testen
echo "[3/6] Testing NFS Server Connectivity..."
if kubectl run --rm -i --restart=Never test-nfs --image=alpine -- sh -c "showmount -e 192.168.1.16" >/dev/null 2>&1; then
    echo "✓ NFS Server 192.168.1.16 reachable"
else
    echo "⚠️  NFS Server 192.168.1.16 not reachable"
fi

if kubectl run --rm -i --restart=Never test-nfs-exo --image=alpine -- sh -c "showmount -e 192.168.1.12" >/dev/null 2>&1; then
    echo "✓ NFS Server 192.168.1.12 reachable"
else
    echo "⚠️  NFS Server 192.168.1.12 not reachable"
fi
echo ""

# 4. Storage Usage überprüfen
echo "[4/6] Checking Storage Usage..."
kubectl get pvc -A -o custom-columns=NAMESPACE:.metadata.namespace,NAME:.metadata.name,CAPACITY:.status.capacity.storage,STATUS:.status.phase | tail -n +2 | while read ns name capacity status; do
    if [ "$status" = "Bound" ] && [ -n "$capacity" ]; then
        echo "✓ $ns/$name: $capacity"
    fi
done
echo ""

# 5. Quota Compliance überprüfen
echo "[5/6] Checking Storage Quotas..."
kubectl get resourcequota -A --no-headers 2>/dev/null | while read ns name rest; do
    if [ -n "$name" ]; then
        quota_info=$(kubectl get resourcequota $name -n $ns -o jsonpath='{.status.hard.requests\.storage}' 2>/dev/null || echo "N/A")
        used_info=$(kubectl get resourcequota $name -n $ns -o jsonpath='{.status.used.requests\.storage}' 2>/dev/null || echo "N/A")
        if [ "$quota_info" != "N/A" ]; then
            echo "✓ $ns: $used_info / $quota_info used"
        fi
    fi
done
echo ""

# 6. Backup Status überprüfen
echo "[6/6] Checking Backup Status..."
if kubectl get cronjob nfs-backup-cronjob -n default >/dev/null 2>&1; then
    last_backup=$(kubectl get jobs -n default -l job-name=nfs-backup-cronjob --sort-by=.metadata.creationTimestamp -o jsonpath='{.items[-1].metadata.name}' 2>/dev/null || echo "none")
    if [ "$last_backup" != "none" ]; then
        echo "✓ NFS Backup CronJob active, last job: $last_backup"
    else
        echo "✓ NFS Backup CronJob active, no jobs yet"
    fi
else
    echo "⚠️  NFS Backup CronJob not found"
fi

echo ""
echo "=== Health Check Complete ==="