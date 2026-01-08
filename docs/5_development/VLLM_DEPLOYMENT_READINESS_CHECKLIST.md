---
title: "vLLM Multi-Arch Deployment Readiness Checklist"
summary: "Pre-deployment validation and post-deployment monitoring for TinyLlama StatefulSet"
updated: 2026-01-08
---

# vLLM Multi-Arch Deployment Readiness Checklist

**Status:** Build in progress (ETA 15-25 min remaining)  
**Target Model:** TinyLlama-1.1B-Chat-v1.0  
**Target Nodes:** 3 heterogeneous (AMD64 ROCm, ARM64 Jetson CUDA, ARM64 T14s CPU-only)

---

## ✅ Pre-Deployment Phase (Before Build Completion)

### Infrastructure Validation

- [ ] **Dockerfile.vllm-multiarch** exists and debugged
  - File: `deploy/k3s/exo/Dockerfile.vllm-multiarch`
  - TARGETARCH-based image selection: amd64, arm64
  - ROCm optimization flags present (ROCM_HOME, HIP_PLATFORM, VLLM_TARGET_DEVICE)
  - Non-root user configured (vllm:vllm)
  - Healthcheck present: `/health` endpoint

- [ ] **build-vllm-multiarch.sh** script ready
  - File: `deploy/k3s/exo/build-vllm-multiarch.sh`
  - Distributed buildx configuration: insecure-multiarch builder
  - 4 image variants configured:
    * `amd64-v0.6.3.post1` (ROCm)
    * `jetson-v0.6.3.post1` (CUDA ARM)
    * `t14s-cpu-v0.6.3.post1` (CPU-only)
    * `v0.6.3.post1` (Universal manifest)
  - Registry target: `192.168.1.12:5000/fluxibri/vllm`
  - Logging to `/tmp/vllm-build-v3.log`

- [ ] **vllm-statefulset.yaml** updated
  - File: `deploy/k3s/exo/vllm-statefulset.yaml`
  - Image tag: `192.168.1.12:5000/fluxibri/vllm:v0.6.3.post1` (multi-arch)
  - No amd64-only nodeSelector (allows all GPU nodes)
  - Model environment variable: `TinyLlama/TinyLlama-1.1B-Chat-v1.0`
  - GPU requests/limits configured per pod
  - Health probes configured (liveness, readiness)
  - PVC size: 100Gi per pod (sufficient for TinyLlama + cache)

- [ ] **Namespace exists**
  - Namespace: `exo-system` (or `default`)
  - Check: `kubectl get ns exo-system` (or `kubectl get ns default`)
  - If missing: `kubectl create namespace exo-system`

- [ ] **GPU nodes ready**
  - Node 1 (192.168.1.16, fluxibriserver): AMD64, ROCm available
  - Node 2 (192.168.1.15, codeaijetson): ARM64, NVIDIA Jetson
  - Node 3 (192.168.1.237, T14s): ARM64, CPU-only
  - Check node labels: `kubectl get nodes --show-labels | grep kubernetes.io/arch`
  - Expected: nodes labeled with `kubernetes.io/arch=amd64` or `kubernetes.io/arch=arm64`

### Registry Readiness

- [ ] **Registry accessible**
  - Command: `curl -s http://192.168.1.12:5000/v2/_catalog | jq .repositories`
  - Expected: Non-empty list (existing images present)
  - If empty: Registry likely not initialized

- [ ] **BuildKit configured for HTTP registry**
  - File: `/etc/buildkitd.toml` or mounted config
  - Key setting: `http = true` in `[registry."192.168.1.12:5000"]`
  - Check: `docker buildx inspect insecure-multiarch` → should show config mounted
  - If missing: `kubectl apply -f deploy/k3s/core/system/registries.yaml` on all nodes

### Build Prerequisites

- [ ] **Docker buildx available**
  - Command: `docker buildx ls | grep insecure-multiarch`
  - Expected: Builder exists and shows all nodes (amd64, arm64)
  - If missing: Run `make -C deploy/k3s mcp-builder-ensure`

- [ ] **Build script executable**
  - Command: `ls -la deploy/k3s/exo/build-vllm-multiarch.sh`
  - Expected: `-rwxr-xr-x` (executable)
  - If not: `chmod +x deploy/k3s/exo/build-vllm-multiarch.sh`

