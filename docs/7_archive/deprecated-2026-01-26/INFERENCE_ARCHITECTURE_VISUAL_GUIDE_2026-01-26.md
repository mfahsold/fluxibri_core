---
title: "Inference Architecture Quick Visual Guide"
summary: "Visual diagrams and quick reference for current vs future inference setup"
updated: 2026-01-08
---

# Inference Architecture - Quick Visual Guide

## Current Setup (Phase 2b): Replicated Inference

### High-Level Architecture

```
┌─────────────────────────────────────────────────────────┐
│                    CLIENT                                │
│            (curl, Python, OpenAI client)                │
└──────────────────────┬──────────────────────────────────┘
                       │
                       │ POST /v1/chat/completions
                       │ (port 8000)
                       ▼
┌─────────────────────────────────────────────────────────┐
│          K8s Service (exo-vllm-api)                      │
│          Load Balancer: Round-robin                      │
└──────────────────────┬──────────────────────────────────┘
                       │
        ┌──────────────┼──────────────┐
        │              │              │
        ▼              ▼              ▼
    ┌────────┐    ┌────────┐    ┌────────┐
    │ Pod-0  │    │ Pod-1  │    │ Pod-2  │
    │ (AMD)  │    │(Jetson)│    │(T14s)  │
    └────────┘    └────────┘    └────────┘
        │              │              │
    TinyLlama      TinyLlama      TinyLlama
    1.1B FULL      1.1B FULL      1.1B FULL
        │              │              │
    GPU Memory    GPU Memory    GPU Memory
    ~3GB used     ~3GB used     ~3GB used
        │              │              │
        └──────────────┼──────────────┘
                       │
                       │ Response
                       ▼
                   CLIENT
```

### Per-Pod Inference Pipeline

```
Pod-0 (AMD64, <NFS_SERVER_IP>):
─────────────────────────────

Request arrives: {"messages": [{"role": "user", "content": "Hello"}]}
    ↓
1. MODEL LOADING (only first time)
   └─ Check if "TinyLlama-1.1B-Chat-v1.0" in GPU memory
      ├─ If NO: Download from HuggingFace + load to GPU (~2-3 min)
      └─ If YES: Skip (already loaded, cached)
    ↓
2. TOKENIZATION (fast)
   └─ Convert "Hello" → Token IDs [1, 15043]
    ↓
3. FORWARD PASS (GPU compute)
   ├─ Input tokens (shape: [1, 2])
   ├─ Through 24 transformer layers
   ├─ Update KV cache for next token
   └─ Output logits for next token position
    ↓
4. TOKEN GENERATION (autoregressive)
   ├─ Sample next token from logits
   ├─ Add to sequence
   ├─ Repeat until [STOP] token or max_tokens
   └─ Total tokens generated: ~50 tokens (for this example)
    ↓
5. DECODE (fast)
   └─ Convert token IDs [1, 15043, 29915, ...] → Text "Hello, how are you?"
    ↓
6. RETURN RESPONSE
   └─ {"choices": [{"message": {"content": "Hello, how are you?"}}]}

TOTAL TIME: ~2 seconds (AMD) / ~4 seconds (Jetson) / ~10 seconds (T14s CPU)
```

### Load Distribution (20 concurrent requests)

```
Scenario: 20 requests arrive at same time
Load Balancer: Round-robin

Request 1  → Pod-0 (Queue: 1)
Request 2  → Pod-1 (Queue: 1)
Request 3  → Pod-2 (Queue: 1)
Request 4  → Pod-0 (Queue: 2)
Request 5  → Pod-1 (Queue: 2)
Request 6  → Pod-2 (Queue: 2)
...
Request 19 → Pod-0 (Queue: 7)
Request 20 → Pod-1 (Queue: 7)

Processing (sequential per pod):
Pod-0: Request 1 (2s) → Request 4 (2s) → Request 7 (2s) ... → Request 19 (2s)
       Total: 7 requests × 2s = 14 seconds
Pod-1: Request 2 (4s) → Request 5 (4s) → Request 8 (4s) ... → Request 20 (4s)
       Total: 7 requests × 4s = 28 seconds
Pod-2: Request 3 (10s) → Request 6 (10s) → Request 9 (10s) ... → Request 18 (10s)
       Total: 7 requests × 10s = 70 seconds

Cluster throughput: 20 requests / 70 seconds = 0.29 req/sec (bottleneck: Pod-2 CPU)
```

### Memory Layout (Per Pod)

