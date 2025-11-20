#!/bin/bash
# Comprehensive Service Test Script
# Purpose: Test all Fluxibri services (OpenWebUI, n8n, ComfyUI, KubeAI models)
# Usage: ./test-all-services.sh

set -euo pipefail

NAMESPACE="kubeai-system"
OUTPUT_FILE="/tmp/fluxibri-service-test-$(date +%Y%m%d-%H%M%S).log"

echo "=== Fluxibri Service Integration Test ===" | tee -a ${OUTPUT_FILE}
echo "Timestamp: $(date -Iseconds)" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

# ============================================================================
# Test 1: Check Pod Status
# ============================================================================
echo "## 1. Pod Status Check" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

PODS=(
  "open-webui-0"
  "n8n"
  "comfyui"
  "model-llava-vision"
  "model-qwen2-5-0-5b-manual"
  "model-qwen2-5-3b-manual"
  "kubeai"
)

for pod_prefix in "${PODS[@]}"; do
  POD=$(kubectl get pods -n ${NAMESPACE} -o name | grep "${pod_prefix}" | head -1 | cut -d/ -f2 2>/dev/null || echo "")
  if [ -n "${POD}" ]; then
    STATUS=$(kubectl get pod ${POD} -n ${NAMESPACE} -o jsonpath='{.status.phase}' 2>/dev/null || echo "Unknown")
    READY=$(kubectl get pod ${POD} -n ${NAMESPACE} -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || echo "Unknown")

    if [ "${STATUS}" == "Running" ] && [ "${READY}" == "True" ]; then
      echo "  ✓ ${pod_prefix}: Running (Ready)" | tee -a ${OUTPUT_FILE}
    else
      echo "  ✗ ${pod_prefix}: ${STATUS} (Ready: ${READY})" | tee -a ${OUTPUT_FILE}
    fi
  else
    echo "  ⚠ ${pod_prefix}: Not found" | tee -a ${OUTPUT_FILE}
  fi
done

echo "" | tee -a ${OUTPUT_FILE}

# ============================================================================
# Test 2: OpenWebUI API
# ============================================================================
echo "## 2. OpenWebUI API Test" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

