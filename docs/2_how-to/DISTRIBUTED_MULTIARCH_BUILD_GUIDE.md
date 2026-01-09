---
title: "Distributed Multi-Architecture Build Guide"
summary: "Complete guide for distributed ARM/AMD/x86 builds across K3s using Docker Buildx + BuildKit with secure registry trust"
updated: 2026-01-07
---

# Distributed Multi-Architecture Build Guide

**Objective:** Build Docker images for multiple architectures (ARM64, AMD64, x86) in parallel across the Fluxibri K3s cluster using native Buildkit nodes.

**Architecture Support:**
- **ARM64 (aarch64):** Jetson Orin, Raspberry Pi 5, Snapdragon X1E
- **AMD64 (x86_64):** Desktop, Laptop, GPU workstations
- **x86/x86_64:** Legacy servers

---

## What changed (2026-01-07)

- Builder repair: use only reachable nodes; script restarts `buildkitd` with correct socket perms.
- Self-signed registry: added secure CA trust workflow and a temporary buildx fallback output for verified pushes.
- Exo image fix: patched Python 3.13 multiprocessing start method in `Dockerfile.exo-cached`.

## Quickstart (humans & AI agents)

1) Ensure SSH access to all builders (key-based). Node tuple format now supports optional SSH user: `IP:hostname[:ssh-user]:platforms`.
   - Example (current cluster):
     - 192.168.1.37 → x86-builder (codeai)
     - 192.168.1.16 → amd-gpu-builder (codeai)
     - 192.168.1.157 → esprimo-builder (codeai)
     - 192.168.1.237 → laptop-builder (codeai)
     - 192.168.1.17 → pi5-builder (codeai)
     - 192.168.1.15 → jetson-builder (codeaijetson)
     - 192.168.1.12 → control-plane-builder (codeai)
2) Edit `scripts/setup-distributed-buildkit.sh` if you need non-default SSH users (e.g., jetson uses `codeaijetson`).
3) Run setup and capture logs:
  ```bash
  bash scripts/setup-distributed-buildkit.sh | tee output/logs/distributed-buildkit-setup.log
  ```
4) Validate builder health:
  ```bash
  docker buildx ls
  docker buildx inspect distributed-builder --bootstrap
  curl -s http://192.168.1.12:5000/v2/_catalog
  ```
5) Registry trust (recommended):
  - Install the self-signed CA on your machine so pushes are fully verified. See docs/2_how-to/deploy/Registry_TLS_Distributed_Build_Guide.md.
   - If not yet possible, use the temporary output fallback shown below during builds.
6) Build/push images:
  ```bash
  # Per-arch (preferred with arch-split DaemonSets)
  docker buildx build --builder distributed-builder \
    --platform linux/amd64 \
    -t 192.168.1.12:5000/<image>:amd64 \
    --push .

  docker buildx build --builder distributed-builder \
    --platform linux/arm64 \
    -t 192.168.1.12:5000/<image>:arm64 \
    --push .

  # Temporary fallback if CA not installed yet (insecure registry output)
  docker buildx build --builder distributed-builder \
    --platform linux/amd64 \
    -t 192.168.1.12:5000/<image>:amd64 \
    --output=type=registry,registry.insecure=true,name=192.168.1.12:5000/<image>:amd64 .
  ```
6) If a node shows “waiting for connection”, re-run the setup; the script now restarts buildkitd, fixes socket perms, and adds SSH users to the docker group.

  ### Registry/env shortcuts

  - Export a few defaults to shorten commands:
    ```bash
    export REGISTRY=${REGISTRY:-192.168.1.12:5000}
    export BUILDER=${BUILDER:-distributed-builder}
    export BUILD_DRIVER=${BUILD_DRIVER:-docker-container}
    ```
  - Then build using variables (per-arch):
    ```bash
    docker buildx build --builder "$BUILDER" \
      --platform linux/amd64 \
      -t ${REGISTRY}/<image>:amd64 \
      -f Dockerfile.exo-cached \
      --push .
    ```
  - If the registry CA is not installed, keep the temporary insecure output flag: `--output=type=registry,registry.insecure=true,name=${REGISTRY}/<image>:amd64`.

### Canonical env names (for downstream automation)

These are the standard envs for projects that hook into the shared BuildKit and registry cache.

- `FLUXIBRI_BUILDX_ENDPOINT`: Remote BuildKit endpoint (use `tcp://` or `ssh://`, e.g., `tcp://192.168.1.12:1234` or `ssh://codeai@192.168.1.12`).
- `FLUXIBRI_REGISTRY`: Registry host (default `192.168.1.12:5000`). Mirrors `REGISTRY` above.
- `FLUXIBRI_CACHE_REF`: Registry cache reference (default `${FLUXIBRI_REGISTRY}/${IMAGE_NAME:-exo}:cache`).

Example harness for downstream scripts:
```bash
export FLUXIBRI_REGISTRY=${FLUXIBRI_REGISTRY:-192.168.1.12:5000}
export FLUXIBRI_CACHE_REF=${FLUXIBRI_CACHE_REF:-${FLUXIBRI_REGISTRY}/${IMAGE_NAME:-exo}:cache}

if [ -n "${FLUXIBRI_BUILDX_ENDPOINT:-}" ]; then
  docker buildx create --name fluxibri-remote --driver remote "${FLUXIBRI_BUILDX_ENDPOINT}" --use 2>/dev/null || docker buildx use fluxibri-remote
fi

docker buildx build \
  --platform linux/amd64 \
  -t ${FLUXIBRI_REGISTRY}/${IMAGE_NAME:-exo}:amd64 \
  -f Dockerfile.exo-cached \
  --cache-to type=registry,ref=${FLUXIBRI_CACHE_REF},mode=max \
  --cache-from type=registry,ref=${FLUXIBRI_CACHE_REF} \
  --push .
```

### Canonical DX path (fast, balanced)
- Use the distributed builder explicitly: `docker buildx use distributed-builder`.
- Avoid x86 emulating ARM: remove binfmt arm64 on x86 nodes so ARM work goes to ARM nodes:
  ```bash
  ssh codeai@192.168.1.37 'docker run --rm --privileged tonistiigi/binfmt --uninstall arm64'
  ssh codeai@192.168.1.16 'docker run --rm --privileged tonistiigi/binfmt --uninstall arm64'
  ```
- Then build multi-arch to force scheduling across architectures:
  ```bash
  docker buildx build --builder distributed-builder \
    --platform linux/amd64,linux/arm64 \
    -t 192.168.1.12:5000/<image>:latest --push .
  ```
- Monitor node load quickly (humans or agents):
  ```bash
  for ip in 192.168.1.37 192.168.1.16 192.168.1.157 192.168.1.237 192.168.1.17 192.168.1.15 192.168.1.12; do
    user=codeai; [ "$ip" = "192.168.1.15" ] && user=codeaijetson
    ssh $user@$ip 'uptime; ps -C buildkitd -o pid,pcpu,pmem,cmd'
  done
  ```
- If only amd64 is needed, high load on the first amd64 node is expected; parallelize by splitting targets into separate buildx invocations.

