#!/usr/bin/env bash
# K3S_GPU_FIX_01: Cleanup orphaned KubeAI deployments
# Purpose: Delete deployments without corresponding Model CRDs
# Related: K3S_ANALYSIS_REMEDIATION_REPORT_2025_11_12.md

set -euo pipefail

NAMESPACE="${1:-kubeai-system}"

echo "🔍 Scanning for orphaned KubeAI deployments in namespace: $NAMESPACE"
echo ""

# Get all Model names
MODELS=$(kubectl get models -n "$NAMESPACE" -o jsonpath='{.items[*].metadata.name}' 2>/dev/null || echo "")

if [ -z "$MODELS" ]; then
    echo "⚠️  No Models found in namespace $NAMESPACE"
    exit 0
fi

echo "✅ Found Models: $MODELS"
echo ""

# Get all deployments starting with "model-"
DEPLOYMENTS=$(kubectl get deployments -n "$NAMESPACE" -o jsonpath='{.items[*].metadata.name}' 2>/dev/null | tr ' ' '\n' | grep '^model-' || echo "")

if [ -z "$DEPLOYMENTS" ]; then
    echo "✅ No model deployments found - nothing to clean up"
    exit 0
fi

echo "🔍 Checking deployments:"
echo "$DEPLOYMENTS"
echo ""

ORPHANS=()

# Check each deployment against Models
while IFS= read -r deployment; do
    # Extract model name from deployment (remove "model-" prefix and hash suffix)
    # Example: model-qwen-14b-gpu-598b996f58 -> qwen-14b-gpu
    model_name=$(echo "$deployment" | sed 's/^model-//' | sed 's/-[a-z0-9]\{10\}$//')
    
    # Check if Model exists
    if echo "$MODELS" | grep -qw "$model_name"; then
        echo "✅ $deployment -> Model exists ($model_name)"
    else
        echo "❌ $deployment -> ORPHANED (no Model: $model_name)"
        ORPHANS+=("$deployment")
    fi
done <<< "$DEPLOYMENTS"

echo ""

if [ ${#ORPHANS[@]} -eq 0 ]; then
    echo "✅ No orphaned deployments found!"
    exit 0
fi

echo "🗑️  Found ${#ORPHANS[@]} orphaned deployment(s):"
printf '%s\n' "${ORPHANS[@]}"
echo ""

read -p "Delete these orphaned deployments? [y/N] " -n 1 -r
echo
if [[ ! $REPLY =~ ^[Yy]$ ]]; then
    echo "Cancelled."
    exit 0
fi

echo ""
echo "🗑️  Deleting orphaned deployments..."
for deployment in "${ORPHANS[@]}"; do
    echo "  Deleting: $deployment"
    kubectl delete deployment "$deployment" -n "$NAMESPACE" --wait=false
done

echo ""
echo "✅ Cleanup complete!"
echo ""
echo "Waiting 10s for pods to terminate..."
sleep 10

echo ""
echo "📊 Current GPU pod status:"
kubectl get pods -n "$NAMESPACE" -o wide | grep -E "(gpu|GPU)" || echo "No GPU pods running"
