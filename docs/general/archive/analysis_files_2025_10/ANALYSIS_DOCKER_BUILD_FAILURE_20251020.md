---
title: "Docker Build Failure Analysis - embed_server Image Not Found"
summary: Root cause analysis and fix for the docker buildx bake failure where embed_server cannot resolve base image
updated: 2025-10-20
---

## Error Summary

```
ERROR: target embed_server: failed to solve: failed to resolve source metadata for localhost:5000/fluxibri-base:bc04585a: localhost:5000/fluxibri-base:bc04585a: not found
```

## Root Cause

**The Problem**: The `embed_server` target references a **published image tag** in its `BASE_IMAGE` argument:

```hcl
# docker-bake.hcl, line ~285
target "embed_server" {
  args = {
    BASE_IMAGE = "localhost:5000/fluxibri-base:${TAG}"  # ❌ WRONG
  }
  depends_on = ["base"]
}
```

**Why This Fails**:
1. Docker buildx attempts to **build all targets in parallel** (not sequentially)
2. The `base` target builds but output is `type=cacheonly` (not published to registry)
3. `embed_server` tries to reference `localhost:5000/fluxibri-base:bc04585a` in registry
4. Registry doesn't have the image yet (buildx cache-only targets don't publish to registry)
5. Build fails: "not found"

**Comparison - How Other Services Do It Correctly**:

```hcl
# ✅ CORRECT PATTERN (used by context_builder, energy_manager)
target "context_builder" {
  contexts = { base = "target:base" }      # Uses buildx context reference
  args = { BASE_IMAGE = "base" }           # References context name, not registry
}

# ❌ WRONG PATTERN (used by embed_server)
target "embed_server" {
  args = { BASE_IMAGE = "localhost:5000/fluxibri-base:${TAG}" }  # Registry reference
  depends_on = ["base"]
}
```

## The Fix (3-Line Change)

**File**: `docker-bake.hcl`, lines ~285-290

Change the `embed_server` target from:

```hcl
target "embed_server" {
  # ... cache config ...
  dockerfile = "infra/docker/embed_server/Dockerfile"
  context    = "."
  args       = {
    BASE_IMAGE = "localhost:5000/fluxibri-base:${TAG}"  # ❌ Registry reference
  }
  tags       = ["${REGISTRY}/fluxibri-embed_server:${TAG}"]
  depends_on = ["base"]
}
```

To:

```hcl
target "embed_server" {
  # ... cache config ...
  dockerfile = "infra/docker/embed_server/Dockerfile"
  context    = "."
  contexts   = { base = "target:base" }    # ✅ Add context reference
  args       = {
    BASE_IMAGE = "base"                     # ✅ Use context name instead
  }
  tags       = ["${REGISTRY}/fluxibri-embed_server:${TAG}"]
  depends_on = ["base"]
}
```

## Why This Works

1. **`contexts = { base = "target:base" }`** tells buildx: "The `base` identifier refers to the build output of the `base` target"
2. **`ARG BASE_IMAGE=base`** in Dockerfile becomes accessible during build time
3. **`FROM ${BASE_IMAGE}`** in embed_server/Dockerfile resolves to the **in-progress build output** of `base` target
4. No registry lookup needed - works even if base image hasn't been pushed yet
5. Docker buildx handles the dependency chain automatically

## Pattern Consistency

This aligns with how other services correctly reference `base`:

**Correct Pattern** (context reference):
- context_builder
- energy_manager
- worker_common (inherits)

**Must Fix** (registry reference):
- ❌ embed_server

## How to Apply

```bash
# 1. Edit docker-bake.hcl
# 2. Find the "embed_server" target (around line 285)
# 3. Add: contexts = { base = "target:base" }
# 4. Change: BASE_IMAGE = "localhost:5000/fluxibri-base:${TAG}" → BASE_IMAGE = "base"
# 5. Save

# 4. Test the fix
./fluxibri up --quick --build
```

## Expected Behavior After Fix

```
#31 [embed_server internal] load metadata for base
#31 DONE 0.2s

[embed_server 2/4] WORKDIR /app
[embed_server 3/4] COPY --from=build-base /usr/local/bin/embed_server /usr/local/bin/embed_server
[embed_server 4/4] COPY --from=build-base /usr/local/lib/libonnxruntime* /usr/local/lib/
[embed_server] writing image localhost:5000/fluxibri-embed_server:bc04585a
```

Build should proceed without "not found" errors.

## DRY Consistency

This fix also improves DRY compliance by:
- Eliminating registry reference duplication
- Using buildx's built-in context mechanism (same pattern as all other services)
- Reducing coupling to registry URL/TAG (varies per environment)

## Related Files

- `docker-bake.hcl` - Build orchestration
- `infra/docker/embed_server/Dockerfile` - Uses `ARG BASE_IMAGE=base`
- Reference patterns: `context_builder`, `energy_manager` targets (correct usage)

