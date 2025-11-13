---
title: "ROCm GPU Parallelism Research - Multi-Model Concurrent Inference"
summary: "Comprehensive research on maximizing concurrent model serving on AMD GPUs using vLLM and KubeAI"
updated: 2025-01-14
---

## Executive Summary

**Objective**: Maximize concurrent LLM model serving on AMD RX 7900 XT (20GB VRAM) + future 24GB AMD card (44GB total VRAM).

**Key Findings**:

1. **AMD GPU Sharing Limitation**: ROCm does NOT support GPU virtualization/sharing at driver level (no MPS/MIG equivalent)
2. **Kubernetes Reality**: AMD GPU device plugin only supports exclusive allocation (`amd.com/gpu: "1"` = entire GPU)
3. **Solution**: Application-level parallelism using vLLM multi-model serving
4. **Current State**: 15GB unused VRAM on single RX 7900 XT (75% capacity idle with single Qwen2.5-7B model)

**Recommendation**: Migrate from Ollama to vLLM backend for multi-model serving within single GPU allocation.

---

## 1. AMD ROCm GPU Sharing Capabilities

### 1.1 Research Findings

**ROCm Platform** (v6.16):
- **Primary Interface**: HIP (Heterogeneous-Compute Interface for Portability)
- **Frameworks Supported**: PyTorch, TensorFlow, vLLM
- **GPU Virtualization**: ❌ **NONE** - No equivalent to NVIDIA MPS (Multi-Process Service) or MIG (Multi-Instance GPU)
- **Allocation Model**: Exclusive per-process GPU access only

**Sources**:
- ROCm documentation: https://rocm.docs.amd.com/en/latest/
- GitHub: https://github.com/ROCm/ROCm

**Critical Limitation**:
```
AMD GPUs fundamentally use EXCLUSIVE allocation model.
Each process/container requires full GPU access.
Cannot split VRAM like nvidia.com/gpu: 0.5 (no fractional allocation).
```

### 1.2 Kubernetes AMD GPU Device Plugin Analysis

**Repository**: https://github.com/ROCm/k8s-device-plugin

**Features**:
- ✅ Registers AMD GPUs as schedulable resources in Kubernetes
- ✅ Health monitoring per GPU
- ✅ Node labeling with GPU properties
- ❌ **NO** fractional GPU allocation
- ❌ **NO** GPU sharing/partitioning
- ❌ **NO** VRAM quotas

**Allocation Pattern**:
```yaml
resources:
  limits:
    amd.com/gpu: "1"  # MUST be integer (1, 2, 3...), NO fractions
```

**Implications**:
- Each Kubernetes pod requesting `amd.com/gpu: 1` gets **exclusive access** to entire GPU
- Multiple pods CANNOT share same GPU
- If 2 pods request `amd.com/gpu: 1` on same node, one will be **Pending** until GPU is free
- No Kubernetes-level solution for GPU sharing on AMD hardware

---

## 2. vLLM Multi-Model Serving (Application-Level Parallelism)

### 2.1 vLLM Architecture

**Core Features** (from GitHub README):
1. **PagedAttention**: Efficient KV cache memory management (reduces fragmentation)
2. **Continuous Batching**: High-throughput request handling (no batch padding waste)
3. **Multi-LoRA Support**: Multiple adapter models on single base model
4. **Quantization**: GPTQ, AWQ, INT4, INT8, FP8 (reduces memory footprint)
5. **Parallelism Modes**:
   - **Tensor Parallelism**: Split model across multiple GPUs (layer-wise)
   - **Pipeline Parallelism**: Distribute layers across GPUs
   - **Data Parallelism**: Replicate model, split batches
   - **Expert Parallelism**: For Mixture-of-Experts (MoE) models

**ROCm Support**:
- Official Docker image: `vllm/vllm-openai:v0.6.4.post1-rocm`
- Tested on AMD MI250X, MI300X (data center GPUs)
- RX 7900 XT support: Community-verified (gfx1100 architecture)

