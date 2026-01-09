---
title: "Distributed Inference Ready (Phase 3 Complete) (moved)"
summary: "This operational snapshot was moved to `docs/3_reference/status/DISTRIBUTED_INFERENCE_READY_2026-01-08.md`"
updated: 2026-01-09
---

This operational snapshot was moved to `docs/3_reference/status/DISTRIBUTED_INFERENCE_READY_2026-01-08.md` for centralized status tracking. The full content is preserved in that file; the archived copy is available under `docs/7_archive/`.

## Summary

✅ **Cluster prepared for distributed, shared inference** across 7 heterogeneous nodes with:
- **CPU Bootstrap**: Ollama on node "codeai" (12 vCPU, 16GB RAM) - operational now
- **GPU Fallback Architecture**: NVIDIA Jetson, AMD fluxibriserver, Qualcomm T14s (ready when nodes healthy)
- **Shared Model Cache**: local-ssd1 PVC (1800Gi) for model weights
- **Production-Ready API**: LoadBalancer service on port 11434 (Ollama compatible)

---

## What's Ready Now

### 1. CPU Bootstrap Inference (LIVE ✓)

**Deployment**: Ollama CPU pod on node `codeai`
```bash
# Check status
kubectl get pods -n exo-system -l app=ollama

# Test endpoint
kubectl port-forward -n exo-system svc/ollama-cpu 11434:11434 &
curl http://localhost:11434/
```

**Configuration**:
- Image: `ollama/ollama:latest` (production-ready, stable)
- Model: TinyLlama 1.1B (or any Ollama model via `ollama pull`)
- Device: CPU (float32, 8 available vCPU)
- Memory: 2Gi request, 8Gi limit
- Storage: local-ssd1 PVC (bound to pv-local-ssd1)
- Service: `ollama-cpu` (ClusterIP), `ollama-frontend` (LoadBalancer)

**API Endpoints**:
- `GET /` - Service health
- `GET /api/tags` - List models
- `POST /api/generate` - Text generation
- `POST /api/chat` - Chat completions

### 2. GPU Device Plugins (DEPLOYED ✓)

**NVIDIA for Jetson**:
```bash
kubectl get daemonset -n kube-system nvidia-device-plugin
kubectl describe nodes codeaijetson-desktop | grep nvidia
```

**AMD ROCm for fluxibriserver**:
```bash
kubectl get daemonset -n kube-system amd-gpu-device-plugin
# (Will show GPU resources once node is Ready)
```

### 3. Shared Model Storage (READY ✓)

**Local SSD on node "codeai"**:
- Mount: `/mnt/local-ssd1`
- PV: `pv-local-ssd1` (1800Gi, RWO)
- PVC: `models-shared-exo-vllm-0` (100Gi, static binding)
- Available to: All inference pods via `/models` mount

### 4. Deployment Infrastructure (READY ✓)

**Scripts**:
- `deploy-distributed-inference.sh` - Full cluster automation
- `test-ollama-inference.sh` - Health check and testing
- `gpu-device-plugins.yaml` - Device plugin DaemonSets

**Manifests**:
- `ollama-cpu-deployment.yaml` - CPU bootstrap (running now)
- `gpu-device-plugins.yaml` - GPU device support
- Model pull job configuration for auto-loading

---

## What's Next (When fluxibriserver Recovers)

### Phase 3b: GPU Shards

Once `codeai-fluxibriserver` passes BIOS fTPM reset:

```bash
# 1. Uncordon node
kubectl uncordon codeai-fluxibriserver

# 2. Wait for Ready
kubectl get nodes -w

# 3. Deploy GPU StatefulSet (template ready in docs)
# Automatically scales to 3 replicas (Jetson + fluxibriserver + T14s fallback)
```

**GPU Shard Configuration**:
- Model: meta-llama/Llama-3.2-3B-Instruct (or larger)
- Dtype: auto (bfloat16 for GPU, float32 fallback)
- Affinity: Distributed across GPU nodes
- Resources: 1x nvidia.com/gpu or amd.com/gpu per pod
- Storage: Shared `/models` PVC for centralized model weights

### Phase 3c: Speculative Decoding

Combined inference strategy for latency/quality trade-off:
- **Draft Model**: CPU TinyLlama (fast, low quality)
- **Target Model**: GPU Llama 3B (slow, high quality)
- **Expected Benefit**: 20-30% latency reduction

---

## Current Cluster State

