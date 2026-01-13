---
title: "Docker BuildKit Multi-Architecture Registry Guide (SOTA 2026)"
summary: "Production-ready multi-arch image builds with self-signed TLS registry using BuildKit"
updated: 2026-01-06
---

# Docker BuildKit Multi-Architecture Registry Guide

**Status:** ✅ PRODUCTION READY
**Author:** Fluxibri Development Team
**Updated:** 2026-01-06
**Version:** 2.0 (TLS-Enabled BuildKit Configuration)

## Problem Statement (Context)

When building multi-architecture Docker images (amd64 + arm64) for a private registry with self-signed certificates, traditional approaches fail:

- **Distributed SSH builders:** Remote nodes don't have CA certificates → TLS validation failures
- **Hardcoded insecure-registry flags:** Security risk, not SOTA
- **Manual per-architecture builds:** No single manifest, complex CI/CD
- **ImagePullPolicy=Always:** Still uses locally cached images despite new registry versions

**Solution:** BuildKit with TOML registry configuration (official, SOTA 2025-2026)

---

## Architecture Overview

```
Developer Workstation
    ↓
docker buildx build --platform linux/amd64,linux/arm64 --push
    ↓
local-builder (docker-container driver)
    ├─ BuildKit TOML config: /tmp/buildkitd-registry.toml
    ├─ Registry CA cert: /etc/docker/certs.d/192.168.1.12:5000/ca.crt
    └─ Network: host (direct access)
    ↓
Build amd64 + arm64 images (multi-arch)
    ↓
192.168.1.12:5000 (Private Registry)
    ├─ Manifest list (sha256:32a3a51d8bbd...)
    ├─ linux/amd64 image (sha256:9895500bc74...)
    └─ linux/arm64 image (sha256:7238761a362...)
    ↓
Kubernetes Cluster
    ├─ Node 1 (amd64): Pulls amd64 image automatically
    └─ Node 2 (arm64): Pulls arm64 image automatically
```

---

## Setup: BuildKit Registry Configuration (SOTA 2026)

### Step 1: Create BuildKit TOML Configuration

BuildKit uses TOML format to specify registry CA certificates:

```toml
# File: /tmp/buildkitd-registry.toml
# BuildKit configuration for private registry with self-signed certificates

[registry."192.168.1.12:5000"]
  ca = ["/etc/docker/certs.d/192.168.1.12:5000/ca.crt"]

[registry."registry.fluxibri.lan:5000"]
  ca = ["/etc/docker/certs.d/192.168.1.12:5000/ca.crt"]

# Enforce TLS validation (security best practice)
insecure = false
```

**Key Points:**
- `[registry."host:port"]` sections map registries to CA certificates
- `ca` array specifies paths to CA certificate files
- `insecure = false` enforces TLS with CA validation
- Paths are **inside the BuildKit container**, must be mounted or accessible

### Step 2: Create Local BuildKit Builder

Create a docker-container driver builder with embedded registry configuration:

```bash
docker buildx create \
  --name local-builder \
  --driver docker-container \
  --config /tmp/buildkitd-registry.toml \
  --driver-opt network=host \
  --driver-opt image=moby/buildkit:master \
  --buildkitd-flags '--allow-insecure-entitlement security.insecure' \
  --use
```

**Parameters:**
- `--driver docker-container`: Isolated BuildKit instance (not docker driver)
- `--config /tmp/buildkitd-registry.toml`: TOML registry config (NEW in 2024+)
- `--driver-opt network=host`: Direct network access (no bridge isolation)
- `--driver-opt image=moby/buildkit:master`: Latest BuildKit features
- `--buildkitd-flags '--allow-insecure-entitlement security.insecure'`: For security context access
- `--use`: Set as active builder immediately

**Result:**
```
Name:   local-builder
Driver: docker-container
Flags:  [...registry CA config embedded...]
Status: active
```

### Step 3: Verify Builder Configuration

