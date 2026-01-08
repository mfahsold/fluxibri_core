---
title: "vLLM Distributed Sharding Deployment Guide"
summary: "Multi-node LLM inference using vLLM + Ray with heterogeneous GPU support"
updated: 2026-01-08
---

# vLLM Distributed Inference Deployment (Phase 2b - REDESIGNED)

## Overview

This guide implements **Phase 2b** using vLLM with Ray orchestration for distributed LLM inference across your heterogeneous 7-node cluster.

**Architecture:**
- **Framework:** vLLM (Production-grade, v0.6.3)
- **Orchestration:** Ray cluster for distributed inference
- **Storage:** NFS provisioner (RWX - ReadWriteMany) for shared model cache
- **Parallelism:** Tensor Parallel (TP=4 per node) + Pipeline Parallel (PP=6 nodes)
- **Model:** Llama-2-70b-chat-hf (or configurable)
- **Replicas:** 6 inference pods across 6 worker nodes

**Performance Target:**
- Baseline (Phase 2a standalone): ~20 tokens/sec
- Expected with sharding: ~80-120 tokens/sec (4-6x throughput)
- Latency: ~50ms per token (vs ~100ms baseline)

---

## Prerequisites

### Cluster Requirements
- ✅ 7 Kubernetes nodes (1 control-plane + 6 workers)
- ✅ GPU support (NVIDIA CUDA or AMD ROCm on at least 4 worker nodes)
- ✅ Heterogeneous hardware (handled by vLLM + Ray)
- ✅ NFS server available (or local node for quick testing)

### Installed Components
- ✅ Kubernetes 1.24+ (K3s 1.26+ recommended)
- ✅ Helm 3.x
- ✅ kubectl configured with cluster access
- ⚠️ NFS provisioner (will install)

### Resource Capacity
```yaml
GPU Requirements:
  Total: 24 GPUs (4 per node × 6 nodes)
  Per Pod: 4 GPUs
  Memory: 16GB per GPU minimum

CPU Requirements:
  Total: 24 vCPU (4 per node × 6 nodes)
  Per Pod: 4 vCPU

Memory Requirements:
  Total: 192GB (16GB per pod × 6 nodes × 2x safety margin)
  Per Pod: 16GB request, 32GB limit

Storage Requirements:
  Shared Model Cache: 500Gi (NFS RWX)
  Per-Pod Cache: 10Gi (local EmptyDir)
```

**Verify Cluster Capacity:**
```bash
kubectl top nodes
kubectl top pods -A --sort-by=memory
```

---

## Deployment Steps

### Step 1: Setup NFS Provisioner (5 minutes)

```bash
cd deploy/k3s/exo

# Make setup script executable
chmod +x nfs-provisioner-setup.sh

# Run provisioner setup
bash nfs-provisioner-setup.sh

# Verify storage class created
kubectl get storageclass | grep nfs-exo

# Verify PVC provisioned
kubectl get pvc -n exo-system
```

**Expected Output:**
```
NAME                 STATUS   VOLUME                                     CAPACITY   ACCESS MODES   STORAGECLASS   AGE
exo-models-cache     Bound    pvc-xxxxx...                               500Gi      RWX            nfs-exo        5s
```

---

### Step 2: Create HuggingFace Token Secret (2 minutes)

If using gated models (Llama-2, Llama-3, etc.), create a secret:

```bash
# Replace with your actual HuggingFace token
export HF_TOKEN="hf_xxxxxxxxxxxxx"

kubectl create secret generic huggingface-token \
  --from-literal=token=$HF_TOKEN \
  -n exo-system

# Verify
kubectl get secrets -n exo-system
```

**To get token:**
1. Visit https://huggingface.co/settings/tokens
2. Create new token with "Read" permission
3. Copy token value

---

### Step 3: Deploy vLLM StatefulSet (5 minutes)

```bash
# Apply all vLLM manifests
kubectl apply -f vllm-ray-config.yaml
kubectl apply -f vllm-statefulset.yaml
kubectl apply -f vllm-services.yaml

# Watch deployment progress
kubectl get pods -n exo-system -l app=exo-vllm -w

# Expected: 6 pods transitioning from Init → Running (2-5 minutes per pod)
```

**Monitor Pod Startup:**
```bash
# In separate terminal, watch logs as pods start
for i in {0..5}; do
  kubectl logs -f exo-vllm-$i -n exo-system &
done
```

---

### Step 4: Verify Ray Cluster Health (3 minutes)

```bash
# Port-forward to head node for Ray Dashboard
kubectl port-forward pod/exo-vllm-0 -n exo-system 8265:8265

# Open browser: http://localhost:8265
# Verify: 6 nodes connected, resources showing GPU counts
```

**Expected Ray Dashboard:**
- **Cluster Status:** "Active"
- **Nodes:** 6 (all green)
- **GPU Resources:** 24 total (4 per node)
- **Memory:** 96GB object store + 96GB heap

---

