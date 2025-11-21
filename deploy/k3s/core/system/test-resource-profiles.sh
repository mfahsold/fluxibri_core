#!/bin/bash
# Test script for verifying resource profile implementation
# Author: AI Infrastructure Team
# Date: 2025-11-08

set -e

echo "🔍 Resource Profile Implementation Test"
echo "========================================="
echo ""

# Test 1: Verify ConfigMap
echo "✓ Test 1: KubeAI ConfigMap Resource Profiles"
kubectl get configmap kubeai-config -n kubeai-system -o jsonpath='{.data.system\.yaml}' | grep -q "cpu-light:" && echo "  ✅ cpu-light profile exists" || echo "  ❌ cpu-light profile missing"
kubectl get configmap kubeai-config -n kubeai-system -o jsonpath='{.data.system\.yaml}' | grep -q "cpu-medium:" && echo "  ✅ cpu-medium profile exists" || echo "  ❌ cpu-medium profile missing"
kubectl get configmap kubeai-config -n kubeai-system -o jsonpath='{.data.system\.yaml}' | grep -q "cpu-heavy:" && echo "  ✅ cpu-heavy profile exists" || echo "  ❌ cpu-heavy profile missing"
kubectl get configmap kubeai-config -n kubeai-system -o jsonpath='{.data.system\.yaml}' | grep -q "amd-gpu-rx7900:" && echo "  ✅ amd-gpu-rx7900 profile exists" || echo "  ❌ amd-gpu-rx7900 profile missing"
echo ""

# Test 2: Verify Node Labels
echo "✓ Test 2: Node Labels for Workload Routing"
GPU_NODE=$(kubectl get nodes -l gpu-type=amd-rdna3 -o jsonpath='{.items[0].metadata.name}')
CPU_NODES=$(kubectl get nodes -l workload-type=cpu-inference -o jsonpath='{.items[*].metadata.name}')

if [ -n "$GPU_NODE" ]; then
  echo "  ✅ GPU node labeled: $GPU_NODE"
else
  echo "  ❌ No GPU node with label gpu-type=amd-rdna3"
fi

if [ -n "$CPU_NODES" ]; then
  echo "  ✅ CPU nodes labeled: $CPU_NODES"
else
  echo "  ❌ No CPU nodes with label workload-type=cpu-inference"
fi
echo ""

# Test 3: Verify Model Resource Profiles
echo "✓ Test 3: Model Resource Profile Assignments"
kubectl get models -n kubeai-system -o custom-columns=NAME:.metadata.name,PROFILE:.spec.resourceProfile,MIN:.spec.minReplicas | tail -n +2 | while read line; do
  echo "  📦 $line"
done
echo ""

# Test 4: Check Running Pods Resources
echo "✓ Test 4: Running Model Pods Resource Requests"
for model in llama3-2-3b qwen2-5-0-5b-cpu qwen2-5-7b; do
  POD=$(kubectl get pods -n kubeai-system -l model=$model -o jsonpath='{.items[0].metadata.name}' 2>/dev/null)
  if [ -n "$POD" ]; then
    CPU_REQ=$(kubectl get pod $POD -n kubeai-system -o jsonpath='{.spec.containers[0].resources.requests.cpu}')
    MEM_REQ=$(kubectl get pod $POD -n kubeai-system -o jsonpath='{.spec.containers[0].resources.requests.memory}')
    echo "  📊 $model: CPU=$CPU_REQ, Memory=$MEM_REQ"
  else
    echo "  ⏸️  $model: No pod running (minReplicas=0 or scaling down)"
  fi
done
echo ""

# Test 5: ComfyUI Deployment
echo "✓ Test 5: ComfyUI Deployment Status"
COMFYUI_POD=$(kubectl get pods -n kubeai-system -l app=comfyui -o jsonpath='{.items[0].metadata.name}' 2>/dev/null)
if [ -n "$COMFYUI_POD" ]; then
  STATUS=$(kubectl get pod $COMFYUI_POD -n kubeai-system -o jsonpath='{.status.phase}')
  NODE=$(kubectl get pod $COMFYUI_POD -n kubeai-system -o jsonpath='{.spec.nodeName}')
  echo "  🎨 ComfyUI Pod: $COMFYUI_POD"
  echo "  📍 Status: $STATUS"
  echo "  🖥️  Node: $NODE"
  
  if [ "$STATUS" = "Running" ]; then
    GPU_REQ=$(kubectl get pod $COMFYUI_POD -n kubeai-system -o jsonpath='{.spec.containers[0].resources.requests.amd\.com/gpu}')
    echo "  🎮 GPU Requested: $GPU_REQ"
  fi
else
  echo "  ❌ ComfyUI pod not found"
fi
echo ""

# Test 6: CPU Utilization (requires metrics-server)
echo "✓ Test 6: Current CPU Utilization"
if kubectl top nodes &>/dev/null; then
  kubectl top nodes --sort-by=cpu
else
  echo "  ⚠️  metrics-server not installed, skipping CPU utilization check"
fi
echo ""

echo "========================================="
echo "✅ Test suite completed!"
echo ""
echo "Next steps:"
echo "1. Wait for ComfyUI image pull to complete (check: kubectl get pods -n kubeai-system -l app=comfyui)"
echo "2. Test ComfyUI inference: curl https://comfyui.fluxibri.lan/"
echo "3. Monitor model pod CPU usage: kubectl top pods -n kubeai-system --containers"
echo "4. Test load-based autoscaling with burst requests"
