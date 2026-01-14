---
title: "Dockerfile Strategies for Multi-Architecture Builds"
summary: "Reference guide for building production Dockerfiles that work across AMD64 and ARM64"
updated: 2026-01-06
---

# Dockerfile Strategies for Multi-Architecture Builds

## Overview

Building Docker images that run correctly on **both AMD64 and ARM64** architectures requires careful handling of:
- Base image selection
- Dependency installation (platform-specific wheels, build tools)
- Python environments and module imports
- GPU/Hardware acceleration (optional per-platform)

This reference documents tested strategies and pitfalls.

---

## Strategy 1: Debian-Based Python (Recommended)

**Best for:** Most Python applications, complex dependencies
**Compatibility:** AMD64 ✅, ARM64 ✅
**Build time:** ~3-5 minutes (cached)

```dockerfile
FROM python:3.13-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    git \
    ca-certificates \
    build-essential \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /opt/app

# Clone or copy application code
RUN git clone --depth=1 https://github.com/user/repo.git .

# Install Python dependencies (--no-cache-dir reduces layer size)
RUN pip install --no-cache-dir --upgrade pip setuptools wheel && \
    pip install --no-cache-dir \
    package1 \
    package2 \
    package3

# Install application as package (SOTA Python practice)
RUN pip install --no-cache-dir -e . --no-deps

# Environment
ENV PYTHONUNBUFFERED=1 \
    PYTHONPATH="/opt/app:${PYTHONPATH}"

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=60s --retries=3 \
    CMD python -c "import app; print('OK')" || exit 1

CMD ["python", "-m", "app.main"]
```

**Advantages:**
- ✅ Large ecosystem of wheels (manylinux_2_35_*)
- ✅ Native performance on both archs
- ✅ Easy system package installation (apt)
- ✅ Well-supported multi-arch base images

**Disadvantages:**
- ❌ Larger base image (~160MB python:3.13-slim)
- ❌ Some packages (mlx, torch) may have arm64 issues

---

## Strategy 2: Alpine Linux (Minimal)

**Best for:** Lightweight services, no heavy dependencies
**Compatibility:** AMD64 ✅, ARM64 ✅ (with caveats)
**Build time:** ~1-2 minutes

```dockerfile
FROM python:3.13-alpine

RUN apk add --no-cache \
    git \
    ca-certificates \
    build-base \
    gcc

WORKDIR /opt/app

RUN git clone --depth=1 https://github.com/user/repo.git . && \
    pip install --no-cache-dir --upgrade pip && \
    pip install --no-cache-dir -e . --no-deps

ENV PYTHONUNBUFFERED=1

CMD ["python", "-m", "app.main"]
```

**Advantages:**
- ✅ Minimal base (~50MB)
- ✅ Small final images
- ✅ Fast builds

**Disadvantages:**
- ❌ **No manylinux wheel support** (glibc vs musl)
- ❌ Many pip packages fail on Alpine
- ❌ Compatibility issues with binary packages

**When to use:**
- Only if you control all dependencies
- Or if packages are pure Python (no C extensions)
- **Not recommended for complex ML/AI workloads**

---

## Strategy 3: Multi-Stage Build (Production)

**Best for:** Minimal final images, complex builds
**Compatibility:** AMD64 ✅, ARM64 ✅
**Build time:** ~3-5 minutes

```dockerfile
# Stage 1: Builder (dependencies and compilation)
FROM python:3.13-slim as builder

RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential git ca-certificates && \
    rm -rf /var/lib/apt/lists/*

WORKDIR /build

RUN git clone --depth=1 https://github.com/user/repo.git .

# Install all dependencies
RUN pip install --no-cache-dir --upgrade pip && \
    pip install --no-cache-dir \
    --user \
    --no-warn-script-location \
    package1 package2 package3 && \
    pip install --no-cache-dir --user -e . --no-deps

# Stage 2: Runtime (minimal, no build tools)
FROM python:3.13-slim

# Copy only the Python site-packages from builder
COPY --from=builder /root/.local /root/.local

WORKDIR /opt/app
COPY --from=builder /build /opt/app

# Minimal runtime dependencies only
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates && \
    rm -rf /var/lib/apt/lists/*

ENV PATH="/root/.local/bin:${PATH}" \
    PYTHONUNBUFFERED=1 \
    PYTHONPATH="/opt/app:${PYTHONPATH}"

HEALTHCHECK --interval=30s --timeout=10s --start-period=60s --retries=3 \
    CMD python -c "from app import __version__; print('OK')" || exit 1

CMD ["python", "-m", "app.main"]
```

**Advantages:**
- ✅ Smallest final images (build-essential excluded)
- ✅ Security (no build tools in final image)
- ✅ Caching per stage

**Disadvantages:**
- ❌ More complex Dockerfile
- ❌ Requires careful `--user` flags for pip

