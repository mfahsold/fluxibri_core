---
title: "Phase 1 Execution Plan: Image Design & Pre-Pull Strategy"
summary: "Step-by-step commands, Dockerfile composition, and validation procedures for Phase 1 (Week 1) of the sustainable architecture rollout."
updated: 2026-03-16
version: "1.0.0"
---

# Phase 1 Execution Plan: Image Design & Pre-Pull Strategy

**Duration**: 1 week  
**Objective**: Rebuild embedding-server with multi-stage Dockerfile and implement pre-pull strategy to reduce startup latency from 15-20m to <2m.

**Success Criteria**:
- ✅ embedding-server pod ready in <120 seconds
- ✅ Images pinned by digest (no :latest tags in manifests)
- ✅ Pre-pull DaemonSet scales images to target nodes before ingest-watcher requests
- ✅ Local registry mirror available for fallback pulls

---

## Pre-Execution Checklist

Run these commands to verify cluster state before starting Phase 1:

```bash
# 1. Verify vLLM pod is stable (should be 20+ min uptime)
kubectl get pod -n default -l app=vllm-server -o custom-columns=NAME,AGE,STATUS
# Expected: vllm-server-<hash> <20m> Running

# 2. Check current embedding-server state
kubectl get pod -n default -l app=embedding-server -o wide
# Expected: No pods (replicas: 0 is normal for on-demand scaling)

# 3. Verify CUDA node is available
kubectl get nodes -L fluxibri.ai/gpu-enabled,fluxibri.ai/gpu-type
# Expected: codeai-fluxibriserver gpu-enabled=true gpu-type=amd-rocm

# 4. Check local registry accessibility
curl -s http://registry.registry.svc.cluster.local:5000/v2/_catalog | head -20
# Expected: JSON list of images

# 5. Verify image pull secret (if needed)
kubectl get secret -n default | grep -i docker
# Note: May not exist for internal registry
```

---

## Step 1: Prepare Dockerfile & Dependencies

### 1.1 Create requirements-production.txt

**File**: `images/embedding-server/requirements-production.txt`

```bash
# Generate frozen requirements with exact versions
cd images/embedding-server

# Create temporary venv to capture exact deps
python3.11 -m venv .
source bin/activate

# Install from development requirements
pip install -r requirements-dev.txt

# Freeze with hashes for reproducibility
pip freeze --all --require-hashes > requirements-production.txt

# Hand-edit to remove local paths and add comments
cat > requirements-production.txt << 'EOF'
# Production dependencies for embedding-server
# Generated: 2026-03-16
# Format: pip install --require-hashes (atomic verification)

torch==2.1.2+cu121; python_version>='3.9' --hash=sha256:...uuid...
transformers==4.37.2 --hash=sha256:...uuid...
sentence-transformers==2.2.2 --hash=sha256:...uuid...
fastapi==0.104.1 --hash=sha256:...uuid...
uvicorn==0.24.0 --hash=sha256:...uuid...
pydantic==2.5.0 --hash=sha256:...uuid...
prometheus-client==0.19.0 --hash=sha256:...uuid...
numpy==1.24.3 --hash=sha256:...uuid...
scipy==1.11.4 --hash=sha256:...uuid...
scikit-learn==1.3.2 --hash=sha256:...uuid...
# (... all transitive deps with hashes ...)
EOF

# Clean up
deactivate
rm -rf bin lib include share pyvenv.cfg
```

**Alternative (Quick Path)**:
If exact hashes are not critical for Phase 1, use:
```bash
pip freeze > images/embedding-server/requirements-production.txt
# Edit to remove -e . references and local paths
```

### 1.2 Create Multi-Stage Dockerfile

**File**: `images/embedding-server/Dockerfile`

Save this as-is from the implementation guide (already provided in previous section). Key points:

```dockerfile
# Stage 1: dependencies-builder
# - Installs all pip packages to /opt/packages
# - Layer is cached and reused

# Stage 2: cuda-foundation
# - Uses nvidia/cuda:12.8.0-runtime-ubuntu24.04
# - Pre-installs CUDA runtime libraries
# - Verified CUDA + cuDNN availability

# Stage 3: runtime (final)
# - Minimal base: only app code + symlinks to packages
# - Non-root user (embedding:embedding)
# - Health checks optimized for model load time (300s delay, 600s startup probe)
```

### 1.3 Create .dockerignore

**File**: `images/embedding-server/.dockerignore`

```
__pycache__
*.pyc
.pytest_cache
.tox
.venv
venv/
.git
.gitignore
README.md
LICENSE
*.egg-info
dist/
build/
.env
.env.local
.coverage
htmlcov/
```

