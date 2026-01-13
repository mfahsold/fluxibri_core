#!/usr/bin/env bash
# K3S_GPU_FIX_02: GPU Resource Leak Detection & Auto-Fix
# Purpose: Monitor GPU allocation vs actual usage, auto-restart device plugin on leak
# Related: K3S_ANALYSIS_REMEDIATION_REPORT_2025_11_12.md

set -euo pipefail

NODE="${1:-codeai-fluxibriserver}"
NAMESPACE="${2:-kubeai-system}"
DRY_RUN="${DRY_RUN:-false}"

echo "🔍 GPU Resource Leak Detector"
echo "Node: $NODE"
echo "Namespace: $NAMESPACE"
echo ""

# Get GPU capacity and allocation from node
GPU_CAPACITY=$(kubectl get node "$NODE" -o jsonpath='{.status.capacity.amd\.com/gpu}' 2>/dev/null || echo "0")
GPU_ALLOCATABLE=$(kubectl get node "$NODE" -o jsonpath='{.status.allocatable.amd\.com/gpu}' 2>/dev/null || echo "0")

if [ "$GPU_CAPACITY" = "0" ]; then
    echo "❌ Node $NODE has no AMD GPUs or node not found"
    exit 1
fi

echo "📊 Node GPU Resources:"
echo "  Capacity: $GPU_CAPACITY"
echo "  Allocatable: $GPU_ALLOCATABLE"

# Get allocated GPUs from describe output
ALLOCATED=$(kubectl describe node "$NODE" | grep "amd.com/gpu" | awk '{print $2}' | tail -1 || echo "0")
echo "  Allocated: $ALLOCATED (from describe)"
echo ""

# Count actual GPU pods running or pending on this node
ACTUAL_GPU_PODS=$(kubectl get pods -A -o json | jq -r --arg NODE "$NODE" '
  .items[] | 
  select(.spec.nodeName == $NODE or (.status.phase == "Pending" and .spec.containers[0].resources.limits."amd.com/gpu")) |
  select((.spec.containers[0].resources.limits."amd.com/gpu" // "0") != "0") |
  {namespace: .metadata.namespace, name: .metadata.name, phase: .status.phase, gpu: .spec.containers[0].resources.limits."amd.com/gpu"}
' | jq -s 'length')

echo "📊 Actual GPU Pods:"
echo "  Count: $ACTUAL_GPU_PODS"

if [ "$ACTUAL_GPU_PODS" -gt 0 ]; then
    echo ""
    echo "  Details:"
    kubectl get pods -A -o json | jq -r --arg NODE "$NODE" '
      .items[] | 
      select(.spec.nodeName == $NODE or (.status.phase == "Pending" and .spec.containers[0].resources.limits."amd.com/gpu")) |
      select((.spec.containers[0].resources.limits."amd.com/gpu" // "0") != "0") |
      "    - \(.metadata.namespace)/\(.metadata.name) (\(.status.phase)) - GPU: \(.spec.containers[0].resources.limits."amd.com/gpu")"
    '
fi

echo ""

# Detect leak: allocated > actual pods
if [ "$ALLOCATED" -gt "$ACTUAL_GPU_PODS" ]; then
    LEAKED=$((ALLOCATED - ACTUAL_GPU_PODS))
    echo "🚨 GPU RESOURCE LEAK DETECTED!"
    echo "   Allocated: $ALLOCATED"
    echo "   Actual:    $ACTUAL_GPU_PODS"
    echo "   Leaked:    $LEAKED GPU(s)"
    echo ""
    
    if [ "$DRY_RUN" = "true" ]; then
        echo "🔍 DRY RUN - Would restart device plugin:"
        echo "   kubectl delete pod -n kube-system -l name=amdgpu-dp-ds"
        exit 0
    fi
    
    echo "🔧 Auto-fixing: Restarting AMD GPU device plugin..."
    
    # Find device plugin pod
    PLUGIN_POD=$(kubectl get pods -n kube-system -l name=amdgpu-dp-ds -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || echo "")
    
    if [ -z "$PLUGIN_POD" ]; then
        echo "❌ AMD GPU device plugin pod not found (label: name=amdgpu-dp-ds)"
        exit 1
    fi
    
    echo "   Deleting pod: $PLUGIN_POD"
    kubectl delete pod "$PLUGIN_POD" -n kube-system
    
    echo ""
    echo "⏳ Waiting 15s for new device plugin pod..."
    sleep 15
    
    # Verify new pod is running
    NEW_POD=$(kubectl get pods -n kube-system -l name=amdgpu-dp-ds -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || echo "")
    POD_STATUS=$(kubectl get pod "$NEW_POD" -n kube-system -o jsonpath='{.status.phase}' 2>/dev/null || echo "Unknown")
    
    echo "   New pod: $NEW_POD (status: $POD_STATUS)"
    
    if [ "$POD_STATUS" = "Running" ]; then
        echo ""
        echo "✅ Device plugin restarted successfully!"
        echo ""
        echo "🔍 Re-checking GPU allocation..."
        sleep 5
        
        NEW_ALLOCATED=$(kubectl describe node "$NODE" | grep "amd.com/gpu" | awk '{print $2}' | tail -1 || echo "0")
        echo "   New Allocated: $NEW_ALLOCATED (was: $ALLOCATED)"
        
        if [ "$NEW_ALLOCATED" = "$ACTUAL_GPU_PODS" ]; then
            echo "✅ Leak fixed! Allocation now matches actual usage."
        else
            echo "⚠️  Allocation still mismatched. May need kubelet restart:"
            echo "   sudo systemctl restart k3s-agent"
        fi
    else
        echo "⚠️  New device plugin pod not Running yet. Check status:"
        echo "   kubectl get pods -n kube-system -l name=amdgpu-dp-ds"
    fi
else
    echo "✅ No GPU resource leak detected!"
    echo "   Allocated matches actual usage ($ALLOCATED GPU(s))"
fi

echo ""
echo "📊 Summary:"
echo "  GPU Capacity: $GPU_CAPACITY"
echo "  Allocated:    $ALLOCATED"
echo "  Actual Pods:  $ACTUAL_GPU_PODS"
echo "  Status:       $([ "$ALLOCATED" -eq "$ACTUAL_GPU_PODS" ] && echo '✅ Healthy' || echo '🚨 Leaked')"