- [ ] **Disk space available on all nodes**
  - Command: `df -h /var/lib/docker` on each node
  - Expected: >50Gi free on at least 2 nodes (for build cache)
  - If low: Run cleanup: `docker system prune --all`

---

## 🔄 Build Execution Phase (In Progress)

### Build Monitoring

- [ ] **Build process running**
  - Terminal ID: `d923f879-610f-4a76-b8cd-2316e8153721`
  - Status: Running AMD64 stage (installing build packages)
  - ETA: 15-25 minutes remaining (~30-45 min total)
  - Log file: `/tmp/vllm-build-v3.log`

- [ ] **Build progress tracked**
  - Check: `tail -100 /tmp/vllm-build-v3.log | tail -50`
  - Expected stages in order:
    1. Pulling base image (`python:3.11-slim-bookworm`)
    2. Installing build packages (apt-get)
    3. Installing ROCm packages (AMD64 only)
    4. Cloning vLLM source (from GitHub)
    5. Running `pip install -e .` (build vLLM)
    6. Creating universal manifest (multi-arch tag)
  - Red flags: NCCL errors, compilation failures, OOM (out of memory)

- [ ] **No build errors detected**
  - Check log for: `error:`, `failed:`, `ERROR`, `FAILED`
  - If found: Review context, may need to re-run with fixes
  - Common issues:
    * Network timeout → re-run (idempotent)
    * NCCL library missing → already fixed in Dockerfile
    * Disk full → cleanup and retry
    * Out of memory → reduce parallel builds

### Resource Monitoring During Build

- [ ] **Cluster health maintained**
  - Command: `kubectl get nodes`
  - Expected: All 7 nodes Ready (not MemoryPressure or DiskPressure)
  - Command: `kubectl top nodes` (should show reasonable CPU/memory)
  - If degraded: Build may be impacting cluster, restart after build completes

- [ ] **BuildKit pod running**
  - Command: `kubectl get pods -n buildkit-system` (if separate namespace)
  - Expected: 1+ buildkitd pod Running
  - Command: `docker buildx du` (check cache usage)
  - Expected: <20Gi total cache (cleanup if exceeds 50Gi)

---

## ✅ Post-Build Phase (After Build Completes)

### Image Verification

- [ ] **All 4 image variants pushed to registry**
  - Command: `curl -s http://192.168.1.12:5000/v2/fluxibri/vllm/tags/list | jq '.tags'`
  - Expected output:
    ```json
    [
      "amd64-v0.6.3.post1",
      "jetson-v0.6.3.post1",
      "t14s-cpu-v0.6.3.post1",
      "v0.6.3.post1"
    ]
    ```
  - If missing: Images may still be building, wait and re-check

- [ ] **Universal manifest created**
  - Tag: `v0.6.3.post1` (no architecture prefix)
  - Contains pointers to all 3 architecture-specific images
  - Kubernetes will auto-select correct variant per node

- [ ] **Image sizes reasonable**
  - Command: `curl -s http://192.168.1.12:5000/v2/fluxibri/vllm/manifests/v0.6.3.post1 | jq '.layers[].size' | awk '{s+=$1} END {print s/1024/1024/1024}'` (approximate)
  - Expected: 3-5Gi per architecture (vLLM + dependencies)
  - If >10Gi: Likely includes unnecessary artifacts, rebuild with cleanup

- [ ] **Image pullable from all nodes**
  - AMD64 (fluxibriserver): `docker pull 192.168.1.12:5000/fluxibri/vllm:amd64-v0.6.3.post1`
  - ARM64 Jetson: `ssh codeaijetson@192.168.1.15 "docker pull 192.168.1.12:5000/fluxibri/vllm:jetson-v0.6.3.post1"`
  - ARM64 T14s: `ssh codeai@192.168.1.237 "docker pull 192.168.1.12:5000/fluxibri/vllm:t14s-cpu-v0.6.3.post1"`
  - Expected: Images pull successfully (may take 2-5 min per node)

### Deployment Preparation

- [ ] **StatefulSet manifest ready**
  - File: `deploy/k3s/exo/vllm-statefulset.yaml`
  - Verified image tag: `192.168.1.12:5000/fluxibri/vllm:v0.6.3.post1`
  - Verified namespace (likely `exo-system` or `default`)
  - Verified PVC size (100Gi)
  - Verified replicas: 3 (one per GPU node)

