#!/usr/bin/env bash
set -euo pipefail

SEED_FILE=${1:-deploy/k3s/bases/openwebui/openwebui-config-seed.json}
NAMESPACE=${K8S_NS:-kubeai-system}
JOB_MANIFEST=deploy/k3s/bases/openwebui/open-webui-config-seed-job.yaml

if ! command -v kubectl &> /dev/null; then
  echo "kubectl not found. Please install and configure kubectl context for the cluster."
  exit 1
fi

if [ ! -f "$SEED_FILE" ]; then
  echo "Seed file $SEED_FILE not found."
  exit 1
fi

echo "Creating ConfigMap with seed JSON..."
kubectl create configmap -n "$NAMESPACE" openwebui-config-seed --from-file=seed.json=$SEED_FILE --dry-run=client -o yaml | kubectl apply -f -

echo "Creating ConfigMap with seeder script..."
kubectl create configmap -n "$NAMESPACE" openwebui-config-seeder-script --from-file=openwebui_db_seeder.py=scripts/ops/openwebui_db_seeder.py --dry-run=client -o yaml | kubectl apply -f -

echo "Checking KubeAI model catalog for 'raptor-mini' (optional)"
KUBEAI_ENDPOINT=${KUBEAI_ENDPOINT:-http://kubeai.kubeai-system.svc.cluster.local/openai/v1}
kubeai_models=$(kubectl run -n "$NAMESPACE" --rm -i --restart=Never --image=curlimages/curl curlkubeai -- sh -c 'curl -s "'"$KUBEAI_ENDPOINT"'"/models || true' 2>/dev/null || true)
if echo "$kubeai_models" | grep -q "raptor-mini"; then
  echo "KubeAI reports model 'raptor-mini' in its catalog ✅"
else
  echo "Warning: KubeAI does not report 'raptor-mini'. If you want Open WebUI to route requests to raptor-mini, create a Model CR (deploy/k3s/models/raptor-mini.yaml) or ensure your provider exposes the model." >&2
fi

echo "Applying job manifest..."
# Attempt to patch job nodeName dynamically based on PVC node affinity for local-path PVs
pv_name=$(kubectl get pvc -n "$NAMESPACE" open-webui-data -o jsonpath='{.spec.volumeName}' 2>/dev/null || true)
if [ -n "$pv_name" ]; then
  node_name=$(kubectl get pv "$pv_name" -o jsonpath='{.spec.nodeAffinity.required.nodeSelectorTerms[0].matchExpressions[0].values[0]}' 2>/dev/null || true)
fi

if [ -n "$node_name" ]; then
  tmp_manifest=$(mktemp)
  sed "s/nodeName: .*/nodeName: $node_name/" "$JOB_MANIFEST" > "$tmp_manifest"
  echo "Applying patched job manifest with nodeName: $node_name"
  kubectl apply -f "$tmp_manifest"
  rm -f "$tmp_manifest"
else
  echo "No PVC node affinity found for pvc=open-webui-data; applying default job manifest"
  kubectl apply -f "$JOB_MANIFEST"
fi

echo "Waiting for job to complete..."
kubectl wait --for=condition=complete job/openwebui-config-seed -n "$NAMESPACE" --timeout=120s

echo "Job completed. Logs:"
kubectl logs -n "$NAMESPACE" job/openwebui-config-seed

echo "Done. If you need to re-run, update $SEED_FILE and then run this script again."

echo "Verifying Open WebUI model list for 'raptor-mini' (if open-webui service exists)..."
if ! kubectl get svc -n "$NAMESPACE" open-webui >/dev/null 2>&1; then
  echo "Open WebUI service not found in namespace $NAMESPACE - skipping verification."
  exit 0
fi

echo "Querying Open WebUI API via a temporary curl pod..."
models_json=$(kubectl run -n "$NAMESPACE" --rm -i --restart=Never --image=curlimages/curl curltest -- sh -c 'curl -s http://open-webui.kubeai-system.svc.cluster.local:8080/api/models || true' 2>/dev/null || true)
if echo "$models_json" | grep -q "raptor-mini"; then
  echo "Model 'raptor-mini' is present in Open WebUI model list ✅"
else
  echo "Warning: Model 'raptor-mini' not found in Open WebUI model list. If the provider isn't available or the UI hasn't reloaded, try restarting the deployment or check logs." >&2
fi
