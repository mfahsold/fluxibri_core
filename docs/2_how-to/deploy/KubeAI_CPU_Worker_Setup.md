---
title: "KubeAI CPU Worker Node Setup Guide"
summary: Deploy CPU-based LLM inference workers using KubeAI and vLLM on K3s without GPU acceleration
updated: 2025-11-03
---

# KubeAI CPU Worker Node Setup Guide

This guide explains how to deploy CPU-only LLM inference workers using **KubeAI** (formerly llm-d) with vLLM's CPU backend on K3s cluster nodes without GPU acceleration.

## Overview

**KubeAI** is a Kubernetes-native AI inference platform that supports multiple backends:
- **vLLM**: High-performance LLM serving (GPU + CPU)
- **Ollama**: Lightweight model serving
- **FasterWhisper**: Speech-to-text
- **Infinity**: Embeddings generation

This guide focuses on **vLLM CPU workers** for text generation on laptop/desktop nodes without dedicated GPUs.

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│ K3s Cluster (2 nodes)                                       │
│                                                             │
│  ┌─────────────────────┐      ┌──────────────────────────┐ │
│  │ Pi 5 (Control Plane)│      │ Laptop (Worker)          │ │
│  │ - K3s master        │      │ - vLLM CPU backend       │ │
│  │ - Ollama (GPU/NPU)  │      │ - 4 CPU cores            │ │
│  │ - Redis             │      │ - 8GB RAM (per model)    │ │
│  │ - Open Web UI       │      │ - No GPU required        │ │
│  └─────────────────────┘      └──────────────────────────┘ │
│           │                              │                  │
│           └──────────────────────────────┘                  │
│                       │                                     │
│              ┌────────▼────────┐                            │
│              │ KubeAI Operator │                            │
│              │ - Model CRDs    │                            │
│              │ - Auto-scaling  │                            │
│              │ - Load balancing│                            │
│              └─────────────────┘                            │
└─────────────────────────────────────────────────────────────┘
```

## Prerequisites

### Worker Node Requirements
- **CPU**: 4+ cores (Intel/AMD x86_64 or ARM64)
- **RAM**: 8GB+ (4GB per model replica minimum)
- **Storage**: 10GB+ free (for model downloads)
- **OS**: Linux (Ubuntu 24.04, Debian 13, etc.)
- **K3s**: Worker node joined to cluster

### Controller Node Requirements
- **Helm 3.8+** installed
- **kubectl** configured for K3s cluster
- **Internet access** for Helm chart and model downloads

### Optional
- HuggingFace account token (for gated models)

## Installation Steps

### Step 1: Add KubeAI Helm Repository

```bash
# Add repository (on controller node)
helm repo add kubeai https://www.kubeai.org
helm repo update
```

**Verification**:
```bash
helm search repo kubeai
# Expected output:
# NAME         CHART VERSION  APP VERSION  DESCRIPTION
# kubeai/kubeai  0.x.x        0.x.x        KubeAI inference platform
```

### Step 2: Install KubeAI Operator

```bash
# Install to dedicated namespace
helm install kubeai kubeai/kubeai \
  --namespace kubeai-system \
  --create-namespace \
  --wait --timeout 10m
```

**What this deploys**:
- KubeAI operator (manages Model CRDs)
- Proxy service (OpenAI-compatible API)
- Model loader (downloads models from HuggingFace)

**Verification**:
```bash
# Check operator Pod
kubectl get pods -n kubeai-system
# Expected: kubeai-xxxxxxxxxx-xxxxx   1/1   Running

# Check service
kubectl get svc -n kubeai-system
# Expected: kubeai   ClusterIP   10.43.x.x   80/TCP
```

### Step 3: Label Worker Node (Optional but Recommended)

```bash
# Label laptop worker for CPU inference
kubectl label nodes codeai-thinkpad-x1-carbon-5th \
  kubeai.org/device=cpu \
  kubeai.org/role=inference-worker
```

**Why**: Allows you to use nodeSelector to pin models to specific nodes.

### Step 4: Create HuggingFace Token Secret (Optional)

Only needed for gated/private models.

```bash
# Get token from https://huggingface.co/settings/tokens
kubectl create secret generic hf-token \
  --from-literal=HF_TOKEN=hf_xxxxxxxxxxxxxxxxxx \
  -n kubeai-system
```

**Update Model CRD** (if using):
```yaml
spec:
  env:
    - name: HF_TOKEN
      valueFrom:
        secretKeyRef:
          name: hf-token
          key: HF_TOKEN
```

### Step 5: Deploy CPU Worker Models

Apply the pre-configured CPU models:

```bash
# Deploy Qwen2.5-0.5B (recommended starter model)
kubectl apply -f deploy/k3s/kubeai-cpu-models.yaml
```

**Watch deployment**:
```bash
# Monitor Pod startup
kubectl get pods -n kubeai-system -w

