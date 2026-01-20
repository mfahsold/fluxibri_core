---
title: "Heterogeneous Distributed Inference Swarm Design"
updated: 2026-01-09
---

# Heterogeneous Distributed Inference Swarm Design

**Date:** 2025-11-10
**Objective:** Experimental distributed inference across heterogeneous hardware (CPU, GPU, NPU)
**Status:** Design Phase

---

## Executive Summary

This document outlines the design and implementation of a **heterogeneous distributed inference swarm** that can utilize:
- ✅ **GPU nodes:** NVIDIA RTX 4090 (FluxibriServer) - High VRAM, fast inference
- ✅ **NPU/GPU edge:** Jetson Nano (Tegra X1) - Low power, edge inference
- ✅ **CPU nodes:** Raspberry Pi workers (ARM64) - General compute, layer hosting
- ✅ **x86 CPU:** ThinkPad (optional) - Development/testing

**Key Goal:** Run models **too large for any single node** by sharding layers across heterogeneous hardware.

---

## Architecture Overview

### Hybrid Approach: vLLM + Petals + FlexGen

We'll implement a **three-tier inference system**:

```
┌─────────────────────────────────────────────────────────────────┐
│                    USER REQUEST LAYER                            │
│  OpenWebUI → Exo API → Select inference strategy                │
└────────────┬────────────────────────────────────────────────────┘
             │
    ┌────────┴────────┬──────────────────┬─────────────────┐
    │                 │                  │                 │
    ▼                 ▼                  ▼                 ▼
┌────────┐      ┌──────────┐      ┌──────────┐     ┌──────────┐
│ Tier 1 │      │ Tier 2   │      │ Tier 3   │     │ Tier 4   │
│ Exo    │      │ Petals   │      │ FlexGen  │     │ Ollama   │
│ (Fast) │      │ (Large)  │      │ (Memory  │     │ (CPU)    │
│ P2P    │      │          │      │  Offload)│     │          │
└────────┘      └──────────┘      └──────────┘     └──────────┘
│               │                  │                 │
▼               ▼                  ▼                 ▼
All GPUs      All nodes        FluxibriServer      Pi nodes
7-34B         70B+ models      34-70B single       1-7B
Distributed   CPU+GPU+NPU      GPU+CPU+SSD         CPU only
<100ms        500-2000ms       200-500ms           1-3s
```

---

## Tier Breakdown

### Tier 1: vLLM (Fast GPU Inference) - CURRENT
**Models:** 7B - 34B (with quantization)
**Hardware:** RTX 4090 only
**Latency:** <100ms TTFT
**Use cases:** Production chat, code completion, real-time
**Status:** ✅ Already deployed

---

### Tier 2: Petals (Distributed Large Models) - TO DEPLOY
**Models:** 70B+ (e.g., Llama-3-70B, Falcon-180B)
**Hardware:** ALL nodes contribute
**Latency:** 500-2000ms TTFT
**Use cases:** Complex reasoning, research, batch processing

#### Architecture

```
┌─────────────────────────────────────────────────────────────┐
│              Petals DHT (Distributed Hash Table)             │
│  Peer discovery, layer routing, fault tolerance              │
└──────┬────────────────────┬────────────────────┬─────────────┘
       │                    │                    │
   ┌───▼────┐          ┌────▼────┐         ┌────▼─────┐
   │ Node 1 │          │ Node 2  │         │ Node 3   │
   │ GPU    │          │ NPU     │         │ CPU      │
   │ (4090) │          │ (Tegson)│         │ (Pi)     │
   ├────────┤          ├─────────┤         ├──────────┤
   │Layers  │          │Layers   │         │Layers    │
   │0-20    │──────────│21-45    │─────────│46-79     │
   │        │ Forward  │         │ Forward │          │
   │24GB    │   pass   │4GB      │  pass   │8GB       │
   │VRAM    │          │Unified  │         │RAM       │
   └────────┘          └─────────┘         └──────────┘
```