```bash
# List all builders
docker buildx ls

# Inspect local-builder details
docker buildx inspect local-builder

# Check builder logs (if TLS issues occur)
docker logs buildx_buildkit_local-builder0 2>&1 | tail -20
```

---

## Usage: Build Multi-Architecture Images

### Basic Command

```bash
cd /path/to/project

# Build for both amd64 and arm64, push to registry
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --builder local-builder \
  --push \
  -t 192.168.1.12:5000/myapp:latest \
  -f Dockerfile \
  .
```

**Flags:**
- `--platform linux/amd64,linux/arm64`: Target architectures (comma-separated)
- `--builder local-builder`: Use the TLS-configured builder
- `--push`: Push to registry immediately (don't save locally)
- `-t 192.168.1.12:5000/myapp:latest`: Tag with registry hostname:port
- `-f Dockerfile`: Dockerfile path (default: ./Dockerfile)

### Build with Cache Management

```bash
# Fresh build without cache (useful after Dockerfile changes)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --builder local-builder \
  --push \
  --no-cache \
  -t 192.168.1.12:5000/myapp:v1.0 \
  -f Dockerfile \
  .

# Clean all builder cache (if layers are stale)
docker buildx prune --builder local-builder -a
```

### Dockerfile Best Practices (Multi-Arch)

**DO:**
```dockerfile
# ✅ Use multi-stage builds (reduces image size)
FROM python:3.13-slim as base
RUN pip install --no-cache-dir package1 package2

FROM base as runtime
COPY --from=base /usr/local/lib /usr/local/lib
WORKDIR /app
...

# ✅ Use --no-cache-dir for pip (reduces layers)
RUN pip install --no-cache-dir package

# ✅ Minimize layers (combine RUN commands)
RUN apt-get update && apt-get install -y pkg1 pkg2 && rm -rf /var/lib/apt/lists/*

# ✅ Use proper package managers for each distro
RUN apt-get install ... # debian/ubuntu
RUN apk add ...        # alpine
```

**DON'T:**
```dockerfile
# ❌ Platform-specific wheels in pip install
RUN pip install mlx  # fails on manylinux Alpine

# ❌ Hardcoded registry URLs
FROM 192.168.1.12:5000/base:latest  # ties you to registry

# ❌ Large unoptimized layers
RUN apt-get update && apt-get install ... && OTHER_COMMANDS && more_stuff

# ❌ Alpine for complex applications (missing glibc)
FROM alpine:latest
RUN pip install mlx  # platform wheel mismatch
```

---

## Troubleshooting

### Issue 1: TLS Certificate Validation Failed

**Error:**
```
ERROR: tls: failed to verify certificate: x509: certificate signed by unknown authority
```

**Solutions:**

a) **Verify CA certificate path:**
```bash
# Check certificate exists and is readable
ls -la /etc/docker/certs.d/192.168.1.12:5000/ca.crt
openssl x509 -in /etc/docker/certs.d/192.168.1.12:5000/ca.crt -text -noout
```

b) **Recreate builder with updated config:**
```bash
# Remove old builder
docker buildx rm local-builder

# Create fresh TOML
cat > /tmp/buildkitd-registry.toml << 'EOF'
[registry."192.168.1.12:5000"]
  ca = ["/etc/docker/certs.d/192.168.1.12:5000/ca.crt"]
insecure = false
EOF

# Recreate builder
docker buildx create \
  --name local-builder \
  --driver docker-container \
  --config /tmp/buildkitd-registry.toml \
  --driver-opt network=host \
  --use
```

c) **Check BuildKit container logs:**
```bash
docker logs buildx_buildkit_local-builder0 | grep -i "tls\|cert\|verify"
```

d) **Last resort: Fallback to insecure (NOT recommended):**
```bash
# Edit daemon.json (SECURITY RISK - only for development)
sudo vi /etc/docker/daemon.json

# Add insecure registry
{
  "insecure-registries": ["192.168.1.12:5000"]
}

sudo systemctl restart docker
```