```
GPU Memory (e.g., 16GB on AMD64):
┌────────────────────────────────────┐
│ TinyLlama-1.1B Model Weights       │  ~2.2 GB
│ (24 transformer layers, embedding) │
├────────────────────────────────────┤
│ KV Cache (for current sequence)    │  ~0.2 GB
│ (stores context for reuse)         │
├────────────────────────────────────┤
│ Activations (intermediate tensors) │  ~0.5 GB
│ (computed during inference)        │
├────────────────────────────────────┤
│ Workspace / Temporary buffers      │  ~0.1 GB
├────────────────────────────────────┤
│ FREE SPACE                         │  ~13.0 GB
└────────────────────────────────────┘

GPU Utilization: 3GB / 16GB = 18.75% (very low)
Headroom: 13GB available (room for larger batch or model)
```

---

## Future Setup (Phase 2c+): Sharded Inference

### Tensor Parallel (TP-3): Split Weights

```
Llama-2-7B Model (doesn't fit on single GPU: 15GB > 16GB)
Solution: Split weights across 3 GPUs (Tensor Parallelism)

Model Weights Distribution:
┌─────────────────────────────────────────────────────────┐
│  COMPLETE MODEL (15 GB, 7 Billion params)               │
│  Llama-2-7B                                              │
└──────────────────────┬──────────────────────────────────┘
                       │
        ┌──────────────┼──────────────┐
        │              │              │
        ▼              ▼              ▼
    ┌────────┐    ┌────────┐    ┌────────┐
    │ Pod-0  │    │ Pod-1  │    │ Pod-2  │
    │GPU Mem │    │GPU Mem │    │GPU Mem │
    │ 5.5GB  │    │ 5.5GB  │    │ 5.5GB  │
    │(Weights│    │(Weights│    │(Weights│
    │ only)  │    │ only)  │    │ only)  │
    └────────┘    └────────┘    └────────┘

For each layer:
┌──────────────────────────────────────────────┐
│ Linear Layer (input @ weight → output)       │
└──────────────────────────────────────────────┘
          │
        Split
          │
    ┌─────┼─────┐
    │     │     │
Pod-0     Pod-1  Pod-2

Input vector (4096,) → Each pod does slice @ its weights → AllReduce Sync

Example (MLP layer):
┌──────────────────────────────────────────────────────┐
│ Input: (batch_size=1, seq_len=1, hidden=4096)       │
├──────────────────────────────────────────────────────┤
│ Dense1: (4096, 11008)                               │
│   Pod-0 @ [0:3669, :]    → Output (1, 1, 3669)      │
│   Pod-1 @ [3669:7338, :] → Output (1, 1, 3669)      │
│   Pod-2 @ [7338:11008, :] → Output (1, 1, 3670)     │
│ AllReduce Sync (concatenate): (1, 1, 11008)         │
├──────────────────────────────────────────────────────┤
│ Activation (ReLU/SwiGLU)                            │
├──────────────────────────────────────────────────────┤
│ Dense2: (11008, 4096)                               │
│ [Similar split across 3 pods]                       │
│ AllReduce Sync: (1, 1, 4096)                        │
└──────────────────────────────────────────────────────┘
```

### Timeline: Tensor Parallel Processing

```
Inference of 1 token with TP-3 (Llama-2-7B):

Time →

Pod-0: [LAYER 0] → [Sync] → [LAYER 1] → [Sync] → ... → [LAYER 31] → [Sync]
Pod-1: [LAYER 0] → [Sync] → [LAYER 1] → [Sync] → ... → [LAYER 31] → [Sync]
Pod-2: [LAYER 0] → [Sync] → [LAYER 1] → [Sync] → ... → [LAYER 31] → [Sync]

Communication overhead:
├─ Layer-wise AllReduce: ~5ms per sync
├─ 32 layers × 5ms = 160ms overhead per token
├─ Token generation: ~200ms (actual compute)
├─ Total per token: ~360ms (vs ~400ms single-GPU)
└─ Overall speedup: ~10% (marginal, mostly communication overhead)

But: Can now fit 7B model (single-GPU: impossible)
```

### Pipeline Parallel (PP-3): Split Layers

```
Alternative to Tensor Parallel (still experimental in vLLM):

Llama-2-7B → 32 layers
├─ Pod-0: Layers 0-10 (embedding, first 10 attention/MLP blocks)
├─ Pod-1: Layers 11-21 (middle attention/MLP blocks)
└─ Pod-2: Layers 22-31 (final attention/MLP blocks, LM head)

Processing flow:
Pod-0 computes layers 0-10
    ↓ (send hidden states to Pod-1)
Pod-1 computes layers 11-21
    ↓ (send hidden states to Pod-2)
Pod-2 computes layers 22-31, produces logits
    ↓ (can send back to Pod-0 if next token needed)

Latency: Similar to single GPU (layers sequential anyway)
Memory: 7GB / 3 = ~2.3GB per pod (much better!)
```

---

## 🔀 Request Routing Comparison

### Current (Replication)