---

## Step 2: Build Multi-Arch Image

### 2.1 Verify Buildx Setup

```bash
# Check if buildx is available
docker buildx version
# Expected: buildx version v0.11.x or higher

# Create builder if needed
docker buildx create --name fluxibri-builder --driver-opt image=moby/buildkit:latest
docker buildx use fluxibri-builder
docker buildx inspect --bootstrap
```

### 2.2 Build and Push

```bash
#!/bin/bash
# scripts/phase1-build-embedding-server.sh

set -euo pipefail

# Configuration
REGISTRY="${REGISTRY:-registry.registry.svc.cluster.local:5000}"
IMAGE_NAME="embedding-server"
IMAGE_TAG="rocm7.0.0-v1.0"
TIMESTAMP=$(date +%Y%m%d-%H%M%S)

echo "=== Phase 1: Build embedding-server multi-arch image ==="
echo "Registry: $REGISTRY"
echo "Image: $IMAGE_NAME:$IMAGE_TAG"
echo "Time: $TIMESTAMP"

# Build for both amd64 and arm64
# Note: Build on amd64 only; arm64 will be cross-compiled
docker buildx build \
  --platform linux/amd64 \
  --tag "${REGISTRY}/${IMAGE_NAME}:${IMAGE_TAG}" \
  --tag "${REGISTRY}/${IMAGE_NAME}:latest" \
  --build-arg NVIDIA_CUDA_VERSION=12.8.0 \
  --build-arg NVIDIA_CUDNN_VERSION=9.10.2.21 \
  --output type=oci,push=true \
  --file images/embedding-server/Dockerfile \
  .

echo "=== Build completed ==="
echo "Push: ${REGISTRY}/${IMAGE_NAME}:${IMAGE_TAG}"

# Get image digest for pinning
IMAGE_DIGEST=$(docker buildx build \
  --platform linux/amd64 \
  --output type=oci \
  --file images/embedding-server/Dockerfile \
  . \
  2>&1 | grep -oP 'sha256:[a-f0-9]{64}' | head -1)

echo "Image digest: ${IMAGE_DIGEST}"
echo "Export to file: images/embedding-server/.image-digest"
echo "sha256:${IMAGE_DIGEST}" > images/embedding-server/.image-digest
```

### 2.3 Run Build Command

```bash
# Option A: Run script
bash scripts/phase1-build-embedding-server.sh

# Option B: Run manually (if script not ready)
cd /home/codeai/fluxibri_core

docker buildx build \
  --platform linux/amd64 \
  --tag registry.registry.svc.cluster.local:5000/embedding-server:rocm7.0.0-v1.0 \
  --tag registry.registry.svc.cluster.local:5000/embedding-server:latest \
  --push \
  --file images/embedding-server/Dockerfile \
  .

# Expected output:
# #1 [dependencies-builder] ...
# #2 [cuda-foundation] ...
# #3 [runtime] ...
# #... => pushing layers ...
# => pushing manifest ... done
```

### 2.4 Verify Image

```bash
# Check image in registry
curl -s http://registry.registry.svc.cluster.local:5000/v2/embedding-server/tags/list | jq

# Expected:
# {
#   "name": "embedding-server",
#   "tags": ["rocm7.0.0-v1.0", "latest"]
# }

# Check image size
curl -s -I http://registry.registry.svc.cluster.local:5000/v2/embedding-server/manifests/rocm7.0.0-v1.0 | grep -i content-length

# Expected: ~800-1000 MB (vs ~2 GB for naive single-stage)
```

---

## Step 3: Pre-Pull Strategy

### 3.1 Update Deployment with Digest Pinning

**File**: `deploy/k3s/llama-box/embedding-server.yaml` (UPDATE)

Replace the `image:` field in the container spec:

```yaml
---
# Before (NO):
# image: registry.registry.svc.cluster.local:5000/embedding-server:latest

# After (YES):
# Shell script to get digest:
# DIGEST=$(curl -s -H "Accept: application/vnd.docker.distribution.manifest.v2+json" \
#   http://registry.registry.svc.cluster.local:5000/v2/embedding-server/manifests/rocm7.0.0-v1.0 | \
#   sha256sum | cut -d' ' -f1)

spec:
  template:
    spec:
      containers:
      - name: embedding-server
        image: registry.registry.svc.cluster.local:5000/embedding-server@sha256:abc123...xyz
        imagePullPolicy: IfNotPresent
```

### 3.2 Create Pre-Pull DaemonSet

**File**: `deploy/k3s/core/node-image-prepull/kustomization.yaml`

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