### Issue 2: Image Layers Use Old Cache

**Symptom:** New image pushed but pods still use old version

**Root Cause:** Docker caches images locally by tag, doesn't re-check registry

**Solutions:**

a) **Use timestamped tags (recommended):**
```bash
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --push \
  -t 192.168.1.12:5000/exo:build-$(date +%Y%m%d-%H%M%S) \
  .

# Update Kubernetes deployment
kubectl set image daemonset/exo-node exo=192.168.1.12:5000/exo:build-20260106-120000
```

b) **Force pod image re-pull:**
```bash
# Update DaemonSet imagePullPolicy to Always
kubectl patch daemonset exo-node --type='json' \
  -p='[{"op":"add","path":"/spec/template/spec/containers/0/imagePullPolicy","value":"Always"}]'

# Force pod restart
kubectl rollout restart daemonset/exo-node
```

c) **Clean local Docker cache:**
```bash
# Remove old images locally
docker rmi 192.168.1.12:5000/exo:old-tag

# Prune all unused images
docker image prune -a

# Force fresh registry pull
docker pull 192.168.1.12:5000/exo:tag
```

### Issue 3: Slow Builds (Cross-Architecture Emulation)

**Symptom:** Building linux/arm64 on amd64 machine is slow (2-3x slower)

**Context:** BuildKit uses QEMU for cross-architecture emulation

**Solutions:**

a) **Build on native hardware:**
```bash
# Use buildx with multiple nodes (one per architecture)
docker buildx create --name native-builders \
  --node amd64-node \
  --driver ssh \
  --driver-opt key=/path/to/ssh/key \
  --driver-opt user=codeai \
  user@192.168.1.16  # amd64 machine

docker buildx create --append --name native-builders \
  --node arm64-node \
  --driver ssh \
  --driver-opt key=/path/to/ssh/key \
  user@192.168.1.17  # arm64 machine

docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --builder native-builders \
  --push \
  -t registry.example.com/app:latest \
  .
```

b) **Cache docker images locally:**
```bash
# Reduce re-downloading same base images
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --push \
  --cache-to type=local,dest=/tmp/docker-cache \
  -t registry.example.com/app:latest \
  .
```

c) **Accept slower cross-arch builds:**
- ARM64 on AMD64: ~2-3x slower (due to QEMU)
- This is normal and acceptable for CI/CD pipelines

---

## Real-World Example: Exo Distributed Inference

### Scenario
Build Exo inference engine for heterogeneous cluster:
- 3 AMD64 nodes (x86_64)
- 4 ARM64 nodes (Snapdragon, Jetson, RPi5)

### Dockerfile (Python 3.13 + pip install)

```dockerfile
FROM python:3.13-slim

# Install system dependencies
RUN apt-get update && apt-get install -y --no-install-recommends \
    git ca-certificates build-essential && \
    rm -rf /var/lib/apt/lists/*

# Clone application
WORKDIR /opt/exo
RUN git clone --depth=1 https://github.com/exo-explore/exo.git .

# Install runtime dependencies (architecture-independent wheels)
RUN pip install --no-cache-dir --upgrade pip setuptools wheel && \
    pip install --no-cache-dir \
    tinygrad \
    aiofiles \
    transformers \
    pydantic \
    fastapi \
    cryptography \
    psutil \
    loguru \
    textual

# Install application package (SOTA Python packaging)
RUN pip install --no-cache-dir -e . --no-deps

# Environment
ENV PYTHONUNBUFFERED=1 \
    HF_HOME=/models/huggingface

EXPOSE 52415 50051 5678

# Run application
CMD ["python", "-m", "exo.main"]
```

### Build Command

