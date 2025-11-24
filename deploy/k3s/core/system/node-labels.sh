#!/bin/bash
# Node labeling script for Fluxibri cluster
# This script applies necessary labels for GPU scheduling and workload placement

set -e

echo "========================================="
echo "Fluxibri Cluster - Node Labeling"
echo "========================================="
echo ""

# Check if kubectl is available
if ! command -v kubectl &> /dev/null; then
    echo "ERROR: kubectl not found. Please install kubectl first."
    exit 1
fi

# Check cluster connectivity
if ! kubectl cluster-info &> /dev/null; then
    echo "ERROR: Cannot connect to cluster. Please check your kubeconfig."
    exit 1
fi

echo "Applying node labels..."
echo ""

# AMD GPU Node - codeai-fluxibriserver
echo "1. Labeling AMD GPU node (codeai-fluxibriserver)..."
kubectl label node codeai-fluxibriserver \
  amd.com/gpu=present \
  --overwrite 2>/dev/null || echo "   - Node not found or already labeled"

kubectl label node codeai-fluxibriserver \
  capability=high-perf \
  device=server \
  node.fluxibri.dev/tier=services \
  --overwrite 2>/dev/null || echo "   - Additional labels failed"

echo "   ✓ AMD GPU node labeled"
echo ""

# NVIDIA GPU Node (Jetson) - codeaijetson-desktop
echo "2. Labeling NVIDIA GPU node (codeaijetson-desktop)..."
kubectl label node codeaijetson-desktop \
  accelerator=nvidia \
  --overwrite 2>/dev/null || echo "   - Node not found or already labeled"

echo "   ✓ NVIDIA GPU node labeled"
echo ""

# Optional: Label other nodes with specific capabilities
echo "3. Labeling other nodes (optional)..."

# Raspberry Pi workers
kubectl label node pi-worker-1 \
  node.fluxibri.dev/arch=arm64 \
  node.fluxibri.dev/tier=edge \
  --overwrite 2>/dev/null || echo "   - pi-worker-1 not found"

kubectl label node raspillm8850 \
  node.fluxibri.dev/arch=arm64 \
  node.fluxibri.dev/tier=control-plane \
  --overwrite 2>/dev/null || echo "   - raspillm8850 not found"

echo "   ✓ Other nodes labeled"
echo ""

echo "========================================="
echo "Node labeling completed successfully!"
echo "========================================="
echo ""

# Display labeled nodes
echo "Current GPU nodes:"
echo ""
kubectl get nodes -L amd.com/gpu,accelerator --no-headers | grep -E "present|nvidia" || echo "No GPU nodes found"
echo ""

echo "To verify all labels, run:"
echo "  kubectl get nodes --show-labels"
