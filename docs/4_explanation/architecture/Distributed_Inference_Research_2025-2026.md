---
title: "Distributed Inference Research: State of the Art 2025/2026"
summary: "Survey of modern VRAM/RAM sharing, model sharding, and distributed inference techniques"
updated: 2026-01-04
---

# Distributed Inference Research: State of the Art 2025/2026

## Executive Summary

This document surveys the latest techniques for distributed AI inference on heterogeneous hardware, focusing on VRAM/RAM sharing, automatic model sharding, and low-latency multi-node execution. It informs Fluxibri's distributed inference strategy.

**Key Findings:**
- **Exo** (peer-to-peer) and **vLLM** (cluster) lead production-ready distributed inference
- **Ring Attention** and **FlexGen** enable long-context and memory-constrained scenarios
- **Speculative Decoding** cuts latency by 2-3x with minimal quality loss
- **Network requirements**: 10+ Gbps for tensor parallelism, 1+ Gbps for pipeline parallelism

---

## 1. Architecture Patterns

### 1.1 Tensor Parallelism (Single Node, Multi-GPU)

**When:** Multiple GPUs on same machine (PCIe/NVLink)  
**Latency:** < 10µs inter-GPU  
**Requirement:** High-bandwidth interconnect (NVLink 600 GB/s, PCIe 5.0 128 GB/s)  
**Best For:** Large models (70B+) on single server

**Example:** vLLM on 4x A100 (80GB each)
```bash
vllm serve meta-llama/Llama-3-70b \
  --tensor-parallel-size 4 \
  --dtype auto
```

**Pros:**
- Lowest latency (GPUs share memory via NVLink/PCIe)
- No network overhead

**Cons:**
- Requires expensive multi-GPU server
- Not applicable to heterogeneous consumer devices

**Fluxibri Relevance:** ❌ Not suitable (single-GPU nodes)

---

### 1.2 Pipeline Parallelism (Multi-Node, Sequential Layers)

**When:** Multiple nodes with GPUs, moderate bandwidth network  
**Latency:** 1-5ms per layer hop  
**Requirement:** 1+ Gbps network, preferably 10 Gbps  
**Best For:** Long-running batch jobs, training

**Example:** DeepSpeed Pipeline Parallelism
```python
from deepspeed.pipe import PipelineModule

model = PipelineModule(layers=model_layers,
                       num_stages=4,  # 4 nodes
                       loss_fn=criterion)
```

**Pros:**
- Works on standard Ethernet (1-10 Gbps)
- Scales to many nodes (8-16+)

**Cons:**
- High latency (sequential layer execution)
- Bubble overhead (GPUs idle waiting for data)

**Fluxibri Relevance:** ⚠️ Possible for batch workloads, not real-time

---

### 1.3 Peer-to-Peer Model Sharding (Exo)

**When:** Heterogeneous consumer devices (Laptops, Pis, phones)  
**Latency:** 50-200ms TTFT (first token), then streaming  
**Requirement:** 100+ Mbps network, automatic shard discovery  
**Best For:** Collaborative inference across consumer hardware

**How Exo Works:**
1. **Model Index:** Requires `model.safetensors.index.json` (layer → file mapping)
2. **Auto-Sharding:** Splits model across available nodes based on VRAM/RAM
3. **Dynamic Discovery:** Nodes announce capabilities via DHT (Distributed Hash Table)
4. **Request Routing:** Client sends prompt → coordinator → shard A → shard B → response

**Example:** Llama 3.2 3B across 2x Mac Mini M2 (8GB each)
```bash
# Node 1: Run first 16 layers
exo-node --model llama-3.2-3b --shard-start 0 --shard-end 15

# Node 2: Run last 16 layers
exo-node --model llama-3.2-3b --shard-start 16 --shard-end 31

# Client: Inference automatically routed across shards
curl http://localhost:8080/v1/chat/completions \
  -d '{"model": "llama-3.2-3b", "messages": [...]}'
```

**Pros:**
- Works on consumer hardware (WiFi, Ethernet)
- No manual model splitting required
- Fault-tolerant (nodes can join/leave)