**Layer Distribution Strategy:**
- **GPU node (4090):** Early layers (0-20) - High compute, large batch
- **NPU node (Jetson):** Middle layers (21-45) - Optimized for matrix ops
- **CPU nodes (Pi):** Late layers (46-79) - Lower compute requirements

---

### Tier 3: FlexGen (GPU+CPU+Disk Offload) - EXPERIMENTAL
**Models:** 30-70B on single node with limited VRAM
**Hardware:** FluxibriServer (GPU + 48GB RAM + NVMe)
**Latency:** 200-500ms TTFT
**Use cases:** Large models when Petals unavailable

**How it works:**
- Model layers stored on: GPU VRAM (hot) → RAM (warm) → SSD (cold)
- Dynamically loads layers as needed during inference
- Trade latency for memory efficiency

```bash
# Example: Run Llama-70B on 24GB GPU using FlexGen
python -m flexgen.flex_opt \
  --model facebook/opt-66b \
  --gpu-batch-size 1 \
  --percent 100 20 80 0 100 0  # GPU%, CPU%, Disk%
```

---

### Tier 4: Ollama (CPU-only small models) - CURRENT
**Models:** 1-7B quantized
**Hardware:** Pi workers
**Latency:** 1-3s TTFT
**Use cases:** Offline inference, edge devices
**Status:** ✅ Already deployed (qwen2-5-0-5b-ollama)

---

## Hardware Capabilities Matrix

| Node | IP | CPU | RAM | GPU/NPU | Petals Role | vLLM | Ollama | FlexGen |
|------|-----|-----|-----|---------|-------------|------|--------|---------|
| FluxibriServer | 192.168.1.215 | x86 8-core+ | 48GB | RTX 4090 24GB | ✅ Primary GPU | ✅ Primary | ❌ | ✅ Offload |
| Jetson Nano | 192.168.1.155 | ARM 4-core | 4GB | Tegra X1 (128 CUDA) | ✅ NPU layers | ❌ Too small | ✅ Quantized | ❌ |
| Pi Master | 192.168.1.12 | ARM 4-core | 8GB | None | ✅ CPU layers | ❌ | ✅ Small | ❌ |
| Pi Worker | 192.168.1.220 | ARM 4-core | ?GB | None | ✅ CPU layers | ❌ | ✅ Small | ❌ |
| ThinkPad | 192.168.1.37 | x86 4-core | 16GB? | None | ⚠️ Optional | ❌ | ✅ Dev | ⚠️ Dev |

---

## Implementation Roadmap

### Phase 1: Petals Core Deployment (Week 1)

#### 1.1 Deploy Petals Server on FluxibriServer (GPU node)
```bash
# On FluxibriServer (192.168.1.215)
ssh codeai@192.168.1.215

# Install Petals
pip install petals

# Run initial peer (master node for swarm)
python -m petals.cli.run_server \
  --model meta-llama/Llama-2-70b-chat-hf \
  --device cuda \
  --torch_dtype float16 \
  --num_blocks 20 \
  --host_maddrs /ip4/0.0.0.0/tcp/31337 \
  --public_name FluxibriServer-GPU \
  --dht_prefix llama-70b-fluxibri \
  2>&1 | tee /var/log/petals-gpu.log
```

**Result:** FluxibriServer hosts layers 0-20 (first 20 transformer blocks)

#### 1.2 Deploy Petals Server on Jetson Nano (NPU node)
```bash
# On Jetson Nano (192.168.1.155)
ssh codeaijetson@192.168.1.155

# Install Petals (use ARM-optimized builds)
pip install petals

# Get initial peer address from FluxibriServer logs
INITIAL_PEER="/ip4/192.168.1.215/tcp/31337/p2p/12D3KooW..."

# Join swarm
python -m petals.cli.run_server \
  --model meta-llama/Llama-2-70b-chat-hf \
  --device cuda \
  --torch_dtype float16 \
  --num_blocks 25 \
  --initial_peers $INITIAL_PEER \
  --public_name Jetson-NPU \
  --dht_prefix llama-70b-fluxibri \
  2>&1 | tee /var/log/petals-npu.log
```