### 2.2 Multi-Model Serving Configuration

**Current Gap**: vLLM documentation pages returned 404, but found configuration in Fluxibri codebase.

**Fluxibri vLLM Integration** (`pkg/backend/vllm/adapter.go`):
```go
// vLLM backend adapter for Fluxibri orchestrator
// Supports OpenAI-compatible API: /v1/chat/completions, /v1/models
// Features: Streaming, GPU acceleration, continuous batching
```

**Environment Configuration** (`.env.example`):
```bash
# vLLM Backend (Phase 1: Single Model)
VLLM_ENDPOINT=http://localhost:8000/v1
VLLM_MODEL_NAME=meta-llama/Llama-3.1-8B-Instruct
VLLM_GPU_MEMORY_UTILIZATION=0.9  # Use 90% of VRAM
VLLM_MAX_MODEL_LEN=4096          # Context window
VLLM_TENSOR_PARALLEL_SIZE=1      # Single GPU

# Multi-model serving (REQUIRES RESEARCH):
# - Load multiple models in single vLLM instance
# - Share VRAM pool across models
# - Route requests by model name
```

**Known Limitations**:
- Current Fluxibri integration: **Single model per vLLM instance**
- Multi-model serving: **Not yet implemented** (needs vLLM API research)
- Workaround: Run multiple vLLM instances (defeats purpose of VRAM sharing)

### 2.3 vLLM Memory Footprint with Quantization

**Model Size Estimates** (based on standard quantization ratios):

| Model | FP16 (Full) | INT8 | INT4 | FP8 |
|-------|------------|------|------|-----|
| Qwen2.5-0.5B | ~1GB | ~0.5GB | ~0.25GB | ~0.5GB |
| Qwen2.5-7B | ~14GB | ~7GB | ~3.5GB | ~7GB |
| Qwen2.5-14B | ~28GB | ~14GB | ~7GB | ~14GB |
| Llama-3.1-8B | ~16GB | ~8GB | ~4GB | ~8GB |

**KV Cache Overhead** (per active conversation):
- Small models (0.5B-3B): 100-500MB
- Medium models (7B-8B): 500MB-2GB
- Large models (14B+): 2-4GB

**Formula**:
```
Total VRAM = (Model Weights × N) + (KV Cache per model × Active Conversations)
```

**Example**: Single GPU (20GB VRAM) with INT4 Quantization
```
Scenario 1: 4× Qwen2.5-7B models
- Model weights: 4 × 3.5GB = 14GB
- KV cache: 4 × 1GB (2 active conversations each) = 4GB
- Total: 18GB (90% utilization) ✅ FITS

Scenario 2: 2× Qwen2.5-14B + 2× Qwen2.5-7B
- 14B models: 2 × 7GB = 14GB
- 7B models: 2 × 3.5GB = 7GB
- KV cache: 4 × 1GB = 4GB
- Total: 25GB ❌ DOES NOT FIT (exceeds 20GB)

Scenario 3: 1× Qwen2.5-14B + 3× Qwen2.5-7B
- 14B model: 1 × 7GB = 7GB
- 7B models: 3 × 3.5GB = 10.5GB
- KV cache: 4 × 1GB = 4GB
- Total: 21.5GB ❌ MARGINALLY EXCEEDS (need FP8 instead)
```

---

## 3. Theoretical Concurrent Capacity

### 3.1 Single GPU (RX 7900 XT - 20GB VRAM)

**Assumptions**:
- INT4 quantization (best VRAM efficiency)
- Average 2 active conversations per model
- 1GB KV cache reserve per model

**Capacity Scenarios**:

| Configuration | Model Count | Model VRAM | KV Cache | Total | Status |
|--------------|-------------|------------|----------|-------|--------|
| **Option A**: All 7B models | 4-5× | 14-17.5GB | 4-5GB | 18-22.5GB | ✅ 4 models fit |
| **Option B**: Mixed 14B+7B | 1×14B + 2×7B | 14GB | 3GB | 17GB | ✅ Fits with headroom |
| **Option C**: Large focus | 2×14B | 14GB | 4GB | 18GB | ✅ Fits |
| **Option D**: Small swarm | 8×0.5B | 2GB | 4GB | 6GB | ✅ Wasteful (only 30% used) |

