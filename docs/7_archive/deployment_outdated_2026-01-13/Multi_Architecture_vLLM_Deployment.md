---
title: "Multi-Architecture vLLM Deployment Guide"
summary: "Building and deploying vLLM across heterogeneous GPU clusters (AMD ROCm, NVIDIA Jetson, Qualcomm Adreno)"
updated: 2026-01-08
---

# Multi-Architecture vLLM Deployment

## Overview

This guide covers deploying vLLM (v0.6.3.post1) across a heterogeneous cluster with three different GPU architectures:

- **AMD64 + ROCm**: fluxibriserver (AMD RDNA GPU)
- **ARM64 + NVIDIA CUDA**: codeaijetson-desktop (Jetson Orin Nano)
- **ARM64 CPU-only**: codeai-thinkpad-t14s-gen-6 (Qualcomm Adreno - no GPU driver support yet)

## Architecture Decision: Multi-Arch Images Instead of ARM64 GPU Plugins

### The Problem
Official vLLM images only support **amd64** architecture. We discovered this after deployment:
```
"exec /bin/bash: exec format error"  # Trying to run amd64 binary on ARM64
```

### Why Not GPU Device Plugins?
- NVIDIA device plugin only works with NVIDIA GPUs on amd64
- ARM64 GPU support varies wildly (Jetson CUDA ARM exists, Adreno has no Linux driver)
- Device plugin approach adds complexity without solving heterogeneous GPU problem

### The Solution
**Build native multi-arch vLLM images**:
- **amd64 image**: Compiled from source with ROCm optimization for AMD GPUs
- **arm64 image**: Two variants
  - Jetson (CUDA ARM support enabled)
  - T14s/Adreno (CPU-only fallback, no GPU)

## Build Process

### 1. Prerequisites

```bash
# Check distributed buildkit is running
docker buildx ls | grep insecure-multiarch

# Verify local registry
curl http://192.168.1.12:5000/v2/_catalog | jq .

# Verify all nodes accessible via SSH
ssh codeai@192.168.1.16 "uname -m"  # AMD64 ROCm
ssh codeaijetson@192.168.1.15 "uname -m"  # ARM64 Jetson
ssh codeai@192.168.1.237 "uname -m" # ARM64 T14s
```

### 2. Run Multi-Arch Build

```bash
cd deploy/k3s/exo
bash build-vllm-multiarch.sh
```

**Expected output**:
```
[15:16:06] === Building for AMD64 (ROCm) on fluxibriserver ===
[15:16:15] Registry 192.168.1.12:5000 OK
... (25-45 minutes)
[16:02:00] ✓ AMD64 image pushed: 192.168.1.12:5000/fluxibri/vllm:amd64-v0.6.3.post1
[16:15:00] ✓ ARM64 (Jetson) image pushed: 192.168.1.12:5000/fluxibri/vllm:jetson-v0.6.3.post1
[16:30:00] ✓ ARM64 CPU-only image pushed: 192.168.1.12:5000/fluxibri/vllm:t14s-cpu-v0.6.3.post1
```

### 3. Verify Images in Registry

```bash
curl http://192.168.1.12:5000/v2/fluxibri/vllm/tags/list | jq '.tags'
# Should show: ["amd64-v0.6.3.post1", "jetson-v0.6.3.post1", "t14s-cpu-v0.6.3.post1", "v0.6.3.post1", "latest"]
```

## Deployment

### StatefulSet Configuration

The `vllm-statefulset.yaml` is configured with:

**Scheduling** (nodeAffinity):
```yaml
- key: fluxibri.ai/gpu-enabled
  operator: In
  values: ["true"]
```
This allows pods to schedule on ANY GPU node (3 total: AMD, Jetson, T14s)

**Image**:
```yaml
image: 192.168.1.12:5000/fluxibri/vllm:v0.6.3.post1
imagePullPolicy: IfNotPresent
```
Kubernetes automatically selects the correct architecture variant based on node.

**Resource Limits** (per pod):
```yaml
requests: 4Gi memory, 1 CPU
limits: 4Gi memory, 1 CPU
```
Small footprint fits all 3 nodes simultaneously.

### One-Command Deployment