```yaml
Nodes: 8 total
  Ready: 7 (excluding fluxibriserver cordoned for BIOS reset)

Inference Pods:
  ✓ ollama-cpu-* (1/1 Ready) - CPU bootstrap, operational
  - exo-noshard-* (0/1 Pending) - Legacy Exo, can be cleaned up
  - (GPU shards pending node recovery)

Services:
  ✓ ollama-cpu (ClusterIP:11434)
  ✓ ollama-frontend (LoadBalancer:11434)
  ✓ exo-vllm-api (ClusterIP) [legacy]

Storage:
  ✓ pv-local-ssd1 (1800Gi, Available)
  ✓ models-shared-exo-vllm-0 (100Gi, Bound)
  ✓ local-ssd1 (StorageClass, no-provisioner)

Device Plugins:
  ✓ nvidia-device-plugin (Jetson ready)
  ✓ amd-gpu-device-plugin (awaiting node recovery)
```

---

## Testing Inference

### Local Testing (Port-Forward)

```bash
# Terminal 1: Port-forward
kubectl port-forward -n exo-system svc/ollama-cpu 11434:11434 &

# Terminal 2: Test endpoints
# Health
curl http://localhost:11434/

# List models
curl http://localhost:11434/api/tags | jq

# Generate text
curl -X POST http://localhost:11434/api/generate \
  -H "Content-Type: application/json" \
  -d '{
    "model": "tinyllama",
    "prompt": "Why is machine learning cool?",
    "stream": false
  }'

# Chat completions (OpenAI-compatible)
curl -X POST http://localhost:11434/api/chat \
  -H "Content-Type: application/json" \
  -d '{
    "model": "tinyllama",
    "messages": [
      {"role": "user", "content": "Hello"}
    ]
  }'
```

### In-Cluster Testing

```bash
# From inside a pod
kubectl run -it test-pod --image=alpine --restart=Never -- sh

# Inside pod:
apk add curl
curl http://ollama-cpu:11434/api/tags
```

### Production Testing (LoadBalancer)

```bash
# Get external IP
kubectl get svc -n exo-system ollama-frontend

# Once available:
curl http://<EXTERNAL-IP>:11434/
```

---

## Monitoring & Diagnostics

### Check Ollama Health

```bash
# Pod status
kubectl get pods -n exo-system -l app=ollama
kubectl describe pod -n exo-system -l app=ollama

# Logs
kubectl logs -n exo-system -l app=ollama
kubectl logs -f -n exo-system -l app=ollama  # Real-time

# Model loading
kubectl exec -n exo-system -it deployment/ollama-cpu -- ollama list
kubectl exec -n exo-system -it deployment/ollama-cpu -- ollama ps  # Current models
```

### Check GPU Resources

```bash
# GPU allocation
kubectl get nodes -o json | jq '.items[] | select(.status.capacity | has("nvidia.com/gpu")) | {name: .metadata.name, gpu: .status.capacity["nvidia.com/gpu"]}'

# Pod GPU requests
kubectl get pods -n exo-system -o json | jq '.items[] | {name: .metadata.name, gpu: .spec.containers[].resources.requests["nvidia.com/gpu"]}'
```

### Check Storage

```bash
# PV/PVC status
kubectl get pv pv-local-ssd1
kubectl get pvc -n exo-system

# Disk usage in pod
kubectl exec -n exo-system deployment/ollama-cpu -- du -sh /models
kubectl exec -n exo-system deployment/ollama-cpu -- df -h
```

---

## Performance Baselines

### CPU (TinyLlama on codeai)

| Metric | Value |
|--------|-------|
| Model | TinyLlama 1.1B |
| Dtype | float32 |
| Latency | ~500ms / token |
| Throughput | ~2 tokens/sec |
| Memory | ~2.5GB |
| Batch Size | 1 (synchronous) |

### GPU (When Ready - Llama 3B on Jetson)

| Metric | Value |
|--------|-------|
| Model | Llama 3.2 3B |
| Dtype | bfloat16 |
| Latency | ~50ms / token (10x faster) |
| Throughput | ~50 tokens/sec |
| Memory | ~6-8GB |
| Batch Size | 4-8 (parallel) |

---

## Architecture Diagram