- [ ] **No deployment conflicts**
  - Check existing: `kubectl get statefulsets -A | grep vllm`
  - If exists: Either delete and recreate or update in place
  - For update: `kubectl apply -f deploy/k3s/exo/vllm-statefulset.yaml`
  - For fresh: `kubectl delete statefulset -n exo-system exo-vllm` first if needed

---

## 📊 Deployment Phase (kubectl apply)

### Deployment Execution

- [ ] **StatefulSet deployed successfully**
  - Command: `kubectl apply -f deploy/k3s/exo/vllm-statefulset.yaml`
  - Expected output: `statefulset.apps/exo-vllm created` or `configured`
  - Check status: `kubectl get statefulset -n exo-system exo-vllm`
  - Expected: `READY: 3/3` (may take 5-10 min initially)

- [ ] **All 3 pods created**
  - Command: `kubectl get pods -n exo-system -l app=exo-vllm -o wide`
  - Expected pods:
    * `exo-vllm-0` (on AMD64 node fluxibriserver)
    * `exo-vllm-1` (on ARM64 Jetson)
    * `exo-vllm-2` (on ARM64 T14s)
  - Status: `Running` (not `Pending`, `CrashLoopBackOff`, `ImagePullBackOff`)

- [ ] **Pods reach Running state**
  - Command: `kubectl get pods -n exo-system -w` (watch mode)
  - Timeline:
    * 0-30s: `Pending` (scheduling, pulling image)
    * 30-120s: `ContainerCreating` (image pull, container start)
    * 120-300s: `Running` (app initialization, model loading)
  - Watch until all 3 show `Running: 1/1 Ready`

### Pod Logs Review

- [ ] **Pod-0 (AMD64) startup logs clean**
  - Command: `kubectl logs -n exo-system exo-vllm-0 --tail=200 | head -50`
  - Expected: vLLM startup messages (loading model, initializing engine)
  - Red flags:
    * `CUDA_ERROR` (GPU not detected)
    * `ROCm error` (ROCm not initialized)
    * `OutOfMemory` (model too large for GPU)
    * `Model not found` (model download failed)

- [ ] **Pod-1 (Jetson) startup logs clean**
  - Command: `kubectl logs -n exo-system exo-vllm-1 --tail=200 | head -50`
  - Expected: Similar vLLM startup (may see Jetson-specific messages)
  - May take longer than AMD (Jetson slower)

- [ ] **Pod-2 (T14s) startup logs clean**
  - Command: `kubectl logs -n exo-system exo-vllm-2 --tail=200 | head -50`
  - Expected: CPU-only mode startup
  - May be slower (no GPU), but should not error

---

## 🏥 Health Checks (Post-Deployment)

### Readiness & Liveness Probes

- [ ] **All probes passing**
  - Command: `kubectl get pods -n exo-system exo-vllm-0 -o jsonpath='{.status.conditions[*]}'`
  - Expected: All conditions True
    * Ready: True
    * ContainersReady: True
    * Initialized: True
    * PodScheduled: True

- [ ] **Model loaded successfully**
  - Command: `kubectl exec -it -n exo-system exo-vllm-0 -- curl -s http://localhost:8000/health | jq`
  - Expected: `{"status": "ok"}` or similar

### API Endpoints

- [ ] **Port forward to Pod-0**
  - Command: `kubectl port-forward -n exo-system svc/exo-vllm 8000:8000 &`
  - Expected: Listening on localhost:8000

- [ ] **List available models**
  - Command: `curl -s http://localhost:8000/v1/models | jq '.data[0]'`
  - Expected: `{"id": "TinyLlama-1.1B-Chat-v1.0", "object": "model", ...}`

- [ ] **Test simple inference**
  - Command:
    ```bash
    curl -X POST http://localhost:8000/v1/chat/completions \
      -H "Content-Type: application/json" \
      -d '{
        "model": "TinyLlama-1.1B-Chat-v1.0",
        "messages": [{"role": "user", "content": "Hello, what is your name?"}],
        "max_tokens": 100
      }' | jq '.choices[0].message.content'
    ```
  - Expected: Generated text response from TinyLlama
  - Latency: 2-5 seconds for AMD (fastest), 5-10 for Jetson, 10-20 for T14s (CPU)