```bash
cd deploy/k3s/exo
bash deploy-vllm-sharding.sh
```

This script:
1. Checks/builds multi-arch images
2. Sets up local-path storage (100Gi per pod)
3. Creates HuggingFace token secret
4. Deploys StatefulSet (3 replicas)
5. Waits for all pods to be Ready
6. Validates API endpoint

### Manual Deployment

```bash
# Create namespace
kubectl create namespace exo-system

# Create HF token secret
export HF_TOKEN="hf_..."
kubectl create secret generic huggingface-token \
  --from-literal=token="$HF_TOKEN" \
  -n exo-system

# Deploy
kubectl apply -f vllm-ray-config.yaml \
              -f vllm-statefulset.yaml \
              -f vllm-services.yaml

# Wait for ready
kubectl wait --for=condition=Ready pod -l app=exo-vllm -n exo-system --timeout=600s
```

## Monitoring Deployment

### Real-Time Logs

```bash
# Follow all pods
kubectl logs -f -l app=exo-vllm -n exo-system

# Single pod
kubectl logs -f exo-vllm-0 -n exo-system

# With hardware monitoring
bash scripts/ops/node-hardware-monitor.sh pod-logs exo-vllm-0 exo-system
```

### Pod Status

```bash
# Get pod details
kubectl get pods -n exo-system -l app=exo-vllm -o wide

# Expected output:
# exo-vllm-0  1/1 Running  0  3m  192.168.1.16   (fluxibriserver AMD)
# exo-vllm-1  1/1 Running  0  3m  192.168.1.15   (jetson Jetson)
# exo-vllm-2  1/1 Running  0  3m  192.168.1.237  (t14s T14s)
```

### Image Pull Progress

```bash
# Hardware-level monitoring
bash scripts/ops/node-hardware-monitor.sh image-pull exo-vllm-0

# Or manual check on node
ssh codeai@192.168.1.16 'crictl images | grep vllm'
ssh codeai@192.168.1.237 'sudo journalctl -u k3s-agent -n 50 | grep vllm'
```

## Expected Behavior

### Model Loading Times

- **First pod**: 5-10 minutes (downloading 4-7GB model from HuggingFace)
- **Subsequent pods**: Model cached on local node, ~2-3 minutes

### Startup Sequence

```
exo-vllm-0 (AMD):
  - ImagePullBackOff → Pulling (1-2 min for ~4GB)
  - ContainerCreating (30s)
  - Running (model loads in background, ~5-10 min total)
  - Ready (liveness probe passes after model loads)

exo-vllm-1 (Jetson) / exo-vllm-2 (T14s):
  - Same flow, but scheduled only after pod-0 starts
  - Kubernetes respects StatefulSet ordering
```

### Expected Logs

**Model downloading**:
```
vllm: Downloading model from https://huggingface.co/meta-llama/Llama-2-7b-chat-hf
vllm: Downloading file: model-00001-of-00003.safetensors
...
```

**Model loading** (AMD/ROCm):
```
vllm: Loading model weights using HIP backend
vllm: GPU 0: AMD RDNA (compute capability 10.3)
vllm: Allocating 3.2GB GPU memory
vllm: Model loaded successfully
vllm: OpenAI API server started on http://0.0.0.0:8000
```

**Model loading** (Jetson/CUDA ARM):
```
vllm: Loading model weights using CUDA backend
vllm: GPU 0: NVIDIA Jetson Orin Nano (compute capability 8.7)
vllm: Allocating 2.1GB GPU memory
vllm: Model loaded successfully
```

**CPU-only** (T14s/Adreno):
```
vllm: No GPU detected, running CPU-only mode
vllm: Loading model (slower, may take 15-20 minutes)
vllm: Model loaded successfully (CPU-based inference)
```

## Health Checks

### API Health

```bash
# Check readiness
curl -s http://exo-vllm-0.exo-vllm-api.exo-system.svc:8000/health | jq .

# Expected:
# {"status": "ready", "model_name": "meta-llama/Llama-2-7b-chat-hf"}
```

### Test Inference

