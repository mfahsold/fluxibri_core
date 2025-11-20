#!/bin/bash
# ComfyUI Availability Health Check Script
# Purpose: Check if ComfyUI can start and what models are available
# Usage: ./check-comfyui-availability.sh

set -euo pipefail

NAMESPACE="kubeai-system"
COMFYUI_POD=""

echo "=== ComfyUI Availability Report ==="
echo "Timestamp: $(date -Iseconds)"
echo ""

# Check if ComfyUI pod exists
echo "🔍 ComfyUI Pod Status:"
COMFYUI_POD=$(kubectl get pods -n ${NAMESPACE} -l app=comfyui -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || echo "")

if [ -z "${COMFYUI_POD}" ]; then
  echo "  ✗ No ComfyUI pod found"
  echo ""
  echo "  Checking deployment status..."
  kubectl get deployment comfyui -n ${NAMESPACE} -o wide 2>/dev/null || echo "  ✗ ComfyUI deployment not found"
  echo ""
  echo "💡 ComfyUI may not be deployed. Deploy with:"
  echo "   kubectl apply -f deploy/k3s/comfyui-deployment.yaml"
  exit 0
fi

POD_STATUS=$(kubectl get pod ${COMFYUI_POD} -n ${NAMESPACE} -o jsonpath='{.status.phase}' 2>/dev/null || echo "Unknown")
POD_NODE=$(kubectl get pod ${COMFYUI_POD} -n ${NAMESPACE} -o jsonpath='{.spec.nodeName}' 2>/dev/null || echo "Unassigned")
POD_READY=$(kubectl get pod ${COMFYUI_POD} -n ${NAMESPACE} -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || echo "Unknown")

echo "  Pod Name: ${COMFYUI_POD}"
echo "  Status: ${POD_STATUS}"
echo "  Node: ${POD_NODE}"
echo "  Ready: ${POD_READY}"
echo ""

# Check node availability (GPU requirement)
echo "🖥️  GPU Node Status:"
GPU_NODE_STATUS=$(kubectl get node codeai-fluxibriserver -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || echo "NotFound")
GPU_NODE_READY=$(kubectl get node codeai-fluxibriserver -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || echo "NotFound")

if [ "${GPU_NODE_STATUS}" == "True" ]; then
  echo "  ✓ GPU node (codeai-fluxibriserver) is Ready"
  GPU_ALLOCATABLE=$(kubectl get node codeai-fluxibriserver -o jsonpath='{.status.allocatable.amd\.com/gpu}' 2>/dev/null || echo "0")
  echo "  GPU Resources: ${GPU_ALLOCATABLE} allocatable"
elif [ "${GPU_NODE_STATUS}" == "NotFound" ]; then
  echo "  ⚠️  GPU node not found in cluster"
else
  echo "  ✗ GPU node (codeai-fluxibriserver) is NotReady"
  echo "  Reason: Node offline (BIOS update, maintenance, or hardware issue)"
fi
echo ""