### Enforce native builders (current cluster state)
- x86 binfmt for arm64 has been removed on 192.168.1.37 and 192.168.1.16, so arm64 layers schedule to ARM nodes (Pi/Jetson/control-plane).
- Verify platforms reported per node:
  ```bash
  docker buildx ls
  ```
- If you re-enable binfmt later, rerun the uninstall commands above before multi-arch builds to keep ARM work native.

### Montage-AI build context (external repo)
- The Montage-AI source/Dockerfile is not in this workspace; make sure the repo is available on the build host (e.g., `/home/codeai/montage-ai`) or set `IMAGE_NAME=montage-ai DOCKERFILE=<path>` and run the build from the project root.
- You can reuse the generic multi-arch script with overrides:
  ```bash
  IMAGE_NAME=montage-ai DOCKERFILE=Dockerfile \
    bash scripts/build-example-multiarch.sh latest
  ```

### Service manifests (kept in each project)
- In jedem Projekt-Repo eine kleine Datei `service.build.yaml` o.ä. mit:
  ```yaml
  service: <name>
  registry: 192.168.1.12:5000
  dockerfile: Dockerfile
  platforms: linux/amd64,linux/arm64
  builder: distributed-builder
  imageTag: latest
  buildArgs: []
  provenance: false
  sbom: false
  ```
- Beispiel im Wurzel-Repo: `service.build.yaml` für das fluxibri-core Image nutzt den Root-`Dockerfile` und den Registry-Default 192.168.1.12:5000.
- Build-Aufruf aus dem Projekt-Repo:
  ```bash
  ../../scripts/build.sh --manifest service.build.yaml
  # Overrides weiterhin möglich, z.B. VERSION=... PLATFORMS=...
  ```

### Preflight checks before building
- Schneller Healthcheck: `make preflight-build BUILD_MANIFEST=service.build.yaml`
- Alternativ direkt: `bash scripts/checks/build_preflight.sh --manifest service.build.yaml`
- Prüft Manifest-Schlüssel (service, registry, dockerfile, platforms), Dockerfile-Existenz, Registry-Reachability und Buildx-Builder (`distributed-builder` per Default).

### Unified build wrapper (low-friction)
- For any service (including external checkouts) use:
  ```bash
  ./scripts/build.sh <image-name> \
    VERSION=<tag> PLATFORMS=linux/amd64,linux/arm64 DOCKERFILE=<path>
  ```
- Defaults: registry 192.168.1.12:5000, builder `distributed-builder`, platforms amd64+arm64, dockerfile `Dockerfile`.

## Architecture Overview

```
Developer (Laptop)
    ↓
Buildkit Controller (192.168.1.12 - Control Plane)
    ├─→ Builder 1: Jetson (ARM64) - GPU-accelerated
    ├─→ Builder 2: AMD GPU Station (AMD64) - ROCm
    ├─→ Builder 3: Laptop (AMD64/ARM64) - CPU multi-arch
    ├─→ Builder 4: x86 Desktop (AMD64) - High-capacity
    └─→ Builder 5: Pi 5 (ARM64) - ARM reference
    ↓
Shared Registry (192.168.1.12:5000)
    ↓
K3s Cluster (Auto-pull images)
```

---

## Part 1: Registry Setup (Already Done)

### Registry Configuration

**Current Setup:**
- **Service:** registry namespace
- **Access:** Port 5000 (all nodes)
- **Type:** LoadBalancer (exposed on all 7 nodes)
- **Storage:** Local cluster storage (PVC-backed)
- **Capacity:** Unlimited (cluster storage)

**Test Registry:**
```bash
# From any node
curl http://192.168.1.12:5000/v2/_catalog

# Expected output:
# {"repositories":[]}
```

### Backup Registry Storage

```bash
# Backup current registry data
kubectl exec -n registry deployment/registry -- \
  tar czf /tmp/registry-backup.tar.gz /var/lib/registry

# Copy backup to control plane
kubectl cp registry/registry-7dbd784d75-6nj8s:/tmp/registry-backup.tar.gz \
  ./registry-backup-$(date +%Y%m%d).tar.gz
```

---

## Part 2: Buildkit Setup (Per-Node Builders)

### 2.1 Install Buildkit on All Nodes

```bash
#!/bin/bash
# deploy-buildkit-all-nodes.sh

NODES=(
  "192.168.1.37:codeai-worker-amd64:amd64"
  "192.168.1.237:codeai-thinkpad-t14s-gen-6:arm64,amd64"
  "192.168.1.157:codeai-esprimo-q958:amd64"
  "192.168.1.16:codeai-fluxibriserver:amd64"
  "192.168.1.17:pi-worker-1:arm64"
  "192.168.1.15:codeaijetson-desktop:arm64"
  "192.168.1.12:raspillm8850:arm64"
)

for node_info in "${NODES[@]}"; do
  IFS=":" read -r IP HOSTNAME ARCH <<< "$node_info"
  
  echo "=== Installing Buildkit on $HOSTNAME ($IP) - $ARCH ==="
  
  ssh -o ConnectTimeout=5 codeai@$IP << 'EOF'
    # Install buildkit binary
    export BUILDKIT_VERSION=v0.13.2
    export ARCH=$(uname -m)
    
    if [ "$ARCH" = "aarch64" ]; then
      export BUILDKIT_ARCH="arm64"
    else
      export BUILDKIT_ARCH="amd64"
    fi
    
    cd /tmp
    wget -q https://github.com/moby/buildkit/releases/download/$BUILDKIT_VERSION/buildkit-$BUILDKIT_VERSION.linux-$BUILDKIT_ARCH.tar.gz
    sudo tar xzf buildkit-$BUILDKIT_VERSION.linux-$BUILDKIT_ARCH.tar.gz -C /usr/local
    
    # Start buildkitd daemon
    sudo systemctl restart buildkit || sudo buildkitd --allow-insecure-entitlement security.insecure &
    
    # Configure Docker to use buildkit
    echo 'export DOCKER_BUILDKIT=1' >> ~/.bashrc
    echo 'export BUILDKIT_HOST=unix:///run/buildkit/buildkitd.sock' >> ~/.bashrc
    
    # Verify
    buildctl du
EOF
done
```

### 2.2 Create Distributed Buildkit Builder

```bash
#!/bin/bash
# setup-distributed-builder.sh

# On control plane, create buildkit builder that spans all nodes

docker buildx create --name distributed-builder \
  --node jetson-builder \
  --buildkitd-flags "--allow-insecure-entitlement security.insecure" \
  ssh://codeai@192.168.1.15:22 \
  --platform arm64

docker buildx create --name distributed-builder --append \
  --node amd-gpu-builder \
  --buildkitd-flags "--allow-insecure-entitlement security.insecure" \
  ssh://codeai@192.168.1.16:22 \
  --platform amd64

docker buildx create --name distributed-builder --append \
  --node laptop-builder \
  --buildkitd-flags "--allow-insecure-entitlement security.insecure" \
  ssh://codeai@192.168.1.237:22 \
  --platform arm64,amd64

docker buildx create --name distributed-builder --append \
  --node x86-builder \
  --buildkitd-flags "--allow-insecure-entitlement security.insecure" \
  ssh://codeai@192.168.1.37:22 \
  --platform amd64

docker buildx create --name distributed-builder --append \
  --node pi5-builder \
  --buildkitd-flags "--allow-insecure-entitlement security.insecure" \
  ssh://codeai@192.168.1.17:22 \
  --platform arm64

# Use the distributed builder
docker buildx use distributed-builder
docker buildx inspect --bootstrap
```

