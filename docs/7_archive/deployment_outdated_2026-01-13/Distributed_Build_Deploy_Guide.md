---
title: "Distributed Build & Deploy Guide"
summary: "Complete guide for building multi-arch images and deploying to Fluxibri cluster - human and LLM friendly"
updated: 2026-01-08
---

# Distributed Build & Deploy Guide

**For:** Developers, DevOps Engineers, AI Agents
**Goal:** Build Docker images for multiple architectures (ARM64, AMD64) and deploy them reliably to the Fluxibri K3s cluster.

---

## 🎯 Quick Start (5 Minutes)

**⚡ New to building? Start here:** [README.md](README.md#-quick-start-3-minutes) — complete setup in 3 minutes.

**Already familiar? Full reference below** — architecture, debugging, optimization.

### Prerequisites Check

```bash
# 1. SSH access to cluster nodes
ssh codeai@192.168.1.12 'echo OK'  # Control plane

# 2. Registry accessible
curl -s http://192.168.1.12:5000/v2/_catalog

# 3. kubectl configured
kubectl get nodes
```

### One-Command Build & Deploy

```bash
# Setup builders (one-time)
bash scripts/setup-distributed-buildkit.sh

# Build image (multi-arch)
export REGISTRY=192.168.1.12:5000
export IMAGE_NAME=myapp
docker buildx build --builder distributed-builder \
  --platform linux/amd64,linux/arm64 \
  -t $REGISTRY/$IMAGE_NAME:latest \
  --push .

# Deploy to cluster
kubectl set image deployment/$IMAGE_NAME $IMAGE_NAME=$REGISTRY/$IMAGE_NAME:latest
```

---

## 📖 Table of Contents

1. [Architecture Overview](#architecture-overview)
2. [Registry Configuration](#registry-configuration)
3. [Build Process](#build-process)
4. [Deploy Process](#deploy-process)
5. [Troubleshooting](#troubleshooting)
6. [Developer Workflows](#developer-workflows)

---

## 🏗️ Architecture Overview

### Cluster Topology

```
┌─────────────────────────────────────────────────────────────┐
│                    Fluxibri K3s Cluster                      │
├─────────────────────────────────────────────────────────────┤
│                                                               │
│  Control Plane (192.168.1.12) - ARM64                       │
│  └─ Registry: 192.168.1.12:5000 (HTTP, TLS available)       │
│                                                               │
│  Worker Nodes:                                                │
│  ├─ 192.168.1.15  (Jetson Orin)    - ARM64, CUDA            │
│  ├─ 192.168.1.17  (Raspberry Pi 5) - ARM64                  │
│  ├─ 192.168.1.16  (AMD GPU)        - AMD64, ROCm            │
│  ├─ 192.168.1.37  (x86 Desktop)    - AMD64                  │
│  ├─ 192.168.1.157 (Esprimo)        - AMD64                  │
│  ├─ 192.168.1.237 (Snapdragon)     - ARM64, Adreno          │
│  └─ 192.168.1.240 (AMD64 Worker)   - AMD64                  │
│                                                               │
└─────────────────────────────────────────────────────────────┘
```

### Build Flow

```mermaid
graph LR
    A[Developer] -->|1. Push Code| B[Local Build]
    B -->|2. Multi-arch Build| C[Distributed Buildkit]
    C -->|3. ARM64 layers| D[ARM Builder]
    C -->|4. AMD64 layers| E[AMD Builder]
    D -->|5. Push ARM64| F[Registry 192.168.1.12:5000]
    E -->|6. Push AMD64| F
    F -->|7. Pull & Deploy| G[K3s Cluster]
```

---

## 🔧 Registry Configuration

### Standard Registry Settings

**✅ CORRECT (Cluster Standard):**
```yaml
registry:
  host: "192.168.1.12"
  port: 5000
  url: "192.168.1.12:5000"
  protocol: "http"  # TLS available, see Registry TLS Guide
```

**❌ INCORRECT (Common Mistakes):**
```yaml
# Wrong IP
registry: "192.168.1.16:30500"  # This is NOT the cluster registry

# Wrong protocol
registry: "https://192.168.1.12:5000"  # Use http unless TLS configured

# Missing port
registry: "192.168.1.12"  # Must include :5000
```

### Environment Variables

```bash
# Standard environment variables (set globally)
export REGISTRY=192.168.1.12:5000
export FLUXIBRI_REGISTRY=192.168.1.12:5000
export BUILDER=distributed-builder

# Optional: Cache reference
export FLUXIBRI_CACHE_REF=$REGISTRY/cache:latest
```

### Registry Access Testing

```bash
# 1. Check registry is online
curl -s http://192.168.1.12:5000/v2/_catalog | jq

# 2. List available images
curl -s http://192.168.1.12:5000/v2/_catalog | jq '.repositories[]'

# 3. Check specific image tags
curl -s http://192.168.1.12:5000/v2/exo/tags/list | jq

# Expected output:
# {
#   "name": "exo",
#   "tags": ["latest", "amd64", "arm64", "v1.0.0"]
# }
```

---

## 🔨 Build Process

### Step 1: Setup Distributed Builders (One-Time)

```bash
# Run setup script
bash scripts/setup-distributed-buildkit.sh

# Verify builders
docker buildx ls
# Expected output:
# NAME/NODE             DRIVER/ENDPOINT             STATUS   PLATFORMS
# distributed-builder   docker-container
#   jetson-builder      ssh://codeai@192.168.1.15   running  linux/arm64
#   pi5-builder         ssh://codeai@192.168.1.17   running  linux/arm64
#   amd-gpu-builder     ssh://codeai@192.168.1.16   running  linux/amd64
#   x86-builder         ssh://codeai@192.168.1.37   running  linux/amd64
```

### Step 2: Build Multi-Arch Image

**Option A: Single Command (Recommended)**

```bash
# Build for both architectures
docker buildx build --builder distributed-builder \
  --platform linux/amd64,linux/arm64 \
  -t $REGISTRY/myapp:latest \
  --cache-from type=registry,ref=$REGISTRY/myapp:cache \
  --cache-to type=registry,ref=$REGISTRY/myapp:cache,mode=max \
  --push \
  .
```

**Option B: Per-Architecture Builds (Advanced)**

```bash
# Build AMD64 only
docker buildx build --builder distributed-builder \
  --platform linux/amd64 \
  -t $REGISTRY/myapp:amd64 \
  --push .

# Build ARM64 only
docker buildx build --builder distributed-builder \
  --platform linux/arm64 \
  -t $REGISTRY/myapp:arm64 \
  --push .

# Create manifest (multi-arch tag)
docker buildx imagetools create \
  -t $REGISTRY/myapp:latest \
  $REGISTRY/myapp:amd64 \
  $REGISTRY/myapp:arm64
```

### Step 3: Verify Build

```bash
# Check image exists in registry
# Example:
# curl -s http://$FLUXIBRI_REGISTRY/v2/${IMAGE_NAME}/tags/list | jq
```

**Post-build verification**

After pushing a multi-arch image, verify the manifest contains the expected platforms using the helper script:

```bash
# Verify default platforms (linux/amd64 + linux/arm64)
./scripts/verify-multiarch.sh $REGISTRY/$IMAGE_NAME:latest

# Or specify platforms explicitly
./scripts/verify-multiarch.sh $REGISTRY/$IMAGE_NAME:latest linux/amd64,linux/arm64
```

This script is also run in CI against a known public multi-arch image to validate `imagetools` availability.


#### Registry Cache Importer (HTTP vs HTTPS)

When using a local, internal registry, some cluster registries are HTTP‑only (no TLS), while buildx's cache importer expects an HTTPS endpoint. If the registry does not support HTTPS you will see errors like:

```
failed to configure registry cache importer: failed to do request: Head "https://10.43.173.243:5000/v2/...": http: server gave HTTP response to HTTPS client
```

To avoid build failures, we now detect HTTPS support automatically in `scripts/build-example-multiarch.sh` and disable registry cache import/export when the registry is HTTP‑only.

Quick checklist:

- Prefer using the ClusterIP (internal) `10.43.173.243:5000` for distributed push access.
- If your registry is HTTP-only, the build script will run without `--cache-from/--cache-to`; builds continue, but first builds take longer.
- Use `scripts/registry-healthcheck.sh` to verify both NodePort and ClusterIP endpoints.
- For CI, run the included smoke test `scripts/ci/smoke-distributed-build.sh` which verifies registry reachability and does a short local build to validate the builder.

Example (manual check):

```bash
# Check HTTPS support
if curl -s --head --max-time 5 "https://$FLUXIBRI_REGISTRY/v2/_catalog" >/dev/null 2>&1; then
  echo "Registry supports HTTPS"
else
  echo "Registry is HTTP-only, cache importer disabled"
fi
```

Troubleshooting steps for the "HTTP response to HTTPS client" error are in the Troubleshooting section below.
curl -s http://192.168.1.12:5000/v2/myapp/tags/list | jq

# Inspect multi-arch manifest
docker buildx imagetools inspect $REGISTRY/myapp:latest
# Expected output:
# Name:      192.168.1.12:5000/myapp:latest
# MediaType: application/vnd.docker.distribution.manifest.list.v2+json
# Platforms:
#   - linux/amd64
#   - linux/arm64
```

---

## 🚀 Deploy Process

### Step 1: Create Deployment Manifest

**✅ GOOD (Use Kustomize):**

```yaml
# deploy/k3s/myapp/kustomization.yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

resources:
  - deployment.yaml
  - service.yaml

images:
  - name: myapp
    newName: 192.168.1.12:5000/myapp
    newTag: latest
```

```yaml
# deploy/k3s/myapp/deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: myapp
spec:
  replicas: 2
  selector:
    matchLabels:
      app: myapp
  template:
    metadata:
      labels:
        app: myapp
    spec:
      containers:
      - name: myapp
        image: myapp  # Will be replaced by Kustomize
        ports:
        - containerPort: 8080
        resources:
          requests:
            cpu: 100m
            memory: 128Mi
          limits:
            cpu: 500m
            memory: 512Mi
```

**❌ BAD (Hardcoded Registry):**

```yaml
# DON'T DO THIS - violates DRY principle
containers:
- name: myapp
  image: 192.168.1.16:30500/myapp:latest  # Wrong registry!
```

### Step 2: Deploy to Cluster

```bash
# Deploy via Kustomize
kubectl apply -k deploy/k3s/myapp/

# Or use kubectl directly
kubectl set image deployment/myapp myapp=$REGISTRY/myapp:latest

# Verify deployment
kubectl get pods -l app=myapp
kubectl rollout status deployment/myapp
```

### Step 3: Verify Deployment

```bash
# Check pod status
kubectl get pods -l app=myapp -o wide
# Expected: Running on both ARM64 and AMD64 nodes

# Check image used
kubectl describe pod -l app=myapp | grep Image:
# Expected: 192.168.1.12:5000/myapp:latest

# Test application
kubectl port-forward deployment/myapp 8080:8080
curl http://localhost:8080/health
```

---

## 🔍 Troubleshooting

### Problem: Image Pull Failures

**Symptoms:**
```
Error: ErrImagePull
  Failed to pull image "192.168.1.16:30500/myapp:latest":
  connection refused
```

**Solution:**
```bash
# 1. Verify registry URL (should be 192.168.1.12:5000)
kubectl get deployment myapp -o yaml | grep image:

# 2. Fix via Kustomize patch
cat > deploy/k3s/myapp/patches/fix-registry.yaml <<EOF
apiVersion: apps/v1
kind: Deployment
metadata:
  name: myapp
spec:
  template:
    spec:
      containers:
      - name: myapp
        image: 192.168.1.12:5000/myapp:latest
EOF

# 3. Add to kustomization.yaml
# patchesStrategicMerge:
#   - patches/fix-registry.yaml

# 4. Reapply
kubectl apply -k deploy/k3s/myapp/
```

### Problem: Builder Not Found

**Symptoms:**
```
Error: no builder "distributed-builder" found
```

**Solution:**
```bash
# Run setup script
bash scripts/setup-distributed-buildkit.sh

# Verify
docker buildx ls | grep distributed-builder
```

### Problem: Build Hangs on One Architecture

**Symptoms:**
```
Building AMD64... OK
Building ARM64... (hangs forever)
```

**Solution:**
```bash
# Check node connectivity
for ip in 192.168.1.15 192.168.1.17 192.168.1.12; do
  ssh codeai@$ip 'echo OK' || echo "$ip FAILED"
done

# Restart buildkit on problem node
ssh codeai@192.168.1.15 'sudo pkill buildkitd && sudo buildkitd &'

# Rebuild
docker buildx build --builder distributed-builder --platform linux/arm64 -t $REGISTRY/myapp:arm64 --push .
```

### Problem: Permission Denied on Registry Push

**Symptoms:**
```
Error: failed to push: permission denied
```

**Solution:**
```bash
# 1. Check registry is accessible
curl -s http://192.168.1.12:5000/v2/_catalog

# 2. Use HTTP registry (not HTTPS)
docker buildx build \
  --output=type=registry,registry.insecure=true,name=$REGISTRY/myapp:latest .

# 3. Or configure TLS properly
# See: docs/2_how-to/setup/Registry_TLS_Complete_Setup.md
```

---

## 👨‍💻 Developer Workflows

### Workflow 1: Quick Iteration (Single Arch)

```bash
# 1. Build for your current architecture only
ARCH=$(uname -m)
[ "$ARCH" = "x86_64" ] && PLATFORM="linux/amd64" || PLATFORM="linux/arm64"

docker buildx build --builder distributed-builder \
  --platform $PLATFORM \
  -t $REGISTRY/myapp:dev \
  --push .

# 2. Deploy to dev namespace
kubectl set image deployment/myapp myapp=$REGISTRY/myapp:dev -n dev

# 3. Test
kubectl logs -f deployment/myapp -n dev
```

### Workflow 2: Production Release (Multi-Arch)

```bash
# 1. Build for all architectures
docker buildx build --builder distributed-builder \
  --platform linux/amd64,linux/arm64 \
  -t $REGISTRY/myapp:v1.2.3 \
  -t $REGISTRY/myapp:latest \
  --cache-from type=registry,ref=$REGISTRY/myapp:cache \
  --cache-to type=registry,ref=$REGISTRY/myapp:cache,mode=max \
  --push .

# 2. Update production deployment
kubectl set image deployment/myapp myapp=$REGISTRY/myapp:v1.2.3 -n production

# 3. Monitor rollout
kubectl rollout status deployment/myapp -n production

# 4. Verify on both architectures
kubectl get pods -n production -l app=myapp -o wide
```

### Workflow 3: External Project Integration (e.g., Montage-AI)

```bash
# Context: Building an external project for Fluxibri cluster

# 1. Clone external project
git clone https://github.com/external/project /tmp/project
cd /tmp/project

# 2. Set registry environment
export REGISTRY=192.168.1.12:5000
export IMAGE_NAME=project

# 3. Build using Fluxibri builders
docker buildx build --builder distributed-builder \
  --platform linux/amd64,linux/arm64 \
  -t $REGISTRY/$IMAGE_NAME:latest \
  --push .

# 4. Create deployment in Fluxibri
cat > /home/codeai/fluxibri_core/deploy/k3s/$IMAGE_NAME/kustomization.yaml <<EOF
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - deployment.yaml
images:
  - name: $IMAGE_NAME
    newName: $REGISTRY/$IMAGE_NAME
    newTag: latest
EOF

# 5. Deploy
kubectl apply -k /home/codeai/fluxibri_core/deploy/k3s/$IMAGE_NAME/
```

---

## 📋 Best Practices

### ✅ DO

1. **Use environment variables** for registry URL
   ```bash
   export REGISTRY=192.168.1.12:5000
   ```

2. **Use Kustomize** for registry URL management
   ```yaml
   images:
     - name: myapp
       newName: 192.168.1.12:5000/myapp
   ```

3. **Build cache layers** for faster rebuilds
   ```bash
   --cache-from type=registry,ref=$REGISTRY/myapp:cache
   --cache-to type=registry,ref=$REGISTRY/myapp:cache,mode=max
   ```

4. **Verify before deploy**
   ```bash
   docker buildx imagetools inspect $REGISTRY/myapp:latest
   ```

5. **Use semantic versioning**
   ```bash
   -t $REGISTRY/myapp:v1.2.3 -t $REGISTRY/myapp:latest
   ```

### ❌ DON'T

1. **Hardcode registry URLs** in deployment manifests
   ```yaml
   # BAD
   image: 192.168.1.16:30500/myapp:latest
   ```

2. **Use wrong registry**
   ```bash
   # BAD
   docker push 192.168.1.16:30500/myapp:latest
   ```

3. **Skip multi-arch builds** for production
   ```bash
   # BAD - only builds for host architecture
   docker build -t myapp .
   ```

4. **Forget to push images**
   ```bash
   # BAD - image stays local
   docker buildx build -t $REGISTRY/myapp:latest .
   # GOOD - image pushed to registry
   docker buildx build -t $REGISTRY/myapp:latest --push .
   ```

5. **Mix architecture tags**
   ```bash
   # BAD
   kubectl set image deployment/myapp myapp=$REGISTRY/myapp:amd64
   # GOOD
   kubectl set image deployment/myapp myapp=$REGISTRY/myapp:latest
   ```

---

## 🔗 Related Documentation

- **[Distributed Multi-Arch Build Guide](Multi_Arch_Build_Complete_Reference.md)** - Technical deep-dive (827 lines)
- **[Registry TLS Setup](../setup/Registry_TLS_Complete_Setup.md)** - Secure registry configuration
- **[Montage-AI Integration Feedback](../../../deploy/k3s/montage-ai/FLUXIBRI_INTEGRATION_FEEDBACK.md)** - Real-world example
- **[DRY Principles](../../../AGENTS.md#dry-principles)** - Configuration best practices

---

## 🆘 Getting Help

**Problem not solved?**

1. Check cluster status:
   ```bash
   kubectl get nodes
   kubectl get pods -A
   ```

2. Check builder status:
   ```bash
   docker buildx ls
   docker buildx inspect distributed-builder
   ```

3. Check registry:
   ```bash
   curl -s http://192.168.1.12:5000/v2/_catalog | jq
   ```

4. Review logs:
   ```bash
   kubectl logs -f deployment/myapp
   docker logs buildx_buildkit_distributed-builder0
   ```

5. Contact maintainers:
   - **Email:** codeai@fluxibri.lan
   - **Discord:** [Fluxibri Community](https://discord.gg/fluxibri)
   - **GitHub Issues:** [fluxibri_core/issues](https://github.com/mfahsold/fluxibri_core/issues)

---

**Last Updated:** 2026-01-07
**Version:** 1.0.0
**Status:** Production Ready ✅