### Step 5: Verify API Health (2 minutes)

```bash
# Create test pod with curl
kubectl run exo-test-curl \
  --image=curlimages/curl \
  --restart=Never \
  -n exo-system \
  --command \
  -- sleep 600

# Wait for pod ready
kubectl wait --for=condition=Ready pod/exo-test-curl -n exo-system --timeout=30s

# Test API endpoint
kubectl exec -it exo-test-curl -n exo-system -- \
  curl -s http://exo-vllm-0.exo-vllm-api.exo-system.svc:8000/health | jq

# Expected Response:
# {
#   "model": "meta-llama/Llama-2-70b-chat-hf",
#   "timestamp": "2026-01-08T...",
#   "status": "ready"
# }
```

---

### Step 6: Performance Baseline (5 minutes)

```bash
# Inference performance test
kubectl exec -it exo-test-curl -n exo-system -- \
  curl -X POST http://exo-vllm-frontend.exo-system.svc:8000/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{
      "model": "meta-llama/Llama-2-70b-chat-hf",
      "messages": [{"role": "user", "content": "Explain quantum computing in one sentence."}],
      "max_tokens": 100,
      "temperature": 0.7
    }' | jq '.usage'

# Record the performance metrics:
# - total_tokens: tokens generated
# - prompt_tokens: input tokens
# - completion_tokens: output tokens
# - time: response time (measure via timestamps or time command)
```

**Baseline Metrics to Record:**
```yaml
Response Time: XXXms  # Time from request to full response
Tokens/Sec: XX  # completion_tokens / time
Throughput: XX  # Requests handled per second (load test with ab, hey, or wrk)
Latency p99: XXXms  # 99th percentile response time
```

---

## Configuration Tuning

### Adjust Tensor/Pipeline Parallelism

If cluster has different GPU counts per node:

```yaml
# Edit vllm-statefulset.yaml, update env vars:
env:
- name: TENSOR_PARALLEL_SIZE
  value: "2"  # Lower if fewer GPUs per node
- name: PIPELINE_PARALLEL_SIZE
  value: "6"  # Keep number of worker nodes
```

**Common Patterns:**
```yaml
2 GPUs per node → TP=2, PP=6
4 GPUs per node → TP=4, PP=6 (recommended)
8 GPUs per node → TP=8, PP=6
16 GPUs per node → TP=8, PP=12 (needs more nodes)
```

### Adjust Model Size

Edit vllm-statefulset.yaml:
```yaml
env:
- name: MODEL_NAME
  value: "meta-llama/Llama-2-13b-chat-hf"  # Smaller model for faster iteration
```

**Recommended Models by Memory:**
- 13B: 4 × 16GB GPU = 64GB total (comfortable fit)
- 70B: 4 × 40GB GPU = 160GB total (tight fit, may require TP=8)
- 7B: 4 × 16GB GPU = 64GB total (excellent utilization)

### Network Optimization

For slower networks (non-RDMA), reduce tensor parallel communication overhead:

```yaml
env:
- name: VLLM_ALLOW_SLOW_COMMUNICATION
  value: "1"  # Allow slower socket-based communication (vs InfiniBand)
- name: NCCL_DEBUG
  value: "TRACE"  # Enable NCCL debugging to verify NET/Socket vs NET/IB
```

Check connection type:
```bash
# In pod logs, look for:
# "NET/IB/GDRDMA" = Fast (InfiniBand/RDMA)
# "NET/Socket" = Slow (regular TCP/IP) - normal for LAN

kubectl logs exo-vllm-0 -n exo-system | grep "NET/"
```

---

## Monitoring & Observability

### Prometheus Metrics

vLLM exposes metrics on port 9090:

```bash
# Port-forward to Prometheus endpoint
kubectl port-forward pod/exo-vllm-0 -n exo-system 9090:9090

# Scrape metrics
curl http://localhost:9090/metrics | head -50
```

**Key Metrics:**
- `vllm_generation_tokens_total` - Total tokens generated
- `vllm_prompt_tokens_total` - Total prompt tokens processed
- `vllm_request_duration_seconds` - Request latency histogram
- `vllm_gpu_cache_usage_perc` - GPU cache utilization %

### Logs & Debugging

```bash
# All vLLM pod logs
kubectl logs -f -l app=exo-vllm -n exo-system --tail=50 --timestamps=true

# Single pod logs with context
kubectl logs pod/exo-vllm-0 -n exo-system -f --tail=100

# Describe pod for events
kubectl describe pod exo-vllm-0 -n exo-system

# Check Ray cluster health from inside pod
kubectl exec -it exo-vllm-0 -n exo-system -- ray status
```

### Resource Monitoring

```bash
# Real-time resource usage
kubectl top pods -n exo-system -l app=exo-vllm --containers --sort-by=memory

# GPU monitoring (if metrics-server installed)
kubectl get --raw /apis/metrics.k8s.io/v1beta1/namespaces/exo-system/pods | jq
```