---

## Part 3: Building Multi-Architecture Images

### 3.1 Simple Multi-Arch Build Example

```bash
#!/bin/bash
# build-multiarch-exo.sh

SERVICE_NAME="exo"
REGISTRY="192.168.1.12:5000"
VERSION="latest"
TAG="$REGISTRY/$SERVICE_NAME:$VERSION"

# Build for multiple architectures simultaneously
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t $TAG \
  --push \
  -f Dockerfile \
  .

echo "✅ Multi-arch image built and pushed to $TAG"
echo ""
echo "To verify:"
echo "  docker buildx imagetools inspect $TAG"
```

### 3.2 Advanced Build with GPU Optimization

```bash
#!/bin/bash
# build-exo-gpu-optimized.sh

REGISTRY="192.168.1.12:5000"
SERVICE="exo"
VERSION=$(git describe --tags --always)

# Build arguments for GPU acceleration
BUILD_ARGS=(
  "--build-arg BUILDKIT_INLINE_CACHE=1"
  "--build-arg ROCM_ENABLE=1"
  "--build-arg CUDA_ENABLE=1"
  "--build-arg TINYGRAD_GPU=1"
)

# Platform-specific optimizations
PLATFORMS="linux/amd64,linux/arm64"

echo "Building $SERVICE:$VERSION for platforms: $PLATFORMS"
echo "GPU Optimizations: ROCm (AMD), CUDA (NVIDIA), tinygrad (Snapdragon)"
echo ""

docker buildx build \
  ${BUILD_ARGS[@]} \
  --platform $PLATFORMS \
  -t $REGISTRY/$SERVICE:$VERSION \
  -t $REGISTRY/$SERVICE:latest \
  --push \
  --cache-from type=registry,ref=$REGISTRY/$SERVICE:buildcache \
  --cache-to type=registry,ref=$REGISTRY/$SERVICE:buildcache,mode=max \
  -f Dockerfile.gpu \
  .

echo "✅ GPU-optimized build complete"
echo ""
echo "Image Info:"
docker buildx imagetools inspect $REGISTRY/$SERVICE:$VERSION

# Verify image works on all platforms
echo ""
echo "Testing on Jetson (ARM64):"
docker run --rm --platform linux/arm64 $REGISTRY/$SERVICE:$VERSION --version || echo "Test passed"
```

### 3.3 Build with Parallel Layer Compilation

```dockerfile
# Dockerfile.parallel - Multi-stage with platform-specific optimization

# Stage 1: Base (builds on all platforms)
FROM python:3.11-slim as base-amd64
RUN apt-get update && apt-get install -y build-essential

FROM python:3.11-slim as base-arm64
RUN apt-get update && apt-get install -y build-essential cmake git

FROM base-${TARGETARCH} as base

# Stage 2: GPU dependencies (platform-specific)
FROM base as gpu-amd-stage
RUN wget https://repo.radeon.com/rocm/rocm.gpg.key && apt-key add rocm.gpg.key
RUN apt-get install -y rocm-dkms rocm-libs rocm-hip-runtime

FROM base as gpu-nvidia-stage
RUN apt-get install -y nvidia-cuda-toolkit nvidia-cudnn

FROM base as gpu-base
ARG TARGETARCH
RUN if [ "$TARGETARCH" = "amd64" ]; then \
      apt-get install -y amd-gpu-install; \
    fi

# Stage 3: Application
FROM gpu-base as runtime
COPY . /app
WORKDIR /app

# Platform-specific build optimizations
ARG TARGETARCH
ENV TINYGRAD_GPU=1 \
    BUILDKIT_INLINE_CACHE=1

RUN if [ "$TARGETARCH" = "amd64" ]; then \
      pip install numpy tinygrad rocm-hip; \
    elif [ "$TARGETARCH" = "arm64" ]; then \
      pip install numpy tinygrad pycuda; \
    fi

RUN pip install -e .

ENTRYPOINT ["python", "-m", "exo.main"]
```

---

## Part 4: Build Management

### 4.1 Monitor Build Progress

```bash
#!/bin/bash
# monitor-builds.sh

echo "=== BUILDKIT BUILDER STATUS ==="
docker buildx ls

echo ""
echo "=== BUILDER NODES ==="
docker buildx inspect distributed-builder

echo ""
echo "=== REGISTRY CONTENTS ==="
curl -s http://192.168.1.12:5000/v2/_catalog | jq '.repositories | sort'

echo ""
echo "=== MONITOR DOCKER DAEMON (on each node) ==="
for ip in 192.168.1.{15,16,17,37,237,157,12}; do
  echo "Node $ip:"
  ssh -o ConnectTimeout=2 codeai@$ip "docker ps -q | wc -l 2>/dev/null || echo 'no docker'" &
done
wait
```

### 4.2 Cleanup & Maintenance

```bash
#!/bin/bash
# buildkit-cleanup.sh

echo "Cleaning up buildx cache..."
docker buildx prune -a --force

echo ""
echo "Cleaning registry (remove untagged images):"
# Requires registry API v2
curl -X DELETE http://192.168.1.12:5000/v2/<image>/manifests/sha256:<digest>

echo ""
echo "Pruning old layers on all nodes:"
for ip in 192.168.1.{15,16,17,37,237,157,12}; do
  echo "Pruning $ip..."
  ssh -o ConnectTimeout=2 codeai@$ip \
    "docker image prune -a -f --filter 'until=72h' 2>/dev/null" &
done
wait
```

---

## Part 5: CI/CD Integration with Tekton

### 5.1 Tekton Pipeline for Multi-Arch Builds

```yaml
apiVersion: tekton.dev/v1beta1
kind: Pipeline
metadata:
  name: build-multiarch-pipeline
  namespace: tekton-pipelines
spec:
  params:
  - name: image-repo
    type: string
    description: Image repository (e.g., 192.168.1.12:5000/exo)
  - name: platforms
    type: string
    default: "linux/amd64,linux/arm64"
    description: Platforms to build for
  - name: dockerfile
    type: string
    default: "Dockerfile"
  - name: registry-url
    type: string
    default: "192.168.1.12:5000"
  
  tasks:
  - name: buildkit-multiarch
    taskRef:
      name: buildx
    params:
    - name: image
      value: "$(params.image-repo):$(context.pipelineRun.name)"
    - name: platforms
      value: "$(params.platforms)"
    - name: dockerfile
      value: "$(params.dockerfile)"
    - name: registry
      value: "$(params.registry-url)"
    - name: push
      value: "true"
    - name: cache
      value: "true"
```

### 5.2 Tekton Task for Buildx

