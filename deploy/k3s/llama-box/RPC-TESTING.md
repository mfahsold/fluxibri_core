# RPC Distributed Inference Testing Guide

This document describes how to test distributed inference using llama.cpp RPC across the cluster.

**Status:** Tested and verified with 8 workers (January 2026)

## Prerequisites

- Kubernetes cluster with 2+ nodes (supports heterogeneous AMD64/ARM64)
- RPC-enabled llama.cpp images built and pushed to registry (`llama-cpp:rpc-patched-v4`)
- Network connectivity between nodes on port 50052
- Patched images with graceful error handling (see `images/llama-cpp/Dockerfile.rpc-patched`)

## Build RPC Images

Build and push the RPC-enabled images:

```bash
cd /home/codeai/fluxibri_core/images/llama-cpp

# Build RPC (CPU) for all architectures
./build.sh rpc

# Build RPC with ROCm for AMD GPU nodes
./build.sh rpc-rocm

# Or build all RPC variants
./build.sh rpc-all
```

Verify images in registry:

```bash
# Using in-cluster registry service
curl -s http://registry.container-registry.svc.cluster.local:5000/v2/llama-cpp/tags/list | jq
# Or via NodePort (from outside cluster)
curl -s http://<any-node-ip>:30500/v2/llama-cpp/tags/list | jq
```

Expected tags: `rpc`, `rpc-rocm`, `rpc-patched-v4`

## Deploy RPC Infrastructure

### Option 1: Use Kustomize (Recommended)

```bash
# Deploy complete RPC stack
kubectl apply -k deploy/k3s/llama-box/rpc/

# Check status
kubectl -n llama-box-system get pods -l component=rpc-worker
kubectl -n llama-box-system get pods -l component=rpc-coordinator
```

### Option 2: Manual Deployment

```bash
# Create namespace
kubectl apply -f deploy/k3s/llama-box/namespace.yaml

# Deploy RPC workers first
kubectl apply -f deploy/k3s/llama-box/rpc-worker.yaml
kubectl apply -f deploy/k3s/llama-box/rpc-services.yaml

# Wait for workers to be ready
kubectl -n llama-box-system wait --for=condition=ready pod -l component=rpc-worker --timeout=120s

# Deploy coordinator
kubectl apply -f deploy/k3s/llama-box/rpc-coordinator.yaml
```

## Test Plan

### Phase 1: RPC Worker Validation

**Objective**: Verify RPC workers start correctly on each node.

```bash
# Check worker pods on each node
kubectl -n llama-box-system get pods -l component=rpc-worker -o wide

# Expected output:
# NAME                      READY   STATUS    NODE
# llama-rpc-worker-xxxxx    1/1     Running   codeai-worker
# llama-rpc-worker-yyyyy    1/1     Running   codeai-thinkpad

# Check worker logs
kubectl -n llama-box-system logs -l component=rpc-worker --tail=50

# Verify RPC port is listening
kubectl -n llama-box-system exec -it ds/llama-rpc-worker -- netstat -tlnp | grep 50052
```

### Phase 2: Worker Discovery

**Objective**: Verify coordinator can discover RPC workers via DNS.

```bash
# Test DNS resolution from within cluster
kubectl -n llama-box-system run dns-test --rm -it --image=alpine -- sh -c "
  apk add --no-cache bind-tools > /dev/null 2>&1
  dig +short llama-rpc-workers.llama-box-system.svc.cluster.local A
"

# Expected: List of worker pod IPs (one per line)
# 10.42.1.5
# 10.42.2.8
```

### Phase 3: Coordinator Startup

**Objective**: Verify coordinator connects to workers and loads model.

```bash
# Check coordinator pod
kubectl -n llama-box-system get pods -l component=rpc-coordinator

# View coordinator logs for RPC connection
kubectl -n llama-box-system logs -l component=rpc-coordinator --tail=100

# Look for:
# - "Starting llama-server with RPC workers: 10.x.x.x:50052,10.x.x.x:50052"
# - "model loaded" or similar success message
```

### Phase 4: Distributed Inference Test

**Objective**: Verify inference works and layers are distributed.

```bash
# Port-forward to coordinator
kubectl -n llama-box-system port-forward svc/llama-rpc-api 8080:8080 &

# Test completion endpoint
curl -X POST http://localhost:8080/completion \
  -H "Content-Type: application/json" \
  -d '{
    "prompt": "The capital of France is",
    "n_predict": 32,
    "temperature": 0.7
  }'

# Test chat endpoint
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2.5-1.5b-instruct",
    "messages": [
      {"role": "user", "content": "What is 2+2?"}
    ],
    "max_tokens": 100
  }'
```