### Cross-Node Validation

- [ ] **Pod-1 (Jetson) responds correctly**
  - Command: `kubectl port-forward -n exo-system exo-vllm-1 8001:8000 &`
  - Test inference: Same curl command, port 8001
  - Expected: Valid response (may be slightly slower than Pod-0)

- [ ] **Pod-2 (T14s) responds correctly**
  - Command: `kubectl port-forward -n exo-system exo-vllm-2 8002:8000 &`
  - Test inference: Same curl command, port 8002
  - Expected: Valid response (slower due to CPU-only)

---

## 📈 Performance Monitoring

### Resource Usage

- [ ] **GPU memory reasonable**
  - Command: `kubectl top pod -n exo-system exo-vllm-0` (repeat for Pod-1, Pod-2)
  - Expected: CPU 1-2 cores, Memory 2-4Gi per pod
  - If >8Gi: Model may be too large, consider smaller model

- [ ] **GPU utilization visible**
  - Command: `ssh codeai@192.168.1.16 "rocm-smi"` (AMD64)
  - Command: `ssh codeaijetson@192.168.1.15 "nvidia-smi"` (Jetson)
  - Expected: GPU memory allocated, compute utilization >0% during inference

- [ ] **Network bandwidth acceptable**
  - Monitor during inference (may be slow on first test)
  - Expected: <100MB/s sustained (model weights loaded once)

### Load Testing (Optional, for Production)

- [ ] **Concurrent requests handled**
  - Script: Generate 10 concurrent requests to each pod
  - Expected: All complete within 30 seconds
  - No `Connection refused` or timeout errors
  - Latency increase <2x at 10 concurrent vs 1

- [ ] **Scaling behavior (if HPA enabled)**
  - Generate sustained load (>70% CPU utilization)
  - Expected: StatefulSet auto-scales to 5+ replicas
  - Check: `kubectl get statefulset -n exo-system exo-vllm --watch`

---

## 🔧 Post-Deployment Cleanup

- [ ] **Remove port-forward processes**
  - Command: `pkill -f 'port-forward'`

- [ ] **Cleanup build logs (optional)**
  - Command: `rm /tmp/vllm-build-v3.log` (if space constrained)
  - Keep for reference if needed

- [ ] **Update documentation**
  - File: `AGENTS_V2.md` → Mark Phase 2b complete
  - File: `CHANGELOG.md` → Add vLLM deployment note
  - Commit: `git add -A && git commit -m "feat: deploy vLLM multi-arch TinyLlama"`

---

## ⚠️ Rollback Procedure (If Issues)

If deployment fails or performance is unacceptable:

```bash
# 1. Delete StatefulSet (keeps PVCs)
kubectl delete statefulset -n exo-system exo-vllm

# 2. Wait for pods to terminate
kubectl get pods -n exo-system -w

# 3. Check PVCs (don't delete unless sure)
kubectl get pvc -n exo-system

# 4. Revert to previous image (if available)
kubectl set image statefulset/exo-vllm \
  vllm=192.168.1.12:5000/fluxibri/vllm:previous-tag \
  -n exo-system

# 5. Or redeploy with fixed manifest
kubectl apply -f deploy/k3s/exo/vllm-statefulset.yaml.backup
```

---

## 📋 Summary Checklist

**Pre-Deployment:**
- [ ] Infrastructure validated (Dockerfile, script, StatefulSet, registry, GPU nodes)
- [ ] Build prerequisites met (buildx, disk space, registry config)

**Build Phase:**
- [ ] Build running and monitored
- [ ] No critical errors detected

**Post-Build:**
- [ ] All 4 image variants pushed to registry
- [ ] Images pullable from all nodes

**Deployment:**
- [ ] StatefulSet deployed, all 3 pods Running
- [ ] Probes passing, model loaded

**Validation:**
- [ ] Health checks passing
- [ ] Inference working on all 3 nodes
- [ ] Performance acceptable

**Post-Deployment:**
- [ ] Documentation updated
- [ ] Changes committed to git
- [ ] Ready for Phase 3 (monitoring setup)

---

**Next Step:** Monitor build completion, then proceed with deployment.  
**Estimated Time to Full Operational:** ~45 min (build) + 10 min (deployment + validation) = 55 min total