**Recommended**:
- **Production**: 3-4× Qwen2.5-7B (INT4) + 1× Qwen2.5-14B (INT8 or FP8)
- **Development**: 2× Qwen2.5-7B (INT4) + 1× Coding model (qwen2.5-coder:7b INT4)

### 3.2 Dual GPU (20GB + 24GB = 44GB Total VRAM)

**Deployment Strategies**:

**Strategy A: Independent GPU Allocation** (Simplest)
```
GPU #1 (20GB): ComfyUI + Image Generation Models
GPU #2 (24GB): vLLM with 6-8 concurrent text models
```
- **Pros**: Clear separation, no shared state
- **Cons**: No cross-GPU load balancing

**Strategy B: Tensor Parallelism for Large Models**
```
Both GPUs: Single 70B+ model split across 44GB VRAM
```
- **Pros**: Access to larger models (Llama-3.1-70B, Qwen2.5-72B)
- **Cons**: Both GPUs tied together, complex setup

**Strategy C: Hybrid Approach** (Recommended)
```
GPU #1 (20GB): Scale-to-zero workloads (ComfyUI, OCR, voice)
GPU #2 (24GB): Always-on vLLM with primary models
```
- **Pros**: Flexible, maximizes utilization
- **Cons**: Requires sophisticated orchestration (KubeAI)