**Cons:**
- Requires shardable models (safetensors index)
- Higher latency than single-node inference

**Fluxibri Relevance:** ✅ Primary strategy (see [deploy/k3s/exo/](../../deploy/k3s/exo/))

---

### 1.4 Memory Offloading (FlexGen, ZeRO)

**When:** Single node, limited VRAM, large model  
**Latency:** 200-500ms TTFT (disk latency)  
**Requirement:** Fast SSD (NVMe), 32+ GB RAM  
**Best For:** Running 70B models on 24GB GPU

**How FlexGen Works:**
- **Layered Storage:** Hot layers (GPU VRAM) → Warm layers (CPU RAM) → Cold layers (SSD)
- **Dynamic Loading:** Fetch next layer from RAM/SSD while current layer executes
- **Compression:** Quantize cold layers (Q4, Q8) to save disk space

**Example:** Llama 70B on 24GB GPU
```bash
python -m flexgen.flex_opt \
  --model meta-llama/Llama-2-70b \
  --gpu-batch-size 1 \
  --percent 20 60 20  # 20% GPU, 60% RAM, 20% SSD
```

**Pros:**
- Run large models on modest hardware
- No network required

**Cons:**
- High latency (disk I/O bottleneck)
- Sequential inference only (no multi-user batching)

**Fluxibri Relevance:** ⚠️ Fallback for single-node large models

---

### 1.5 Speculative Decoding (Draft Model Acceleration)

**When:** Any inference setup, low latency critical  
**Latency Reduction:** 2-3x faster (30ms → 10ms per token)  
**Requirement:** Small draft model (1-7B) + target model (70B)  
**Best For:** Real-time chat, edge devices

**How Speculative Decoding Works:**
1. **Draft Phase:** Small fast model generates N tokens (e.g., 5 tokens)
2. **Verification Phase:** Target model verifies draft in parallel (accepts/rejects each token)
3. **Accept Valid:** Tokens accepted by target model are returned immediately
4. **Reject Invalid:** Re-generate rejected tokens with target model

**Example:** vLLM with speculative decoding
```bash
vllm serve meta-llama/Llama-3-70b \
  --speculative-model TinyLlama-1.1B \
  --num-speculative-tokens 5
```

**Pros:**
- No quality loss (draft verified by target model)
- Works on any hardware (CPU + GPU, or 2x GPU)
- Multiplicative speedup (2-3x)

**Cons:**
- Requires compatible draft model (same tokenizer)
- Adds memory overhead (both models in RAM)

**Fluxibri Relevance:** ✅ High priority for latency-sensitive workloads

---

## 2. Memory Optimization Techniques

### 2.1 Unified Memory Architecture (Apple Silicon, Qualcomm)

**Advantage:** CPU and GPU share same physical RAM (no PCIe copy overhead)  
**Example:** Mac Mini M2 (16GB unified memory)

**Implications:**
- Model runs in system RAM, GPU accesses directly
- No VRAM limit (use all 16GB for model + context)
- Lower latency for CPU↔GPU data transfer

**Fluxibri Optimization:**
- Prefer ARM64 nodes (M-series, Snapdragon) for large context windows
- Use `--unified-memory` flag in Exo

---

### 2.2 Quantization (Reduced Precision)

| Precision | Memory Saving | Quality Loss | Use Case |
|-----------|---------------|--------------|----------|
| **FP16** | 50% vs FP32 | Negligible | GPU inference (default) |
| **Q8_0** (8-bit) | 75% | Minimal | CPU inference, large models |
| **Q4_0** (4-bit) | 87.5% | Slight (5-10% perplexity) | Small devices, extreme memory constraints |
| **Q2_K** (2-bit) | 93.75% | Moderate (15-20% perplexity) | Experimental, low-quality acceptable |

**Recommendation:**
- **GPU nodes:** FP16 (best quality/speed)
- **CPU nodes:** Q8_0 (good quality/speed balance)
- **Edge devices:** Q4_0 (acceptable quality, max throughput)