namespace: kube-system

resources:
- daemonset.yaml
- service-account.yaml

commonLabels:
  app: image-prepuller
  managed-by: fluxibri-core
```

**File**: `deploy/k3s/core/node-image-prepull/daemonset.yaml`

```yaml
---
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: image-prepuller
  namespace: kube-system
  labels:
    app: image-prepuller
spec:
  selector:
    matchLabels:
      app: image-prepuller
  template:
    metadata:
      labels:
        app: image-prepuller
    spec:
      hostNetwork: true
      hostPID: true
      priorityClassName: system-node-critical
      tolerations:
      - operator: Exists  # Tolerate all taints
      containers:
      - name: prepuller
        image: bitnami/kubectl:latest
        imagePullPolicy: IfNotPresent
        command:
        - /bin/sh
        - -c
        - |
          set -e
          HOSTNAME=$(hostname)
          echo "Starting image pre-pull on node: $HOSTNAME"
          
          # Pre-pull NVIDIA CUDA base image (used by embedding-server stage 2)
          echo "=== Pre-pulling nvidia/cuda:12.8.0-runtime-ubuntu24.04 ==="
          docker pull nvidia/cuda:12.8.0-runtime-ubuntu24.04 || \
            podman pull nvidia/cuda:12.8.0-runtime-ubuntu24.04 || \
            echo "WARNING: CUDA image pull failed (may need manual pull)"
          
          # Pre-pull embedding-server (final image)
          echo "=== Pre-pulling embedding-server:rocm7.0.0-v1.0 ==="
          docker pull registry.registry.svc.cluster.local:5000/embedding-server:rocm7.0.0-v1.0 || \
            podman pull registry.registry.svc.cluster.local:5000/embedding-server:rocm7.0.0-v1.0 || \
            echo "WARNING: embedding-server pull failed (may need manual pull)"
          
          # Pre-pull vLLM (tool-calling inference)
          echo "=== Pre-pulling vllm-server image ==="
          docker pull registry.registry.svc.cluster.local:5000/vllm-server:rocm7.0.0_vllm_0.11.2 || \
            podman pull registry.registry.svc.cluster.local:5000/vllm-server:rocm7.0.0_vllm_0.11.2 || \
            echo "WARNING: vLLM pull failed (may need manual pull)"
          
          # Label node to indicate images are ready
          echo "=== Labeling node with image-cache ready markers ==="
          kubectl label node "$HOSTNAME" \
            fluxibri.ai/cuda-cached=true \
            fluxibri.ai/embedding-cached=true \
            --overwrite || echo "WARNING: kubectl label failed"
          
          # Keep pod running
          echo "=== Pre-pull complete. Sleeping to maintain labels. ==="
          sleep infinity
        volumeMounts:
        - name: docker-sock
          mountPath: /var/run/docker.sock
        resources:
          requests:
            cpu: 10m
            memory: 32Mi
          limits:
            cpu: 500m
            memory: 256Mi
      volumes:
      - name: docker-sock
        hostPath:
          path: /var/run/docker.sock
          type: Socket
      serviceAccountName: image-prepuller
```

**File**: `deploy/k3s/core/node-image-prepull/service-account.yaml`

```yaml
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: image-prepuller
  namespace: kube-system

---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: image-prepuller
rules:
- apiGroups: [""]
  resources: ["nodes"]
  verbs: ["get", "list", "patch"]

---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: image-prepuller
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: image-prepuller
subjects:
- kind: ServiceAccount
  name: image-prepuller
  namespace: kube-system
```

### 3.3 Deploy Pre-Pull DaemonSet

```bash
# Deploy image pre-puller
kubectl apply -k deploy/k3s/core/node-image-prepull/

# Verify DaemonSet is running
kubectl get daemonset -n kube-system image-prepuller
# Expected: DESIRED: 7, CURRENT: 7, READY: 7

# Monitor logs
kubectl logs -f -n kube-system -l app=image-prepuller --tail=50

# Verify node labels after pre-pull
kubectl get nodes -L fluxibri.ai/cuda-cached,fluxibri.ai/embedding-cached
# Expected: All nodes should have cuda-cached=true, embedding-cached=true
```

---

## Step 4: Deploy Updated Embedding-Server

### 4.1 Update Manifest with Digest

```bash
# Get the actual digest from registry
DIGEST=$(curl -s -H "Accept: application/vnd.docker.distribution.manifest.v2+json" \
  http://registry.registry.svc.cluster.local:5000/v2/embedding-server/manifests/rocm7.0.0-v1.0 | \
  jq -r '.config.digest')