**Size comparison:**
- Standard build: ~900MB (with build-essential)
- Multi-stage: ~400-500MB (build tools removed)

---

## Strategy 4: Python + C/Rust (Complex)

**Best for:** Applications with Rust/C extensions (exo, torch, etc.)
**Compatibility:** AMD64 ⚠️, ARM64 ⚠️ (requires Rust compiler)
**Build time:** 10-15+ minutes

### Approach A: Rust Compilation in Image (NOT RECOMMENDED)

```dockerfile
FROM python:3.13-slim

# Install Rust AND Python build tools (VERY LARGE)
RUN apt-get update && apt-get install -y --no-install-recommends \
    git ca-certificates build-essential curl && \
    curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh -s -- -y && \
    rm -rf /var/lib/apt/lists/*

ENV PATH="/root/.cargo/bin:${PATH}"

WORKDIR /opt/app
RUN git clone --depth=1 https://github.com/exo-explore/exo.git .

# Compile Rust bindings (SLOW, 10+ minutes)
RUN pip install --no-cache-dir --upgrade pip && \
    pip install --no-cache-dir -e . 2>&1 | tee /tmp/build.log

CMD ["python", "-m", "exo.main"]
```

**Problems:**
- ❌ **VERY SLOW** (full Rust toolchain compilation in docker)
- ❌ **Image size 2-3GB+** (Rust toolchain + Python deps)
- ❌ Cross-arch emulation makes it 10x slower on non-native arch
- ❌ Rust compilation can fail on ARM64 due to missing/incompatible crates

### Approach B: Pre-Compiled Wheels (RECOMMENDED)

```dockerfile
# If available: use pre-built wheel for your architecture
FROM python:3.13-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates && \
    rm -rf /var/lib/apt/lists/*

WORKDIR /opt/app

# Download pre-compiled wheel (if available from package maintainer)
RUN pip install --no-cache-dir \
    exo-pyo3-bindings@https://github.com/exo-explore/exo/releases/download/v0.3.0/exo_pyo3_bindings-0.3.0-cp313-cp313-manylinux_2_35_x86_64.whl

# Then install other deps
RUN pip install --no-cache-dir exo

CMD ["python", "-m", "exo.main"]
```

**Advantages:**
- ✅ Fast (no compilation)
- ✅ Small image
- ✅ Reliable

**Disadvantages:**
- ❌ Requires pre-compiled wheels for your architecture
- ❌ Many packages don't provide multi-arch wheels

### Approach C: Skip Complex Dependencies

```dockerfile
FROM python:3.13-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    git ca-certificates && \
    rm -rf /var/lib/apt/lists/*

WORKDIR /opt/app
RUN git clone --depth=1 https://github.com/exo-explore/exo.git .

# Install dependencies EXCEPT problematic ones
RUN pip install --no-cache-dir \
    tinygrad \
    aiofiles \
    transformers \
    pydantic \
    fastapi

# Install app without problematic deps
RUN pip install --no-cache-dir -e . --no-deps

CMD ["python", "-m", "exo.main"]
```

**Advantages:**
- ✅ Works on all architectures
- ✅ Fast builds
- ✅ Simple

**Disadvantages:**
- ❌ Missing functionality (GPU support, etc.)
- ❌ May not work for core features

---

## Dependency Compatibility Matrix

| Package | AMD64 | ARM64 | Notes |
|---------|-------|-------|-------|
| **torch** | ✅ | ⚠️ | Need torch[cu121] for GPU; arm64 slower |
| **transformers** | ✅ | ✅ | Pure Python, always works |
| **tinygrad** | ✅ | ✅ | Pure Python, works fine |
| **mlx** | ✅ | ❌ | Only x86_64 wheels, no ARM support |
| **onnxruntime** | ✅ | ⚠️ | Slow on ARM, prefer CPU version |
| **tensorflow** | ✅ | ⚠️ | Limited ARM support |
| **cryptography** | ✅ | ✅ | Has manylinux wheels for both |
| **numpy** | ✅ | ✅ | Wheels for both architectures |
| **pandas** | ✅ | ✅ | Works well on both |

**Legend:**
- ✅ Fully supported, native wheels available
- ⚠️ Supported but with caveats (slow, limited, or requires compilation)
- ❌ Not supported on this architecture

---

## Python Package Installation Best Practices

### Requirement 1: Use `--no-cache-dir`

```dockerfile
# WRONG - keeps pip cache in layers
RUN pip install package1 package2

# RIGHT - removes cache, reduces image size
RUN pip install --no-cache-dir package1 package2
# Saves ~100MB per layer
```

### Requirement 2: Use `-e .` for Local Packages

```dockerfile
# WRONG - hard to maintain versions
COPY . /app
RUN pip install /app/subpackage1 /app/subpackage2

# RIGHT - uses setup.py/pyproject.toml
RUN pip install --no-cache-dir -e .
# Single source of truth for versions
```