---

## Troubleshooting

### Pods Stuck in Init

**Problem:** Pods in `Init:0/1` state for >30 seconds

**Causes & Solutions:**
```bash
# 1. Check PVC binding
kubectl describe pvc exo-models-cache -n exo-system
# Expected: "Bound" status

# 2. Verify NFS server is running
kubectl get pods -n kube-system -l app=nfs-subdir-external-provisioner

# 3. Test NFS connectivity from pod
kubectl run nfs-test --image=ubuntu --restart=Never -n exo-system -it -- \
  bash -c "apt-get update && apt-get install -y nfs-common && \
  showmount -e 192.168.1.12"  # Replace with NFS server IP

# 4. Check storage class
kubectl get storageclass nfs-exo -o yaml
```

### Pods Stuck in Init: CrashLoopBackOff

**Problem:** Pods restart repeatedly with errors

**Diagnosis:**
```bash
# Check pod logs
kubectl logs exo-vllm-0 -n exo-system --previous

# Common errors:
# - "CUDA out of memory" → Reduce TP or batch size
# - "Model not found on HuggingFace" → Check HF_TOKEN secret
# - "Address already in use" → Port conflict, check iptables
# - "Ray initialization failed" → Ray cluster not healthy
```

**Solutions:**
```bash
# Re-download model (clear cache)
kubectl delete pvc exo-models-cache -n exo-system
bash nfs-provisioner-setup.sh

# Reduce tensor parallelism
kubectl set env statefulset/exo-vllm \
  TENSOR_PARALLEL_SIZE=2 -n exo-system

# Force pod restart
kubectl rollout restart statefulset/exo-vllm -n exo-system
```

### API Not Responding

**Problem:** `curl http://exo-vllm-frontend.exo-system.svc:8000/health` hangs or errors

**Diagnosis:**
```bash
# Check service endpoints
kubectl get endpoints exo-vllm-frontend -n exo-system

# Check pod health status
kubectl get pods -n exo-system -l app=exo-vllm -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.status.conditions[?(@.type=="Ready")].status}{"\n"}{end}'

# Check recent pod events
kubectl get events -n exo-system --sort-by='.lastTimestamp' | tail -20
```

**Solutions:**
```bash
# Wait for model to load (can take 10-30 minutes for large models)
kubectl logs -f exo-vllm-0 -n exo-system | grep -E "Loading|loaded|ready"

# Reduce model size temporarily for faster testing
kubectl set env statefulset/exo-vllm MODEL_NAME="meta-llama/Llama-2-7b-hf" -n exo-system
kubectl rollout restart statefulset/exo-vllm -n exo-system
```

### High Latency or Slow Inference

**Problem:** Tokens generating slowly (<5 tokens/sec)

**Root Causes:**
```yaml
1. Model still loading: Check logs for "loaded" message
2. Insufficient GPU: Check tensor-parallel-size matches available GPUs
3. Network bottleneck: Verify network bandwidth between nodes (iperf3)
4. Batch size too small: Increase throughput by batching multiple requests
5. KV-Cache exhausted: Reduce max_tokens in requests
```

**Optimization:**
```bash
# Increase batch processing
kubectl set env statefulset/exo-vllm \
  VLLM_BATCH_SIZE=128 -n exo-system

# Enable prefix caching (already enabled in YAML)
# This reduces redundant computation for repeated prefixes

# Profile performance
kubectl exec exo-vllm-0 -n exo-system -- \
  python -c "import vllm; vllm.utils.print_GPU_utilization()"

# Check Ray distributed executor efficiency
kubectl exec exo-vllm-0 -n exo-system -- ray status
```

---

## Rollback to Phase 2a (Standalone)

If multi-node sharding doesn't meet performance targets:

```bash
# Delete vLLM StatefulSet
kubectl delete statefulset exo-vllm -n exo-system

# Redeploy standalone Phase 2a
kubectl apply -f exo-noshard.yaml

# Verify
kubectl get pods -n exo-system -l app=exo-noshard
```

---

## Next Steps

1. **Load Testing:** Use `ab`, `hey`, or `wrk` for sustained throughput measurement
2. **Monitoring Dashboard:** Create Grafana dashboard for vLLM metrics
3. **Production Hardening:**
   - Implement health checks for Ray cluster
   - Setup pod disruption budgets
   - Configure cluster autoscaling
4. **Model Serving:** Expose via Traefik ingress (Day 3 task)
5. **Optimization:** Collect profiling data, tune layer placement for your hardware

---

## References

- **vLLM Documentation:** https://docs.vllm.ai/en/stable/serving/parallelism_scaling/
- **Ray Clusters:** https://docs.ray.io/en/latest/cluster/getting-started.html
- **NFS Provisioner:** https://github.com/kubernetes-sigs/nfs-subdir-external-provisioner
- **NCCL Debugging:** https://docs.nvidia.com/deeplearning/nccl/user-guide/docs/troubleshooting.html