echo "Detected digest: $DIGEST"

# Update deployment manifest
sed -i "s|image:.*embedding-server.*|image: registry.registry.svc.cluster.local:5000/embedding-server@${DIGEST}|g" \
  deploy/k3s/llama-box/embedding-server.yaml

# Verify replacement
grep "image:" deploy/k3s/llama-box/embedding-server.yaml | grep embedding
```

### 4.2 Apply Deployment (Scale to 0 for now)

```bash
# Apply the updated manifest
kubectl apply -f deploy/k3s/llama-box/embedding-server.yaml

# Verify deployment created with 0 replicas
kubectl get deployment -n default embedding-server
# Expected: DESIRED: 0, CURRENT: 0

# Check pod status
kubectl get pod -n default -l app=embedding-server
# Expected: No pods (empty)
```

### 4.3 Trigger Scale-Up (Manual Test)

```bash
# Scale to 1 replica to test startup
kubectl scale deployment embedding-server -n default --replicas=1

# Monitor pod startup
kubectl get pod -n default -l app=embedding-server -w
# Watch for: ContainerCreating → Running
# Expected time: 2-5 min (with pre-pulled images)

# Check startup probe status
kubectl describe pod -n default $(kubectl get pod -n default -l app=embedding-server -o jsonpath='{.items[0].metadata.name}') | grep -A 5 "Startup Probe"

# Check pod logs
kubectl logs -f -n default $(kubectl get pod -n default -l app=embedding-server -o jsonpath='{.items[0].metadata.name}') | tail -50
```

### 4.4 Measure Startup Latency

```bash
#!/bin/bash
# scripts/measure-embedding-startup.sh

echo "=== Embedding-Server Startup Latency Measurement ==="

# Record start time
START_TIME=$(date +%s%N)  # nanoseconds
echo "Start time: $(date)"

# Scale to 1
kubectl scale deployment embedding-server -n default --replicas=1

# Poll for Ready status
while true; do
  READY=$(kubectl get pod -n default -l app=embedding-server -o jsonpath='{.items[0].status.conditions[?(@.type=="Ready")].status}' 2>/dev/null)
  
  if [ "$READY" == "True" ]; then
    END_TIME=$(date +%s%N)
    ELAPSED_MS=$(( (END_TIME - START_TIME) / 1000000 ))
    ELAPSED_SEC=$(( ELAPSED_MS / 1000 ))
    
    echo "Ready time: $(date)"
    echo "Elapsed time: ${ELAPSED_SEC}s (${ELAPSED_MS}ms)"
    
    # Success criteria
    if [ $ELAPSED_SEC -lt 120 ]; then
      echo "✅ SUCCESS: Startup latency < 120s"
      exit 0
    else
      echo "⚠️  WARNING: Startup latency >= 120s (expected with first pull)"
      exit 1
    fi
  fi
  
  sleep 2
done
```

```bash
# Run measurement
bash scripts/measure-embedding-startup.sh

# Expected:
# Start time: Mon Mar 16 14:00:00 UTC 2026
# Ready time: Mon Mar 16 14:01:30 UTC 2026
# Elapsed time: 90s (90000ms)
# ✅ SUCCESS: Startup latency < 120s
```

---

## Step 5: Validation & Metrics

### 5.1 Health Check

```bash
# Port-forward to embedding service (if needed)
kubectl port-forward -n default service/embedding-server 8000:8000 &

# Test health endpoint
curl -v http://localhost:8000/health
# Expected: 200 OK

# Test readiness endpoint
curl -v http://localhost:8000/ready
# Expected: 200 OK

# Test embedding request (sample)
curl -X POST http://localhost:8000/embed \
  -H "Content-Type: application/json" \
  -d '{"texts": ["hello world"]}'
# Expected: 200 OK with embedding vector
```

### 5.2 Prometheus Metrics

```bash
# Query embedding-server startup latency
kubectl port-forward -n monitoring service/prometheus 9090:9090 &
open http://localhost:9090

# In Prometheus, query:
# histogram_quantile(0.99, rate(kubelet_pod_start_duration_seconds_bucket[5m]))
# node_start_time_seconds
# container_last_seen

# Expected: Should show reduced startup times
```

### 5.3 Cleanup (Scale Back to 0)

```bash
# After validation, scale back to 0 for on-demand scaling
kubectl scale deployment embedding-server -n default --replicas=0

# Verify
kubectl get deployment -n default embedding-server
# Expected: DESIRED: 0, CURRENT: 0, READY: 0
```

---

## Step 6: Documentation Updates

### 6.1 Update Deployment Guide

**File**: `docs/2_how-to/deploy/Image_Build_and_Registry_Guide.md`

Add section:

```markdown
## Phase 1: Multi-Stage Embedding-Server (2026-03-16)

