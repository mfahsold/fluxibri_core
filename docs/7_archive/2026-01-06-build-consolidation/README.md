---
title: "Build Documentation Consolidation (2026-01-06)"
summary: "Archive note: superseded by Docker_BuildKit_Multi_Arch_Registry_Guide.md"
updated: 2026-01-06
---

# Build Documentation Consolidation

**Date:** 2026-01-06  
**Status:** ✅ CONSOLIDATED

## What Changed

This archive contains superseded build documentation from previous iterations. The multi-arch build process has been consolidated into two canonical documents:

### New Canonical Documentation

1. **[Docker BuildKit Multi-Architecture Registry Guide](../../2_how-to/build/Docker_BuildKit_Multi_Arch_Registry_Guide.md)**
   - Complete setup of BuildKit with TOML registry configuration
   - SOTA 2026 approach using docker-container driver
   - TLS certificate handling for self-signed registries
   - Real-world Exo example
   - Troubleshooting guide

2. **[Dockerfile Strategies for Multi-Architecture Builds](../../3_reference/Dockerfile_Strategies_Multi_Arch.md)**
   - Comparison of build strategies (Debian, Alpine, multi-stage)
   - Dependency compatibility matrix
   - Python packaging best practices
   - Debugging Docker images
   - Layer caching optimization

### Archived Documents

| File | Reason for Archival |
|------|---------------------|
| `MULTIARCH_ROLLOUT_STATUS.md` | Status doc from Phase 3; incorporated into AGENTS.md |
| `MULTIARCH_BUILD_STRATEGY.md` | Superseded by BuildKit guide |
| `MULTIARCH_DEPLOYMENT_CHECKLIST.md` | Obsolete; deployment covered in main guide |
| `DOCKERFILE_COMPARISON.md` | Content merged into Dockerfile_Strategies_Multi_Arch.md |
| `DRY_REFACTORING_SUMMARY_2026-01-06.md` | Status snapshot; consolidated into AGENTS.md |
| `DISTRIBUTED_BUILD_QUICKSTART.md` | SSH builder approach deprecated; replaced by local docker-container |

## Key Learnings (Jan 2026)

### What Worked ✅
- BuildKit TOML registry configuration for TLS
- docker-container driver (isolated BuildKit instance)
- Multi-stage builds for size optimization
- Layer caching with `--mount=type=cache`

### What Failed ❌
- SSH-based distributed builders (TLS issues on remote nodes)
- Hardcoded insecure-registries flags (security risk)
- Rust compilation in Docker for multi-arch (too slow)
- Alpine Linux for complex dependencies (wheel compatibility)

### Current Status (Jan 6, 2026)
- **Local buildx builder:** ✅ Working with TLS
- **Multi-arch image builds:** ✅ Successful (AMD64+ARM64)
- **Registry push:** ✅ Successful via TLS-configured BuildKit
- **Exo deployment:** ⏳ Blocked on exo-pyo3-bindings (Rust requirement)

## Migration Path

If you were using old approaches:

**From SSH Distributed Builders:**
```bash
# OLD (broken)
docker buildx create --builder distributed --driver ssh user@host
docker buildx build --builder distributed --push ...  # ❌ TLS fails

# NEW (working)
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
  --push ...  # ✅ TLS works
```

**From Alpine Base Images:**
```bash
# OLD (failed with wheel mismatches)
FROM alpine:latest
RUN pip install mlx transformers torch

# NEW (working)
FROM python:3.13-slim
RUN pip install --no-cache-dir mlx transformers torch
```

**From Direct Rust Compilation:**
```bash
# OLD (slow, 15+ minutes)
FROM python:3.13-slim
RUN curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh
RUN pip install -e /opt/exo

# NEW (skip problematic deps)
FROM python:3.13-slim
RUN pip install --no-cache-dir -e /opt/exo --no-deps
# + selective pip install for other deps
```

## References to Archived Content

If you need to review previous approaches, they're stored in:
```
docs/7_archive/2026-01-06-build-consolidation/
├── MULTIARCH_ROLLOUT_STATUS.md
├── MULTIARCH_BUILD_STRATEGY.md
├── MULTIARCH_DEPLOYMENT_CHECKLIST.md
├── DOCKERFILE_COMPARISON.md
├── DRY_REFACTORING_SUMMARY_2026-01-06.md
└── DISTRIBUTED_BUILD_QUICKSTART.md
```

## Going Forward

**All multi-arch build work should reference:**
1. [Docker_BuildKit_Multi_Arch_Registry_Guide.md](../../2_how-to/build/Docker_BuildKit_Multi_Arch_Registry_Guide.md) for setup & troubleshooting
2. [Dockerfile_Strategies_Multi_Arch.md](../../3_reference/Dockerfile_Strategies_Multi_Arch.md) for dependency & strategy choices
3. [AGENTS.md](../../AGENTS.md) for current cluster state & Exo status

---

**Consolidation completed:** 2026-01-06  
**Archived by:** Fluxibri Development Team