**Result:** Jetson hosts layers 21-45

#### 1.3 Deploy Petals Server on Pi Nodes (CPU)
```bash
# On Pi Master (192.168.1.12)
ssh codeai@192.168.1.12

# Install Petals
pip install petals

# Join swarm (CPU mode)
python -m petals.cli.run_server \
  --model meta-llama/Llama-2-70b-chat-hf \
  --device cpu \
  --torch_dtype float32 \
  --num_blocks 34 \
  --initial_peers $INITIAL_PEER \
  --public_name Pi-Master-CPU \
  --dht_prefix llama-70b-fluxibri \
  2>&1 | tee /var/log/petals-cpu.log
```

**Result:** Pi hosts layers 46-79 (final layers)

---

### Phase 2: Client Integration (Week 2)

#### 2.1 Create Unified Inference Router

```python
# File: /home/codeai/fluxibri_core/internal/inference/router.py

from enum import Enum
from typing import Optional
import httpx
from petals import AutoDistributedModelForCausalLM
from transformers import AutoTokenizer

class InferenceTier(Enum):
    VLLM_FAST = "vllm"           # <10B models, <100ms
    PETALS_LARGE = "petals"      # 70B+ models, ~1s
    FLEXGEN_MEDIUM = "flexgen"   # 30-70B, 200-500ms
    OLLAMA_CPU = "ollama"        # 1-7B CPU, 1-3s

class InferenceRouter:
    def __init__(self):
        self.vllm_endpoint = "http://kubeai.kubeai-system.svc.cluster.local"
        self.petals_initial_peers = [
            "/ip4/192.168.1.215/tcp/31337/p2p/..."
        ]
        self.petals_dht_prefix = "llama-70b-fluxibri"

    def select_tier(self, model_name: str, max_latency_ms: int) -> InferenceTier:
        """Select optimal inference tier based on model size and latency budget."""
        if "70b" in model_name.lower() or "180b" in model_name.lower():
            return InferenceTier.PETALS_LARGE
        elif "34b" in model_name.lower() and max_latency_ms > 200:
            return InferenceTier.FLEXGEN_MEDIUM
        elif max_latency_ms < 100:
            return InferenceTier.VLLM_FAST
        else:
            return InferenceTier.OLLAMA_CPU

    async def generate(self,
                      prompt: str,
                      model: str,
                      max_latency_ms: int = 1000,
                      **kwargs) -> str:
        """Route inference request to appropriate backend."""
        tier = self.select_tier(model, max_latency_ms)

        if tier == InferenceTier.VLLM_FAST:
            return await self._vllm_generate(prompt, model, **kwargs)
        elif tier == InferenceTier.PETALS_LARGE:
            return await self._petals_generate(prompt, model, **kwargs)
        elif tier == InferenceTier.OLLAMA_CPU:
            return await self._ollama_generate(prompt, model, **kwargs)
        else:
            raise NotImplementedError(f"Tier {tier} not yet implemented")

    async def _vllm_generate(self, prompt: str, model: str, **kwargs) -> str:
        """Use KubeAI/vLLM for fast GPU inference."""
        async with httpx.AsyncClient() as client:
            response = await client.post(
                f"{self.vllm_endpoint}/v1/completions",
                json={
                    "model": model,
                    "prompt": prompt,
                    "max_tokens": kwargs.get("max_tokens", 512),
                    "temperature": kwargs.get("temperature", 0.7),
                }
            )
            return response.json()["choices"][0]["text"]

    async def _petals_generate(self, prompt: str, model: str, **kwargs) -> str:
        """Use Petals swarm for large distributed models."""
        # Load tokenizer
        tokenizer = AutoTokenizer.from_pretrained(model)

        # Connect to distributed model
        distributed_model = AutoDistributedModelForCausalLM.from_pretrained(
            model,
            dht_prefix=self.petals_dht_prefix,
            initial_peers=self.petals_initial_peers,
        )

        # Generate
        inputs = tokenizer(prompt, return_tensors="pt")
        outputs = distributed_model.generate(
            **inputs,
            max_new_tokens=kwargs.get("max_tokens", 512),
            temperature=kwargs.get("temperature", 0.7),
        )

        return tokenizer.decode(outputs[0], skip_special_tokens=True)

    async def _ollama_generate(self, prompt: str, model: str, **kwargs) -> str:
        """Use Ollama for CPU-based small models."""
        # Route to Ollama service in K3s
        async with httpx.AsyncClient() as client:
            response = await client.post(
                "http://ollama.kubeai-system.svc.cluster.local:11434/api/generate",
                json={
                    "model": model,
                    "prompt": prompt,
                    "stream": False,
                }
            )
            return response.json()["response"]
```