**Tool:** `llama.cpp` quantization scripts
```bash
python convert-hf-to-gguf.py meta-llama/Llama-3-8B --outtype q4_0
```

---

### 2.3 Context Window Optimization (Ring Attention)

**Problem:** Long contexts (128k+ tokens) exceed VRAM  
**Solution:** Split context across multiple GPUs/nodes, pass attention in ring topology

**How Ring Attention Works:**
1. Split context into chunks (e.g., 4x 32k chunks)
2. Each GPU holds one chunk + computes attention locally
3. Pass KV-cache in ring: GPU0 → GPU1 → GPU2 → GPU3 → GPU0
4. Aggregate attention scores globally

**Example:** LongLLaMA with Ring Attention
```python
# Not production-ready in most frameworks yet
model.generate(..., use_ring_attention=True)
```

**Fluxibri Relevance:** 🔮 Future (Q3 2026), requires low-latency network

---

## 3. Network Requirements

### 3.1 Bandwidth Requirements by Parallelism Type

| Parallelism | Bandwidth (Min) | Bandwidth (Ideal) | Rationale |
|-------------|-----------------|-------------------|-----------|
| **Tensor Parallel** | 10 Gbps | 25+ Gbps (InfiniBand) | High inter-GPU traffic (all-reduce ops) |
| **Pipeline Parallel** | 1 Gbps | 10 Gbps | Moderate (sequential layer activations) |
| **Exo P2P Sharding** | 100 Mbps | 1 Gbps | Low (prompt + generated tokens only) |
| **Single Node** | N/A | N/A | No network required |

### 3.2 Latency Sensitivity

| Use Case | Max Latency | Tolerable Jitter |
|----------|-------------|------------------|
| **Real-time Chat** | 10ms/token | < 5ms |
| **Batch Processing** | 1s/token | < 100ms |
| **Training** | 10s/step | < 1s |

**Implication for Fluxibri:**
- WiFi nodes (1-3ms latency, high jitter) → single-node inference only
- Gigabit Ethernet (< 200µs latency) → Exo P2P sharding OK
- 10 Gbps+ Ethernet (< 50µs latency) → Pipeline parallelism possible

---

## 4. Production-Ready Tools Comparison

| Tool | Parallelism | Network Requirement | Heterogeneous Support | Fluxibri Fit |
|------|-------------|---------------------|----------------------|--------------|
| **Exo** | Peer-to-peer sharding | 100 Mbps+ | ✅ Yes (automatic) | ⭐⭐⭐⭐⭐ Primary |
| **vLLM** | Tensor (single node) | N/A (single server) | ❌ No | ⭐⭐ Fallback (GPU node) |
| **Ray + vLLM** | Pipeline (multi-node) | 1 Gbps+ | ⚠️ Partial (manual setup) | ⭐⭐⭐ Future (Phase 3) |
| **DeepSpeed** | Pipeline, ZeRO | 10 Gbps+ | ❌ No (training-focused) | ⭐ Not suitable |
| **FlexGen** | Offloading (single node) | N/A | ❌ No | ⭐⭐ Fallback (single large model) |
| **Petals** | P2P swarm (Blockchain-style) | 100 Mbps+ | ✅ Yes | ⭐⭐⭐ Research (privacy concerns) |

**Legend:**
- ⭐⭐⭐⭐⭐ Core technology
- ⭐⭐⭐⭐ High priority
- ⭐⭐⭐ Future consideration
- ⭐⭐ Fallback/niche
- ⭐ Not suitable

---

## 5. Fluxibri Strategy (Current + Roadmap)

### Phase 1: Current (Q4 2025)
- ✅ **Exo P2P Sharding:** Primary distributed inference engine
- ✅ **vLLM Single-Node:** GPU fallback on RTX 4090 node
- ✅ **Quantization:** Q4/Q8 for CPU nodes, FP16 for GPU nodes
- ✅ **Shared Model Cache:** RWX `/models` volume (download once, use everywhere)