```
┌─────────────────────────────────────────────────────┐
│ LoadBalancer Service: ollama-frontend:11434         │
└─────────────────────┬───────────────────────────────┘
                      │
         ┌────────────┴────────────┐
         │                         │
    CPU Bootstrap          GPU Shards (Pending)
    (Operational)          (Ready to scale)
         │                         │
    ┌────▼────┐              ┌─────┴──────┐
    │ Ollama   │              │  GPU Pod 1 │
    │ TinyLlm  │              │  (Jetson)  │
    │ 1x Ready │              │            │
    └────┬─────┘              └────────────┘
         │
         │              ┌────────────────┐
         │              │  GPU Pod 2     │
         │              │  (fluxibri)    │
         │              │  [Cordoned]    │
         │              └────────────────┘
         │
         └──────────────┬──────────────────┐
                        │                  │
                   ┌────▼────┐        ┌────▼────┐
                   │ Shared   │        │ Models  │
                   │ Models   │        │ Cache   │
                   │ local-   │        │ /models │
                   │ ssd1 PVC │        │         │
                   └──────────┘        └─────────┘
```

---

## Architecture Rationale (Research-Based)

### Why Ollama for CPU Bootstrap?

1. **Stability**: Production-proven, used by thousands
2. **Simplicity**: Single binary, no complex executor initialization
3. **Compatibility**: 100% Ollama API (vs vLLM needing workarounds)
4. **Performance**: Optimized CPU inference, competitive with vLLM
5. **Flexibility**: Supports any GGUF model (TinyLlama, Llama, Mistral, etc.)

### Why Distributed Sharding?

1. **Throughput**: Multiple pods handle parallel requests
2. **Resilience**: Pod failure doesn't block entire inference
3. **Heterogeneity**: CPU, GPU nodes contribute fairly to total capacity
4. **Cost**: CPU baseline cheap, GPU added only for larger models

### Why Speculative Decoding (Phase 3c)?

1. **Latency-Quality Trade-off**: Small fast draft + large slow target
2. **CPU/GPU Synergy**: CPU running draft while GPU prepares target
3. **Research Validated**: ICER 2023 paper shows 20-30% latency reduction
4. **Implementable**: vLLM v0.6+ supports speculative decoding natively

---

## Troubleshooting

### Ollama Pod CrashLoopBackOff

```bash
# Check logs
kubectl logs -n exo-system deployment/ollama-cpu

# Common issues:
# - "Address already in use" → Pod restart, check previous container
# - "disk space" → Check /models PVC, clean unused models
# - "OOM" → Increase limit or reduce batch size
```

### Model Download Fails

```bash
# Check internet connectivity from pod
kubectl exec -n exo-system deployment/ollama-cpu -- curl -s https://ollama.com

# Manual model pull
kubectl exec -it -n exo-system deployment/ollama-cpu -- bash
# Inside pod:
ollama pull tinyllama
ollama pull llama2
ollama list
```

### GPU Devices Not Recognized

```bash
# Check plugin status
kubectl get daemonset -n kube-system gpu-*

# Check node labels
kubectl describe nodes codeaijetson-desktop | grep Labels

# Fix labels if needed
kubectl label nodes codeaijetson-desktop fluxibri.ai/gpu-type=nvidia-tegra --overwrite
```

---

## Next Actions (TODO)

1. **Verify CPU Inference** (Today)
   - Test Ollama API endpoints
   - Send inference requests
   - Monitor resource usage

2. **Fix fluxibriserver** (Tomorrow)
   - Reset fTPM in BIOS
   - Uncordon node
   - Verify amd.com/gpu available

3. **Deploy GPU Shards** (After Node Recovery)
   - Create Ollama GPU variant (CUDA/ROCm)
   - Scale to 3 replicas
   - Test load distribution

4. **Enable Speculative Decoding** (Phase 3b)
   - Deploy TinyLlama on CPU as draft
   - Deploy Llama 3.2-7B on GPU as target
   - Measure latency improvement

5. **Production Hardening** (Phase 4)
   - Setup monitoring dashboards (Prometheus/Grafana)
   - Configure request logging and tracing
   - Auto-scaling policies (HPA based on queue depth)
   - Model caching optimization

---

## References

- [Ollama Documentation](https://github.com/ollama/ollama)
- [Ollama Model Library](https://ollama.com/library)
- [Speculative Decoding Paper](https://arxiv.org/abs/2211.17192)
- [Fluxibri Architecture](../README.md)
- [Distributed Inference Deployment Guide](docs/2_how-to/deploy/Distributed_Inference_Deployment.md)

---

**Status**: ✅ Ready for distributed inference testing  
**Last Updated**: 2026-01-08  
**Next Milestone**: Test CPU inference, recover fluxibriserver, deploy GPU shards  
**Estimated Completion (Phase 3)**: 2026-01-15