### Requirement 3: Use `--no-deps` to Skip Redundant Installs

```dockerfile
# WRONG - installs dependencies twice
RUN pip install dependency1 dependency2
RUN pip install --no-cache-dir -e .
# dependency1, dependency2 installed twice

# RIGHT - dependencies only from setup.py
RUN pip install --no-cache-dir --upgrade pip && \
    pip install --no-cache-dir dependency1 dependency2 && \
    pip install --no-cache-dir -e . --no-deps
# Cleaner dependency resolution
```

### Requirement 4: Upgrade pip, setuptools, wheel First

```dockerfile
# WRONG - old pip can't handle modern wheels
RUN pip install package

# RIGHT - modern pip handles manylinux wheels better
RUN pip install --no-cache-dir --upgrade pip setuptools wheel && \
    pip install --no-cache-dir package
```

---

## PYTHONPATH and Module Imports

### Problem: `ModuleNotFoundError: No module named 'exo'`

**Common root causes:**

1. **Python `-m` doesn't use PYTHONPATH:**
```dockerfile
# WRONG
WORKDIR /opt/app
CMD ["python", "-m", "exo.main"]
# Python looks in /opt/app/exo/main.py
# But exo is in /opt/app/src/exo/main.py
```

**Fix: Set PYTHONPATH or use proper installation:**
```dockerfile
# OPTION 1: Set PYTHONPATH
WORKDIR /opt/app
ENV PYTHONPATH="/opt/app/src:${PYTHONPATH}"
CMD ["python", "-m", "exo.main"]

# OPTION 2: Use pip install -e (RECOMMENDED)
RUN pip install --no-cache-dir -e .
CMD ["python", "-m", "exo.main"]
```

2. **Package not installed correctly:**
```dockerfile
# WRONG - clones repo but doesn't install
RUN git clone https://github.com/exo/exo.git /opt/exo
WORKDIR /opt/exo
CMD ["python", "-m", "exo.main"]  # FAILS: exo not installed

# RIGHT - install with pip
RUN pip install --no-cache-dir -e /opt/exo
CMD ["python", "-m", "exo.main"]  # WORKS
```

3. **Nested package structure:**
```dockerfile
# WRONG - doesn't work for nested packages
RUN pip install /path/to/repo --no-deps

# RIGHT - ensure setup.py has correct packages list
RUN pip install -e /path/to/repo --no-deps
# setup.py must define:
# packages=find_packages(where='src')
# package_dir={"": "src"}
```

---

## Debugging Dockerfile Issues

### Test Docker Image Locally

```bash
# Build locally first (faster than pushing)
docker build -t myapp:test -f Dockerfile .

# Test image structure
docker run --rm myapp:test ls -la /opt/app

# Test Python imports
docker run --rm myapp:test python -c "import exo; print(exo.__version__)"

# Test module execution
docker run --rm myapp:test python -m exo.main --help

# Check environment variables
docker run --rm myapp:test env | grep PYTHON
```

### Inspect Multi-Arch Manifest

```bash
# Check manifest structure
docker manifest inspect registry.registry.svc.cluster.local:5000/myapp:latest

# Pull specific architecture
docker pull --platform linux/amd64 registry.registry.svc.cluster.local:5000/myapp:latest
docker pull --platform linux/arm64 registry.registry.svc.cluster.local:5000/myapp:latest

# Compare sizes
docker image inspect registry.registry.svc.cluster.local:5000/myapp:latest | jq '.Size'
```

---

## Layer Caching for Faster Builds

BuildKit supports mount types for improved caching:

```dockerfile
# Cache pip downloads
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install --no-cache-dir \
    numpy \
    pandas \
    torch

# Cache apt packages (with locking for concurrent builds)
RUN --mount=type=cache,target=/var/cache/apt,sharing=locked \
    apt-get update && \
    apt-get install -y --no-install-recommends package1 package2

# Results:
# First build: 5-10 minutes
# Second build: 30-60 seconds (cache hit)
```

---

## Dockerfile Linting (Best Practices)

Use `hadolint` to catch common issues:

```bash
# Install hadolint
brew install hadolint  # macOS
apt-get install hadolint  # Ubuntu

# Check Dockerfile
hadolint Dockerfile

# Fix common issues:
# - Use COPY instead of ADD
# - Use && to combine RUN steps
# - Always use --no-cache-dir for pip
# - Use specific base image tags (not latest)
```

---

## References

- **Python Dockerfile Best Practices:** https://docs.docker.com/language/python/build-images/
- **BuildKit Cache Mounts:** https://github.com/moby/buildkit#cache-mounts
- **manylinux Wheels:** https://packaging.python.org/specifications/binary-distribution-format/
- **hadolint:** https://github.com/hadolint/hadolint