```
Request from Client:
│
├─ Load Balancer
│  └─ Round-robin policy
│     └─ "Which pod gets this request?"
│
├─ Pod Selection:
│  └─ Pod-0, Pod-1, or Pod-2 (simple)
│
└─ Response:
   └─ From whichever pod processed it

Network cost: 1 request → 1 response (minimal)
Pod independence: 100% (pods don't need to talk)
```

### Future (Sharding)

```
Request from Client:
│
├─ vLLM Router Service
│  └─ "Route to sharded inference endpoint"
│
├─ Distributed Executor (Ray)
│  └─ Coordinates all 3 pods
│
├─ Pod Orchestration (All 3 must participate):
│  ├─ Pod-0: Process input → layers 0-10
│  ├─ Pod-1: layers 11-21
│  └─ Pod-2: layers 22-31 → produce output
│
├─ Synchronization points:
│  ├─ AllReduce at layer boundaries (5ms each)
│  ├─ × 32 layers = 160ms overhead
│  └─ Total: 200ms compute + 160ms communication
│
└─ Response:
   └─ From primary pod (Pod-0)

Network cost: Multiple messages between pods (higher overhead)
Pod interdependency: High (failure of any pod = system down)
Requires: Homogeneous GPUs, Ray cluster setup
```

---

## 📊 Performance Comparison

### Throughput (requests/second)

```
Model: TinyLlama-1.1B (current)
├─ Single Pod: 0.5 req/sec
├─ 3 Pods (Replication): 1.5 req/sec ✓ (current setup)
└─ 3 Pods (Sharding): N/A (doesn't make sense for 1.1B)

Model: Llama-2-7B (future)
├─ Single Pod: Can't fit! (15GB > 16GB GPU)
├─ 3 Pods (Replication): 1.5 req/sec ✓ (memory still too much)
└─ 3 Pods (TP-3): 0.8 req/sec (due to AllReduce sync) ✓ (future upgrade path)
```

### Latency (seconds per request)

```
TinyLlama-1.1B:
├─ AMD64 (Pod-0): 2.0s
├─ Jetson (Pod-1): 4.0s
├─ T14s CPU (Pod-2): 10.0s
└─ With queue: 2.0s + queue_wait_time

Llama-2-7B (TP-3):
├─ Compute: 1.0s
├─ Communication: 0.16s (AllReduce overhead)
├─ Per-pod latency: ~1.16s (faster than single-GPU due to parallelism!)
└─ With queue: 1.16s + queue_wait_time
```

### Memory Efficiency

```
TinyLlama-1.1B:
├─ Single Pod: 3GB / 16GB = 18.75% utilization
├─ Replication (3 pods): 9GB / 48GB = 18.75% (wasteful!)
└─ Total cluster memory wasted: 39GB available

Llama-2-7B (TP-3):
├─ Per Pod: 5.5GB / 16GB = 34.4% utilization
├─ Sharding (3 pods): 16.5GB / 48GB = 34.4% (better)
└─ Total cluster memory saved: 31.5GB available (vs 45GB for replication)
```

---

## 🎯 Decision Matrix

**Use Replication When:**
- ✓ Model fits on single GPU
- ✓ Want high throughput (multiple independent requests)
- ✓ Want fault tolerance (loss of one pod ≠ system down)
- ✓ Have heterogeneous hardware (different GPU types)
- ✓ Care about latency per single request

**Use Sharding When:**
- ✓ Model too large for single GPU
- ✓ Want to fit model on cluster (not replicate everywhere)
- ✓ OK with higher latency due to communication
- ✓ Have homogeneous hardware (all same GPU type)
- ✓ Care about total throughput (efficiency > individual request latency)

---

## 📝 Summary

```
┌────────────────────────────────────────────────────────┐
│            FLUXIBRI INFERENCE STRATEGY                 │
├────────────────────────────────────────────────────────┤
│                                                        │
│ Phase 2b (NOW):  TinyLlama-1.1B × 3 (Replication)     │
│                  • Simple, fast, fault-tolerant       │
│                  • 1.5 req/sec throughput             │
│                  • ~2 sec latency (AMD) to 10s (CPU)  │
│                                                        │
│ Phase 2c (NEXT): Upgrade to Llama-2-7B               │
│                  → Switch to TP-3 (Sharding)          │
│                  → 0.8 req/sec (communication overhead)│
│                  → ~1.2 sec latency (homogeneous)     │
│                                                        │
│ Phase 3+ (FUTURE): Multi-model cluster               │
│                    ├─ TinyLlama (replication)         │
│                    ├─ Llama-7B (sharding)             │
│                    └─ Mixtral-8×7B (mixture experts)  │
│                                                        │
└────────────────────────────────────────────────────────┘
```

---

**For detailed explanation, see:** [INFERENCE_ARCHITECTURE_AND_SHARDING.md](../4_explanation/INFERENCE_ARCHITECTURE_AND_SHARDING.md)