### Phase 2: Near-Term (Q1 2026)
- [ ] **Speculative Decoding:** 2-3x latency reduction for chat workloads
- [ ] **Dynamic Partitioning:** Automatic shard planning based on node capabilities
- [ ] **Network Topology Detection:** Classify nodes into tiers (WiFi vs Ethernet vs 10Gbps)

### Phase 3: Mid-Term (Q2 2026)
- [ ] **Pipeline Parallelism (Ray + vLLM):** Multi-node 70B+ models on Gigabit LAN
- [ ] **FlexGen Offloading:** Single-node 70B fallback for memory-constrained nodes
- [ ] **Ring Attention:** Long-context (128k+) across multiple nodes

### Phase 4: Long-Term (Q3+ 2026)
- [ ] **Mixture of Experts (MoE):** Conditional routing to specialized models
- [ ] **Federated Inference:** Multi-site collaboration (WAN latency)
- [ ] **Homomorphic Encryption:** Privacy-preserving inference (research)

---

## 6. Implementation Checklist

Based on this research, the following tasks are critical:

**Infrastructure:**
- [x] Exo cluster deployment (K8s manifests in `deploy/k3s/exo/`)
- [ ] Network tier detection script (RTT probing, classify WiFi/Gigabit/10Gbps)
- [ ] Node capability manifest (CPU, GPU, memory, network tier)

**Scheduler:**
- [ ] Capability-aware node selection (filter by VRAM, quantization support)
- [ ] Topology-aware placement (prefer low-latency nodes for distributed inference)
- [ ] SLA enforcement (reject cross-DC tensor parallelism)

**Monitoring:**
- [x] Prometheus metrics for KubeAI, Exo
- [ ] Cross-node bandwidth metrics (`network_topology_bandwidth_gbps`)
- [ ] Distributed inference latency tracking (`model_partition_latency_seconds`)

**Testing:**
- [ ] Benchmark: Llama 70B split across 3x Mac Mini M2 (16GB each)
- [ ] Benchmark: Speculative decoding with TinyLlama draft model
- [ ] Stress test: WiFi node + Gigabit node in same shard (should degrade gracefully)

---

## 7. References

### Papers
- [FlexGen: High-Throughput Generative Inference of Large Language Models with a Single GPU](https://arxiv.org/abs/2303.06865) (2023)
- [Ring Attention with Blockwise Transformers for Near-Infinite Context](https://arxiv.org/abs/2310.01889) (2023)
- [SpecInfer: Accelerating Generative LLM Serving with Speculative Inference and Token Tree Verification](https://arxiv.org/abs/2305.09781) (2023)
- [DeepSpeed-Inference: Enabling Efficient Inference of Transformer Models at Unprecedented Scale](https://arxiv.org/abs/2207.00032) (2022)

### Tools & Repos
- **Exo:** https://github.com/exo-explore/exo
- **vLLM:** https://github.com/vllm-project/vllm
- **FlexGen:** https://github.com/FMInference/FlexGen
- **DeepSpeed:** https://github.com/microsoft/DeepSpeed
- **Petals:** https://github.com/bigscience-workshop/petals (decentralized inference)

### Industry Blog Posts
- vLLM Benchmarks (2024): https://blog.vllm.ai/2024/09/05/perf-update.html
- Hugging Face Distributed Inference: https://huggingface.co/docs/transformers/parallelism

---

## 8. Glossary

- **Tensor Parallelism:** Split model weights across GPUs, compute layers in parallel
- **Pipeline Parallelism:** Split model layers across nodes, compute sequentially
- **Quantization:** Reduce precision (FP32 → FP16 → Q8 → Q4) to save memory
- **Speculative Decoding:** Use small draft model to predict tokens, verify with target model
- **Ring Attention:** Split context across nodes, pass attention in ring topology
- **Unified Memory:** CPU and GPU share same physical RAM (Apple Silicon, Qualcomm)
- **VRAM:** Video RAM (GPU memory), typically 8-80 GB on consumer/prosumer GPUs
- **TTFT:** Time To First Token (latency before first generated token)

---

*Last updated: 2026-01-04*  
*Maintainer: Fluxibri Research Team*