```bash
cd /home/codeai/fluxibri_core

# Clean old builds
docker buildx prune --builder local-builder -a

# Build multi-arch (both platforms in one command)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --builder local-builder \
  --push \
  --no-cache \
  -t 192.168.1.12:5000/exo:latest \
  -f Dockerfile.exo-production \
  . 2>&1 | tee /tmp/build.log

# Verify manifest list
docker manifest inspect 192.168.1.12:5000/exo:latest | jq '.manifests[] | .platform'
```

### Deploy to Kubernetes

```bash
# Update DaemonSet image
kubectl set image daemonset/exo-node -n kubeai-system \
  exo=192.168.1.12:5000/exo:latest

# Verify pods pull correct architecture
kubectl get pods -n kubeai-system -o jsonpath='{.items[*].status.containerStatuses[0].imageID}' | tr ' ' '\n' | sort -u

# Expected: Both amd64 and arm64 image digests appear
```

---

## Performance Characteristics (Fluxibri Cluster Jan 2026)

| Metric | Value | Notes |
|--------|-------|-------|
| **First build (no cache)** | 5-10 min | Depends on dependencies (torch ~900MB) |
| **Cached rebuild** | 30-60s | With full layer cache |
| **Cross-arch emulation** | 2-3x slower | ARM64 on AMD64 uses QEMU |
| **Push time** | 30-60s | Parallel push for both platforms |
| **Registry TLS validation** | <100ms | With BuildKit TOML config |
| **Pod scheduling** | 1-2 min | Image pull + container startup |

### Build Time Breakdown (Exo)
```
Layer 1 (python:3.13-slim):        ~5s (cached from docker.io)
Layer 2 (git clone):               ~3s
Layer 3 (pip install tinygrad):   ~60s (large package)
Layer 4 (pip install other):      ~30s
Layer 5 (pip install -e .):       ~10s
Export (both architectures):      ~10s
Push to registry:                 ~40s
─────────────────────────────────
Total:                           ~158s (~2.6 min)
```

---

## SOTA Best Practices (2026)

### 1. Always Use `--builder` Flag
```bash
docker buildx build --builder local-builder ...
```
- Ensures consistent BuildKit version
- Uses configured CA certificates
- Avoids "default builder not found" errors

### 2. Tag with Semantic Versioning
```bash
docker buildx build \
  -t registry.example.com/app:1.0.0 \
  -t registry.example.com/app:latest \
  -t registry.example.com/app:build-20260106 \
  ...
```
- Timestamp tag for debugging
- Version tag for releases
- Latest tag for rolling deployments

### 3. Use BuildKit Cache Mounts for Large Dependencies
```dockerfile
# Layer caching for pip cache
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install --no-cache-dir package1 package2

# Layer caching for apt cache
RUN --mount=type=cache,target=/var/cache/apt,sharing=locked \
    apt-get update && apt-get install -y pkg
```

### 4. Validate Registry Connection Before Building
```bash
# Test registry connectivity
curl -k https://192.168.1.12:5000/v2/_catalog

# Verify CA certificate
openssl x509 -in /etc/docker/certs.d/192.168.1.12:5000/ca.crt -text -noout

# Test BuildKit can reach registry
docker buildx build --builder local-builder --push (dry-run would be ideal)
```

### 5. Use `.dockerignore` to Reduce Build Context
```
# .dockerignore
.git
.gitignore
*.md
.env
node_modules
dist
build
__pycache__
*.pyc
.pytest_cache
```

---

## Common Pitfalls (Learned from Fluxibri)

### ❌ Pitfall 1: Hardcoded Registry URLs in Dockerfile
```dockerfile
# WRONG - ties image to specific registry
FROM 192.168.1.12:5000/python:3.13-slim
```

**Fix:**
```dockerfile
# RIGHT - use docker.io default or parameterize
FROM python:3.13-slim
```

### ❌ Pitfall 2: Platform-Specific Wheels Without Fallback
```dockerfile
# WRONG - mlx has no Alpine wheels
FROM alpine:latest
RUN pip install mlx
```

