---
title: "LLM Inference Stack Guide"
summary: "Unified guide for vLLM/Exo distributed inference - choose the right solution for your workload"
updated: 2026-01-08
---

# LLM Inference Stack Guide

**Choose the right inference engine for your Fluxibri cluster.**

---

## 🎯 Quick Decision Matrix

| Use Case | Recommended Engine | Why |
| -------- | ------------------ | --- |
| **Production inference** (70B+ models, high throughput) | vLLM + Ray | Proven, 4-6x faster, Ray orchestration |
| **Multi-GPU sharding** (Llama-2-70b, DeepSeek-R1) | vLLM + Ray | Tensor/pipeline parallelism (TP=4, PP=6) |
| **Experimental P2P** (research, learning) | Exo standalone | P2P discovery, Tinygrad backend |
| **CPU-only inference** (small models, ARM64) | Exo standalone | Works without GPU |
| **Hybrid GPU types** (AMD + NVIDIA + Qualcomm) | vLLM + Ray | Heterogeneous hardware support |

---

## 📚 Inference Engines Comparison

### vLLM + Ray (Production Grade)

**Status:** ✅ **READY FOR DEPLOYMENT** (Phase 2b redesigned)

**Strengths:**
- Production-ready (widely adopted, battle-tested)
- High performance (4-6x throughput vs. Exo)
- Ray orchestration (automatic sharding, fault tolerance)
- Heterogeneous GPU support (AMD ROCm, NVIDIA CUDA, CPU fallback)
- Rich configuration (TP, PP, max_model_len, KV cache)

**Deployment:**
- **Quick Start:** [Phase_2b_vLLM_Sharding_Ready.md](../2_how-to/exo/Phase_2b_vLLM_Sharding_Ready.md)
- **Full Guide:** [vLLM_Distributed_Sharding_Deployment.md](../2_how-to/exo/vLLM_Distributed_Sharding_Deployment.md)
- **Architecture:** StatefulSet (6 replicas) + NFS PVC (RWX) + Ray cluster

**Commands:**
```bash
# Deploy NFS provisioner + vLLM stack
bash deploy/k3s/exo/nfs-provisioner-setup.sh
kubectl apply -f deploy/k3s/exo/vllm-ray-config.yaml
kubectl apply -f deploy/k3s/exo/vllm-statefulset.yaml
kubectl apply -f deploy/k3s/exo/vllm-services.yaml

# Verify deployment
kubectl get pods -n exo-system -l app=exo-vllm
curl http://exo-vllm-frontend.exo-system.svc:8000/health
```

**Performance Metrics:**
- **Throughput:** 80-120 tokens/sec (vs. 20-30 for Exo)
- **Latency:** 50-100ms first token
- **Scalability:** Linear with GPU count (TP=4 → 4x throughput)

---

### Exo Standalone (Experimental)

**Status:** ✅ **DEPLOYED** (Phase 2a complete)

**Strengths:**
- P2P discovery (auto-detect cluster nodes via UDP)
- Tinygrad backend (universal, no GPU vendor lock-in)
- Works on ARM64 + x86_64 + CPU-only
- Small footprint (single pod, 73 models cached)

**Deployment:**
- **Quick Start:** [Exo_Quick_Reference.md](../2_how-to/deploy/Exo_Quick_Reference.md)
- **Full Guide:** [Exo_Deployment_Guide.md](../2_how-to/deploy/Exo_Deployment_Guide.md)
- **Architecture:** Single pod (exo-noshard) or DaemonSet (P2P mode)

**Commands:**
```bash
# Deploy standalone (recommended for testing)
kubectl apply -f deploy/k3s/exo/exo-noshard.yaml

# Verify deployment
kubectl get pods -n exo-system -l app=exo-noshard
curl http://exo-api.exo-system.svc:8000/v1/models
```

**Performance Metrics:**
- **Throughput:** 20-30 tokens/sec (single GPU)
- **Latency:** 200-500ms first token
- **Scalability:** Experimental (P2P sharding not production-ready)

