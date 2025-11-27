---
title: "Model Deployment Matrix"
summary: "Comprehensive matrix of all LLM models deployed across heterogeneous cluster nodes"
updated: 2025-11-13
---

# Fluxibri Model Deployment Matrix

## Quick Reference

| Model | Parameters | Hardware | Engine | VRAM/RAM | Quantization | Tokens/s | Replicas | Status |
|-------|-----------|----------|--------|----------|-------------|----------|----------|--------|
| qwen2.5-coder-14b-instruct | 14B | AMD GPU | vLLM | 16GB | INT8 | ~40 | 0→1 | 🟡 Planned |
| qwen2.5-7b-instruct | 7B | AMD GPU | vLLM | 8GB | INT4 | ~60 | 0→1 | 🔵 Deployed |
| qwen2.5-3b-instruct | 3B | Pi 5 (×2) | Ollama | 5.4GB | FP16 | 9-12 | 2 | 🟡 Planned |
| qwen2.5-1.5b-instruct | 1.5B | Jetson Nano | Ollama/TRT | 1.5GB | INT4 | 9.5 | 1 | 🟡 Planned |
| qwen3-axera-1.7b | 1.7B | Axera NPU | Axera | N/A | Axera | 13.9 | 1 | 🟢 Active |
| qwen3-axera-0.6b | 0.6B | Axera NPU | Axera | N/A | Axera | 13.9 | 1 | 🟢 Active |
| qwen2-5-14b-instruct | 14B | AMD GPU | vLLM | 14GB | FP16 | ~35 | 0→1 | 🔵 Deployed |
| qwen2-5-coder-7b | 7B | AMD GPU | vLLM | 7GB | FP16 | ~50 | 0→1 | 🔵 Deployed |
| ComfyUI | N/A | AMD GPU | ROCm | 8-22GB | N/A | N/A | 0→1 | 🟢 Active (KEDA) |

**Status Legend:**
- 🟢 Active (running now)
- 🔵 Deployed (available but may be scaled to 0)
- 🟡 Planned (manifest ready, not deployed)
- 🔴 Deprecated (will be removed)

---

## Detailed Model Specifications

### 1. qwen2.5-coder-14b-instruct (Planned)

```yaml
Purpose: Production coding assistant (highest accuracy)
Hardware: AMD RX 7900 XT (20GB VRAM)
Architecture: x86_64

Specifications:
  Parameters: 14 billion
  Context Length: 32,768 tokens
  Quantization: INT8 (8-bit)
  Engine: vLLM
  VRAM Required: ~16GB
  Expected Throughput: 35-40 tokens/s

KubeAI Configuration:
  Name: qwen2-5-coder-14b-instruct
  Namespace: kubeai-system
  Resource Profile: amd-gpu-high:1
  Priority Class: gpu-high-priority
  Min Replicas: 0
  Max Replicas: 1
  Scale Down Delay: 300s (5 min)
  Autoscaling: KEDA Prometheus trigger

Use Cases:
  - Complex code generation (multi-file projects)
  - Code review and refactoring
  - API design and architecture
  - Debugging complex issues
  - Production coding workflows

Routing Rules:
  - Keywords: "code", "function", "class", "debug", "refactor"
  - Request length: > 200 chars
  - Priority: HIGH (can preempt ComfyUI)

Deployment Status:
  - Manifest: deploy/k3s/models/qwen2-5-coder-14b-amd.yaml (to be created)
  - Model weights: Auto-download from Hugging Face
  - Estimated cold-start: 60-90s (model loading)
```

### 2. qwen2.5-7b-instruct (Deployed)

```yaml
Purpose: General-purpose chat and reasoning
Hardware: AMD RX 7900 XT (20GB VRAM)
Architecture: x86_64

Specifications:
  Parameters: 7 billion
  Context Length: 32,768 tokens
  Quantization: INT4 (4-bit AWQ)
  Engine: vLLM
  VRAM Required: ~8GB
  Current Throughput: ~50-60 tokens/s

KubeAI Configuration:
  Name: qwen2-5-7b
  Namespace: kubeai-system
  Resource Profile: amd-gpu-medium:1
  Priority Class: gpu-medium-priority
  Min Replicas: 0
  Max Replicas: 1
  Scale Down Delay: 300s
  Autoscaling: KEDA Prometheus trigger

Use Cases:
  - General conversation
  - Long-context understanding (up to 32K tokens)
  - Multi-turn dialogues
  - Fallback for 3B model when saturated

Routing Rules:
  - Request length: > 2000 chars
  - Fallback: When Pi 5 CPU saturated
  - Priority: MEDIUM

Deployment Status:
  - ✅ Currently deployed and active
  - Model weights: Cached on GPU node
  - Cold-start: 30-45s
```