**Fix:**
```dockerfile
# RIGHT - use Debian-based or skip problematic packages
FROM python:3.13-slim
RUN pip install mlx --skip-dependency-check  # or conditional install
```

### ❌ Pitfall 3: Not Setting PYTHONPATH for Module Imports
```dockerfile
# WRONG - Python -m won't find modules
WORKDIR /opt/app
CMD ["python", "-m", "myapp"]
```

**Fix:**
```dockerfile
# RIGHT - set PYTHONPATH explicitly
WORKDIR /opt/app
ENV PYTHONPATH="/opt:${PYTHONPATH}"
CMD ["python", "-m", "myapp"]
```

### ❌ Pitfall 4: Ignoring Image Layer Cache
```bash
# WRONG - forces full rebuild every time
docker buildx build --no-cache ...

# WRONG - old tag reuses old layers
docker buildx build -t app:latest ...  # Even after Dockerfile changes
```

**Fix:**
```bash
# RIGHT - use fresh tags for debugging
docker buildx build \
  -t app:build-$(date +%s) \
  -t app:latest \
  --no-cache \
  ...
```

### ❌ Pitfall 5: Using SSH Remote Builders with Self-Signed Certs
```bash
# WRONG - remote nodes don't have CA certificates
docker buildx create --builder distributed \
  --driver ssh \
  user@192.168.1.16 \
  ...
# TLS validation fails because remote doesn't have /etc/docker/certs.d/
```

**Fix:**
```bash
# RIGHT - use docker-container driver locally with embedded TOML config
docker buildx create \
  --builder local-builder \
  --driver docker-container \
  --config /tmp/buildkitd-registry.toml \
  ...
```

---

## Migration Guide (From Old Approaches)

### From Distributed SSH Builders → Local docker-container Builder

**Before (BROKEN):**
```bash
docker buildx create --builder distributed \
  --driver ssh \
  --driver-opt key=/path/to/key \
  user@192.168.1.16
docker buildx build --builder distributed --push ...
# ❌ FAILS: TLS validation on remote node
```

**After (WORKING):**
```bash
cat > /tmp/buildkitd-registry.toml << 'EOF'
[registry."192.168.1.12:5000"]
  ca = ["/etc/docker/certs.d/192.168.1.12:5000/ca.crt"]
insecure = false
EOF

docker buildx create \
  --builder local-builder \
  --driver docker-container \
  --config /tmp/buildkitd-registry.toml \
  --driver-opt network=host \
  --use

docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --builder local-builder \
  --push ...
# ✅ WORKS: BuildKit container has CA cert via TOML config
```

### From Hardcoded Insecure Registry → TOML Config

**Before (INSECURE):**
```json
{
  "insecure-registries": ["192.168.1.12:5000"]
}
```

**After (SECURE):**
```toml
[registry."192.168.1.12:5000"]
  ca = ["/etc/docker/certs.d/192.168.1.12:5000/ca.crt"]
insecure = false
```

---

## References

- **BuildKit Config Reference:** https://github.com/moby/buildkit/blob/master/docs/buildkitd.toml.md
- **Docker Buildx Documentation:** https://docs.docker.com/build/architecture/
- **Multi-Platform Builds:** https://docs.docker.com/build/building/multi-platform/
- **Dockerfile Best Practices:** https://docs.docker.com/develop/develop-images/dockerfile_best-practices/

---

## Changelog

### v2.0 (2026-01-06)
- ✅ Added BuildKit TOML registry configuration (SOTA 2026)
- ✅ Documented local docker-container builder setup
- ✅ Added TLS troubleshooting guide
- ✅ Real-world Exo example with full Dockerfile
- ✅ Performance characteristics from Fluxibri cluster

### v1.0 (2025-12-xx)
- Initial distributed SSH builder approach (deprecated)
- Insecure registry workarounds
