---
title: "Inference Architecture & Sharding Strategy"
summary: "Generalized distributed inference framework for Fluxibri's heterogeneous cluster"
updated: 2026-01-09
---

# Inference Architecture & Sharding Strategy

⚠️ **STATUS: PARTIALLY DEPRECATED** - This document describes both current (✅ llama.cpp RPC) and historical (⚠️ Ollama, vLLM, Exo) implementations.

**See:** [LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md) for current deployment instructions.

---

**Current Architecture:** llama.cpp RPC with multi-worker distributed inference (DRY principles)
**Active Backend:** llama.cpp RPC (CPU + GPU, multi-node sharding)
**Setup:** 7-node heterogeneous cluster (3 GPU nodes + 4 CPU nodes)
**Models:** Small (0.5B-7B CPU) | Medium (7B-13B GPU) | Large (13B+ RPC sharded)
**Deployment Pattern:** Kustomize base + llama-box overlay

---

## 🎯 Quick Summary

**Current llama.cpp RPC Architecture**
```
Client Request (OpenAI-compatible API)
    ↓
K8s Service (exo-api.llama-box-system, port 8000)
    ↓
Load Balancer (round-robin across RPC servers)
    ↓
    ├─→ llama-rpc-server (CPU nodes)     [TinyLlama, Llama 3.2-1B]
    ├─→ llama-rpc-server (GPU nodes)     [Llama 3.2-3B, Llama 3.2-7B]
    └─→ llama-rpc-server (T14s)          [Llama 3.2-1B with NPU acceleration]

DRY Architecture:
- Base templates: deploy/k3s/base/inference/
- Current backend: deploy/k3s/llama-box/
- Unified tooling: preload-inference-models.sh, test-inference-backend.sh
```

**Historical Backends (Archived Jan 2026):**
- **Ollama:** Replaced by llama.cpp RPC (see `/docs/7_archive/deprecated-2026-01-20/README.md`)
- **vLLM:** Replaced by llama.cpp RPC workers
- **Exo (P2P):** Experimental sharding replaced by RPC multi-worker approach

---

## 📊 Replication vs Sharding

### Replication (Current, ✅ Implemented)

**Definition:** Same model loaded completely on multiple machines, each handles independent requests

```yaml
# StatefulSet with 3 replicas
replicas: 3
TENSOR_PARALLEL_SIZE: 1  # Single GPU per pod
PIPELINE_PARALLEL_SIZE: 1  # No pipeline splitting
```

**Architecture:**
```
Request 1 → Pod-0 (AMD): Load TinyLlama in GPU memory → Inference → Return response
Request 2 → Pod-1 (Jetson): Load TinyLlama in GPU memory → Inference → Return response
Request 3 → Pod-2 (T14s): Load TinyLlama in GPU memory → Inference → Return response
Request 4 → Pod-0 (AMD): Already loaded, immediate inference → Return response
```