#### 2.2 Deploy Router as K8s Service

```yaml
# File: /home/codeai/fluxibri_core/deploy/k3s/inference-router.yaml

apiVersion: v1
kind: ConfigMap
metadata:
  name: inference-router-config
  namespace: kubeai-system
data:
  config.yaml: |
    tiers:
      vllm:
        endpoint: http://kubeai.kubeai-system.svc.cluster.local
        models: ["qwen2.5-7b", "llama-3-8b", "codellama-13b"]
      petals:
        dht_prefix: llama-70b-fluxibri
        initial_peers:
          - /ip4/192.168.1.215/tcp/31337/p2p/PLACEHOLDER
        models: ["llama-2-70b-chat", "falcon-180b"]
      ollama:
        endpoint: http://ollama.kubeai-system.svc.cluster.local:11434
        models: ["qwen2.5-0.5b", "tinyllama-1.1b"]

---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: inference-router
  namespace: kubeai-system
spec:
  replicas: 2
  selector:
    matchLabels:
      app: inference-router
  template:
    metadata:
      labels:
        app: inference-router
    spec:
      containers:
      - name: router
        image: registry.registry.svc.cluster.local:5000/inference-router:latest
        ports:
        - containerPort: 8000
        env:
        - name: CONFIG_PATH
          value: /config/config.yaml
        volumeMounts:
        - name: config
          mountPath: /config
      volumes:
      - name: config
        configMap:
          name: inference-router-config

---
apiVersion: v1
kind: Service
metadata:
  name: inference-router
  namespace: kubeai-system
spec:
  selector:
    app: inference-router
  ports:
  - port: 8000
    targetPort: 8000
  type: ClusterIP

---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: inference-router
  namespace: kubeai-system
spec:
  ingressClassName: traefik
  rules:
  - host: ai.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: inference-router
            port:
              number: 8000
```

---

### Phase 3: Monitoring & Optimization (Week 3)

#### 3.1 Petals-Specific Metrics

**Custom ServiceMonitor for Petals:**

```yaml
# File: /home/codeai/fluxibri_core/deploy/k3s/petals-monitoring.yaml

apiVersion: v1
kind: Service
metadata:
  name: petals-gpu-metrics
  namespace: kubeai-system
  labels:
    app: petals
    node: gpu
spec:
  type: ClusterIP
  clusterIP: None  # Headless service
  selector:
    # Point to external Petals server (not in K8s)
  ports:
  - name: metrics
    port: 8080
    targetPort: 8080

---
apiVersion: v1
kind: Endpoints
metadata:
  name: petals-gpu-metrics
  namespace: kubeai-system
subsets:
- addresses:
  - ip: 192.168.1.215  # FluxibriServer external IP
  ports:
  - name: metrics
    port: 8080

---
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: petals-swarm
  namespace: kubeai-system
  labels:
    prometheus: kube-prometheus
spec:
  selector:
    matchLabels:
      app: petals
  endpoints:
  - port: metrics
    interval: 30s
    path: /health
```