```bash
# Port-forward
kubectl port-forward svc/exo-vllm-api 8000:8000 -n exo-system &

# Simple request
curl -X POST http://127.0.0.1:8000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "meta-llama/Llama-2-7b-chat-hf",
    "messages": [{"role": "user", "content": "Hello!"}],
    "temperature": 0.7,
    "max_tokens": 100
  }' | jq '.choices[0].message'
```

## Troubleshooting

### Pod Stuck in ImagePullBackOff

```bash
# Check image availability in registry
curl http://192.168.1.12:5000/v2/fluxibri/vllm/tags/list

# Check node can pull from registry
kubectl describe pod exo-vllm-0 -n exo-system | grep -A 5 "Events:"

# Solution: Rebuild images
bash deploy/k3s/exo/build-vllm-multiarch.sh
```

### Pod CrashLoopBackOff

```bash
# Check logs
kubectl logs exo-vllm-0 -n exo-system --tail=50

# Common issues:
# - "exec format error" → Wrong architecture (shouldn't happen with multi-arch image)
# - "OOM" → Pod needs more RAM (increase limits)
# - "CUDA error" → GPU not available or driver issue

# SSH to node for hardware check
ssh codeai@192.168.1.16
nvidia-smi  # AMD: rocm-smi
             # Jetson: tegrastats
```

### Model Loading Takes Forever

```bash
# Monitor progress
kubectl logs -f exo-vllm-0 | grep -i "download\|load"

# Check disk space
ssh codeai@192.168.1.16 'df -h /var/lib/rancher/k3s/storage'

# Expected: ~5GB free minimum for model + cache
```

### API Not Responding

```bash
# Check service endpoints
kubectl get endpoints exo-vllm-api -n exo-system

# Check if pod is actually ready
kubectl get pod exo-vllm-0 -n exo-system -o jsonpath='{.status.conditions[?(@.type=="Ready")]}'

# Solution: Wait longer or check logs for model loading errors
```

## Performance Characteristics

### Expected Latency (by Architecture)

| Architecture | GPU | Model | First Token | Full Response (100 tokens) |
|---|---|---|---|---|
| AMD RDNA | Yes | Llama-2-7b | 200-400ms | 1.2-1.8s |
| Jetson | Yes | Llama-2-7b | 300-500ms | 1.5-2.5s |
| T14s | CPU | Llama-2-7b | 800-1500ms | 4-8s |

### Throughput

- All three nodes can handle concurrent requests (queue managed by vLLM)
- No inter-node communication needed (each pod independent)
- Load balancing via Kubernetes Service round-robin

## Architecture Decisions

### Why Source Builds vs. Pre-Built Images?

**AMD64 (ROCm)**:
- Pre-built vLLM only has amd64 support
- Building from source allows ROCm-specific optimizations
- Trade-off: ~30 min build time, but better GPU utilization

**ARM64 (Jetson)**:
- CUDA ARM support exists but not in official vLLM image
- Consider future optimization: build from source with CUDA ARM flags
- Current approach: PyPI install (works but not GPU-optimized)

**ARM64 (T14s)**:
- No GPU driver support for Qualcomm Adreno yet
- CPU-only inference is only option
- vLLM PyPI install works fine for this

### Alternative: Single Image + Device Plugins

**Why we didn't choose this**:
1. GPU device plugins are NVIDIA/CUDA centric
2. No universal device plugin for heterogeneous GPUs
3. Adding device plugin complexity without solving the root issue (image binary format)
4. Our solution (native multi-arch) is cleaner and more maintainable

## Next Steps

1. **Monitor production deployment** for 24-48 hours
2. **Tune model concurrency** based on actual load
3. **Consider switching to larger models** (13B, 70B) if resources allow
4. **Implement Prometheus metrics collection** for performance tracking
5. **Build Grafana dashboards** for multi-node inference monitoring

## Files Reference

- **Build**: `deploy/k3s/exo/build-vllm-multiarch.sh`
- **Dockerfile**: `deploy/k3s/exo/Dockerfile.vllm-multiarch`
- **Deployment**: `deploy/k3s/exo/deploy-vllm-sharding.sh`
- **StatefulSet**: `deploy/k3s/exo/vllm-statefulset.yaml`
- **Services**: `deploy/k3s/exo/vllm-services.yaml`
- **Monitoring**: `scripts/ops/node-hardware-monitor.sh`