OPENWEBUI_VERSION=$(kubectl exec -n ${NAMESPACE} open-webui-0 -- curl -s http://localhost:8080/api/version 2>/dev/null | jq -r '.version' 2>/dev/null || echo "Error")

if [ "${OPENWEBUI_VERSION}" != "Error" ] && [ -n "${OPENWEBUI_VERSION}" ]; then
  echo "  ✓ OpenWebUI API responding" | tee -a ${OUTPUT_FILE}
  echo "    Version: ${OPENWEBUI_VERSION}" | tee -a ${OUTPUT_FILE}
else
  echo "  ✗ OpenWebUI API not responding" | tee -a ${OUTPUT_FILE}
fi

echo "  URL: https://openwebui.fluxibri.lan" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

# ============================================================================
# Test 3: n8n Health Check
# ============================================================================
echo "## 3. n8n Health Check" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

N8N_POD=$(kubectl get pods -n ${NAMESPACE} -l app=n8n -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || echo "")

if [ -n "${N8N_POD}" ]; then
  N8N_READY=$(kubectl get pod ${N8N_POD} -n ${NAMESPACE} -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || echo "False")

  if [ "${N8N_READY}" == "True" ]; then
    echo "  ✓ n8n is Running" | tee -a ${OUTPUT_FILE}
    N8N_VERSION=$(kubectl logs -n ${NAMESPACE} ${N8N_POD} --tail=50 2>/dev/null | grep "Version:" | tail -1 | awk '{print $2}' || echo "Unknown")
    echo "    Version: ${N8N_VERSION}" | tee -a ${OUTPUT_FILE}
  else
    echo "  ✗ n8n pod not ready" | tee -a ${OUTPUT_FILE}
  fi
else
  echo "  ✗ n8n pod not found" | tee -a ${OUTPUT_FILE}
fi

echo "  URL: https://n8n.fluxibri.lan" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

# ============================================================================
# Test 4: ComfyUI Status
# ============================================================================
echo "## 4. ComfyUI Status" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

COMFYUI_POD=$(kubectl get pods -n ${NAMESPACE} -l app=comfyui -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || echo "")

if [ -n "${COMFYUI_POD}" ]; then
  COMFYUI_STATUS=$(kubectl get pod ${COMFYUI_POD} -n ${NAMESPACE} -o jsonpath='{.status.phase}' 2>/dev/null || echo "Unknown")

  if [ "${COMFYUI_STATUS}" == "Running" ]; then
    echo "  ✓ ComfyUI is Running" | tee -a ${OUTPUT_FILE}

    # Check available models
    MODEL_COUNT=$(kubectl exec -n ${NAMESPACE} ${COMFYUI_POD} -- ls -1 /workspace/ComfyUI/models/checkpoints 2>/dev/null | wc -l || echo "0")
    echo "    Checkpoint models: ${MODEL_COUNT}" | tee -a ${OUTPUT_FILE}

    if [ "${MODEL_COUNT}" -gt 0 ]; then
      echo "    Available models:" | tee -a ${OUTPUT_FILE}
      kubectl exec -n ${NAMESPACE} ${COMFYUI_POD} -- ls -1 /workspace/ComfyUI/models/checkpoints 2>/dev/null | head -5 | sed 's/^/      - /' | tee -a ${OUTPUT_FILE}
    else
      echo "    ⚠ No models downloaded yet" | tee -a ${OUTPUT_FILE}
    fi
  else
    echo "  ✗ ComfyUI: ${COMFYUI_STATUS}" | tee -a ${OUTPUT_FILE}
  fi
else
  echo "  ✗ ComfyUI pod not found" | tee -a ${OUTPUT_FILE}
fi

echo "  URL: https://comfyui.fluxibri.lan" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

# ============================================================================
# Test 5: LLaVA Vision Model
# ============================================================================
echo "## 5. LLaVA Vision Model Test" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

LLAVA_TAGS=$(kubectl exec -n ${NAMESPACE} open-webui-0 -- curl -s http://model-llava-vision.kubeai-system.svc.cluster.local:8000/api/tags 2>/dev/null | jq -r '.models[0].name' 2>/dev/null || echo "Error")

if [ "${LLAVA_TAGS}" != "Error" ] && [ -n "${LLAVA_TAGS}" ]; then
  echo "  ✓ LLaVA Vision Model responding" | tee -a ${OUTPUT_FILE}
  echo "    Model: ${LLAVA_TAGS}" | tee -a ${OUTPUT_FILE}
  echo "    Capabilities: Vision-Language Understanding, Object Recognition" | tee -a ${OUTPUT_FILE}
else
  echo "  ✗ LLaVA Vision Model not responding" | tee -a ${OUTPUT_FILE}
fi

echo "" | tee -a ${OUTPUT_FILE}

# ============================================================================
# Test 6: KubeAI Model Availability
# ============================================================================
echo "## 6. KubeAI Model Availability" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

MODELS=$(kubectl get models -n ${NAMESPACE} -o jsonpath='{.items[*].metadata.name}' 2>/dev/null || echo "")

if [ -n "${MODELS}" ]; then
  TOTAL=0
  ACTIVE=0
  SCALED_ZERO=0
  UNAVAILABLE=0

  for model in ${MODELS}; do
    TOTAL=$((TOTAL + 1))
    READY=$(kubectl get model ${model} -n ${NAMESPACE} -o jsonpath='{.status.replicas.ready}' 2>/dev/null || echo "0")
    ALL=$(kubectl get model ${model} -n ${NAMESPACE} -o jsonpath='{.status.replicas.all}' 2>/dev/null || echo "0")
    MIN=$(kubectl get model ${model} -n ${NAMESPACE} -o jsonpath='{.spec.minReplicas}' 2>/dev/null || echo "0")

    if [ "${READY}" -gt 0 ]; then
      ACTIVE=$((ACTIVE + 1))
    elif [ "${ALL}" -eq 0 ] && [ "${MIN}" -eq 0 ]; then
      SCALED_ZERO=$((SCALED_ZERO + 1))
    else
      UNAVAILABLE=$((UNAVAILABLE + 1))
    fi
  done

  echo "  Total Models: ${TOTAL}" | tee -a ${OUTPUT_FILE}
  echo "  ✓ Active (Ready): ${ACTIVE}" | tee -a ${OUTPUT_FILE}
  echo "  ⏸ Scaled to Zero: ${SCALED_ZERO}" | tee -a ${OUTPUT_FILE}
  echo "  ✗ Unavailable: ${UNAVAILABLE}" | tee -a ${OUTPUT_FILE}
else
  echo "  ✗ No models found" | tee -a ${OUTPUT_FILE}
fi

echo "" | tee -a ${OUTPUT_FILE}

# ============================================================================
# Test 7: Ingress URLs
# ============================================================================
echo "## 7. Service URLs" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

kubectl get ingress -n ${NAMESPACE} -o jsonpath='{range .items[*]}{"  - https://"}{.spec.rules[0].host}{" ("}{.metadata.name}{")"}{"\n"}{end}' 2>/dev/null | sort | tee -a ${OUTPUT_FILE}

echo "" | tee -a ${OUTPUT_FILE}

# ============================================================================
# Summary
# ============================================================================
echo "## Summary" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}
echo "Test completed at: $(date -Iseconds)" | tee -a ${OUTPUT_FILE}
echo "Full log saved to: ${OUTPUT_FILE}" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}
echo "Next Steps:" | tee -a ${OUTPUT_FILE}
echo "  1. Access OpenWebUI: https://openwebui.fluxibri.lan" | tee -a ${OUTPUT_FILE}
echo "  2. Access n8n: https://n8n.fluxibri.lan" | tee -a ${OUTPUT_FILE}
echo "  3. Access ComfyUI: https://comfyui.fluxibri.lan" | tee -a ${OUTPUT_FILE}
echo "  4. Download ComfyUI models: Use ComfyUI Manager or manual download" | tee -a ${OUTPUT_FILE}
echo "  5. Import n8n workflow: workflows/n8n-kubeai-model-monitor.json" | tee -a ${OUTPUT_FILE}
echo "" | tee -a ${OUTPUT_FILE}

cat ${OUTPUT_FILE}