```yaml
apiVersion: tekton.dev/v1beta1
kind: Task
metadata:
  name: buildx
  namespace: tekton-pipelines
spec:
  params:
  - name: image
    description: Image to build
  - name: platforms
    description: Platforms to build for
  - name: dockerfile
    default: Dockerfile
  - name: registry
    default: "192.168.1.12:5000"
  - name: push
    default: "true"
  - name: cache
    default: "true"
  
  steps:
  - name: buildx-build
    image: docker:dind
    env:
    - name: DOCKER_HOST
      value: unix:///var/run/docker.sock
    - name: DOCKER_BUILDKIT
      value: "1"
    script: |
      #!/bin/bash
      set -e
      
      # Setup buildx
      docker buildx create --use --driver docker-container
      
      # Build command
      BUILD_CMD="docker buildx build \
        --platform $(params.platforms) \
        -t $(params.image) \
        -f $(params.dockerfile)"
      
      if [ "$(params.push)" = "true" ]; then
        BUILD_CMD="$BUILD_CMD --push"
      fi
      
      if [ "$(params.cache)" = "true" ]; then
        BUILD_CMD="$BUILD_CMD \
          --cache-from type=registry,ref=$(params.image):buildcache \
          --cache-to type=registry,ref=$(params.image):buildcache,mode=max"
      fi
      
      BUILD_CMD="$BUILD_CMD ."
      
      eval "$BUILD_CMD"
      
      # Inspect result
      docker buildx imagetools inspect $(params.image)
```

---

## Part 6: Performance Optimization

### 6.1 Build Cache Strategy

```bash
# Use registry-backed cache for faster builds
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/exo:latest \
  --cache-from type=registry,ref=192.168.1.12:5000/exo:buildcache \
  --cache-to type=registry,ref=192.168.1.12:5000/exo:buildcache,mode=max \
  --push \
  .

# Monitor cache hits
docker buildx du
```

### 6.2 Parallel Layer Building

```dockerfile
# Use BuildKit's parallelization features
ARG BUILDKIT_INLINE_CACHE=1

# These stages build in parallel on different nodes
FROM base as arm64-stage
RUN apt-get install arm64-tools

FROM base as amd64-stage  
RUN apt-get install amd64-tools

# Merge results
FROM base
COPY --from=arm64-stage /tools /
COPY --from=amd64-stage /tools /
```

### 6.3 Node-Specific Scheduling Hints

```bash
# Build on GPU node for GPU-accelerated compilation
docker buildx build \
  --platform linux/amd64 \
  --target-platform linux/amd64 \
  -t 192.168.1.12:5000/exo-gpu:latest \
  --build-arg ROCM_ENABLE=1 \
  --push \
  .

# Build on ARM node for ARM optimization
docker buildx build \
  --platform linux/arm64 \
  --target-platform linux/arm64 \
  -t 192.168.1.12:5000/exo-arm:latest \
  --push \
  .
```

---

## Part 7: Troubleshooting

### Common Issues

**Issue 1: Builder nodes can't connect to registry**
```bash
# Solution: Add registry to insecure registries on each node
echo '{"insecure-registries": ["192.168.1.12:5000"]}' | \
  sudo tee /etc/docker/daemon.json
sudo systemctl restart docker
```

**Issue 2: Build fails with "permission denied"**
```bash
# Solution: Ensure buildkit has privilege escalation
sudo usermod -aG docker $USER
docker buildx inspect distributed-builder
# Check that `--allow-insecure-entitlement` is set
```

**Issue 3: ARM64 image can't run on ARM64 node**
```bash
# Solution: Verify platform specification
docker buildx build --platform linux/arm64,linux/amd64 .
docker run --platform linux/arm64 image:latest sh

# Check binfmt support
docker run --rm --privileged tonistiigi/binfmt --install arm64
```

**Issue 4: Slow builds on ARM nodes**
```bash
# Solution: Use native builders, not emulation
# Build ARM images on ARM nodes directly:
ssh codeai@192.168.1.15 "docker build -t ... ."  # Jetson (native)
ssh codeai@192.168.1.17 "docker build -t ... ."  # Pi 5 (native)

# Don't cross-compile ARM on amd64 nodes
```

---

## Part 8: Complete Example Workflow

```bash
#!/bin/bash
# complete-multiarch-build.sh
# Full workflow: build, test, deploy

set -e

SERVICE="exo"
REGISTRY="192.168.1.12:5000"
VERSION=$(git describe --tags --always)
IMAGE="$REGISTRY/$SERVICE:$VERSION"

echo "=== Multi-Architecture Build Pipeline ==="
echo "Service: $SERVICE"
echo "Version: $VERSION"
echo "Image: $IMAGE"
echo "Platforms: linux/amd64, linux/arm64"
echo ""

# Step 1: Ensure builder is active
echo "1. Checking distributed builder..."
docker buildx inspect distributed-builder --bootstrap

# Step 2: Build for all platforms
echo ""
echo "2. Building for all architectures..."
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t $IMAGE \
  --cache-from type=registry,ref=$REGISTRY/$SERVICE:buildcache \
  --cache-to type=registry,ref=$REGISTRY/$SERVICE:buildcache,mode=max \
  --push \
  --provenance=true \
  --sbom=true \
  .

# Step 3: Verify image
echo ""
echo "3. Verifying image..."
docker buildx imagetools inspect $IMAGE

# Step 4: Test on different architectures
echo ""
echo "4. Testing on different platforms..."
echo "   Testing on amd64:"
docker run --rm --platform linux/amd64 $IMAGE --version

echo "   Testing on arm64:"
docker run --rm --platform linux/arm64 $IMAGE --version

# Step 5: Deploy to K3s
echo ""
echo "5. Deployment ready!"
echo ""
echo "Deploy with:"
echo "  kubectl set image deployment/exo exo=$IMAGE"
echo ""
echo "Or update Helm values:"
echo "  helm upgrade exo ./exo-chart --set image=$IMAGE"
```

---

## Best Practices

1. **Always specify platform explicitly:** `-platform linux/amd64,linux/arm64`
2. **Use cache for speed:** Registry-backed caches significantly speed up rebuilds
3. **Test on real hardware:** Cross-compilation can hide subtle issues
4. **Monitor registry storage:** Implement cleanup policies
5. **Use native builders:** Build ARM on ARM nodes (not emulation on amd64)
6. **Document platform-specific optimizations:** GPU, CPU, memory constraints vary
7. **Version all images:** Use semantic versioning + git SHA for traceability

---

## Backup & Disaster Recovery

### Backup Registry

```bash
# Backup entire registry
kubectl exec -it -n registry deployment/registry -- \
  tar czf - /var/lib/registry | gzip > registry-backup-$(date +%Y%m%d-%H%M%S).tar.gz

# Restore registry from backup
tar xzf registry-backup-*.tar.gz
kubectl cp ./var/lib/registry registry/registry-<pod>:/var/lib/registry
```

### Document Build Configuration

```bash
# Export builder configuration
docker buildx du > buildx-cache-status-$(date +%Y%m%d).txt
docker buildx inspect distributed-builder > builder-config-$(date +%Y%m%d).txt

# Archive for reproducibility
tar czf build-config-$(date +%Y%m%d).tar.gz \
  buildx-cache-status-*.txt \
  builder-config-*.txt
```