### Phase 5: Performance Comparison

**Objective**: Compare distributed inference vs single-node.

#### Baseline (Single Node)

```bash
# Deploy single-node server
kubectl apply -f deploy/k3s/llama-box/server.yaml

# Run benchmark
time curl -X POST http://localhost:8080/completion \
  -H "Content-Type: application/json" \
  -d '{
    "prompt": "Write a detailed essay about machine learning",
    "n_predict": 256,
    "temperature": 0.7
  }'
```

#### Distributed (RPC)

```bash
# Ensure RPC deployment is active
kubectl -n llama-box-system port-forward svc/llama-rpc-api 8081:8080 &

# Run same benchmark
time curl -X POST http://localhost:8081/completion \
  -H "Content-Type: application/json" \
  -d '{
    "prompt": "Write a detailed essay about machine learning",
    "n_predict": 256,
    "temperature": 0.7
  }'
```

**Metrics to Compare**:
- Time to first token (TTFT)
- Tokens per second (TPS)
- Total completion time
- Memory usage per node

### Phase 6: Layer Distribution Verification

**Objective**: Confirm model layers are actually distributed.

```bash
# Check coordinator metrics
curl http://localhost:8080/metrics | grep -E "(layers|rpc)"

# Check worker logs for layer loading
kubectl -n llama-box-system logs -l component=rpc-worker | grep -i "layer"
```

## Troubleshooting

### Workers Not Starting

```bash
# Check events
kubectl -n llama-box-system describe ds/llama-rpc-worker

# Check image pull
kubectl -n llama-box-system get events --sort-by='.lastTimestamp' | grep -i pull
```

### Coordinator Cannot Find Workers

```bash
# Verify headless service
kubectl -n llama-box-system get svc llama-rpc-workers -o yaml

# Check endpoints
kubectl -n llama-box-system get endpoints llama-rpc-workers

# Manual DNS test
kubectl -n llama-box-system run dns-debug --rm -it --image=busybox -- nslookup llama-rpc-workers
```

### RPC Connection Failures

```bash
# Test direct connectivity
kubectl -n llama-box-system run nc-test --rm -it --image=alpine -- sh -c "
  apk add --no-cache netcat-openbsd
  nc -vz <worker-ip> 50052
"

# Check for NetworkPolicy blocking traffic
kubectl -n llama-box-system get networkpolicy
```

### Performance Issues

```bash
# Check network latency between nodes
kubectl -n llama-box-system run ping-test --rm -it --image=alpine -- ping -c 5 <worker-ip>

# Check for CPU throttling
kubectl -n llama-box-system top pods

# Check node resources
kubectl top nodes
```

## Expected Results

### Verified Test Results (8 Workers, January 2026)

| Test | Result | Time |
|------|--------|------|
| Basic Inference | PASS | ~1s |
| Long Context (866 tokens) | PASS | 16s |
| Extreme Context (742 words output) | PASS | 35s |
| 5 Concurrent Requests | 100% | 40-65s |
| 10 Concurrent Requests | 80% | 2 timeouts |
| 50 Rapid Requests | 100% | stable |

### Performance Metrics (Observed)

| Metric | Single Node | 2-Node RPC | 8-Node RPC |
|--------|-------------|------------|------------|
| Worker CPU (peak) | 100% | 60-70% | 60-80% |
| Memory/Worker | full model | ~150 MiB | ~105-150 MiB |
| Model Distribution | N/A | sharded | sharded |
| Stability | stable | stable | stable |

**Notes**:
- Memory usage per worker decreases with more workers (model layer sharding)
- CPU load is well distributed across all workers
- Larger models become possible with distributed memory
- RPC overhead is minimal with hostNetwork configuration
- Recommended: 2-6 workers for optimal performance, 8+ workers may increase latency

## Security Considerations

The RPC protocol is **NOT SECURE** and should never be exposed outside the cluster:

1. RPC workers only listen on internal cluster network (hostNetwork)
2. NetworkPolicy restricts RPC traffic to coordinator pods
3. No external ingress for port 50052
4. Use hostNetwork for lowest latency between nodes

For production, consider:
- Running on dedicated GPU VLAN
- Additional firewall rules at node level
- Monitoring for unusual RPC traffic patterns

## Cleanup

```bash
# Remove RPC deployment
kubectl delete -k deploy/k3s/llama-box/rpc/

# Or manual cleanup
kubectl delete -f deploy/k3s/llama-box/rpc-coordinator.yaml
kubectl delete -f deploy/k3s/llama-box/rpc-worker.yaml
kubectl delete -f deploy/k3s/llama-box/rpc-services.yaml
```
