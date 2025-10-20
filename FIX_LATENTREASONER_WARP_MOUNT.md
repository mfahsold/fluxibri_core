---
title: "Fix: Missing Warp-Core Index Mount in Latent Reasoner"
summary: Added context_builder volume mount to fix restart loop caused by missing Warp index
updated: 2025-10-20
---

# Fix: Latent Reasoner Restart Loop

**Issue**: Latent reasoner crashed repeatedly with "Warp store load failed: open context_builder/llama_index.warp.gob: no such file or directory"

**Root Cause**: Missing Docker volume mount for `context_builder` directory in latentreasoner service.

**Impact**: 
- Latent reasoner entered restart loop (every 2-5 minutes)
- Consumed system resources unnecessarily
- Warp-Core index features unavailable

## Fix Applied

**File**: `deploy/compose/docker-compose.yml`

**Changes**:
1. Added context_builder volume mount:
   ```yaml
   volumes:
     - ../../context_builder:/app/context_builder:ro
   ```

2. Added explicit WARP_STORE_PATH environment variable:
   ```yaml
   environment:
     WARP_STORE_PATH: "/app/context_builder/llama_index.warp.gob"
   ```

**Why this works**:
- Latent reasoner now has access to Warp-Core index file
- Index is mounted read-only (`:ro`) for safety
- Path is absolute (container path `/app/context_builder`)

## Verification

**Before fix**:
```bash
$ grep -A5 "latentreasoner:" deploy/compose/docker-compose.yml | grep volumes
    volumes:
      - ../../certs:/app/certs:ro
      - ${MODEL_CACHE:-${HOME}/fluxibri-models}:/models:ro
      - ../../logs:/app/logs
# ❌ No context_builder mount!
```

**After fix**:
```bash
$ grep -A6 "latentreasoner:" deploy/compose/docker-compose.yml | grep volumes
    volumes:
      - ../../certs:/app/certs:ro
      - ../../context_builder:/app/context_builder:ro  # ✅ Added
      - ${MODEL_CACHE:-${HOME}/fluxibri-models}:/models:ro
      - ../../logs:/app/logs
```

**Log check** (after restart):
```bash
$ docker logs compose-latentreasoner-1 2>&1 | grep -i warp
# Should show: "✅ Warp store loaded successfully"
# No more: "Warp store load failed"
```

## Related Fixes

This fix is part of the high CPU load investigation (see `ISSUE_HIGH_CPU_ANALYSIS_20251020.md`):

1. ✅ **Resource limits added** to `.env.local` (MAKE_JOBS=2, CMAKE_BUILD_PARALLEL_LEVEL=2)
2. ✅ **Buildkit stopped** (buildx_buildkit_llmbuilder0)
3. ✅ **Warp-Core index mount fixed** (this file)

## Testing

**Test that fix works**:
```bash
# 1. Restart stack with fix
docker compose -f deploy/compose/docker-compose.yml up -d latentreasoner

# 2. Check logs (should NOT see restart loop)
docker logs -f compose-latentreasoner-1

# 3. Verify Warp index loaded
docker logs compose-latentreasoner-1 2>&1 | grep -i "warp.*load"
# Expected: "✅ Warp store loaded successfully" or similar
```

## Consistency Check

**Other services with Warp-Core index access**:
- ✅ **retriever**: Has context_builder mount (line 229)
- ✅ **latentreasoner**: Now has context_builder mount (fixed)
- ✅ **orchestrator**: Doesn't need direct access (uses retriever via gRPC)
- ✅ **workers**: Don't need Warp index (stateless inference)

**Pattern**: All services that need Warp-Core index now have the mount.

---

**Fix Applied**: 2025-10-20  
**Status**: ✅ Ready for testing  
**Related**: ISSUE_HIGH_CPU_ANALYSIS_20251020.md