### 3. qwen2.5-3b-instruct (Planned - Pi 5)

```yaml
Purpose: Cost-effective 24/7 always-on chat model
Hardware: Raspberry Pi 5 16GB (×2 replicas)
Architecture: ARM64

Specifications:
  Parameters: 3 billion
  Context Length: 32,768 tokens
  Quantization: FP16 or INT8 (depending on RAM)
  Engine: Ollama
  RAM Required: ~5.4GB
  Expected Throughput: 9-12 tokens/s per node

KubeAI Configuration:
  Name: qwen2-5-3b-instruct
  Namespace: kubeai-system
  Resource Profile: pi5-cpu:2
  Priority Class: cpu-medium-priority
  Min Replicas: 2 (one per Pi 5 node)
  Max Replicas: 2
  Load Balancing: KubeAI round-robin
  No Scale-down: Always-on (24/7)

Use Cases:
  - General chat (< 500 chars)
  - FAQ answering
  - Simple coding help
  - 24/7 availability for instant response
  - Cost-effective inference

Routing Rules:
  - Default model for most queries
  - Request length: < 2000 chars
  - No keywords matching "code" or "debug"
  - Priority: PRIMARY (80% of queries)

Performance:
  - Latency: < 1s time-to-first-token
  - Throughput: 9-12 tokens/s (good quality)
  - Power: 10W per node (20W total)
  - Cost: €52/year for 2 nodes (vs €400 GPU)

Deployment Status:
  - Manifest: deploy/k3s/models/qwen2-5-3b-pi5.yaml (to be created)
  - Model weights: Ollama pull qwen2.5:3b-instruct-q4_K_M
  - Estimated download: ~2GB per node
```

### 4. qwen2.5-1.5b-instruct (Planned - Jetson Nano)

```yaml
Purpose: Ultra-low-power edge inference
Hardware: NVIDIA Jetson Nano 4GB
Architecture: ARM64 + Maxwell GPU

Specifications:
  Parameters: 1.5 billion
  Context Length: 32,768 tokens
  Quantization: INT4 (4-bit)
  Engine: Ollama or TensorRT-LLM
  Memory Required: ~1.5GB
  Expected Throughput: 9-10 tokens/s

KubeAI Configuration:
  Name: qwen2-5-1.5b-instruct
  Namespace: kubeai-system
  Resource Profile: jetson-nano-gpu:1
  Priority Class: edge-low-priority
  Min Replicas: 1 (always-on)
  Max Replicas: 1
  No Scale-down: Always-on (24/7)

Use Cases:
  - Simple queries (< 100 chars)
  - Edge inference (low-latency)
  - IoT integration
  - Fallback for 3B model

Routing Rules:
  - Request length: < 100 chars
  - Simple questions ("What is...", "How do I...")
  - Fallback tier (lowest priority)

Performance:
  - Latency: < 500ms time-to-first-token
  - Throughput: 9-10 tokens/s
  - Power: 10W continuous
  - Cost: €26/year

Deployment Status:
  - Manifest: deploy/k3s/models/qwen2-5-1.5b-jetson.yaml (to be created)
  - Engine decision: Test Ollama vs TensorRT-LLM
  - TensorRT-LLM may provide 2-3x speedup
```

### 5. qwen3-axera-1.7b (Active - Axera NPU)

```yaml
Purpose: NPU-accelerated inference for Axera-optimized models
Hardware: Axera AX630C NPU (on Raspberry Pi 5)
Architecture: ARM64 + Axera NPU

Specifications:
  Parameters: 1.7 billion
  Context Length: 4,096 tokens (Axera limitation)
  Quantization: Axera proprietary format
  Engine: Axera Runtime
  Memory Required: N/A (NPU-specific)
  Measured Throughput: 13.9 tokens/s

KubeAI Configuration:
  Name: qwen3-axera-1-7b
  Namespace: kubeai-system
  Resource Profile: axera-npu:1
  Priority Class: npu-low-priority
  Replicas: 1 (fixed, no autoscaling currently)
  autoscalingDisabled: true

Use Cases:
  - NPU-specific workloads
  - Testing Axera performance
  - Fallback for simple queries

Performance:
  - TTFT: 346ms (measured)
  - Throughput: 13.9 tokens/s (measured)
  - Power: Minimal NPU overhead (~2W)

Deployment Status:
  - ✅ Currently deployed and active
  - Model source: /home/codeai/fluxibri_core/models/axera/qwen3-1.7b
  - Documentation: docs/how-to/deploy/Axera_NPU_Model_Onboarding.md
```