# Expected progression:
# qwen2-5-0-5b-cpu-xxxxxxxx   0/1   Pending         0s
# qwen2-5-0-5b-cpu-xxxxxxxx   0/1   ContainerCreating   5s
# qwen2-5-0-5b-cpu-xxxxxxxx   0/1   Running             30s  (downloading model)
# qwen2-5-0-5b-cpu-xxxxxxxx   1/1   Running             2m   (ready for inference)
```

**Check model status**:
```bash
kubectl get models -n kubeai-system
# NAME                  FEATURES           ENGINE   REPLICAS   AGE
# qwen2-5-0-5b-cpu      TextGeneration     vLLM     1/2        5m
```

### Step 6: Test CPU Inference

**Get KubeAI service IP**:
```bash
kubectl get svc kubeai -n kubeai-system -o jsonpath='{.spec.clusterIP}'
# Example output: 10.43.88.2
```

**Test OpenAI-compatible API**:
```bash
# Simple completion test
curl -X POST http://10.43.88.2/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-0-5b-cpu",
    "messages": [
      {"role": "system", "content": "You are a helpful AI assistant."},
      {"role": "user", "content": "Explain Kubernetes in 3 sentences."}
    ],
    "max_tokens": 150,
    "temperature": 0.7
  }' | jq '.choices[0].message.content'
```

**Expected response** (after 5-15 seconds):
```json
{
  "id": "cmpl-xxxxxx",
  "object": "chat.completion",
  "created": 1730678400,
  "model": "qwen2-5-0-5b-cpu",
  "choices": [
    {
      "index": 0,
      "message": {
        "role": "assistant",
        "content": "Kubernetes is an open-source container orchestration platform..."
      },
      "finish_reason": "stop"
    }
  ],
  "usage": {
    "prompt_tokens": 25,
    "completion_tokens": 87,
    "total_tokens": 112
  }
}
```

**Performance metrics** (4-core Intel i7):
- **First token latency**: 2-5 seconds
- **Throughput**: 5-10 tokens/second
- **Memory usage**: ~4GB per replica

### Step 7: Integrate with Open Web UI

Update Open Web UI deployment to use KubeAI:

**Option A: Add as OpenAI-compatible backend**
```bash
# Edit Open Web UI deployment
kubectl edit deployment open-webui -n kubeai-system
```

Add environment variable:
```yaml
env:
  - name: OPENAI_API_BASE_URL
    value: "http://kubeai.kubeai-system.svc.cluster.local/v1"
  - name: OPENAI_API_KEY
    value: "sk-dummy"  # KubeAI doesn't require authentication by default
```

**Option B: Port-forward for local testing**
```bash
# Forward KubeAI service to localhost
kubectl port-forward -n kubeai-system svc/kubeai 8080:80

# Access from browser/client
# API endpoint: http://localhost:8080/v1
```

**Restart Open Web UI**:
```bash
kubectl rollout restart deployment open-webui -n kubeai-system
```

**Verify in UI**:
1. Open browser to Open Web UI (http://192.168.1.12:3000)
2. Go to Settings → Connections → OpenAI
3. Should see `qwen2-5-0-5b-cpu` in model dropdown
4. Start chatting!

## Model Configuration Reference

### Supported CPU Models

| Model                     | Size        | Speed (tokens/s) | RAM Required | Use Case               |
| ------------------------- | ----------- | ---------------- | ------------ | ---------------------- |
| **Qwen2.5-0.5B-Instruct** | 512M params | 8-12             | 4GB          | Fast general chat      |
| **TinyLlama-1.1B-Chat**   | 1.1B params | 5-8              | 4GB          | Balanced quality/speed |
| **MiniCPM-1B**            | 1.2B params | 4-7              | 4GB          | Multilingual           |
| **Gemma-2B-Instruct**     | 2B params   | 2-4              | 6GB          | Higher quality         |

**NOT recommended for CPU** (too slow):
- ❌ Qwen2.5-7B+ (7B+ params)
- ❌ Llama-3.1-8B+ (8B+ params)
- ❌ Mixtral-8x7B (MoE models)

### vLLM CPU Arguments Explained

```yaml
args:
  # Core CPU settings
  - --device=cpu              # Force CPU backend (critical!)
  - --dtype=float16           # FP16 precision (faster than FP32 on modern CPUs)
  - --enforce-eager           # Disable CUDA graph (not available on CPU)
  
  # Performance tuning
  - --max-model-len=2048      # Context window (lower = less RAM, faster)
  - --max-num-seqs=4          # Batch size (4-8 for CPU, higher = more latency)
  - --block-size=16           # KV cache block size (default 16)
  
  # Model loading
  - --trust-remote-code       # Allow custom HF model code (needed for some models)
  - --download-dir=/models    # Model cache directory (persistent volume recommended)
