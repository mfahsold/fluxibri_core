---
title: "Scale-to-Zero GPU Sharing - Technology Comparison & Lessons"
summary: Comparison of KubeAI, KEDA, vLLM, Ray Serve for single-GPU scale-to-zero autoscaling
updated: 2025-11-12
---

# Scale-to-Zero GPU Sharing - Technology Comparison

## Executive Summary

Fluxibri's AMD RX 7900 XT GPU-sharing implementation uses **KubeAI v0.22.1** with **native scale-from-zero** (0→1 in <10s validated ✅). This document compares alternative approaches and documents lessons learned for future deployments.

---

## Technology Landscape

### 1. KubeAI (CHOSEN SOLUTION) ✅

**Homepage**: https://www.kubeai.org | https://github.com/kubeai-project/kubeai

**Status**: CNCF Graduated Project, v0.22.1 (latest release: Oct 2025)

**Key Features**:
- ✅ **Native Scale-from-Zero**: Built-in request queueing, no external dependencies
- ✅ **Intelligent Load Balancing**: Prefix-aware routing optimizes KV cache (CHWBL paper)
- ✅ **Ollama + vLLM Support**: Multi-engine architecture (Ollama works with AMD ROCm ✅)
- ✅ **OpenAI-Compatible API**: `/v1/chat/completions`, `/v1/embeddings`, `/v1/rerank`
- ✅ **Zero Dependencies**: No Istio, Knative, or Prometheus adapter required
- ✅ **Multi-Backend**: Supports vLLM, Ollama, FasterWhisper, Infinity

