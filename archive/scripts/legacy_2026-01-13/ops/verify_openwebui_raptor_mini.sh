#!/usr/bin/env bash
set -euo pipefail

NAMESPACE=${K8S_NS:-kubeai-system}

if ! command -v kubectl >/dev/null 2>&1; then
  echo "kubectl not found. Please install and configure kubectl context for the cluster."
  exit 1
fi

if ! kubectl get svc -n "$NAMESPACE" open-webui >/dev/null 2>&1; then
  echo "Open WebUI service not found in namespace $NAMESPACE - ensure open-webui is installed"
  exit 1
fi

# Query the Open WebUI service via a temporary curl pod
models_json=$(kubectl run -n "$NAMESPACE" --rm -i --restart=Never --image=curlimages/curl curltest -- sh -c 'curl -s http://open-webui.kubeai-system.svc.cluster.local:8080/api/models || true' 2>/dev/null || true)

if echo "$models_json" | grep -q "raptor-mini"; then
  echo "Model 'raptor-mini' is present in Open WebUI model list ✅"
  exit 0
else
  echo "Model 'raptor-mini' not found in Open WebUI model list."
  echo "If the provider isn't available or UI hasn't reloaded, try restarting open-webui deployment or verify KubeAI provider"
  exit 2
fi