**Metrics to track:**
- Swarm peer count
- Layers hosted per node
- Inference latency per layer
- Network throughput between nodes
- DHT lookup times

---

### Phase 4: Advanced Features (Week 4+)

#### 4.1 Dynamic Layer Rebalancing

**Problem:** GPU node goes offline → layers need to migrate

**Solution:** Petals auto-rebalances, but we can optimize:

```python
# File: scripts/petals/rebalance_layers.py

import asyncio
from petals import DistributedBloomForCausalLM

async def monitor_swarm_health():
    """Monitor swarm and trigger rebalancing if nodes fail."""
    while True:
        swarm_status = get_swarm_status()

        if swarm_status['gpu_node_down']:
            # GPU node down, reduce batch size on CPU nodes
            await reduce_batch_size(['pi-master', 'pi-worker-1'])

        if swarm_status['peer_count'] < 3:
            # Not enough peers, alert
            send_alert("Petals swarm degraded: only 2 peers available")

        await asyncio.sleep(60)
```

#### 4.2 Hybrid Inference (vLLM prefill + Petals decode)

**Idea:** Use fast GPU (vLLM) for prompt processing, distributed swarm for generation

```python
async def hybrid_inference(prompt: str, model: str):
    """Use vLLM for prefill, Petals for decode."""

    # Step 1: Fast prefill on GPU (vLLM)
    kv_cache = await vllm_prefill(prompt, model)

    # Step 2: Distributed decode on Petals
    output = await petals_decode(kv_cache, max_tokens=512)

    return output
```

**Benefit:** ~50% latency reduction (fast prefill, distributed long-context generation)

---

## Alternative Technologies to Consider

### 1. **FlexGen** (Stanford)
- **Pros:** Single-node, GPU+CPU+Disk offload, no network needed
- **Cons:** Slower than Petals, doesn't utilize cluster
- **Use case:** Fallback when Petals unavailable

**Installation:**
```bash
git clone https://github.com/FMInference/FlexGen
cd FlexGen
pip install -e .
```

### 2. **Alpa** (Berkeley)
- **Pros:** Automatic parallelization, heterogeneous support
- **Cons:** Requires JAX, complex setup
- **Status:** Research-stage

### 3. **DeepSpeed Inference**
- **Pros:** Tensor parallelism, pipeline parallelism
- **Cons:** Requires homogeneous GPUs (all NVIDIA or all AMD)
- **Status:** Not suitable for CPU+GPU+NPU mix

### 4. **LLM-Swarm** (HuggingFace, new)
- **Pros:** Modern alternative to Petals, better fault tolerance
- **Cons:** Early stage, fewer models supported
- **Status:** Monitor for future migration

---

## Testing & Validation

### Test 1: Swarm Formation
```bash
# Verify all nodes joined Petals DHT
python test_swarm_connectivity.py
# Expected: 3-4 peers visible, all layers accounted for
```

### Test 2: Latency Benchmark
```python
import time
from petals import AutoDistributedModelForCausalLM

model = AutoDistributedModelForCausalLM.from_pretrained(
    "meta-llama/Llama-2-70b-chat-hf",
    dht_prefix="llama-70b-fluxibri",
    initial_peers=[...],
)

prompt = "Explain quantum computing in simple terms:"

start = time.time()
output = model.generate(..., max_new_tokens=512)
latency = time.time() - start

print(f"TTFT: {latency * 1000:.0f}ms")
# Target: <2000ms for 70B model
```

### Test 3: Fault Tolerance
```bash
# Kill GPU node mid-inference
ssh codeai@192.168.1.215 "killall python3"

# Inference should continue (slower) on CPU nodes
# Expected: Request completes, latency increases 2-3x
```