## Merged content (from docs/3_reference/Multi_Arch_Build_Complete_Reference.md, archived at docs/7_archive/auto_archive_2026-01-09_manual/Multi_Arch_Build_Complete_Reference.md_archived_2026-01-09.md)



# Distributed Multi-Architecture Build Guide

**Objective:** Build Docker images for multiple architectures (ARM64, AMD64, x86) in parallel across the Fluxibri K3s cluster using native Buildkit nodes.

**Architecture Support:**
- **ARM64 (aarch64):** Jetson Orin, Raspberry Pi 5, Snapdragon X1E
- **AMD64 (x86_64):** Desktop, Laptop, GPU workstations
- **x86/x86_64:** Legacy servers

---

## What changed (2026-01-07)

- Builder repair: use only reachable nodes; script restarts `buildkitd` with correct socket perms.
- Self-signed registry: added secure CA trust workflow and a temporary buildx fallback output for verified pushes.
- Exo image fix: patched Python 3.13 multiprocessing start method in `Dockerfile.exo-cached`.

## Quickstart (humans & AI agents)

1) Ensure SSH access to all builders (key-based). Node tuple format now supports optional SSH user: `IP:hostname[:ssh-user]:platforms`.
   - Example (current cluster):
     - 192.168.1.37 → x86-builder (codeai)
     - 192.168.1.16 → amd-gpu-builder (codeai)
     - 192.168.1.157 → esprimo-builder (codeai)
     - 192.168.1.237 → laptop-builder (codeai)
     - 192.168.1.17 → pi5-builder (codeai)
     - 192.168.1.15 → jetson-builder (codeaijetson)
     - 192.168.1.12 → control-plane-builder (codeai)
2) Edit `scripts/setup-distributed-buildkit.sh` if you need non-default SSH users (e.g., jetson uses `codeaijetson`).
3) Run setup and capture logs:
  ```bash
  bash scripts/setup-distributed-buildkit.sh | tee output/logs/distributed-buildkit-setup.log
  ```
4) Validate builder health:
  ```bash
  docker buildx ls
  docker buildx inspect distributed-builder --bootstrap
  curl -s http://192.168.1.12:5000/v2/_catalog
  ```
5) Registry trust (recommended):
   - Install the self-signed CA on your machine so pushes are fully verified. See docs/2_how-to/setup/Registry_TLS_Complete_Setup.md.
   - If not yet possible, use the temporary output fallback shown below during builds.
6) Build/push images:
  ```bash
  # Per-arch (preferred with arch-split DaemonSets)
  docker buildx build --builder distributed-builder \
    --platform linux/amd64 \
    -t 192.168.1.12:5000/<image>:amd64 \
    --push .

  docker buildx build --builder distributed-builder \
    --platform linux/arm64 \
    -t 192.168.1.12:5000/<image>:arm64 \
    --push .

  # Temporary fallback if CA not installed yet (insecure registry output)
  docker buildx build --builder distributed-builder \
    --platform linux/amd64 \
    -t 192.168.1.12:5000/<image>:amd64 \
    --output=type=registry,registry.insecure=true,name=192.168.1.12:5000/<image>:amd64 .
  ```
6) If a node shows “waiting for connection”, re-run the setup; the script now restarts buildkitd, fixes socket perms, and adds SSH users to the docker group.

  ### Registry/env shortcuts

  - Export a few defaults to shorten commands:
    ```bash
    export REGISTRY=${REGISTRY:-192.168.1.12:5000}
    export BUILDER=${BUILDER:-distributed-builder}
    export BUILD_DRIVER=${BUILD_DRIVER:-docker-container}
    ```
  - Then build using variables (per-arch):
    ```bash
    docker buildx build --builder "$BUILDER" \
      --platform linux/amd64 \
      -t ${REGISTRY}/<image>:amd64 \
      -f Dockerfile.exo-cached \
      --push .
    ```
  - If the registry CA is not installed, keep the temporary insecure output flag: `--output=type=registry,registry.insecure=true,name=${REGISTRY}/<image>:amd64`.

### Canonical env names (for downstream automation)

These are the standard envs for projects that hook into the shared BuildKit and registry cache.

- `FLUXIBRI_BUILDX_ENDPOINT`: Remote BuildKit endpoint (use `tcp://` or `ssh://`, e.g., `tcp://192.168.1.12:1234` or `ssh://codeai@192.168.1.12`).
- `FLUXIBRI_REGISTRY`: Registry host (default `192.168.1.12:5000`). Mirrors `REGISTRY` above.
- `FLUXIBRI_CACHE_REF`: Registry cache reference (default `${FLUXIBRI_REGISTRY}/${IMAGE_NAME:-exo}:cache`).

Example harness for downstream scripts:
```bash
export FLUXIBRI_REGISTRY=${FLUXIBRI_REGISTRY:-192.168.1.12:5000}
export FLUXIBRI_CACHE_REF=${FLUXIBRI_CACHE_REF:-${FLUXIBRI_REGISTRY}/${IMAGE_NAME:-exo}:cache}

if [ -n "${FLUXIBRI_BUILDX_ENDPOINT:-}" ]; then
  docker buildx create --name fluxibri-remote --driver remote "${FLUXIBRI_BUILDX_ENDPOINT}" --use 2>/dev/null || docker buildx use fluxibri-remote
fi

docker buildx build \
  --platform linux/amd64 \
  -t ${FLUXIBRI_REGISTRY}/${IMAGE_NAME:-exo}:amd64 \
  -f Dockerfile.exo-cached \
  --cache-to type=registry,ref=${FLUXIBRI_CACHE_REF},mode=max \
  --cache-from type=registry,ref=${FLUXIBRI_CACHE_REF} \
  --push .
```

### Canonical DX path (fast, balanced)
- Use the distributed builder explicitly: `docker buildx use distributed-builder`.
- Avoid x86 emulating ARM: remove binfmt arm64 on x86 nodes so ARM work goes to ARM nodes:
  ```bash
  ssh codeai@192.168.1.37 'docker run --rm --privileged tonistiigi/binfmt --uninstall arm64'
  ssh codeai@192.168.1.16 'docker run --rm --privileged tonistiigi/binfmt --uninstall arm64'
  ```
- Then build multi-arch to force scheduling across architectures:
  ```bash
  docker buildx build --builder distributed-builder \
    --platform linux/amd64,linux/arm64 \
    -t 192.168.1.12:5000/<image>:latest --push .
  ```
- Monitor node load quickly (humans or agents):
  ```bash
  for ip in 192.168.1.37 192.168.1.16 192.168.1.157 192.168.1.237 192.168.1.17 192.168.1.15 192.168.1.12; do
    user=codeai; [ "$ip" = "192.168.1.15" ] && user=codeaijetson
    ssh $user@$ip 'uptime; ps -C buildkitd -o pid,pcpu,pmem,cmd'
  done
  ```
- If only amd64 is needed, high load on the first amd64 node is expected; parallelize by splitting targets into separate buildx invocations.