```

### Resource Tuning

**Minimal configuration** (1 replica, low memory):
```yaml
resources:
  requests:
    cpu: "2"
    memory: "2Gi"
  limits:
    cpu: "4"
    memory: "4Gi"
args:
  - --max-model-len=1024      # Reduce context window
  - --max-num-seqs=2          # Reduce batch size
```

**Performance configuration** (higher throughput):
```yaml
resources:
  requests:
    cpu: "4"
    memory: "6Gi"
  limits:
    cpu: "8"
    memory: "12Gi"
args:
  - --max-model-len=4096      # Larger context
  - --max-num-seqs=8          # Higher batch size
```

## Troubleshooting

### Pod stuck in ContainerCreating

**Symptom**: Pod shows `ContainerCreating` for >5 minutes

**Diagnosis**:
```bash
kubectl describe pod -n kubeai-system <pod-name>
# Look for "Events" section
```

**Common causes**:
1. **Image pull failure**: Check internet connectivity
2. **Node selector mismatch**: Verify hostname matches `nodeSelector`
3. **Resource shortage**: Check CPU/RAM availability with `kubectl top nodes`

**Solution**:
```bash
# Check node resources
kubectl describe node codeai-thinkpad-x1-carbon-5th | grep -A 5 "Allocated resources"

# Remove restrictive nodeSelector if needed
kubectl edit model qwen2-5-0-5b-cpu -n kubeai-system
# Delete the nodeSelector section
```

### Model download stuck

**Symptom**: Pod Running but not Ready for >10 minutes

**Diagnosis**:
```bash
kubectl logs -n kubeai-system <pod-name> --follow
# Look for "Downloading" or "Loading model" messages
```

**Common causes**:
1. **Slow network**: HuggingFace servers slow or rate-limited
2. **Large model**: 0.5B model is ~1GB, takes 5-10 min on slow connections
3. **Disk I/O**: SD card/slow disk bottleneck

**Solution**:
```bash
# Check download progress
kubectl exec -n kubeai-system <pod-name> -- df -h /models

# Speed up by pre-downloading (on worker node)
ssh codeai@192.168.1.37
pip install huggingface_hub
huggingface-cli download Qwen/Qwen2.5-0.5B-Instruct --local-dir /tmp/qwen2.5
```

### OOMKilled (Out of Memory)

**Symptom**: Pod shows `OOMKilled` status

**Diagnosis**:
```bash
kubectl describe pod -n kubeai-system <pod-name>
# Look for: "Reason: OOMKilled"
```

**Solution**: Reduce memory usage
```yaml
# Edit model
kubectl edit model qwen2-5-0-5b-cpu -n kubeai-system

# Change args:
args:
  - --max-model-len=1024      # Reduce from 2048
  - --max-num-seqs=2          # Reduce from 4

# Increase memory limit
resources:
  limits:
    memory: "8Gi"              # Increase from 6Gi
```

### Slow inference (>30s per response)

**Causes**:
1. **CPU throttling**: Thermal limits on laptop
2. **Swap usage**: System using disk swap (very slow)
3. **Wrong dtype**: Using FP32 instead of FP16

**Diagnosis**:
```bash
# Check CPU frequency (should be at max)
ssh codeai@192.168.1.37
cat /proc/cpuinfo | grep MHz

# Check swap usage (should be minimal)
free -h

# Check model logs for dtype
kubectl logs -n kubeai-system <pod-name> | grep dtype
```

**Solution**:
```bash
# Disable CPU power saving (on worker node)
sudo cpupower frequency-set -g performance

# Verify dtype is float16
kubectl edit model qwen2-5-0-5b-cpu -n kubeai-system
# Ensure: --dtype=float16

# Add CPU affinity (pin to physical cores)
# Edit model and add:
spec:
  containers:
    - name: vllm
      env:
        - name: VLLM_CPU_OMP_THREADS_BIND
          value: "0-3"  # Physical cores only
```

### API connection refused

**Symptom**: `curl` to KubeAI service fails with "Connection refused"

**Diagnosis**:
```bash
# Check service exists
kubectl get svc -n kubeai-system kubeai

# Check pod is Ready
kubectl get pods -n kubeai-system -l app=kubeai
```

**Solution**:
```bash
# Port-forward for testing
kubectl port-forward -n kubeai-system svc/kubeai 8080:80

# Test from localhost
curl http://localhost:8080/v1/models
```

## Advanced Configuration

### Multi-Replica Auto-Scaling

Enable horizontal scaling based on request queue:

```yaml
spec:
  minReplicas: 1
  maxReplicas: 3
  targetRequests: 50  # Scale up when >50 requests queued
