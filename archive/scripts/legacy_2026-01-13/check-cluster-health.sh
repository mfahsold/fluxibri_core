#!/bin/bash
# Quick Resource Snapshot - Non-interactive monitoring check

NAMESPACE="${1:-exo-system}"

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║           CLUSTER RESOURCE SNAPSHOT                          ║"
echo "║           $(date '+%Y-%m-%d %H:%M:%S')                             ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo

# Node Resources
echo "═══ NODE STATUS ═══"
kubectl top nodes --sort-by=cpu 2>/dev/null || echo "⚠️  Metrics not available"
echo

# Top Pods
echo "═══ TOP 5 PODS (Memory) ═══"
kubectl top pods -A --sort-by=memory 2>/dev/null | head -6
echo

# Storage
echo "═══ STORAGE ═══"
kubectl exec -n $NAMESPACE deploy/ollama-cpu -- df -h /models 2>/dev/null | tail -1 || echo "⚠️  Storage check failed"
echo

# Network
echo "═══ NETWORK ═══"
kubectl exec -n $NAMESPACE deploy/ollama-cpu -- timeout 2 ping -c 1 8.8.8.8 2>/dev/null >/dev/null && echo "✅ Internet: OK" || echo "❌ Internet: FAILED"
echo

# Ollama Status
echo "═══ OLLAMA PROCESS ═══"
PROC=$(kubectl exec -n $NAMESPACE deploy/ollama-cpu -- ps aux 2>/dev/null | grep '/bin/ollama serve' | grep -v grep | awk '{print "CPU: "$3"% | Mem: "$4"% | RSS: "$6"KB"}')
if [ -n "$PROC" ]; then
    echo "✅ Running: $PROC"
else
    echo "❌ Not running"
fi
echo

# Recent Activity
echo "═══ RECENT POD EVENTS ═══"
kubectl get events -n $NAMESPACE --sort-by='.lastTimestamp' 2>/dev/null | tail -5 || echo "No recent events"
echo

echo "════════════════════════════════════════════════════════════════"