### 6. qwen3-axera-0.6b (Active - Axera NPU)

```yaml
Purpose: Ultra-lightweight NPU inference
Hardware: Axera AX630C NPU (on Raspberry Pi 5)
Architecture: ARM64 + Axera NPU

Specifications:
  Parameters: 0.6 billion
  Context Length: 4,096 tokens
  Quantization: Axera proprietary
  Engine: Axera Runtime
  Measured Throughput: 13.9 tokens/s

KubeAI Configuration:
  Name: qwen3-axera-0-6b
  Namespace: kubeai-system
  Resource Profile: axera-npu:1
  Priority Class: npu-low-priority
  Replicas: 1 (fixed)
  autoscalingDisabled: true

Use Cases:
  - Ultra-simple queries
  - Quick lookups
  - NPU testing

Deployment Status:
  - ✅ Currently deployed and active
  - Model source: /home/codeai/fluxibri_core/models/axera/qwen3-0.6b
```

### 7. ComfyUI (Active - KEDA Scale-to-Zero)

```yaml
Purpose: Stable Diffusion image generation
Hardware: AMD RX 7900 XT (20GB VRAM)
Architecture: x86_64 + ROCm

Specifications:
  Model: Stable Diffusion 3.5 (or custom)
  VRAM Required: 8-22GB (model-dependent)
  Engine: ComfyUI + ROCm 6.4+
  GPU: AMD RDNA3 (gfx1100)

Kubernetes Configuration:
  Name: comfyui
  Namespace: kubeai-system
  Priority Class: gpu-low-priority (PREEMPTIBLE)
  Min Replicas: 0 (KEDA scale-to-zero)
  Max Replicas: 1
  Scale-up Trigger: HTTP request to comfyui.fluxibri.lan
  Scale-down Delay: 300s (5 minutes idle)

KEDA HTTP Add-on:
  Interceptor: keda-add-ons-http-interceptor-proxy.keda.svc
  Ingress: NGINX (not Traefik, due to ExternalName support)
  Host: comfyui.fluxibri.lan

Performance:
  - Cold-start: 60-90s (model loading)
  - Generation time: 10-60s (depending on settings)
  - Can be preempted: HIGH/MEDIUM priority LLMs evict ComfyUI

Deployment Status:
  - ✅ Currently deployed and working
  - Manifest: deploy/k3s/comfyui-keda-deployment.yaml
  - Status: Scaled to 0 (no active requests)
```

---

## Deployment Workflows

### Deploying a New Model

```bash
# Example: Deploy qwen2.5-coder-14b on AMD GPU

# 1. Create model manifest
cat > deploy/k3s/models/qwen2-5-coder-14b-amd.yaml <<EOF
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen2-5-coder-14b-instruct
  namespace: kubeai-system
spec:
  features:
    - TextGeneration
  owner: Qwen
  url: hf://Qwen/Qwen2.5-Coder-14B-Instruct-AWQ
  engine: VLLM
  resourceProfile: amd-gpu-high:1
  minReplicas: 0
  maxReplicas: 1
  targetRequests: 10
  scaleDownDelaySeconds: 300
  args:
    - --max-model-len=16384
    - --gpu-memory-utilization=0.9
    - --dtype=auto
    - --quantization=awq
EOF

# 2. Apply manifest
kubectl apply -f deploy/k3s/models/qwen2-5-coder-14b-amd.yaml

# 3. Verify model registered
kubectl get models -n kubeai-system

# 4. Scale up (trigger download)
kubectl patch model qwen2-5-coder-14b-instruct -n kubeai-system \
  --type merge -p '{"spec":{"minReplicas":1}}'

# 5. Monitor deployment
kubectl logs -f -n kubeai-system -l kubeai.org/model=qwen2-5-coder-14b-instruct

# 6. Test inference
curl -s http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-coder-14b-instruct",
    "messages": [{"role": "user", "content": "Write a Python function to reverse a string"}]
  }' | jq '.choices[0].message.content'
```

### Deploying Ollama Models (Pi 5, Jetson)

```bash
# On the target node (e.g., pi-worker-1):

# 1. Install Ollama (if not already installed)
curl -fsSL https://ollama.com/install.sh | sh

# 2. Pull model
ollama pull qwen2.5:3b-instruct-q4_K_M

# 3. Verify model works
ollama run qwen2.5:3b-instruct-q4_K_M "Hello, world!"

# 4. Create Kubernetes Service + Deployment
kubectl apply -f deploy/k3s/models/qwen2-5-3b-pi5.yaml

# 5. Register with KubeAI
# (KubeAI Model CRD points to the Ollama service endpoint)
```