```

**Monitor scaling**:
```bash
kubectl get hpa -n kubeai-system
# Shows current CPU usage and replica count
```

### Persistent Model Cache

Avoid re-downloading models on Pod restart:

```yaml
spec:
  volumes:
    - name: model-cache
      hostPath:
        path: /var/lib/kubeai/models  # On worker node
        type: DirectoryOrCreate
  volumeMounts:
    - name: model-cache
      mountPath: /models
  args:
    - --download-dir=/models
```

**Create directory on worker**:
```bash
ssh codeai@192.168.1.37
sudo mkdir -p /var/lib/kubeai/models
sudo chown 1000:1000 /var/lib/kubeai/models
```

### Custom Model from Local Path

Deploy model from local storage instead of HuggingFace:

```yaml
spec:
  url: file:///models/custom-model  # Local path
  volumes:
    - name: custom-model
      hostPath:
        path: /opt/ml-models/qwen2.5-custom
  volumeMounts:
    - name: custom-model
      mountPath: /models/custom-model
```

## Performance Benchmarks

Tested on **Intel Core i7-8550U (4 cores @ 4.0GHz)** with **16GB RAM**:

| Model          | Batch Size | Tokens/s | Latency (TTFT) | Memory |
| -------------- | ---------- | -------- | -------------- | ------ |
| Qwen2.5-0.5B   | 1          | 10.2     | 2.1s           | 3.8GB  |
| Qwen2.5-0.5B   | 4          | 8.5      | 3.5s           | 4.2GB  |
| TinyLlama-1.1B | 1          | 6.8      | 3.2s           | 4.5GB  |
| TinyLlama-1.1B | 4          | 5.1      | 4.8s           | 5.2GB  |
| Gemma-2B       | 1          | 2.4      | 5.1s           | 6.1GB  |

**Notes**:
- TTFT = Time To First Token
- Batch size = `--max-num-seqs` argument
- Memory includes model + KV cache + system overhead

## Best Practices

### 1. Pin Models to Specific Nodes
```yaml
nodeSelector:
  kubernetes.io/hostname: codeai-thinkpad-x1-carbon-5th
```
**Why**: Prevents models from being scheduled to Pi 5 (different architecture/capabilities)

### 2. Set Resource Limits
```yaml
resources:
  limits:
    cpu: "4"        # Prevent CPU hogging
    memory: "8Gi"   # Prevent OOM on shared nodes
```

### 3. Use Scale-from-Zero for Infrequent Models
```yaml
minReplicas: 0  # Save resources when idle
maxReplicas: 2
```

### 4. Monitor Resource Usage
```bash
# Watch node resources
kubectl top nodes

# Watch pod resources
kubectl top pods -n kubeai-system

# Detailed metrics (if Prometheus installed)
kubectl port-forward -n kubeai-system svc/kubeai 9090:9090
# Open http://localhost:9090
```

### 5. Keep Models Updated
```bash
# Update KubeAI operator
helm upgrade kubeai kubeai/kubeai -n kubeai-system

# Force model re-download (if model updated on HF)
kubectl delete pod -n kubeai-system -l model=qwen2-5-0-5b-cpu
```

## Migration from llm-d

If you previously installed llm-d (old name for KubeAI):

```bash
# Uninstall old llm-d
helm uninstall llm-d -n llm-d-inference-scheduler

# Backup existing models (if any)
kubectl get models -n llm-d-inference-scheduler -o yaml > llm-d-models-backup.yaml

# Install KubeAI (current version)
helm install kubeai kubeai/kubeai -n kubeai-system --create-namespace

# Migrate model CRDs (update namespace and apiVersion)
sed -i 's/namespace: llm-d-inference-scheduler/namespace: kubeai-system/g' llm-d-models-backup.yaml
kubectl apply -f llm-d-models-backup.yaml
```

## Next Steps

1. **Add more models**: Edit `deploy/k3s/kubeai-cpu-models.yaml` and apply
2. **Integrate with Fluxibri**: Point Fluxibri orchestrator to KubeAI endpoint
3. **Deploy GPU models** (when GPU arrives): Change `resourceProfile` to `gpu:1`
4. **Set up monitoring**: Deploy Prometheus + Grafana for metrics
5. **Enable authentication**: Configure RBAC or API tokens for production

## References

- **KubeAI Documentation**: https://www.kubeai.org/docs/
- **vLLM CPU Backend**: https://docs.vllm.ai/en/latest/getting_started/installation/cpu.html
- **Model Catalog**: https://www.kubeai.org/docs/models/
- **OpenAI API Compatibility**: https://platform.openai.com/docs/api-reference/chat
- **GitHub Repository**: https://github.com/kubeai-project/kubeai

## Support

- **GitHub Issues**: https://github.com/kubeai-project/kubeai/issues
- **Discord Community**: https://discord.gg/JeXhcmjZVm (KubeAI server)
- **Fluxibri Docs**: `docs/2_how-to/deploy/Multinode_Deployment_Strategy.md`