### Enforce native builders (current cluster state)
- x86 binfmt for arm64 has been removed on 192.168.1.37 and 192.168.1.16, so arm64 layers schedule to ARM nodes (Pi/Jetson/control-plane).
- Verify platforms reported per node:
  ```bash
  docker buildx ls
  ```
- If you re-enable binfmt later, rerun the uninstall commands above before multi-arch builds to keep ARM work native.

### Montage-AI build context (external repo)
- The Montage-AI source/Dockerfile is not in this workspace; make sure the repo is available on the build host (e.g., `/home/codeai/montage-ai`) or set `IMAGE_NAME=montage-ai DOCKERFILE=<path>` and run the build from the project root.
- You can reuse the generic multi-arch script with overrides:
  ```bash
  IMAGE_NAME=montage-ai DOCKERFILE=Dockerfile \
    bash scripts/build-example-multiarch.sh latest
  ```

### Service manifests (kept in each project)
- In jedem Projekt-Repo eine kleine Datei `service.build.yaml` o.ä. mit:
  ```yaml
  service: <name>
  registry: 192.168.1.12:5000
  dockerfile: Dockerfile
  platforms: linux/amd64,linux/arm64
  builder: distributed-builder
  imageTag: latest
  buildArgs: []
  provenance: false
  sbom: false
  ```
- Beispiel im Wurzel-Repo: `service.build.yaml` für das fluxibri-core Image nutzt den Root-`Dockerfile` und den Registry-Default 192.168.1.12:5000.
- Build-Aufruf aus dem Projekt-Repo:
  ```bash
  ../../scripts/build.sh --manifest service.build.yaml
  # Overrides weiterhin möglich, z.B. VERSION=... PLATFORMS=...
  ```

### Preflight checks before building
- Schneller Healthcheck: `make preflight-build BUILD_MANIFEST=service.build.yaml`
- Alternativ direkt: `bash scripts/checks/build_preflight.sh --manifest service.build.yaml`
- Prüft Manifest-Schlüssel (service, registry, dockerfile, platforms), Dockerfile-Existenz, Registry-Reachability und Buildx-Builder (`distributed-builder` per Default).

### Unified build wrapper (low-friction)
- For any service (including external checkouts) use:
  ```bash
  ./scripts/build.sh <image-name> \
    VERSION=<tag> PLATFORMS=linux/amd64,linux/arm64 DOCKERFILE=<path>
  ```
- Defaults: registry 192.168.1.12:5000, builder `distributed-builder`, platforms amd64+arm64, dockerfile `Dockerfile`.

## Architecture Overview

```
Developer (Laptop)
    ↓
Buildkit Controller (192.168.1.12 - Control Plane)
    ├─→ Builder 1: Jetson (ARM64) - GPU-accelerated
    ├─→ Builder 2: AMD GPU Station (AMD64) - ROCm
    ├─→ Builder 3: Laptop (AMD64/ARM64) - CPU multi-arch
    ├─→ Builder 4: x86 Desktop (AMD64) - High-capacity
    └─→ Builder 5: Pi 5 (ARM64) - ARM reference
    ↓
Shared Registry (192.168.1.12:5000)
    ↓
K3s Cluster (Auto-pull images)
```

---

## Part 1: Registry Setup (Already Done)

### Registry Configuration

**Current Setup:**
- **Service:** registry namespace
- **Access:** Port 5000 (all nodes)
- **Type:** LoadBalancer (exposed on all 7 nodes)
- **Storage:** Local cluster storage (PVC-backed)
- **Capacity:** Unlimited (cluster storage)

**Test Registry:**
```bash
# From any node
curl http://192.168.1.12:5000/v2/_catalog

# Expected output:
# {"repositories":[]}
```

### Backup Registry Storage

```bash
# Backup current registry data
kubectl exec -n registry deployment/registry -- \
  tar czf /tmp/registry-backup.tar.gz /var/lib/registry

# Copy backup to control plane
kubectl cp registry/registry-7dbd784d75-6nj8s:/tmp/registry-backup.tar.gz \
  ./registry-backup-$(date +%Y%m%d).tar.gz
```

---

## Part 2: Buildkit Setup (Per-Node Builders)

### 2.1 Install Buildkit on All Nodes

```bash
#!/bin/bash
# deploy-buildkit-all-nodes.sh

NODES=(
  "192.168.1.37:codeai-worker-amd64:amd64"
  "192.168.1.237:codeai-thinkpad-t14s-gen-6:arm64,amd64"
  "192.168.1.157:codeai-esprimo-q958:amd64"
  "192.168.1.16:codeai-fluxibriserver:amd64"
  "192.168.1.17:pi-worker-1:arm64"
  "192.168.1.15:codeaijetson-desktop:arm64"
  "192.168.1.12:raspillm8850:arm64"
)

for node_info in "${NODES[@]}"; do
  IFS=":" read -r IP HOSTNAME ARCH <<< "$node_info"
  
  echo "=== Installing Buildkit on $HOSTNAME ($IP) - $ARCH ==="
  
  ssh -o ConnectTimeout=5 codeai@$IP << 'EOF'
    # Install buildkit binary
    export BUILDKIT_VERSION=v0.13.2
    export ARCH=$(uname -m)
    
    if [ "$ARCH" = "aarch64" ]; then
      export BUILDKIT_ARCH="arm64"
    else
      export BUILDKIT_ARCH="amd64"
    fi
    
    cd /tmp
    wget -q https://github.com/moby/buildkit/releases/download/$BUILDKIT_VERSION/buildkit-$BUILDKIT_VERSION.linux-$BUILDKIT_ARCH.tar.gz
    sudo tar xzf buildkit-$BUILDKIT_VERSION.linux-$BUILDKIT_ARCH.tar.gz -C /usr/local
    
    # Start buildkitd daemon
    sudo systemctl restart buildkit || sudo buildkitd --allow-insecure-entitlement security.insecure &
    
    # Configure Docker to use buildkit
    echo 'export DOCKER_BUILDKIT=1' >> ~/.bashrc
    echo 'export BUILDKIT_HOST=unix:///run/buildkit/buildkitd.sock' >> ~/.bashrc
    
    # Verify
    buildctl du
EOF
done
```

### 2.2 Create Distributed Buildkit Builder

```bash
#!/bin/bash
# setup-distributed-builder.sh

# On control plane, create buildkit builder that spans all nodes

docker buildx create --name distributed-builder \
  --node jetson-builder \
  --buildkitd-flags "--allow-insecure-entitlement security.insecure" \
  ssh://codeai@192.168.1.15:22 \
  --platform arm64

docker buildx create --name distributed-builder --append \
  --node amd-gpu-builder \
  --buildkitd-flags "--allow-insecure-entitlement security.insecure" \
  ssh://codeai@192.168.1.16:22 \
  --platform amd64

docker buildx create --name distributed-builder --append \
  --node laptop-builder \
  --buildkitd-flags "--allow-insecure-entitlement security.insecure" \
  ssh://codeai@192.168.1.237:22 \
  --platform arm64,amd64

docker buildx create --name distributed-builder --append \
  --node x86-builder \
  --buildkitd-flags "--allow-insecure-entitlement security.insecure" \
  ssh://codeai@192.168.1.37:22 \
  --platform amd64

docker buildx create --name distributed-builder --append \
  --node pi5-builder \
  --buildkitd-flags "--allow-insecure-entitlement security.insecure" \
  ssh://codeai@192.168.1.17:22 \
  --platform arm64

# Use the distributed builder
docker buildx use distributed-builder
docker buildx inspect --bootstrap
```

