#!/bin/bash
# Model Availability Health Check Script
# Purpose: Check which KubeAI models have ready replicas and report status
# Usage: ./check-model-availability.sh

set -euo pipefail

NAMESPACE="kubeai-system"
KUBEAI_ENDPOINT="http://kubeai.kubeai-system.svc.cluster.local/openai/v1"

echo "=== KubeAI Model Availability Report ==="
echo "Timestamp: $(date -Iseconds)"
echo ""

# Get all models from KubeAI API
echo "📋 Models advertised by KubeAI API:"
kubectl exec -n kubeai-system open-webui-0 -- \
  curl -s ${KUBEAI_ENDPOINT}/models 2>/dev/null | \
  grep -o '"id":"[^"]*"' | cut -d'"' -f4 | sort

echo ""
echo "✅ KubeAI Model CRD Status (Scale-from-Zero):"

# Check each Model CRD for ready replicas
total_models=0
available_models=0
scaled_to_zero=0

for model in $(kubectl get models -n ${NAMESPACE} -o jsonpath='{.items[*].metadata.name}'); do
  total_models=$((total_models + 1))
  ready_replicas=$(kubectl get model ${model} -n ${NAMESPACE} -o jsonpath='{.status.replicas.ready}' 2>/dev/null || echo "0")
  all_replicas=$(kubectl get model ${model} -n ${NAMESPACE} -o jsonpath='{.status.replicas.all}' 2>/dev/null || echo "0")
  min_replicas=$(kubectl get model ${model} -n ${NAMESPACE} -o jsonpath='{.spec.minReplicas}' 2>/dev/null || echo "0")

  if [ "${ready_replicas}" -gt 0 ]; then
    echo "  ✓ ${model}: ${ready_replicas}/${all_replicas} ready (ACTIVE)"
    available_models=$((available_models + 1))
  elif [ "${all_replicas}" -eq 0 ] && [ "${min_replicas}" -eq 0 ]; then
    echo "  ⏸ ${model}: 0/0 ready (SCALED TO ZERO - will auto-start on request)"
    scaled_to_zero=$((scaled_to_zero + 1))
  else
    echo "  ✗ ${model}: ${ready_replicas}/${all_replicas} ready (UNAVAILABLE - node offline or error)"
  fi
done

echo ""
echo "📊 Summary:"
echo "  Total Models: ${total_models}"
echo "  Active (Ready): ${available_models}"
echo "  Scaled to Zero: ${scaled_to_zero}"
echo "  Unavailable: $((total_models - available_models - scaled_to_zero))"

echo ""
echo "🔍 Model Pods Status:"
kubectl get pods -n ${NAMESPACE} -l app.kubernetes.io/component=model-pod -o wide 2>/dev/null || \
  kubectl get pods -n ${NAMESPACE} | grep "^model-" || echo "  No model pods found"

echo ""
echo "💡 Understanding Model States:"
echo ""
echo "  ✓ ACTIVE: Model pods are running and ready to serve requests immediately"
echo "  ⏸ SCALED TO ZERO: Model will auto-start on first request (15-60s delay)"
echo "  ✗ UNAVAILABLE: Model cannot start (node offline, resource constraints, or errors)"
echo ""
echo "📝 Testing Cluster Resilience:"
echo "  - Scaled-to-zero models will start when you select them in OpenWebUI"
echo "  - Unavailable models will fail with 'model not found' or timeout errors"
echo "  - Check node status: kubectl get nodes"
echo "  - Monitor scaling: watch kubectl get pods -n kubeai-system | grep model"