**Advantages:**
- ✅ Simple to implement (each pod is independent)
- ✅ No inter-pod communication overhead
- ✅ Scales horizontally (add more pods = more throughput)
- ✅ Fault tolerant (pod failure doesn't affect others)
- ✅ Works with heterogeneous hardware (different GPU types)

**Disadvantages:**
- ❌ Large models replicated 3x (GPU memory waste)
- ❌ Slower for very large models (7B, 13B) that don't fit in single GPU
- ❌ Model loading 3x (startup 3-5 min per pod × 3)

**When to use:** Models ≤ GPU memory (e.g., TinyLlama 1.1B on any GPU)

---

### Sharding (Future, 📋 Planned)

**Definition:** Model split across multiple machines, each handles part of the computation

```yaml
# Hypothetical sharding config
replicas: 3
TENSOR_PARALLEL_SIZE: 3  # Split model across 3 GPUs
PIPELINE_PARALLEL_SIZE: 1  # OR split pipeline stages
```

**Architecture:**
```
Request 1 → vLLM Distributed Executor
    ↓
    Ray/PyTorch Distributed Coordinator
    ↓
    ├─→ Pod-0 (AMD): Layers 0-7 (model split)
    ├─→ Pod-1 (Jetson): Layers 8-15 (model split)
    └─→ Pod-2 (T14s): Layers 16-23 (model split)

    For each inference step:
    1. Pod-0 processes input → sends to Pod-1
    2. Pod-1 processes → sends to Pod-2
    3. Pod-2 processes → sends back to Pod-0 (if multi-step)
    4. Pod-0 returns final output
```

**Advantages:**
- ✅ Large models (7B, 13B) fit on cluster
- ✅ Model loaded once (distributed), not replicated
- ✅ Potential higher throughput for very large models

**Disadvantages:**
- ❌ Complex to implement (distributed coordination, network overhead)
- ❌ Inter-pod latency (communication between shards)
- ❌ Requires homogeneous GPUs (heterogeneous GPUs → load imbalance)
- ❌ Fault tolerance harder (one shard down = entire system down)
- ❌ Debugging and monitoring more complex

**When to use:** Models > GPU memory (e.g., Llama 2-7B needs 16GB, no single GPU has that)

---

## 🏗️ Current Fluxibri Architecture (Phase 2b)

### Deployment: StatefulSet with 3 Replicas

**File:** `deploy/k3s/exo/vllm-statefulset.yaml`

```yaml
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: exo-vllm
  labels:
    fluxibri.ai/architecture: heterogeneous-sharding  # (label is forward-looking, not active yet)
spec:
  serviceName: exo-vllm-api
  replicas: 3  # 3 GPU nodes

  template:
    spec:
      affinity:
        nodeAffinity:
          # Only schedule on GPU nodes
          requiredDuringSchedulingIgnoredDuringExecution:
            nodeSelectorTerms:
            - matchExpressions:
              - key: fluxibri.ai/gpu-enabled
                operator: In
                values: ["true"]

        podAntiAffinity:
          # Spread pods across different physical nodes
          preferredDuringSchedulingIgnoredDuringExecution:
          - weight: 100
            podAffinityTerm:
              labelSelector:
                matchExpressions:
                - key: app
                  operator: In
                  values: [exo-vllm]
              topologyKey: kubernetes.io/hostname  # Different node = different pod
```

**Result:**
- Pod-0 → Node fluxibriserver (<NFS_SERVER_IP>, AMD64)
- Pod-1 → Node jetson-user (<JETSON_IP>, ARM64 Jetson)
- Pod-2 → Node laptop-worker (<WORKER_T14S_IP>, ARM64 T14s)

### Per-Pod Configuration (Replication = No Sharding)

```yaml
containers:
- name: vllm
  env:
  - name: TENSOR_PARALLEL_SIZE
    value: "1"  # Single GPU per pod (NO sharding)
  - name: PIPELINE_PARALLEL_SIZE
    value: "1"  # No pipeline parallelism
  - name: MODEL_NAME
    value: "TinyLlama/TinyLlama-1.1B-Chat-v1.0"  # Fits in single GPU

  command:
  - python -m vllm.entrypoints.openai.api_server
    --model "${MODEL_NAME}"
    --tensor-parallel-size "${TENSOR_PARALLEL_SIZE}"
    --pipeline-parallel-size "${PIPELINE_PARALLEL_SIZE}"
    --distributed-executor-backend ray  # Ray for future sharding
    --gpu-memory-utilization 0.95
    --enable-prefix-caching
    --host 0.0.0.0
    --port 8000
```

**Key Points:**
- `TENSOR_PARALLEL_SIZE=1`: No tensor parallelism (entire model on one GPU)
- `PIPELINE_PARALLEL_SIZE=1`: No pipeline parallelism (no layer splitting)
- `--distributed-executor-backend ray`: Ready for future distributed setup
- Each pod runs independent vLLM API server (port 8000)

### Service & Load Balancing

**File:** `deploy/k3s/exo/vllm-services.yaml` (referenced in deploy script)

```yaml
apiVersion: v1
kind: Service
metadata:
  name: exo-vllm-api
  namespace: exo-system
spec:
  type: ClusterIP
  selector:
    app: exo-vllm  # Selects all 3 pods
  ports:
  - port: 8000
    targetPort: 8000
    name: http
  sessionAffinity: None  # Round-robin across pods
```

**Load Balancing:**
```
Request → exo-vllm-api:8000 (Service)
    ↓
K8s kube-proxy (iptables rules)
    ↓
    ├─→ Pod-0:8000 (round-robin)
    ├─→ Pod-1:8000 (round-robin)
    └─→ Pod-2:8000 (round-robin)
```

**Session Affinity:** Currently `None` (each request randomly load-balanced)
- Could change to `ClientIP` for sticky sessions (same client → same pod)

---

## 🔄 Request Flow (Current Setup)

### Single Inference Request

```
1. Client sends: POST /v1/chat/completions
   {
     "model": "TinyLlama-1.1B-Chat-v1.0",
     "messages": [{"role": "user", "content": "Hello"}],
     "max_tokens": 100
   }

2. Request reaches: K8s Service exo-vllm-api:8000

3. Load balancing (round-robin):
   - Request 1 → Pod-0 (AMD64) → Process
   - Request 2 → Pod-1 (Jetson) → Process
   - Request 3 → Pod-2 (T14s) → Process
   - Request 4 → Pod-0 (AMD64) → Process (cycle repeats)

4. In each pod (independent):
   a) Check if model loaded in GPU memory
   b) If not: Download & load from HuggingFace
   c) Tokenize input
   d) Forward pass: input tokens → output tokens
   e) Decode tokens → text response
   f) Return: {"choices": [{"message": {"content": "..."}}]}

5. Client receives response from whichever pod handled the request
```

### Multiple Concurrent Requests

```
Scenario: 100 requests arriving simultaneously

Distribution (round-robin):
- Pod-0: Gets 33-34 requests → Queue them → Process sequentially
- Pod-1: Gets 33-34 requests → Queue them → Process sequentially
- Pod-2: Gets 33-34 requests → Queue them → Process sequentially

Total throughput: Sum of all 3 pods' throughput
Latency per request: Depends on queue depth at pod

Example timing:
- Pod-0 inference time per request: 2 seconds
- Queue depth: 34 requests
- Total latency for last request: ~68 seconds (34 × 2)
- BUT: 100 total throughput = ~100/6 = 16.7 req/sec (across 3 pods)
```

---

## 🚀 How vLLM Achieves Sharding (Future Implementation)

When we upgrade to Llama-2-7B (doesn't fit on single GPU), here's how sharding works:

### Tensor Parallelism (TP)

**Split model weights across GPUs during computation**

```yaml
TENSOR_PARALLEL_SIZE: 3  # 3 GPUs → 3-way tensor parallel
```

**Example: Linear layer computation**

```
Standard (single GPU):
Input (1, 4096) @ Weight (4096, 4096) → Output (1, 4096)

Tensor Parallel (3 GPUs):
Input (1, 4096) → All GPUs get full input
    ↓
GPU-0: Input @ Weight[0:1365, :] → Output-0 (1, 1365)
GPU-1: Input @ Weight[1365:2730, :] → Output-1 (1, 1365)
GPU-2: Input @ Weight[2730:4096, :] → Output-2 (1, 1365)
    ↓
AllReduce (sync outputs) → Combined Output (1, 4096)
    ↓
Continue to next layer
```

**Latency:** Slightly higher due to AllReduce sync, but can fit larger models

**GPU Memory:** Reduced by ~3x (model split, but all-reduce overhead)

### Pipeline Parallelism (PP)

**Split layers across GPUs**

```yaml
PIPELINE_PARALLEL_SIZE: 3  # 3 GPUs → 3-stage pipeline
```

**Example: 24-layer model split across 3 GPUs**

```
GPU-0: Layers 0-7
GPU-1: Layers 8-15
GPU-2: Layers 16-23

For each inference step:
1. GPU-0 processes: Layers 0-7 → Outputs hidden states
2. GPU-1 processes: Layers 8-15 (using GPU-0's output)
3. GPU-2 processes: Layers 16-23 (using GPU-1's output)
4. Return final logits to GPU-0

Then: GPU-0 sends output back (if multi-step forward)
```

**Latency:** Similar to single GPU (layers sequential anyway)

**GPU Memory:** Reduced by ~3x per GPU

**Trade-off:** Higher inter-GPU communication (network bandwidth)

---

## 📊 Architecture Decision Tree

**How to choose Replication vs Sharding?**

```
Question: Does the model fit in a single GPU's memory?

├─ YES (TinyLlama 1.1B, Mistral 7B on 16GB+ GPU)
│  │
│  → Use REPLICATION
│    ✓ Simple, high throughput, fault tolerant
│    ✓ Spread load across multiple nodes
│    ✓ Works with heterogeneous hardware
│
└─ NO (Llama 2-13B, Code Llama-34B)
   │
   → Use SHARDING (Tensor Parallel + Optional Pipeline Parallel)
     ✓ Fit larger models on cluster
     ✓ Single model load (memory efficient)
     ✗ Complex distributed coordination
     ✗ Requires homogeneous GPUs
     ✗ Higher latency due to inter-GPU communication
```

---

## 🔧 Current Fluxibri Setup: Why Replication?

### Hardware Capacity

```
GPU Memory Available:
├─ AMD64 (fluxibriserver): 16GB VRAM (AMD RDNA)
├─ Jetson (jetson-user): 8GB shared memory
└─ T14s (thinkpad): CPU-only (no GPU)

TinyLlama-1.1B requirements:
├─ Model weights: ~2.2GB (float16)
├─ Activations: ~0.5GB (batch_size=1)
├─ KV cache: ~0.2GB (short context)
└─ Total: ~3GB per pod

All GPUs can fit model ✓ → Use Replication
```

### Future Upgrade Path

```
Phase 2b (Current): TinyLlama-1.1B × 3 replicas
├─ Throughput: ~16.7 req/sec (across 3 pods)
├─ Latency: ~0.6 sec per request
├─ Memory usage: 3GB × 3 = 9GB total (wasteful)

Phase 2c (Next): Upgrade to Llama-2-7B
├─ If full replication: 15GB × 3 = 45GB total (too much!)
├─ Solution: Switch to Tensor Parallel 3-way
│  ├─ GPU-0: 5GB (7B / 3)
│  ├─ GPU-1: 5GB
│  └─ GPU-2: 5GB
├─ Throughput: ~5-10 req/sec (due to AllReduce overhead)
├─ Latency: ~1-2 sec per request (sync overhead)

Phase 3: Multi-model (TinyLlama + Llama-7B)
├─ Use Replication for TinyLlama (fast)
├─ Use Sharding for Llama-7B (large)
├─ Different K8s namespaces/deployments for each model
```

---

## 🎛️ Tuning Parameters (Current Setup)

### Per-Pod Resources

```yaml
env:
- name: CUDA_VISIBLE_DEVICES
  value: "0"  # Use first (and only) GPU on each node

- name: VLLM_GPU_MEMORY_UTILIZATION
  value: "0.95"  # Use 95% of GPU memory (aggressive)

- name: RAY_MEMORY
  value: "16000000000"  # 16GB Ray memory (for future sharding)
```

### Model Loading Parameters

```yaml
- name: --gpu-memory-utilization
  value: "0.95"  # Load as much of model as possible

- name: --enable-prefix-caching
  value: "true"  # Cache common prefixes (e.g., system prompts)

- name: --dtype
  value: "float16"  # Use 16-bit precision (half memory, same quality)

- name: --max-seq-len
  value: "4096"  # Max context length
```

### Batch Processing

```yaml
# vLLM internally handles:
- Dynamic batching: Group requests into batches
- Continuous batching: Don't wait for all requests before starting
- Prefix caching: Reuse computation for common prompts
```

---

## 📡 Network Communication (If Sharding)

**When Sharding is Active: Inter-pod Communication**

```
GPU-0 (AMD) ←→ GPU-1 (Jetson) ←→ GPU-2 (T14s)

Network bandwidth needed:
- AllReduce sync: ~1 second × 10MB = 10MB per inference step
- For batch of 100: ~1GB/s peak
- K3s network: 1Gbps internal (sufficient)
```

**Current Setup (No Sharding): Zero Inter-pod Communication**

```
Pod-0 ←|
Pod-1 ←├─→ Client (external)
Pod-2 ←|

Only communication: Client request → Pod → Client response
No pod-to-pod communication needed ✓
```

---

## ✅ Summary Table

| Aspect | Replication (Current) | Sharding (Future) |
|--------|----------------------|-------------------|
| **Model Size** | Any size that fits on one GPU | Larger than single GPU |
| **Setup Complexity** | Simple (K8s StatefulSet) | Complex (Ray, distributed) |
| **Memory Efficiency** | Wasteful (replicated × 3) | Efficient (shared across GPUs) |
| **Throughput** | High (~16 req/sec for small models) | Medium (~5-10 req/sec) |
| **Latency** | Low (~0.6 sec) | Higher (~1-2 sec) |
| **Fault Tolerance** | Excellent (pod loss = 1/3 throughput) | Poor (shard loss = system down) |
| **Hardware Requirement** | Can be heterogeneous (different GPUs) | Must be homogeneous (same GPUs) |
| **Scaling** | Horizontal (add more pods) | Harder (need matching GPUs) |
| **Implementation Status** | ✅ Active (TinyLlama) | 📋 Planned (Llama-2-7B) |

---

## 🔮 Future: Combining Both

**Hybrid Strategy (Phase 3+)**

```
Fluxibri Inference Cluster:

Deployment 1: TinyLlama (REPLICATION)
├─ 3 replicas (one per GPU node)
├─ Small model, high throughput
└─ Namespace: default

Deployment 2: Llama-2-7B (SHARDING)
├─ Tensor Parallel size: 3 (split across all GPUs)
├─ Large model, single instance
└─ Namespace: large-models

Deployment 3: Mistral-7B (REPLICATION + LoRA)
├─ Base model replicated 3x
├─ Fine-tuned via LoRA (low-rank adaptation)
└─ Namespace: finetuned-models

Routing:
Client requests:
├─ Fast, simple tasks → Route to TinyLlama (replication)
├─ Complex reasoning → Route to Llama-7B (sharding)
└─ Domain-specific → Route to Mistral-LoRA (finetuned)
```

---

## 📚 Key Concepts

**Tensor Parallelism (TP):** Split model weights horizontally (across layers in parallel)
**Pipeline Parallelism (PP):** Split model vertically (split stages sequentially)
**Replication:** Load entire model on multiple nodes
**Distributed Executor:** vLLM's Ray-based coordinator for managing sharded inference
**AllReduce:** Synchronize gradients/activations across distributed GPUs
**Prefix Caching:** Reuse computation for repeated prompt prefixes
**Continuous Batching:** Don't wait for batch to fill, start processing immediately

---

## 🏛️ Generalized Inference Framework (DRY Architecture)

### Design Principles

**DRY (Don't Repeat Yourself):**

- Single source of truth for deployment patterns
- Base templates + Kustomize overlays for backend-specific config
- Shared resource tier definitions across all backends
- Unified tooling for model preload and testing

**Backend Flexibility:**

- Ollama: Fast CPU inference, OpenAI-compatible API
- vLLM: GPU-optimized, high throughput, sharding support
- Exo: P2P distributed inference (experimental)
- Future: LocalAI, llama.cpp, custom backends

### Framework Structure

```text
deploy/k3s/
├── base/
│   └── inference/
│       ├── kustomization.yaml      # Base for all backends
│       ├── deployment.yaml         # Generic deployment template
│       └── base-config.yaml        # Common labels, resources, probes
├── exo/
│   ├── ollama-cpu-deployment.yaml  # Ollama overlay (uses base)
│   ├── vllm-statefulset.yaml      # vLLM overlay (GPU)
│   └── exo-noshard.yaml            # Exo overlay (P2P)
└── config-global.yaml              # Cluster-wide configuration

scripts/ops/
├── preload-inference-models.sh     # Backend-agnostic model loader
├── test-inference-backend.sh       # Unified smoke tests
└── fix-ollama-blob-integrity.sh    # Auto-repair for corrupted downloads
```

### Base Template Usage

**Base Deployment** (`deploy/k3s/base/inference/deployment.yaml`):

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: inference-backend
spec:
  template:
    spec:
      containers:
      - name: backend
        image: placeholder/inference:latest  # Override in overlay
        env:
        - name: MODEL_PATH
          value: /models
        volumeMounts:
        - name: models
          mountPath: /models
      volumes:
      - name: models
        emptyDir: {}  # Override with hostPath/PVC in overlay
```

**Ollama Overlay** (patches base):

```yaml
# deploy/k3s/exo/ollama-cpu-deployment.yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

bases:
- ../../base/inference

patchesStrategicMerge:
- |-
  apiVersion: apps/v1
  kind: Deployment
  metadata:
    name: inference-backend
  spec:
    template:
      spec:
        nodeName: cpu-worker  # Pin to CPU node
        containers:
        - name: backend
          image: ollama/ollama:latest
          env:
          - name: OLLAMA_MODELS
            value: /models
          - name: OLLAMA_NOPRUNE
            value: "1"
        volumes:
        - name: models
          hostPath:
            path: /mnt/local-ssd1/ollama-models
            type: DirectoryOrCreate
```

### Unified Tooling

**Preload Models** (any backend):

```bash
# Ollama (default)
scripts/ops/preload-inference-models.sh --backend ollama --deployment ollama-cpu

# vLLM
scripts/ops/preload-inference-models.sh --backend vllm --deployment vllm-gpu \
  --models "meta-llama/Llama-3.1-8B,mistralai/Mistral-7B"

# Custom model list
scripts/ops/preload-inference-models.sh --config models.txt
```

**Run Tests** (any backend):

```bash
# Ollama
scripts/ops/test-inference-backend.sh --backend ollama

# vLLM
scripts/ops/test-inference-backend.sh --backend vllm --deployment vllm-gpu

# Custom prompt
scripts/ops/test-inference-backend.sh --prompt "Summarize this article..." --tokens 256
```

### Resource Tier System

All backends share standardized resource tiers (defined in `base-config.yaml`):

```yaml
resources:
  minimal:    # Utility pods
    requests: {cpu: 100m, memory: 512Mi}
    limits: {cpu: 500m, memory: 2Gi}

  small:      # Small models (0.5B-1B)
    requests: {cpu: 500m, memory: 2Gi}
    limits: {cpu: 2, memory: 8Gi}

  medium:     # Medium models (3B-7B)
    requests: {cpu: 2, memory: 4Gi}
    limits: {cpu: 8, memory: 16Gi}

  large-cpu:  # Large CPU models (7B-13B)
    requests: {cpu: 4, memory: 8Gi}
    limits: {cpu: 16, memory: 32Gi}

  gpu-enabled: # GPU inference
    requests: {cpu: 1, memory: 4Gi}
    limits: {cpu: 16, memory: 64Gi}
```

### Backend Selection Matrix

| Model Size | Hardware    | Backend     | Config                                |
|------------|-------------|-------------|---------------------------------------|
| 0.5B-1B    | CPU         | Ollama      | `ollama-cpu` on cpu-worker node           |
| 1B-7B      | CPU         | Ollama      | `ollama-cpu` with 8Gi+ RAM node       |
| 3B-13B     | GPU         | Ollama/vLLM | `ollama-gpu` or `vllm-gpu` single node|
| 13B-70B    | Multi-GPU   | vLLM        | Tensor parallel (`TP=2-4`)            |
| 70B+       | GPU Cluster | Exo         | P2P sharding across all GPU nodes     |

### Migration Path

**Phase 1 (Current):** Ollama CPU baseline

- ✅ Deployment persisted with hostPath storage
- ✅ Models: qwen2.5:0.5b, qwen2.5:7b-instruct
- ✅ Smoke tests passing on small model
- ⚠️ Memory-bound for 7B (needs higher-RAM node)

**Phase 2 (Next):** GPU node recovery + vLLM

- 🔧 Fix fluxibriserver BIOS (GPU node blocked)
- 🔧 Deploy vLLM StatefulSet on GPU nodes
- 🔧 Test multi-arch builds (AMD64 ROCm, ARM64 Jetson)
- 🔧 Benchmark CPU vs GPU performance baseline

**Phase 3 (Future):** Distributed sharding

- 📋 Enable tensor parallelism (vLLM TP=3 across GPU nodes)
- 📋 Deploy Exo P2P for dynamic sharding
- 📋 Compare replication vs sharding throughput
- 📋 Production load balancing strategy

---

**References:**

- [vLLM Distributed Inference](https://docs.vllm.ai/en/latest/serving/distributed_serving.html)
- [Ray Distributed Framework](https://docs.ray.io/)
- [Llama 2 Technical Paper](https://arxiv.org/abs/2307.09288)