# Check if pod is running and accessible
if [ "${POD_STATUS}" == "Running" ] && [ "${POD_READY}" == "True" ]; then
  echo "✅ ComfyUI Status: RUNNING"
  echo ""

  # Check persistent volumes
  echo "💾 Persistent Volume Status:"
  for pvc in comfyui-models comfyui-output comfyui-custom-nodes; do
    PVC_STATUS=$(kubectl get pvc ${pvc} -n ${NAMESPACE} -o jsonpath='{.status.phase}' 2>/dev/null || echo "NotFound")
    PVC_SIZE=$(kubectl get pvc ${pvc} -n ${NAMESPACE} -o jsonpath='{.spec.resources.requests.storage}' 2>/dev/null || echo "N/A")

    if [ "${PVC_STATUS}" == "Bound" ]; then
      echo "  ✓ ${pvc}: Bound (${PVC_SIZE})"
    else
      echo "  ✗ ${pvc}: ${PVC_STATUS}"
    fi
  done
  echo ""

  # Try to list models from ComfyUI
  echo "🎨 Available Stable Diffusion Models:"
  echo "  Checking model folders..."

  # Check models via ComfyUI pod
  MODEL_COUNT=$(kubectl exec -n ${NAMESPACE} ${COMFYUI_POD} -- ls -1 /workspace/ComfyUI/models/checkpoints 2>/dev/null | wc -l || echo "0")

  if [ "${MODEL_COUNT}" -gt 0 ]; then
    echo "  ✓ Found ${MODEL_COUNT} checkpoint models:"
    kubectl exec -n ${NAMESPACE} ${COMFYUI_POD} -- ls -lh /workspace/ComfyUI/models/checkpoints 2>/dev/null | tail -n +2 | awk '{print "    - " $9 " (" $5 ")"}'
  else
    echo "  ⚠️  No checkpoint models found in /workspace/ComfyUI/models/checkpoints"
    echo "  Download models manually or via ComfyUI Manager"
  fi
  echo ""

  # Check LoRA models
  LORA_COUNT=$(kubectl exec -n ${NAMESPACE} ${COMFYUI_POD} -- ls -1 /workspace/ComfyUI/models/loras 2>/dev/null | wc -l || echo "0")
  if [ "${LORA_COUNT}" -gt 0 ]; then
    echo "  ✓ Found ${LORA_COUNT} LoRA models"
  fi

  # Check custom nodes
  CUSTOM_NODE_COUNT=$(kubectl exec -n ${NAMESPACE} ${COMFYUI_POD} -- ls -1 /workspace/ComfyUI/custom_nodes 2>/dev/null | grep -v "__pycache__" | wc -l || echo "0")
  if [ "${CUSTOM_NODE_COUNT}" -gt 0 ]; then
    echo "  ✓ Found ${CUSTOM_NODE_COUNT} custom node packages"
  fi

  echo ""
  echo "🌐 ComfyUI Access:"
  COMFYUI_URL=$(kubectl get ingress comfyui -n ${NAMESPACE} -o jsonpath='{.spec.rules[0].host}' 2>/dev/null || echo "Not configured")
  echo "  URL: https://${COMFYUI_URL}"
  echo "  Port-forward: kubectl port-forward -n ${NAMESPACE} svc/comfyui 8188:8188"
  echo "  Then access: http://localhost:8188"

elif [ "${POD_STATUS}" == "Pending" ]; then
  echo "⏸️  ComfyUI Status: PENDING"
  echo ""
  echo "  Reason: Waiting for GPU node"
  echo ""
  echo "  Pod Events:"
  kubectl describe pod ${COMFYUI_POD} -n ${NAMESPACE} | grep -A 10 "Events:" | tail -n +2
  echo ""
  echo "💡 ComfyUI requires GPU node (codeai-fluxibriserver) with label:"
  echo "   gpu-type: amd-rdna3"
  echo ""
  echo "   When big worker returns online, ComfyUI will start automatically."

else
  echo "⚠️  ComfyUI Status: ${POD_STATUS}"
  echo ""
  echo "  Recent logs:"
  kubectl logs -n ${NAMESPACE} ${COMFYUI_POD} --tail=20 2>/dev/null || echo "  (Logs not available)"
fi

echo ""
echo "📊 Summary:"
if [ "${POD_STATUS}" == "Running" ] && [ "${POD_READY}" == "True" ]; then
  echo "  ✅ ComfyUI is AVAILABLE and ready for image generation"
elif [ "${POD_STATUS}" == "Pending" ] && [ "${GPU_NODE_STATUS}" != "True" ]; then
  echo "  ⏸️  ComfyUI is WAITING for GPU node to come online"
else
  echo "  ✗ ComfyUI is UNAVAILABLE (check logs and node status)"
fi

echo ""
echo "🔧 Troubleshooting Commands:"
echo "  View pod details: kubectl describe pod ${COMFYUI_POD} -n ${NAMESPACE}"
echo "  View logs: kubectl logs -n ${NAMESPACE} ${COMFYUI_POD} -f"
echo "  Check GPU node: kubectl describe node codeai-fluxibriserver"
echo "  Restart ComfyUI: kubectl rollout restart deployment/comfyui -n ${NAMESPACE}"
