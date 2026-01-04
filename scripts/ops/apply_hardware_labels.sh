#!/bin/bash
# Apply hardware-specific labels to all Fluxibri cluster nodes

set -e

echo "=== Applying Hardware Labels to Cluster Nodes ==="

# GPU Node: AMD RX 7900 XTX (192.168.1.16)
kubectl label node codeai-fluxibriserver \
  hardware.fluxibri.io/gpu=amd \
  hardware.fluxibri.io/gpu-model=rx-7900-xtx \
  hardware.fluxibri.io/memory=32GB \
  hardware.fluxibri.io/arch=amd64 \
  network.fluxibri.io/tier=fast \
  node.fluxibri.io/tier=compute-gpu \
  --overwrite 2>/dev/null && echo "✓ codeai-fluxibriserver labeled"

# NVIDIA Jetson (192.168.1.15)
kubectl label node codeaijetson-desktop \
  hardware.fluxibri.io/gpu=nvidia \
  hardware.fluxibri.io/accel=jetson-nano \
  hardware.fluxibri.io/arch=arm64 \
  network.fluxibri.io/tier=standard \
  node.fluxibri.io/tier=compute-edge \
  --overwrite 2>/dev/null && echo "✓ codeaijetson-desktop labeled"

# Control Plane: Raspberry Pi 5 (192.168.1.12)
kubectl label node raspillm8850 \
  hardware.fluxibri.io/arch=arm64 \
  hardware.fluxibri.io/memory=8GB \
  hardware.fluxibri.io/cpu=bcm2712 \
  network.fluxibri.io/tier=fast \
  node.fluxibri.io/tier=services \
  --overwrite 2>/dev/null && echo "✓ raspillm8850 labeled"

# Worker: Raspberry Pi (192.168.1.17)
kubectl label node pi-worker-1 \
  hardware.fluxibri.io/arch=arm64 \
  hardware.fluxibri.io/memory=8GB \
  network.fluxibri.io/tier=standard \
  node.fluxibri.io/tier=compute \
  --overwrite 2>/dev/null && echo "✓ pi-worker-1 labeled"

# Worker: AMD64 (192.168.1.37)
kubectl label node codeai-worker-amd64 \
  hardware.fluxibri.io/arch=amd64 \
  network.fluxibri.io/tier=standard \
  node.fluxibri.io/tier=compute \
  --overwrite 2>/dev/null && echo "✓ codeai-worker-amd64 labeled"

echo ""
echo "=== Hardware Labels Applied ==="
echo ""
echo "View labels:"
echo "  kubectl get nodes --show-labels"
echo ""
echo "Filter by GPU:"
echo "  kubectl get nodes -l hardware.fluxibri.io/gpu=amd"
echo "  kubectl get nodes -l hardware.fluxibri.io/gpu=nvidia"
echo ""
echo "Filter by network tier:"
echo "  kubectl get nodes -l network.fluxibri.io/tier=fast"