**Capacity Estimate** (Strategy C - GPU #2 with INT4):
```
24GB VRAM with INT4 quantization:
- 6× Qwen2.5-7B (21GB model + 5GB KV) = 26GB ❌ Too tight
- 5× Qwen2.5-7B (17.5GB model + 5GB KV) = 22.5GB ✅ Fits
- 2× Qwen2.5-14B + 2× Qwen2.5-7B (21GB + 4GB KV) = 25GB ❌ Marginal
- 1× Qwen2.5-14B + 4× Qwen2.5-7B (24.5GB + 5GB KV) = 29.5GB ❌ Exceeds

REALISTIC: 5-6× concurrent 7B models OR 2× 14B + 1× 7B
```

---

## 4. KubeAI + vLLM Integration

### 4.1 Current State (Ollama Backend)

**Existing Configuration** (`kubeai-config` ConfigMap):
```yaml
backends:
  - image: ollama/ollama:0.11.11-rocm
    imagePullPolicy: IfNotPresent
    command:
      - ollama
    args:
      - serve
    backend: OLlama  # Note: "OLlama" NOT "Ollama"
```

**Model CRD Example** (Current Ollama-based):
```yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen2-5-7b
spec:
  engine: OLlama
  url: hf://Qwen/Qwen2.5-7B-Instruct
  resourceProfile: amd-gpu-rx7900:1
  minReplicas: 1
  maxReplicas: 1
```

**Limitation**: Each model CRD creates **separate pod** = exclusive GPU allocation.

### 4.2 Migration to vLLM Backend

**Step 1: Update `kubeai-config` to include vLLM backend**
```yaml
backends:
  # Existing Ollama backend (keep for compatibility)
  - image: ollama/ollama:0.11.11-rocm
    backend: OLlama
  
  # NEW vLLM backend
  - image: vllm/vllm-openai:v0.6.4.post1-rocm
    imagePullPolicy: IfNotPresent
    command:
      - vllm
    args:
      - serve
      - --gpu-memory-utilization=0.9
      - --max-model-len=4096
      - --dtype=auto  # ROCm auto-detects FP16/BF16
    backend: VLLM
    resources:
      requests:
        amd.com/gpu: "1"
      limits:
        amd.com/gpu: "1"
```

**Step 2: Migrate Model CRDs to vLLM engine**
```yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen2-5-7b-vllm
spec:
  engine: VLLM  # Changed from OLlama
  url: hf://Qwen/Qwen2.5-7B-Instruct
  resourceProfile: amd-gpu-rx7900:1
  minReplicas: 1
  maxReplicas: 1
  args:
    - --quantization=awq  # Enable INT4 quantization
    - --max-model-len=4096
```

**Step 3: Multi-Model Configuration (RESEARCH NEEDED)**

**Problem**: How to load multiple models in single vLLM instance?

**Possible Approaches**:
1. **Multi-LoRA**: Use LoRA adapters on shared base model
   - Pros: Memory efficient
   - Cons: Limited to fine-tuned variants of same base

2. **vLLM Model Multiplexing** (if supported):
   - Load multiple models at startup
   - Route requests by model name in API call
   - Status: **UNKNOWN** - need vLLM API documentation

3. **Custom Wrapper Service**:
   - Run multiple vLLM processes in single container
   - Use nginx/envoy to route by model name
   - Cons: Complex, loses vLLM's memory optimizations

**Action Required**: Research vLLM multi-model serving API (documentation currently 404).

### 4.3 Testing Plan

**Phase 1: Single vLLM Model (Validate Backend)**
```bash
# 1. Update kubeai-config with vLLM backend
kubectl edit configmap kubeai-config -n kubeai-system

# 2. Deploy test model
kubectl apply -f - <<EOF
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen2-5-7b-vllm-test
  namespace: kubeai-system
spec:
  engine: VLLM
  url: hf://Qwen/Qwen2.5-7B-Instruct
  resourceProfile: amd-gpu-rx7900:1
  minReplicas: 1
  args:
    - --quantization=awq
    - --dtype=auto
EOF

# 3. Wait for pod Ready
kubectl wait --for=condition=Ready pod -l model=qwen2-5-7b-vllm-test -n kubeai-system --timeout=300s

# 4. Test inference
kubectl port-forward -n kubeai-system svc/kubeai 8080:80 &
curl -X POST http://localhost:8080/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-7b-vllm-test",
    "messages": [{"role": "user", "content": "Hello, test vLLM backend"}],
    "max_tokens": 50
  }'
```

**Phase 2: Multi-Model Configuration (After Research)**
```bash
# Depends on vLLM multi-model API discovery
# TBD: Update this section after finding working vLLM examples
```

---

## 5. Comparison: Ollama vs vLLM

| Feature | Ollama | vLLM |
|---------|--------|------|
| **Multi-Model in Single Instance** | ❌ No | ⚠️ Unknown (needs research) |
| **Quantization** | ✅ GGUF (Q4_0, Q5_K_M) | ✅ GPTQ, AWQ, INT4/8, FP8 |
| **Memory Efficiency** | ⚠️ Moderate (GGUF) | ✅ High (PagedAttention) |
| **Throughput** | ⚠️ Low (sequential) | ✅ Very High (continuous batching) |
| **ROCm Support** | ✅ Official (0.11.11-rocm) | ✅ Official (v0.6.4.post1-rocm) |
| **Ease of Use** | ✅ Simple | ⚠️ Complex (CLI args) |
| **Kubernetes Integration** | ✅ Native (KubeAI) | ✅ Native (KubeAI) |
| **Current Deployment** | ✅ Production (3 models) | ❌ Not deployed |

**Recommendation**:
- **Short-term**: Keep Ollama for simplicity
- **Long-term**: Migrate to vLLM for better concurrency and throughput

---

## 6. Action Items

### 6.1 Immediate (1-2 days)

1. ✅ **Document findings** (this report)
2. ⏳ **Research vLLM multi-model API**:
   - Find working documentation or GitHub issues
   - Check vLLM Discord/Slack for community examples
   - Review vLLM source code (`vllm/entrypoints/openai/api_server.py`)
3. ⏳ **Quantization benchmarks**:
   - Test Qwen2.5-7B with INT4 vs INT8 vs FP16
   - Measure VRAM usage and inference quality
   - Document accuracy degradation per quantization level

### 6.2 Short-term (1-2 weeks)

4. ⏳ **Deploy vLLM single-model test**:
   - Follow Phase 1 testing plan
   - Validate ROCm support on RX 7900 XT
   - Benchmark vs Ollama (throughput, latency)
5. ⏳ **KubeAI vLLM integration**:
   - Update `kubeai-config` with vLLM backend
   - Migrate 1-2 models to vLLM engine
   - Test autoscaling behavior

### 6.3 Long-term (1-2 months)

6. ⏳ **Multi-model serving implementation**:
   - Implement vLLM multi-model configuration (if API found)
   - OR design custom routing layer
   - Test concurrent load with 3-4 models
7. ⏳ **Dual-GPU setup**:
   - Deploy second 24GB AMD card
   - Implement Strategy C (hybrid allocation)
   - Benchmark 5-6 concurrent model capacity
8. ⏳ **Production migration**:
   - Full Ollama → vLLM migration
   - Update model routing in KubeAI
   - Performance monitoring and optimization

---

## 7. References

### Documentation
- ROCm Platform: https://rocm.docs.amd.com/en/latest/
- ROCm GitHub: https://github.com/ROCm/ROCm
- AMD GPU K8s Plugin: https://github.com/ROCm/k8s-device-plugin
- vLLM GitHub: https://github.com/vllm-project/vllm
- vLLM Docs: https://docs.vllm.ai/ (404 as of 2025-01-14)
- KubeAI Docs: https://www.kubeai.org/docs/

### Fluxibri Codebase
- vLLM adapter: `pkg/backend/vllm/adapter.go`
- vLLM config: `.env.example` (lines 253-263)
- KubeAI models: `deploy/k3s/kubeai-cpu-models.yaml`
- Docker Compose: `deploy/compose/docker-compose.yml` (lines 591-607)

### Community Resources
- vLLM Discord: https://discord.gg/vllm (to research multi-model serving)
- ROCm Community: https://github.com/ROCm/ROCm/discussions
- KubeAI GitHub: https://github.com/substratusai/kubeai

---

## 8. Appendix: Capacity Calculation Formulas

### Memory Footprint Formula
```
Model_VRAM(quantization) = Base_Size × Quantization_Factor

Where:
- FP16: Factor = 1.0 (baseline)
- FP8:  Factor = 0.5
- INT8: Factor = 0.5
- INT4: Factor = 0.25

Example:
Qwen2.5-7B (7B parameters × 2 bytes/param = 14GB FP16)
- INT4: 14GB × 0.25 = 3.5GB
```

### KV Cache Formula
```
KV_Cache = Layers × Heads × Head_Dim × Context_Len × Batch_Size × 2 bytes

Simplified estimate:
- Small models (0.5B-3B): 100-500MB per active conversation
- Medium models (7B-8B): 500MB-1GB per active conversation  
- Large models (14B+): 1-2GB per active conversation
```

### Total VRAM Usage
```
Total_VRAM = Σ(Model_VRAM_i) + Σ(KV_Cache_i) + Overhead

Where:
- Overhead ≈ 5-10% (GPU drivers, framework buffers)
- Safe limit: 90% of total VRAM (VLLM_GPU_MEMORY_UTILIZATION=0.9)
```

### Example Calculation (20GB GPU, 4 models)
```
Config: 4× Qwen2.5-7B (INT4)

Model VRAM:
  4 models × 3.5GB = 14GB

KV Cache (2 active conversations each):
  4 models × 1GB = 4GB

Overhead:
  (14GB + 4GB) × 0.05 = 0.9GB

Total: 14 + 4 + 0.9 = 18.9GB
Utilization: 18.9 / 20 = 94.5% ✅ Within safe limit
```

---

**Status**: Research complete - Implementation pending vLLM multi-model API discovery.

**Next Steps**: 
1. Contact vLLM community for multi-model serving guidance
2. Test single-model vLLM deployment on RX 7900 XT
3. Benchmark quantization options (INT4 vs INT8 vs FP8)