---

## 🗂️ Architecture Comparison

### vLLM + Ray Architecture

```
┌─────────────────────────────────────────┐
│ Client → exo-vllm-frontend Service       │
│          (LoadBalancer, 8000)            │
└───────────┬─────────────────────────────┘
            │
            ▼
┌───────────────────────────────────────────┐
│ Ray Cluster (6-node StatefulSet)          │
│  ┌─────────────────────────────────────┐  │
│  │ exo-vllm-0: Head Node               │  │
│  │  - Ray Dashboard (8265)             │  │
│  │  - Model Loading (Llama-2-70b)      │  │
│  │  - TP Shard 0/4                     │  │
│  └─────────────────────────────────────┘  │
│  ┌─────────────────────────────────────┐  │
│  │ exo-vllm-{1-5}: Worker Nodes        │  │
│  │  - TP Shards 1-3/4, PP Layers 1-5   │  │
│  │  - NCCL communication mesh           │  │
│  └─────────────────────────────────────┘  │
└───────────────────────────────────────────┘
            │
            ▼
┌───────────────────────────────────────────┐
│ NFS PVC (RWX, 500Gi)                      │
│  /models - Shared model weights cache     │
└───────────────────────────────────────────┘
```

**Key components:**
- **Ray Head:** Orchestration, scheduling, model loading
- **Ray Workers:** Inference execution (TP/PP sharding)
- **NCCL:** GPU-GPU communication (high bandwidth)
- **NFS:** Shared model cache (no duplication)

---

### Exo Standalone Architecture

```
┌─────────────────────────────────────────┐
│ Client → exo-api Service (8000)          │
└───────────┬─────────────────────────────┘
            │
            ▼
┌───────────────────────────────────────────┐
│ exo-noshard Pod (Deployment)              │
│  - Tinygrad inference engine              │
│  - 73 models cached (Llama, DeepSeek)     │
│  - Single GPU allocation                  │
└───────────┬─────────────────────────────┘
            │
            ▼
┌───────────────────────────────────────────┐
│ NFS PVC (RWX, 500Gi)                      │
│  /models - Model weights + cache          │
└───────────────────────────────────────────┘
```

**Key components:**
- **Exo Pod:** Standalone inference (no orchestration)
- **Tinygrad:** Universal backend (CPU/GPU/TPU)
- **NFS:** Model cache (persistent across restarts)

---

## 🚀 Deployment Paths

### Path A: Production Inference (Recommended)

**Use vLLM + Ray for high-performance inference.**

1. **Prerequisites:**
   - GPU nodes with CUDA/ROCm drivers
   - NFS provisioner installed (or local-path for testing)
   - 500GB+ free space for model cache

2. **Deploy:**
   ```bash
   # Full deployment
   bash deploy/k3s/exo/deploy-vllm-sharding.sh
   
   # Manual steps (if preferred)
   bash deploy/k3s/exo/nfs-provisioner-setup.sh
   kubectl apply -f deploy/k3s/exo/vllm-ray-config.yaml
   kubectl apply -f deploy/k3s/exo/vllm-statefulset.yaml
   kubectl apply -f deploy/k3s/exo/vllm-services.yaml
   ```

3. **Verify:**
   ```bash
   kubectl get pods -n exo-system -l app=exo-vllm
   curl http://exo-vllm-frontend.exo-system.svc:8000/health
   ```

4. **Scale (if needed):**
   ```bash
   # Add more replicas
   kubectl scale statefulset exo-vllm -n exo-system --replicas=10
   ```

**Timeline:** 30-60 minutes (NFS setup + model download)

---

### Path B: Experimental Testing

**Use Exo standalone for quick tests or CPU-only environments.**

1. **Prerequisites:**
   - ARM64 or x86_64 nodes (GPU optional)
   - NFS PVC (or local-path)

2. **Deploy:**
   ```bash
   kubectl apply -f deploy/k3s/exo/exo-noshard.yaml
   ```

