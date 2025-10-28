# Changelog: Docker Image Tagging & Registry Push Robustness

**Date**: 2025-10-07 **Type**: Bugfix + Robustness Improvement
**Component**: Build System (`pkg/builder/build.go`, `.env`, quickstart)

# # Problem

Docker builds completed successfully but images were **not available**
for `docker-compose` or `./fluxibri up`:

1.  **Root Cause**: `.env` had `TAG=latest` hardcoded, overriding
    git-hash derivation
2.  **Symptom**: Images pushed to registry with `:latest` tag only, not
    with commit hash
3.  **Impact**: `docker images` showed old images, `tagImagesAsLatest()`
    failed silently
4.  **Silent Failure**: No validation that images reached registry with
    correct tags

# # Solution

# ## 1. Fixed TAG Derivation Logic (`pkg/builder/build.go`)

**Before**:

``` go
if strings.TrimSpace(viper.GetString("TAG")) == "" {
    envBase = append(envBase, fmt.Sprintf("TAG=%s", gitShort()))
}
```

**Problem**: If `TAG=latest` in `.env`, git-hash was never used.

**After**:

``` go
tagValue := strings.TrimSpace(viper.GetString("TAG"))
if tagValue == "" || tagValue == "auto" || tagValue == "latest" {
    tagValue = gitShort()
    if verbose {
        fmt.Fprintf(Stdout, "ℹ️  Using git-hash tag: %s\n", tagValue)
    }
}
envBase = append(envBase, fmt.Sprintf("TAG=%s", tagValue))
```

**Improvement**: Treats "auto" and "latest" as "derive from git", only
respects explicit tags.

# ## 2. Updated .env Default (`/.env`)

**Before**:

``` bash
TAG=latest  # Hardcoded, caused the bug
```

**After**:

``` bash
# TAG=auto   # Commented out, derives from git automatically
```

**Rationale**: Dev builds should **always** be versioned with commit
hash for reproducibility.

# ## 3. Added Post-Build Validation (`pkg/builder/build.go`)

New `validateRegistryImages(tag, verbose)` function: - Queries registry
HTTP API (`/v2/<service>/tags/list`) - Verifies core services
(worker_big, worker_small, orchestrator) have correct tag -
**Non-fatal** but warns if images missing (BuildKit cache vs registry
mismatch) - Provides clear error messages for debugging

**Example output**:

    ℹ️  Using git-hash tag: 2f96fc96
    [... build output ...]
    ✅ Registry validation passed - all images tagged correctly

Or on failure:

    ⚠️  Build succeeded but image validation failed: images not in registry: fluxibri-worker_big:2f96fc96
        Images may be in BuildKit cache but not in registry.
        This is non-fatal but may cause issues with docker-compose.

# # Testing

# ## Before Fix

``` bash
$ grep TAG= .env
TAG=latest

$ ./scripts/quickstart.sh --build-only
[build succeeds]

$ curl -s http://localhost:5000/v2/fluxibri-worker_big/tags/list | jq '.tags'
["latest", "fe4905de", "fd68cee4"]  # Missing current commit 2f96fc96!

$ docker images | grep worker_big
localhost:5000/fluxibri-worker_big   latest   7a79f2f49f08   3 hours ago   224MB
# ^^^ Old image! New build didn't update :latest
```

# ## After Fix

``` bash
$ grep TAG= .env
# TAG=auto

$ ./scripts/quickstart.sh --build-only
ℹ️  Using git-hash tag: 2f96fc96
[... build ...]
✅ Registry validation passed - all images tagged correctly

$ curl -s http://localhost:5000/v2/fluxibri-worker_big/tags/list | jq '.tags'
["latest", "2f96fc96", "fe4905de"]  # ✅ Current commit present!

$ docker pull localhost:5000/fluxibri-worker_big:2f96fc96
2f96fc96: Pulling from fluxibri-worker_big
[...]
Status: Downloaded newer image for localhost:5000/fluxibri-worker_big:2f96fc96
```

# # Impact

-   ✅ **Dev builds now properly versioned** with git commit hash
-   ✅ **Silent failures caught** with post-build validation
-   ✅ **Clear error messages** when registry push fails
-   ✅ **Reproducible builds** - can always trace image → commit
-   ✅ **Backward compatible** - explicit TAG overrides still work

# # Follow-Up Work

-   [ ] Add `make validate-images` target for manual checks
-   [ ] Extend validation to all services (not just core 3)
-   [ ] Add pre-build registry health check (fail-fast if registry down)
-   [ ] Document TAG override for production releases in AGENTS.md

# # Related Issues

This fix resolves the "Docker build succeeds but images not found" issue
during Vulkan/OpenCL Docker build iterations (7 failed attempts before
discovering root cause).

# # Migration Guide

**For local development** (recommended):

``` bash
# .env or .env.local
# TAG=auto  # Or just remove the TAG line entirely
```

**For production releases**:

``` bash
# Explicit tag for release
TAG=v1.2.3
```

**For CI/CD**:

``` bash
# Let CI set TAG from branch/PR
export TAG=${GITHUB_SHA:0:8}
```