---

## Model Selection Logic (n8n Smart Router)

```javascript
// Implemented in n8n workflow: "Claude Smart Router"

function selectModel(request) {
  const content = request.messages[0].content;
  const length = content.length;

  // Routing rules (priority order):

  // 1. Coding tasks → 14B Coder (AMD GPU)
  if (/\b(code|function|class|debug|refactor|api|algorithm)\b/i.test(content)) {
    return {
      model: "qwen2-5-coder-14b-instruct",
      backend: "amd-gpu",
      priority: "HIGH",
      fallback: "qwen2-5-3b-instruct"
    };
  }

  // 2. Image generation → ComfyUI (KEDA scale-up)
  if (/\b(image|picture|draw|generate.*image|photo)\b/i.test(content)) {
    return {
      model: "comfyui",
      backend: "comfyui-service",
      priority: "LOW",
      fallback: null // No LLM fallback for images
    };
  }

  // 3. Very short queries → Jetson or Axera (low-latency)
  if (length < 100) {
    return {
      model: "qwen2-5-1.5b-instruct", // or qwen3-axera-1-7b
      backend: "jetson-nano",
      priority: "LOW",
      fallback: "qwen2-5-3b-instruct"
    };
  }

  // 4. Long context → 7B or 14B (AMD GPU)
  if (length > 2000) {
    return {
      model: "qwen2-5-7b-instruct",
      backend: "amd-gpu",
      priority: "MEDIUM",
      fallback: "qwen2-5-3b-instruct"
    };
  }

  // 5. Default → 3B on Pi 5 (80% of queries)
  return {
    model: "qwen2-5-3b-instruct",
    backend: "pi5-cpu",
    priority: "MEDIUM",
    fallback: "qwen2-5-7b-instruct"
  };
}

// Failover logic:
// 1. Try primary model
// 2. If unavailable or timeout → try fallback
// 3. If all fail → return error with retry-after header
```

---

## Performance Benchmarks

### Expected Throughput (tokens/s)

| Model | Hardware | Engine | Throughput | TTFT | Quality |
|-------|----------|--------|-----------|------|---------|
| qwen2.5-coder-14b (INT8) | AMD GPU | vLLM | 35-40 | 500ms | ⭐⭐⭐⭐⭐ |
| qwen2.5-7b (INT4) | AMD GPU | vLLM | 50-60 | 300ms | ⭐⭐⭐⭐ |
| qwen2.5-3b (FP16) | Pi 5 | Ollama | 9-12 | 800ms | ⭐⭐⭐ |
| qwen2.5-1.5b (INT4) | Jetson Nano | Ollama | 9-10 | 500ms | ⭐⭐⭐ |
| qwen3-axera-1.7b | Axera NPU | Axera | 13.9 | 346ms | ⭐⭐⭐ |

**Quality Legend:**
- ⭐⭐⭐⭐⭐ Excellent (GPT-4 class for coding)
- ⭐⭐⭐⭐ Very Good (suitable for most tasks)
- ⭐⭐⭐ Good (acceptable for simple queries)

### Cost per 1M Tokens

| Model | Power Cost | Hardware Amortization | Total Cost |
|-------|-----------|----------------------|------------|
| qwen2.5-coder-14b (8h/day) | €0.08 | €0.10 | €0.18 |
| qwen2.5-7b (on-demand) | €0.05 | €0.10 | €0.15 |
| qwen2.5-3b (24/7) | €0.01 | €0.02 | €0.03 |
| qwen2.5-1.5b (24/7) | €0.01 | €0.02 | €0.03 |
| qwen3-axera (24/7) | €0.005 | €0.01 | €0.015 |

*Estimates based on €0.30/kWh power, 3-year hardware amortization*

---

## Migration Path (From Current to Optimized)

### Current State (2025-11-13)
```yaml
Active Models:
  - qwen2-5-14b-instruct (AMD GPU, FP16, always-on)
  - qwen2-5-7b (AMD GPU, FP16, always-on)
  - qwen2-5-coder-7b (AMD GPU, FP16, always-on)
  - qwen3-axera-0-6b (Axera NPU, always-on)
  - qwen3-axera-1-7b (Axera NPU, always-on)

Power Consumption: ~315W continuous (AMD GPU alone)
Annual Cost: ~€400 (GPU only)
```

