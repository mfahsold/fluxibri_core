# # Problem

When running `./fluxibri up --quick`, the Docker build failed with:

    ERROR: target embed_server: failed to solve: failed to resolve source metadata
    for localhost:5000/fluxibri-base:bc04585a: localhost:5000/fluxibri-base:bc04585a: not found

# # Root Cause

The `embed_server` target in `docker-bake.hcl` was attempting to
reference the base image via a **registry URL** instead of using Docker
buildx's **context reference** mechanism:

``` hcl
# ❌ WRONG - Registry reference (not available in parallel builds)
args = {
  BASE_IMAGE = "localhost:5000/fluxibri-base:${TAG}"
}
```

**Why This Fails**: - Docker buildx builds all targets in **parallel**
(not sequential) - The `base` target produces a `type=cacheonly` output
(not published to registry) - When `embed_server` tries to resolve the
registry URL, the image doesn't exist yet - Build fails with "not found"
error

# # Solution Applied

Changed the `embed_server` target to use the **buildx context reference
pattern** (same as `context_builder` and `energy_manager`):

``` hcl
# ✅ CORRECT - Buildx context reference
contexts = { base = "target:base" }
args     = { BASE_IMAGE = "base" }
```

**What This Does**: - `contexts = { base = "target:base" }` tells
buildx: "The identifier 'base' refers to the `base` target's build
output" - `BASE_IMAGE = "base"` in Dockerfile becomes available as
`$BASE_IMAGE` - Docker buildx resolves the dependency and uses
in-progress build output (no registry lookup) - Works even if the base
image hasn't been pushed to registry

# # Changes Made

**File**: `docker-bake.hcl` (lines 288-290)

``` diff
  target "embed_server" {
# ... cache config ...
    dockerfile = "infra/docker/embed_server/Dockerfile"
    context    = "."
+   contexts   = { base = "target:base" }
    args       = {
# Use base image with pre-installed ONNX Runtime (DRY consolidation)
-     BASE_IMAGE = "localhost:5000/fluxibri-base:${TAG}"
+     BASE_IMAGE = "base"
    }
    tags       = ["${REGISTRY}/fluxibri-embed_server:${TAG}"]
    depends_on = ["base"]
  }
```

# # Verification

To test the fix:

``` bash
# Build the stack images
./fluxibri up --quick --build

# You should see:
# [embed_server] writing image localhost:5000/fluxibri-embed_server:bc04585a
# SUCCESS: All images built
```

# # Pattern Consistency

This fix aligns with how other services correctly reference the base
image:

  -----------------------------------------------------------------------------
  Service             Pattern                                 Status
  ------------------- --------------------------------------- -----------------
  context_builder     `contexts = { base = "target:base" }`   ✅ Correct

  energy_manager      `contexts = { base = "target:base" }`   ✅ Correct

  worker_common       inherits from base                      ✅ Correct

  embed_server        (NOW)                                   ✅ Fixed
                      `contexts = { base = "target:base" }`   
  -----------------------------------------------------------------------------

# # Benefits

1.  **Eliminates registry lookup race condition** - Uses buildx's
    dependency resolution instead
2.  **Improves DRY compliance** - Single context reference pattern
    across all services
3.  **Reduces environment coupling** - No hardcoded registry URL
    (REGISTRY and TAG are computed)
4.  **Enables parallel builds** - All targets can build concurrently
    without registry dependencies

# # Git History

-   Commit: Documents the fix with full explanation
-   Previous work: DRY build framework refactor (commits d726beb8
    through af5b592a)

# # Related Documentation

-   See `ANALYSIS_DOCKER_BUILD_FAILURE_20251020.md` for detailed
    technical analysis
-   Reference patterns: `context_builder`, `energy_manager` targets in
    `docker-bake.hcl`
-   Dockerfile: `infra/docker/embed_server/Dockerfile` (uses
    `ARG BASE_IMAGE=base`)