3. **Verify:**
   ```bash
   kubectl get pods -n exo-system -l app=exo-noshard
   curl http://exo-api.exo-system.svc:8000/v1/models
   ```

**Timeline:** 5-10 minutes (model download on first request)

---

## 📋 Configuration Reference

### vLLM Configuration

**Key environment variables (vllm-statefulset.yaml):**
- `VLLM_TENSOR_PARALLEL_SIZE=4` - GPU count for tensor parallelism
- `VLLM_PIPELINE_PARALLEL_SIZE=6` - Stages for pipeline parallelism
- `VLLM_MAX_MODEL_LEN=4096` - Maximum sequence length
- `VLLM_GPU_MEMORY_UTILIZATION=0.9` - GPU memory usage (0-1)
- `RAY_ADDRESS=auto` - Ray cluster auto-discovery

**Model configuration:**
```bash
# Edit vllm-ray-config.yaml
spec:
  data:
    model_config.yaml: |
      model: "meta-llama/Llama-2-70b-chat-hf"
      tokenizer: "meta-llama/Llama-2-70b-chat-hf"
      max_model_len: 4096
      tensor_parallel_size: 4
```

---

### Exo Configuration

**Key environment variables (exo-noshard.yaml):**
- `EXO_HOME=/models/exo` - Exo cache directory
- `HF_HOME=/models/huggingface` - Hugging Face cache
- `TMPDIR=/models/exo/tmp` - Temporary files
- `INFERENCE_ENGINE=tinygrad` - Backend engine

**Command-line arguments:**
```bash
# In exo.yaml
args:
  - --chatgpt-api-port=8000
  - --inference-engine=tinygrad
  - --discovery-module=udp
  - --discovery-port=5678
```

---

## 🆘 Troubleshooting

### vLLM Common Issues

| Problem | Solution |
| ------- | -------- |
| Pods stuck in Init | Check NFS PVC bound: `kubectl get pvc -n exo-system` |
| NCCL timeout | Enable slow communication: `VLLM_ALLOW_SLOW_COMMUNICATION=true` |
| Out of memory | Reduce `VLLM_MAX_MODEL_LEN` or `VLLM_GPU_MEMORY_UTILIZATION` |
| Model not loading | Check Ray dashboard: `kubectl port-forward exo-vllm-0 8265:8265` |

**Detailed troubleshooting:** [vLLM_Distributed_Sharding_Deployment.md#troubleshooting](../2_how-to/exo/vLLM_Distributed_Sharding_Deployment.md#-troubleshooting)

---

### Exo Common Issues

| Problem | Solution |
| ------- | -------- |
| P2P discovery fails | Use standalone mode (exo-noshard.yaml) |
| Model download slow | Pre-download to NFS: `kubectl exec -it exo-noshard -- exo download <model>` |
| Tinygrad crash | Check GPU drivers: `kubectl exec exo-noshard -- nvidia-smi` |

**Detailed troubleshooting:** [Exo_Deployment_Guide.md#troubleshooting](../2_how-to/deploy/Exo_Deployment_Guide.md)

---

## 🔗 Quick Links

### vLLM Resources
- [vLLM GitHub](https://github.com/vllm-project/vllm)
- [Ray Documentation](https://docs.ray.io/en/latest/)
- [vLLM Official Docs](https://docs.vllm.ai/)

### Exo Resources
- [Exo GitHub](https://github.com/exo-explore/exo)
- [Tinygrad Docs](https://github.com/tinygrad/tinygrad)
- [Exo Discord](https://discord.gg/exo-community)

### Fluxibri Guides
- [Operations Index](../2_how-to/ops/README.md)
- [Documentation Hub](../README.md)
- [Developer Quick Reference](../2_how-to/dev/DX_Quick_Reference.md)

---

**Last updated:** 2026-01-08  
**Unified inference guide** - For architecture decisions, see [Full Stack Deployment Plan](../../FULL_STACK_DEPLOYMENT_PLAN.md)