### Target State (After Optimization)
```yaml
Optimized Models:
  - qwen2-5-coder-14b (AMD GPU, INT8, KEDA scale-to-zero)
  - qwen2-5-7b (AMD GPU, INT4, KEDA scale-to-zero)
  - qwen2-5-3b (Pi 5 ×2, FP16, always-on)
  - qwen2-5-1.5b (Jetson Nano, INT4, always-on)
  - qwen3-axera-1.7b (Axera NPU, always-on)
  - ComfyUI (AMD GPU, KEDA scale-to-zero, preemptible)

Power Consumption:
  - AMD GPU: ~80W average (scaled down most of the time)
  - Pi 5: 20W (2 nodes)
  - Jetson: 10W
  - Total: ~110W average (65% reduction!)

Annual Cost: ~€288 (€112 savings = 28% reduction)
```

### Migration Steps

1. **Deploy Pi 5 CPU models** (no GPU disruption)
2. **Deploy Jetson Nano model** (no GPU disruption)
3. **Configure n8n Smart Router** to prefer Pi 5/Jetson
4. **Monitor traffic patterns** for 1 week
5. **Enable KEDA ScaledObjects** for GPU models
6. **Verify scale-to-zero works** correctly
7. **Enable priority-based preemption** (ComfyUI)
8. **Decommission redundant GPU models** (keep only coder-14b + 7b)

---

## Troubleshooting

### Model Not Scaling Up

```bash
# Check KEDA scaler status
kubectl get scaledobjects -n kubeai-system
kubectl describe scaledobject <model-name> -n kubeai-system

# Check model status
kubectl get models -n kubeai-system
kubectl describe model <model-name> -n kubeai-system

# Check pod events
kubectl get events -n kubeai-system --sort-by='.lastTimestamp'

# Common issues:
# - Resource profile not found → check kubeai-resource-profiles
# - Node selector not matching → check node labels
# - KEDA trigger not firing → check Prometheus metrics
```

### Poor Performance (Low tokens/s)

```bash
# Check node resource usage
kubectl top nodes
kubectl top pods -n kubeai-system

# Check GPU utilization (AMD)
ssh codeai@192.168.1.215
rocm-smi

# Check model logs
kubectl logs -n kubeai-system -l kubeai.org/model=<model-name>

# Common issues:
# - GPU not being used (check vLLM args)
# - Quantization not applied (check model spec)
# - CPU throttling (check node resources)
```

### Model Download Stuck

```bash
# Check pod status
kubectl get pods -n kubeai-system -l kubeai.org/model=<model-name>

# Check model download progress
kubectl logs -f -n kubeai-system <pod-name>

# Common issues:
# - No internet access from pod
# - Hugging Face rate limit
# - Insufficient disk space

# Manual download (if needed):
ssh to node
docker run -v /models:/models -it huggingface/transformers-pytorch-gpu \
  python -c "from transformers import AutoModel; AutoModel.from_pretrained('Qwen/Qwen2.5-Coder-14B-Instruct', cache_dir='/models')"
```

---

## Future Models (Roadmap)

### Short-Term (Q1 2025)
- [ ] **qwen2.5-coder-32b** (AMD GPU, 4-bit AWQ) - if 20GB VRAM sufficient
- [ ] **llama-3.2-3b-vision** (Jetson Nano, multimodal) - image understanding
- [ ] **deepseek-coder-v2-lite-16b** (AMD GPU, alternative to Qwen coder)

### Medium-Term (Q2 2025)
- [ ] **qwen3-7b** (when released, Pi 5 CPU or AMD GPU)
- [ ] **vision-language model** (Jetson or AMD GPU, for multimodal)
- [ ] **specialized embedding model** (for RAG pipeline)

### Long-Term (2025+)
- [ ] **Axera qwen3-3b** (if/when available in Axera format)
- [ ] **Custom fine-tuned models** (domain-specific)
- [ ] **Mixture-of-Experts** (efficient 50B+ on GPU)

---

## References

- [Qwen2.5 Model Card](https://huggingface.co/Qwen/Qwen2.5-Coder-14B-Instruct)
- [vLLM Documentation](https://docs.vllm.ai/)
- [Ollama Model Library](https://ollama.com/library)
- [KubeAI Model CRD Spec](https://www.kubeai.org/how-to/install-models/)
- [Axera NPU Onboarding Guide](../how-to/deploy/Axera_NPU_Model_Onboarding.md)
- [KEDA HTTP Add-on](https://github.com/kedacore/http-add-on)