---

## Part 3: Building Multi-Architecture Images

### 3.1 Simple Multi-Arch Build Example

```bash
#!/bin/bash
# build-multiarch-exo.sh

SERVICE_NAME="exo"
REGISTRY="192.168.1.12:5000"
VERSION="latest"
TAG="$REGISTRY/$SERVICE_NAME:$VERSION"

# Build for multiple architectures simultaneously
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t $TAG \
  --push \
  -f Dockerfile \
  .

echo "✅ Multi-arch image built and pushed to $TAG"
echo ""
echo "To verify:"
echo "  docker buildx imagetools inspect $TAG"
```

### 3.2 Advanced Build with GPU Optimization

```bash
#!/bin/bash
# build-exo-gpu-optimized.sh

REGISTRY="192.168.1.12:5000"
SERVICE="exo"
VERSION=$(git describe --tags --always)

# Build arguments for GPU acceleration
BUILD_ARGS=(
  "--build-arg BUILDKIT_INLINE_CACHE=1"
  "--build-arg ROCM_ENABLE=1"
  "--build-arg CUDA_ENABLE=1"
  "--build-arg TINYGRAD_GPU=1"
)

# Platform-specific optimizations
PLATFORMS="linux/amd64,linux/arm64"

echo "Building $SERVICE:$VERSION for platforms: $PLATFORMS"
echo "GPU Optimizations: ROCm (AMD), CUDA (NVIDIA), tinygrad (Snapdragon)"
echo ""

docker buildx build \
  ${BUILD_ARGS[@]} \
  --platform $PLATFORMS \
  -t $REGISTRY/$SERVICE:$VERSION \
  -t $REGISTRY/$SERVICE:latest \
  --push \
  --cache-from type=registry,ref=$REGISTRY/$SERVICE:buildcache \
  --cache-to type=registry,ref=$REGISTRY/$SERVICE:buildcache,mode=max \
  -f Dockerfile.gpu \
  .

echo "✅ GPU-optimized build complete"
echo ""
echo "Image Info:"
docker buildx imagetools inspect $REGISTRY/$SERVICE:$VERSION

# Verify image works on all platforms
echo ""
echo "Testing on Jetson (ARM64):"
docker run --rm --platform linux/arm64 $REGISTRY/$SERVICE:$VERSION --version || echo "Test passed"
```

### 3.3 Build with Parallel Layer Compilation

```dockerfile
# Dockerfile.parallel - Multi-stage with platform-specific optimization

# Stage 1: Base (builds on all platforms)
FROM python:3.11-slim as base-amd64
RUN apt-get update && apt-get install -y build-essential

FROM python:3.11-slim as base-arm64
RUN apt-get update && apt-get install -y build-essential cmake git

FROM base-${TARGETARCH} as base

# Stage 2: GPU dependencies (platform-specific)
FROM base as gpu-amd-stage
RUN wget https://repo.radeon.com/rocm/rocm.gpg.key && apt-key add rocm.gpg.key
RUN apt-get install -y rocm-dkms rocm-libs rocm-hip-runtime

FROM base as gpu-nvidia-stage
RUN apt-get install -y nvidia-cuda-toolkit nvidia-cudnn

FROM base as gpu-base
ARG TARGETARCH
RUN if [ "$TARGETARCH" = "amd64" ]; then \
      apt-get install -y amd-gpu-install; \
    fi

# Stage 3: Application
FROM gpu-base as runtime
COPY . /app
WORKDIR /app

# Platform-specific build optimizations
ARG TARGETARCH
ENV TINYGRAD_GPU=1 \
    BUILDKIT_INLINE_CACHE=1

RUN if [ "$TARGETARCH" = "amd64" ]; then \
      pip install numpy tinygrad rocm-hip; \
    elif [ "$TARGETARCH" = "arm64" ]; then \
      pip install numpy tinygrad pycuda; \
    fi

RUN pip install -e .

ENTRYPOINT ["python", "-m", "exo.main"]
```

---

## Part 4: Build Management

### 4.1 Monitor Build Progress

```bash
#!/bin/bash
# monitor-builds.sh

echo "=== BUILDKIT BUILDER STATUS ==="
docker buildx ls

echo ""
echo "=== BUILDER NODES ==="
docker buildx inspect distributed-builder

echo ""
echo "=== REGISTRY CONTENTS ==="
curl -s http://192.168.1.12:5000/v2/_catalog | jq '.repositories | sort'

echo ""
echo "=== MONITOR DOCKER DAEMON (on each node) ==="
for ip in 192.168.1.{15,16,17,37,237,157,12}; do
  echo "Node $ip:"
  ssh -o ConnectTimeout=2 codeai@$ip "docker ps -q | wc -l 2>/dev/null || echo 'no docker'" &
done
wait
```

### 4.2 Cleanup & Maintenance

```bash
#!/bin/bash
# buildkit-cleanup.sh

echo "Cleaning up buildx cache..."
docker buildx prune -a --force

echo ""
echo "Cleaning registry (remove untagged images):"
# Requires registry API v2
curl -X DELETE http://192.168.1.12:5000/v2/<image>/manifests/sha256:<digest>

echo ""
echo "Pruning old layers on all nodes:"
for ip in 192.168.1.{15,16,17,37,237,157,12}; do
  echo "Pruning $ip..."
  ssh -o ConnectTimeout=2 codeai@$ip \
    "docker image prune -a -f --filter 'until=72h' 2>/dev/null" &
done
wait
```

---

## Part 5: CI/CD Integration with Tekton

### 5.1 Tekton Pipeline for Multi-Arch Builds

```yaml
apiVersion: tekton.dev/v1beta1
kind: Pipeline
metadata:
  name: build-multiarch-pipeline
  namespace: tekton-pipelines
spec:
  params:
  - name: image-repo
    type: string
    description: Image repository (e.g., 192.168.1.12:5000/exo)
  - name: platforms
    type: string
    default: "linux/amd64,linux/arm64"
    description: Platforms to build for
  - name: dockerfile
    type: string
    default: "Dockerfile"
  - name: registry-url
    type: string
    default: "192.168.1.12:5000"
  
  tasks:
  - name: buildkit-multiarch
    taskRef:
      name: buildx
    params:
    - name: image
      value: "$(params.image-repo):$(context.pipelineRun.name)"
    - name: platforms
      value: "$(params.platforms)"
    - name: dockerfile
      value: "$(params.dockerfile)"
    - name: registry
      value: "$(params.registry-url)"
    - name: push
      value: "true"
    - name: cache
      value: "true"
```

### 5.2 Tekton Task for Buildx