### Test 4: Resource Utilization
```bash
# GPU utilization
ssh codeai@192.168.1.215 "nvidia-smi dmon -s u"
# Target: 70-90% GPU utilization during inference

# CPU utilization on Pi
ssh codeai@192.168.1.12 "top -b -n 1 | grep python"
# Target: 300-400% CPU (using all 4 cores)

# NPU on Jetson
ssh codeaijetson@192.168.1.155 "tegrastats"
# Target: GR3D (GPU) at 80%+
```

---

## Cost-Benefit Analysis

### Hardware Utilization

| Scenario | vLLM Only | Petals Swarm | Benefit |
|----------|-----------|--------------|---------|
| **7B model** | 24GB GPU (100%) | 24GB GPU (100%) | No change |
| **70B model** | ❌ Impossible (35GB needed) | ✅ 24GB GPU + 12GB RAM distributed | **Can run 70B!** |
| **Latency (7B)** | 80ms | 150ms | 1.9x slower |
| **Latency (70B)** | N/A | 1500ms | ✅ Usable |
| **Idle hardware** | Pi unused (0%) | Pi hosting layers (80%) | **4x better utilization** |

### When to Use Each Tier

| Use Case | Recommended Tier | Rationale |
|----------|------------------|-----------|
| Production chat (Qwen-7B) | vLLM | <100ms latency required |
| Code completion (CodeLlama-13B) | vLLM | Fast iteration |
| Complex reasoning (Llama-70B) | Petals | Only way to run 70B |
| Research experiments | Petals | Can try any model size |
| Edge offline (embedded) | Ollama | No network needed |
| Batch processing | Petals | Latency-tolerant, utilize all nodes |

---

## Security & Isolation

### Network Isolation

**Problem:** Petals uses P2P, might expose nodes to external DHT

**Solution:** Private DHT prefix + firewall

```bash
# On all nodes: Block external Petals DHT traffic
sudo iptables -A INPUT -p tcp --dport 31337 -s 192.168.1.0/24 -j ACCEPT
sudo iptables -A INPUT -p tcp --dport 31337 -j DROP

# Use unique DHT prefix
--dht_prefix fluxibri-private-$(openssl rand -hex 8)
```

---

## Migration Path

### Current State → Target State

**Phase 1 (Current):**
```
vLLM (7B-34B on GPU) ✅
Ollama (1-7B on CPU) ✅
```

**Phase 2 (Week 1-2):**
```
vLLM (7B-34B on GPU) ✅
Petals (70B+ distributed) 🚧 Deploy
Ollama (1-7B on CPU) ✅
```

**Phase 3 (Week 3-4):**
```
vLLM (7B-34B on GPU) ✅
Petals (70B+ distributed) ✅
Inference Router (auto-select) 🚧 Deploy
Monitoring (Petals metrics) 🚧 Deploy
Ollama (1-7B on CPU) ✅
```

**Phase 4 (Month 2):**
```
All above ✅
FlexGen (30-70B fallback) 🚧 Experimental
Hybrid inference (vLLM+Petals) 🚧 Research
```

---

## Success Metrics

1. **Can run Llama-70B:** ✅/❌
2. **Inference latency <2s:** Target for 70B model
3. **All nodes utilized:** CPU/GPU/NPU all >50% during inference
4. **Fault tolerant:** Swarm survives 1 node failure
5. **Cost effective:** Can run 70B for <$0.01/request (local compute)

---

## Next Steps

1. **Immediate:** Deploy Petals server on FluxibriServer (GPU node)
2. **Day 2:** Join Jetson Nano to swarm (NPU node)
3. **Day 3:** Join Pi workers to swarm (CPU nodes)
4. **Week 2:** Deploy inference router
5. **Week 3:** Add monitoring and metrics

**Ready to proceed with Phase 1?** I can start deploying Petals on FluxibriServer now.