**Recent Updates** (v0.22.0 → v0.22.1):
- `/rerank` endpoint integration (#565)
- S3-compatible model loading (#482)
- Multi-namespace support (#518)
- vLLM adapter loading fixes (#607)

**Architecture**:
```
Client Request
    ↓
KubeAI Proxy (OpenAI API)
    ├─ Prefix-Aware Load Balancing (CHWBL)
    ├─ Request Queueing (scale-from-zero)
    └─ Retry Logic (bad backends)
    ↓
KubeAI Controller (Model CRD)
    ├─ Auto-download models
    ├─ Manage Deployments/Pods
    ├─ LoRA adapter orchestration
    └─ Scale 0↔N based on traffic
    ↓
Backend Pods (Ollama/vLLM)
    └─ GPU-accelerated inference
```

**Why We Chose KubeAI**:
1. **Built-in scale-from-zero** (no KEDA needed)
2. **Ollama support** (vLLM has NO AMD ROCm Docker images)
3. **Simple deployment** (single Helm chart, no service mesh)
4. **Production-proven** (Google Cloud Edge, Telescope, Arcee users)

**Limitations Encountered**:
- ❌ **Model CRD health checks too aggressive** during model downloads → CrashLoopBackOff
- ❌ **No native scale-to-zero for generic workloads** (ComfyUI needs manual scripting)
- ⚠️ **Orphaned Deployments** when Model CRDs deleted (requires cleanup script)

**Workarounds Implemented**:
- `scripts/cluster/cleanup_kubeai_orphans.sh` - Automated orphaned deployment cleanup
- `scripts/cluster/comfyui_start.sh` - Manual 0→1 scaling for ComfyUI
- `deploy/k3s/models/comfyui-scale-to-zero-hybrid.yaml` - Hybrid manual+HPA strategy

---

### 2. KEDA (Event-Driven Autoscaling)

**Homepage**: https://keda.sh | https://github.com/kedacore/keda

**Status**: CNCF Graduated Project, v2.18.1 (latest release: Nov 2025)

**Key Features**:
- ✅ **70+ Built-in Scalers**: Kafka, Redis, Prometheus, HTTP, Cron, etc.
- ✅ **True Scale-to-Zero**: Supports minReplicas: 0 with external triggers
- ✅ **Multiple Workload Types**: Deployments, Jobs, ScaledObjects
- ✅ **Vendor-Agnostic**: Works across cloud providers
- ✅ **HPA Extension**: Extends Kubernetes HPA v2 with event-driven triggers

**HTTP Add-on** (for scale-from-zero on HTTP requests):
```yaml
apiVersion: keda.sh/v1alpha1
kind: HTTPScaledObject
metadata:
  name: comfyui-http-scaler
spec:
  scaleTargetRef:
    deployment: comfyui
  minReplicas: 0
  maxReplicas: 1
  targetPendingRequests: 1  # Scale up on any request
```

**When to Use KEDA**:
- ✅ Generic workloads (non-ML) that need scale-to-zero
- ✅ Event-driven scaling (message queues, metrics, schedules)
- ✅ Multi-cloud deployments (AWS SQS, Azure Service Bus, GCP Pub/Sub)

**Why We Didn't Use KEDA for KubeAI Models**:
- ❌ **Redundant**: KubeAI already has native scale-from-zero
- ❌ **Extra complexity**: Requires HTTP add-on installation
- ❌ **Model-specific optimizations lost**: KEDA doesn't understand KV cache routing

**Where KEDA Would Help**:
- ✅ **ComfyUI scale-to-zero** (HTTP trigger on port 8188)
- ✅ **Batch jobs** (Cron-based model fine-tuning)
- ✅ **Multi-trigger scaling** (e.g., scale on queue depth + GPU metrics)

**Decision**: Not needed for Phase 1 (KubeAI handles AI models, ComfyUI uses manual script)

---

### 3. vLLM (Inference Engine)

**Homepage**: https://github.com/vllm-project/vllm

**Status**: Open-source, highly active (1.9k open issues, v0.11.0 latest)

**Key Features**:
- ✅ **High-performance LLM inference** (continuous batching, PagedAttention)
- ✅ **OpenAI-compatible API** (`/v1/chat/completions`)
- ✅ **Multi-GPU support** (tensor parallelism, pipeline parallelism)
- ✅ **LoRA adapter support** (dynamic loading)

**CRITICAL DISCOVERY - AMD ROCm Incompatibility** 🚨:
- ❌ **NO official AMD ROCm Docker images exist**
  - `vllm/vllm-openai:latest` → **Tag does not exist**
  - `vllm/vllm-openai:v0.11.0-x86_64` → **CUDA-only** (libcuda.so.1 required)
  - Searched Docker Hub for `rocm` tags → **0 results**
- ❌ **Error on AMD GPU**: `RuntimeError: Failed to infer device type`
- ❌ **No scale-to-zero support** (requires KubeAI or KEDA wrapper)

**Open Issues Related to ROCm**:
- #28553 - `[Bug][ROCm] gpt-oss TypeError: cannot assign 'triton_kernels.tensor.Tensor'`
- #28547 - `[Bug]: vLLM server not running on CPU AMD EPYC 9J14`
- #28494 - `[Bug][AMD gfx1100] Enabling include_usage with stream=True results in freeze`

**Why We Switched to Ollama**:
- ✅ **Ollama has native AMD ROCm support**: `ollama/ollama:0.11.11-rocm`
- ✅ **Smaller Docker images** (~2GB vs vLLM's 5GB+)
- ✅ **KubeAI integration tested** (ConfigMap defaults work)

**When to Use vLLM**:
- ✅ NVIDIA GPUs (CUDA support mature)
- ✅ High-throughput production serving (continuous batching)
- ✅ Multi-GPU tensor parallelism needed

---

### 4. Ray Serve (Autoscaling Framework)

**Homepage**: https://docs.ray.io/en/latest/serve/

**Status**: Open-source, part of Ray ecosystem

**Key Features**:
- ✅ **Application-level autoscaling** (sits on top of Ray Autoscaler)
- ✅ **Manual + Auto scaling** (`num_replicas: auto`)
- ✅ **Custom metrics** (`target_ongoing_requests`, `max_ongoing_requests`)
- ✅ **Multi-framework support** (PyTorch, TensorFlow, HuggingFace)

**Autoscaling Config Example**:
```yaml
deployments:
  - name: Model
    num_replicas: auto
    autoscaling_config:
      target_ongoing_requests: 2
      min_replicas: 0  # ✅ Scale-to-zero supported
      max_replicas: 100
```

**Why We Didn't Use Ray Serve**:
- ❌ **Requires Ray cluster** (additional infrastructure)
- ❌ **Kubernetes-native alternatives exist** (KubeAI, KEDA)
- ❌ **Complexity overhead** for single-GPU use case

**When to Use Ray Serve**:
- ✅ Already using Ray for distributed training/tuning
- ✅ Need custom autoscaling logic (e.g., based on queue depth + latency)
- ✅ Multi-cloud/hybrid deployments (Ray Autoscaler abstracts cloud APIs)

---

## Lessons Learned - GPU Sharing Challenges

### 1. **Docker Image Verification is CRITICAL** 🔑
- ❌ **Assumption**: "vLLM supports AMD" (GitHub says ROCm compatible)
- ✅ **Reality**: Official Docker images are CUDA-only
- **Lesson**: Always verify tags exist via `curl -s https://hub.docker.com/v2/repositories/<org>/<repo>/tags | jq`

### 2. **Health Checks Must Account for Cold Starts**
- ❌ **Problem**: Ollama model download (~3GB) takes 5-10 min, health checks fail → CrashLoopBackOff
- ✅ **Solution**: Increase `initialDelaySeconds` and `periodSeconds` for model-loading workloads
- **Lesson**: Model download time ≠ startup time (need separate readiness probe)

### 3. **K8s HPA Native Scale-to-Zero Limitations**
- ❌ **HPA v2 minReplicas: 0 requires external metrics** (Object/External type)
- ✅ **Workaround**: KEDA HTTP add-on OR manual scripting
- **Lesson**: For simple HTTP scale-to-zero, KEDA is overkill if you can script it

### 4. **Orphaned Deployments from CRD Controllers**
- ❌ **Problem**: KubeAI doesn't always garbage-collect Deployments when Model CRDs deleted
- ✅ **Solution**: `scripts/cluster/cleanup_kubeai_orphans.sh` (automated detection)
- **Lesson**: CRD controllers need explicit finalizers for cleanup (upstream bug)

### 5. **GPU Resource Leak Detection**
- ❌ **AMD GPU Device Plugin Bug**: Logs "Allocating" but never "Freeing"
- ✅ **Workaround**: `scripts/cluster/detect_gpu_leak.sh` + CronJob auto-restart
- **Lesson**: Kubernetes resource accounting ≠ actual hardware state (need reconciliation)

### 6. **Model Download as Blocking Operation**
- ❌ **Problem**: Scale-from-zero triggers pod → waits for 3GB download → high P95 latency
- ✅ **Solution**: Pre-pull models OR use PVCs for model cache
- **Lesson**: Cold-start latency = download + load + warmup (plan for 5-15 min initial request)

---

## Comparison Matrix

| Feature                        | KubeAI                   | KEDA            | vLLM               | Ray Serve         |
| ------------------------------ | ------------------------ | --------------- | ------------------ | ----------------- |
| **Scale-from-Zero**            | ✅ Native                 | ✅ HTTP add-on   | ❌ Requires wrapper | ✅ Built-in        |
| **Scale-to-Zero**              | ⚠️ Model CRDs only        | ✅ All workloads | ❌ N/A              | ✅ Built-in        |
| **AMD ROCm Support**           | ✅ Ollama engine          | ✅ Any container | ❌ No Docker images | ✅ Any container   |
| **NVIDIA CUDA Support**        | ✅ vLLM engine            | ✅ Any container | ✅ Native           | ✅ Any container   |
| **OpenAI API**                 | ✅ Native                 | ❌ N/A           | ✅ Native           | ⚠️ Custom adapter  |
| **Intelligent Load Balancing** | ✅ CHWBL (KV cache)       | ❌ Standard K8s  | ❌ Standard K8s     | ⚠️ Custom logic    |
| **Multi-Engine Support**       | ✅ Ollama+vLLM+Whisper    | ✅ Generic       | ❌ Single           | ✅ Generic         |
| **Dependencies**               | 0️⃣ None                   | 1️⃣ KEDA operator | 0️⃣ None             | 1️⃣ Ray cluster     |
| **Kubernetes-Native**          | ✅ CRDs                   | ✅ CRDs          | ⚠️ Deployment only  | ⚠️ Deployment only |
| **Production Users**           | Google, Arcee, Telescope | 100+ listed     | Many               | Many              |
| **CNCF Status**                | Graduated                | Graduated       | N/A                | N/A               |

---

## Recommended Architecture Decision Tree

```
┌─ Need GPU sharing on Kubernetes? ──────────────────────────────┐
│                                                                  │
├─ AI/ML inference workload?                                      │
│  ├─ YES: Use KubeAI                                             │
│  │  ├─ AMD GPU → engine: OLlama                                 │
│  │  ├─ NVIDIA GPU → engine: VLLM                                │
│  │  └─ Scale-from-zero built-in ✅                              │
│  │                                                               │
│  └─ NO: Generic HTTP service?                                   │
│     ├─ Use KEDA HTTP add-on                                     │
│     ├─ OR: K8s HPA + manual script (KISS)                       │
│     └─ Scale-to-zero via HTTP trigger                           │
│                                                                  │
├─ Multi-cloud/hybrid deployment?                                 │
│  └─ Use Ray Serve (abstracts cloud APIs)                        │
│                                                                  │
├─ Already using Ray for training?                                │
│  └─ Use Ray Serve (unified stack)                               │
│                                                                  │
└─ Single GPU + multiple models? (OUR USE CASE)                   │
   ├─ AI models: KubeAI (scale-from-zero ✅)                      │
   ├─ Generic apps: Manual script OR KEDA                         │
   └─ GPU freed when all workloads at replicas: 0                 │
```

---

## Implementation Summary - Fluxibri

**Hardware**: Single AMD RX 7900 XT (20GB VRAM)

**Stack**:
- **K3s v1.33.5** (4 nodes: 1 control-plane + 1 GPU worker + 2 CPU workers)
- **KubeAI v0.22.1** (AI model orchestration)
- **Ollama 0.11.11-rocm** (AMD GPU inference engine)
- **Manual scripts** (ComfyUI on-demand scaling)

**Workloads**:
1. **AI Models** (KubeAI-managed):
   - `qwen2-5-3b-gpu-test` (minReplicas: 0) → Scale-from-zero validated ✅
   - `qwen2-5-7b` (minReplicas: 1) → Always-on baseline
   - Future: `command-r:35b`, `llava:7b` (OCR/vision)

2. **Image Generation** (manual):
   - ComfyUI (script: `scripts/cluster/comfyui_start.sh`)
   - Scale 0→1 manually, 1→0 after 15 min idle

**Validation Results**:
- ✅ **Scale-from-zero**: Replicas 0→1 in <10 seconds (inference request triggered pod creation)
- ⏳ **Scale-to-zero**: Pending (need 5.5 min idle after inference completes)
- ✅ **GPU leak detection**: No leaks currently (automated monitoring active)
- ✅ **Orphaned deployments**: 5 cleaned up, automation script created

**Next Steps**:
1. ⏳ Complete scale-to-zero validation (wait 5 min idle)
2. 📊 Deploy GPU monitoring (rocm-smi-exporter + Grafana)
3. 🧪 Load testing (k6 scripts for P95 latency validation)
4. 📚 Documentation finalization (CHANGELOG, backlog sync)

---

## References

- KubeAI Project: https://github.com/kubeai-project/kubeai
- KEDA Project: https://github.com/kedacore/keda
- vLLM Project: https://github.com/vllm-project/vllm
- Ray Serve Docs: https://docs.ray.io/en/latest/serve/
- CHWBL Paper (KubeAI Load Balancing): https://www.kubeai.org/blog/2025/02/26/llm-load-balancing-at-scale-chwbl/
- Fluxibri Remediation Report: `K3S_ANALYSIS_REMEDIATION_REPORT_2025_11_12.md`

---

## Contributors

- **Author**: Fluxibri Development Team
- **Date**: 2025-11-12
- **Status**: Active Implementation (Phase 1 scale-from-zero validated)
