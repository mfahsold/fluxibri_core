#!/usr/bin/env bash
set -euo pipefail

# Operator-focused health snapshot: Open WebUI + Cognee ingest path + cluster anomalies.
# Usage: bash scripts/ops/check-ai-stack-health.sh
# Optional env: SINCE=30m (default 20m)

NS=default
SINCE=${SINCE:-20m}

echo "== Deployments (${NS}) =="
kubectl get deploy -n "$NS" \
  open-webui ingest-watcher ingest-status-api docling embedding-server cognee-mcp cognee-mcp-user-proxy \
  -o wide

echo
echo "== Open WebUI Pods =="
kubectl get pods -n "$NS" -l app=open-webui -o wide

echo
echo "== Open WebUI log noise check (last ${SINCE}) =="
NOISE_COUNT=$(kubectl logs -n "$NS" -l app=open-webui --since="$SINCE" --tail=1000 | \
  grep -E "Permission denied|Read-only file system|ollama-playground|ERROR" -c || true)
echo "noise_count=${NOISE_COUNT}"

echo
echo "== Open WebUI API smoke (in-pod, unauthenticated) =="
POD=$(kubectl get pod -n "$NS" -l app=open-webui -o jsonpath='{.items[0].metadata.name}')
kubectl exec -n "$NS" "$POD" -- python -c "import requests; b='http://localhost:8080';\
print('/health', requests.get(b+'/health',timeout=10).status_code);\
print('/api/ingest/status', requests.get(b+'/api/ingest/status',timeout=10).status_code);\
print('/api/models', requests.get(b+'/api/models',timeout=10).status_code);\
print('/api/v1/tools/', requests.get(b+'/api/v1/tools/',timeout=10).status_code)"

echo
echo "== Docling reachability from ingest-watcher =="
kubectl exec -n "$NS" deployment/ingest-watcher -- python -c "import requests; r=requests.get('http://docling.default.svc.cluster.local:5001/health',timeout=10); print('docling_health', r.status_code)"

echo
echo "== Ingest watcher recent errors (last ${SINCE}) =="
kubectl logs -n "$NS" deployment/ingest-watcher --since="$SINCE" --tail=300 | \
  grep -E "ERROR|Traceback|Docling request error" || echo "(none)"

echo
echo "== Ingest status API recent activity (last ${SINCE}) =="
kubectl logs -n "$NS" deployment/ingest-status-api --since="$SINCE" --tail=80 | tail -40

echo
echo "== Cluster anomaly check (non-Running/non-Completed pods) =="
ANOMALIES=$(kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded 2>/dev/null | \
  grep -v "Completed\|NAME" || true)
if [ -n "$ANOMALIES" ]; then
  echo "$ANOMALIES"
else
  echo "(none)"
fi

echo
echo "Health snapshot complete."
