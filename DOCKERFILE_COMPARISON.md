# Exo Dockerfile Comparison (SOTA 2026)

**Recommended:** Use `Dockerfile.exo-cached` for all builds.

## Quick Reference

| Dockerfile | Purpose | Build Time | Cache | Status |
|-----------|---------|------------|-------|--------|
| **Dockerfile.exo-cached** | Production (SOTA) | 7s ARM64, 60s AMD64 (cached) | ✅ BuildKit mounts | ✅ **USE THIS** |
| Dockerfile.exo-multiarch | Legacy | 10+ min | ❌ No cache | ⚠️ Superseded |
| Dockerfile.exo-gpu | GPU-specific | N/A | ❌ | 🗑️ Archived |

## Why Dockerfile.exo-cached?

### ✅ BuildKit Cache Mounts
```dockerfile
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install torch transformers accelerate peft
```
- **Benefit:** 900MB torch + 3GB CUDA libs cached between builds
- **Result:** 10+ min → <60s rebuild time

### ✅ Layer Splitting
```dockerfile
# Layer 4: Heavy dependencies (torch, CUDA) - cache these!
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install torch transformers accelerate peft

# Layer 5: Lighter dependencies (separate for faster rebuilds)
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install tinygrad huggingface-hub aiohttp fastapi uvicorn pydantic
```
- **Benefit:** Change in light deps doesn't invalidate torch layer
- **Result:** Incremental builds are fast (only changed layers rebuild)

### ✅ No `--no-cache-dir` Flag
- **Old:** `pip install --no-cache-dir ...` (forces fresh downloads every time)
- **New:** `pip install ...` (uses cache) + BuildKit mount (persistent across builds)
- **Result:** 95%+ cache hit rate on rebuilds

## Build Commands

### Production Build (Cached)
```bash
docker buildx build \
  --builder secure-multiarch \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/exo:cached \
  -t 192.168.1.12:5000/exo:latest \
  -f Dockerfile.exo-cached \
  --push \
  .
```

### Quick Helper Script
```bash
bash scripts/build-exo-cached-reference.sh
```

## Build Time Comparison

### Cold Build (No Cache)
- **Dockerfile.exo-multiarch:** 10-12 minutes
- **Dockerfile.exo-cached:** 8-10 minutes (similar, cache not helping yet)

### Rebuild (With Cache)
- **Dockerfile.exo-multiarch:** 10-12 minutes (NO CACHE - full rebuild every time!)
- **Dockerfile.exo-cached:** 
  - ARM64: 7 seconds (tiny deps only, no torch needed)
  - AMD64: 30-60 seconds (cache hits on torch/CUDA, only new deps downloaded)

### Cache Effectiveness
```
ARM64:  95%+ cache hit rate (minimal deps)
AMD64:  90%+ cache hit rate (torch + CUDA cached)
```

## What Gets Cached?

### Large Packages (AMD64)
- `torch`: 899.8 MB
- `nvidia_cublas_cu12`: 594.3 MB
- `nvidia_cudnn_cu12`: 706.8 MB
- `nvidia_cusparse_cu12`: 288.2 MB
- `nvidia_cusparselt_cu12`: 287.2 MB
- `nvidia_nccl_cu12`: 322.3 MB
- `triton`: 170.4 MB
- **Total:** ~3-4 GB cached

### Small Packages (ARM64 + AMD64)
- `transformers`, `huggingface-hub`, `fastapi`, `uvicorn`, etc.
- Fast to download even without cache

## Migration Guide

### If you're currently using Dockerfile.exo-multiarch:

1. **Stop existing builds:**
   ```bash
   pkill -9 -f "docker buildx build.*exo-multiarch"
   ```

2. **Switch to cached Dockerfile:**
   ```bash
   docker buildx build \
     --builder secure-multiarch \
     --platform linux/amd64,linux/arm64 \
     -t 192.168.1.12:5000/exo:cached \
     -f Dockerfile.exo-cached \
     --push \
     .
   ```

3. **Update deployment scripts:**
   - Already done: `scripts/post-build-deploy-multiarch-exo.sh` uses `cached` tag
   - Already done: `deploy/k3s/exo/exo.yaml` pulls `exo:latest` (same as `cached`)

4. **First build:** ~10 min (normal, establishing cache)
5. **Subsequent builds:** <60s (cache kicks in)

## Troubleshooting

### Cache not working?
```bash
# Check cache size
docker buildx du --verbose

# Inspect builder config
docker buildx inspect secure-multiarch
```

### Want to clear cache?
```bash
docker buildx prune --builder secure-multiarch --all
```

### Check build progress
```bash
LOG=$(ls -t /tmp/exo-build-cached-*.log | head -1)
tail -f "$LOG"
```

## Performance Baseline (January 2026)

**Cluster:** 7 nodes (4 ARM64, 3 AMD64)

**Build Times Observed:**
- ARM64 (RPi5, Jetson): **7 seconds** cached rebuild
- AMD64 (x86_64): **45-60 seconds** cached rebuild (torch download)

**Cache Storage:**
- Location: BuildKit builder container (`/root/.cache/pip`)
- Size: ~4 GB per architecture
- Persistence: Until `docker buildx prune` or builder restart

---

**Last Updated:** 2026-01-06  
**Status:** Production-ready, all deployment scripts updated  
**Recommendation:** Use `Dockerfile.exo-cached` for all new builds