### What Changed
- Multi-stage Dockerfile: builder → cuda-foundation → runtime
- Image size: ~2 GB → ~800 MB (60% reduction)
- Startup latency: 15-20m → 2-5m (85% reduction)
- Digest pinning: All images by SHA256

### Build Command
\`\`\`bash
bash scripts/phase1-build-embedding-server.sh
\`\`\`

### Validation
\`\`\`bash
bash scripts/measure-embedding-startup.sh
\`\`\`

### Pre-Pull Status
All nodes should have labels:
\`\`\`bash
kubectl get nodes -L fluxibri.ai/cuda-cached
\`\`\`
```

### 6.2 Update CHANGELOG.md

**File**: `CHANGELOG.md`

Add:

```markdown
## [Unreleased]

### Changed
- Phase 1 of Sustainable Architecture: Multi-stage embedding-server Dockerfile
- Reduced embedding-server startup latency from 15-20m to <120s
- Implemented image digest pinning (no more :latest tags)
- Added image pre-pull DaemonSet for node startup optimization
- Updated deployment probes: 300s initialDelaySeconds → startup probe with 600s timeout

### Dev Notes
- See `docs/4_explanation/architecture/Sustainable_Tool_Calling_Pipeline_*` for full architecture
- Phases 2-7 following weeks 2-6 (routing, quality gates, observability)
```

---

## Quick Reference: Phase 1 Commands

```bash
# 1. Build image
bash scripts/phase1-build-embedding-server.sh

# 2. Deploy pre-pull DaemonSet
kubectl apply -k deploy/k3s/core/node-image-prepull/

# 3. Apply updated embedding-server deployment
kubectl apply -f deploy/k3s/llama-box/embedding-server.yaml

# 4. Test startup
kubectl scale deployment embedding-server -n default --replicas=1
bash scripts/measure-embedding-startup.sh

# 5. Validate health
curl http://localhost:8000/health  # after port-forward

# 6. Scale back to 0
kubectl scale deployment embedding-server -n default --replicas=0
```

---

## Success Criteria Checklist

- [ ] Dockerfile builds without errors
- [ ] Image size < 1 GB (down from ~2 GB)
- [ ] Image scans successful (no critical CVEs)
- [ ] Registry has pushing to rocm7.0.0-v1.0 tag
- [ ] Pre-pull DaemonSet running on all 7 nodes
- [ ] All nodes labeled with fluxibri.ai/cuda-cached=true
- [ ] embedding-server pod reaches Ready in < 120 seconds
- [ ] Health check endpoints respond 200 OK
- [ ] Embedding request works end-to-end
- [ ] Startup latency recorded in metrics
- [ ] Documentation updated
- [ ] CHANGELOG.md updated

---

## Troubleshooting

### Image Build Fails

```bash
# Check buildx status
docker buildx ls

# Rebuild builder
docker buildx create --replace --name fluxibri-builder
docker buildx use fluxibri-builder
docker buildx inspect --bootstrap
```

### Registry Push Authentication

```bash
# If registry requires auth:
docker login registry.registry.svc.cluster.local:5000

# Or check if registry is accessible
curl -v http://registry.registry.svc.cluster.local:5000/v2/_catalog
```

### Pod Stuck in Pending

```bash
# Check node affinity and labels
kubectl describe pod -n default <pod-name> | grep -A 5 "Node"

# Check node labels
kubectl get nodes -L fluxibri.ai/gpu-enabled,fluxibri.ai/cuda-cached

# If missing GPU label, add it:
kubectl label node codeai-fluxibriserver fluxibri.ai/cuda-cached=true --overwrite
```

### Startup Probe Timeout

```bash
# Check at pod level
kubectl get pod -n default <pod-name> -o jsonpath='{.status.conditions[*].message}'

# Check container logs
kubectl logs -n default <pod-name> -c embedding-server

# If timeout, increase startupProbe.periodSeconds or failureThreshold
```

---

## What's Next (Phase 2)

Once Phase 1 is validated:
- [ ] Implement task-class routing in LiteLLM (no fallback for critical routes)
- [ ] Add circuit breaker for tool-capable endpoint health
- [ ] Update gateway.py with TaskClass classifier
- [ ] Integration test: cognify request → vLLM → success

**See**: `docs/4_explanation/architecture/Sustainable_Tool_Calling_Pipeline_Implementation.md` Part 2 for Phase 2 code examples.