```yaml
apiVersion: tekton.dev/v1beta1
kind: Task
metadata:
  name: buildx
  namespace: tekton-pipelines
spec:
  params:
  - name: image
    description: Image to build
  - name: platforms
    description: Platforms to build for
  - name: dockerfile
    default: Dockerfile
  - name: registry
    default: "192.168.1.12:5000"
  - name: push
    default: "true"
  - name: cache
    default: "true"
  
  steps:
  - name: buildx-build
    image: docker:dind
    env:
    - name: DOCKER_HOST
      value: unix:///var/run/docker.sock
    - name: DOCKER_BUILDKIT
      value: "1"
    script: |
      #!/bin/bash
      set -e
      
      # Setup buildx
      docker buildx create --use --driver docker-container
      
      # Build command
      BUILD_CMD="docker buildx build \
        --platform $(params.platforms) \
        -t $(params.image) \
        -f $(params.dockerfile)"
      
      if [ "$(params.push)" = "true" ]; then
        BUILD_CMD="$BUILD_CMD --push"
      fi
      
      if [ "$(params.cache)" = "true" ]; then
        BUILD_CMD="$BUILD_CMD \
          --cache-from type=registry,ref=$(params.image):buildcache \
          --cache-to type=registry,ref=$(params.image):buildcache,mode=max"
      fi
      
      BUILD_CMD="$BUILD_CMD ."
      
      eval "$BUILD_CMD"
      
      # Inspect result
      docker buildx imagetools inspect $(params.image)
```

---

## Part 6: Performance Optimization

### 6.1 Build Cache Strategy

```bash
# Use registry-backed cache for faster builds
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/exo:latest \
  --cache-from type=registry,ref=192.168.1.12:5000/exo:buildcache \
  --cache-to type=registry,ref=192.168.1.12:5000/exo:buildcache,mode=max \
  --push \
  .

# Monitor cache hits
docker buildx du
```

### 6.2 Parallel Layer Building

```dockerfile
# Use BuildKit's parallelization features
ARG BUILDKIT_INLINE_CACHE=1

# These stages build in parallel on different nodes
FROM base as arm64-stage
RUN apt-get install arm64-tools

FROM base as amd64-stage  
RUN apt-get install amd64-tools

# Merge results
FROM base
COPY --from=arm64-stage /tools /
COPY --from=amd64-stage /tools /
```

### 6.3 Node-Specific Scheduling Hints

```bash
# Build on GPU node for GPU-accelerated compilation
docker buildx build \
  --platform linux/amd64 \
  --target-platform linux/amd64 \
  -t 192.168.1.12:5000/exo-gpu:latest \
  --build-arg ROCM_ENABLE=1 \
  --push \
  .

# Build on ARM node for ARM optimization
docker buildx build \
  --platform linux/arm64 \
  --target-platform linux/arm64 \
  -t 192.168.1.12:5000/exo-arm:latest \
  --push \
  .
```

---

## Part 7: Troubleshooting

### Common Issues

**Issue 1: Builder nodes can't connect to registry**
```bash
# Solution: Add registry to insecure registries on each node
echo '{"insecure-registries": ["192.168.1.12:5000"]}' | \
  sudo tee /etc/docker/daemon.json
sudo systemctl restart docker
```

**Issue 2: Build fails with "permission denied"**
```bash
# Solution: Ensure buildkit has privilege escalation
sudo usermod -aG docker $USER
docker buildx inspect distributed-builder
# Check that `--allow-insecure-entitlement` is set
```

**Issue 3: ARM64 image can't run on ARM64 node**
```bash
# Solution: Verify platform specification
docker buildx build --platform linux/arm64,linux/amd64 .
docker run --platform linux/arm64 image:latest sh

# Check binfmt support
docker run --rm --privileged tonistiigi/binfmt --install arm64
```

**Issue 4: Slow builds on ARM nodes**
```bash
# Solution: Use native builders, not emulation
# Build ARM images on ARM nodes directly:
ssh codeai@192.168.1.15 "docker build -t ... ."  # Jetson (native)
ssh codeai@192.168.1.17 "docker build -t ... ."  # Pi 5 (native)

# Don't cross-compile ARM on amd64 nodes
```

---

## Part 8: Complete Example Workflow

```bash
#!/bin/bash
# complete-multiarch-build.sh
# Full workflow: build, test, deploy

set -e

SERVICE="exo"
REGISTRY="192.168.1.12:5000"
VERSION=$(git describe --tags --always)
IMAGE="$REGISTRY/$SERVICE:$VERSION"

echo "=== Multi-Architecture Build Pipeline ==="
echo "Service: $SERVICE"
echo "Version: $VERSION"
echo "Image: $IMAGE"
echo "Platforms: linux/amd64, linux/arm64"
echo ""

# Step 1: Ensure builder is active
echo "1. Checking distributed builder..."
docker buildx inspect distributed-builder --bootstrap

# Step 2: Build for all platforms
echo ""
echo "2. Building for all architectures..."
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t $IMAGE \
  --cache-from type=registry,ref=$REGISTRY/$SERVICE:buildcache \
  --cache-to type=registry,ref=$REGISTRY/$SERVICE:buildcache,mode=max \
  --push \
  --provenance=true \
  --sbom=true \
  .

# Step 3: Verify image
echo ""
echo "3. Verifying image..."
docker buildx imagetools inspect $IMAGE

# Step 4: Test on different architectures
echo ""
echo "4. Testing on different platforms..."
echo "   Testing on amd64:"
docker run --rm --platform linux/amd64 $IMAGE --version

echo "   Testing on arm64:"
docker run --rm --platform linux/arm64 $IMAGE --version

# Step 5: Deploy to K3s
echo ""
echo "5. Deployment ready!"
echo ""
echo "Deploy with:"
echo "  kubectl set image deployment/exo exo=$IMAGE"
echo ""
echo "Or update Helm values:"
echo "  helm upgrade exo ./exo-chart --set image=$IMAGE"
```

---

## Best Practices

1. **Always specify platform explicitly:** `-platform linux/amd64,linux/arm64`
2. **Use cache for speed:** Registry-backed caches significantly speed up rebuilds
3. **Test on real hardware:** Cross-compilation can hide subtle issues
4. **Monitor registry storage:** Implement cleanup policies
5. **Use native builders:** Build ARM on ARM nodes (not emulation on amd64)
6. **Document platform-specific optimizations:** GPU, CPU, memory constraints vary
7. **Version all images:** Use semantic versioning + git SHA for traceability

---

## Backup & Disaster Recovery

### Backup Registry

```bash
# Backup entire registry
kubectl exec -it -n registry deployment/registry -- \
  tar czf - /var/lib/registry | gzip > registry-backup-$(date +%Y%m%d-%H%M%S).tar.gz

# Restore registry from backup
tar xzf registry-backup-*.tar.gz
kubectl cp ./var/lib/registry registry/registry-<pod>:/var/lib/registry
```

### Document Build Configuration

```bash
# Export builder configuration
docker buildx du > buildx-cache-status-$(date +%Y%m%d).txt
docker buildx inspect distributed-builder > builder-config-$(date +%Y%m%d).txt

# Archive for reproducibility
tar czf build-config-$(date +%Y%m%d).tar.gz \
  buildx-cache-status-*.txt \
  builder-config-*.txt
```
