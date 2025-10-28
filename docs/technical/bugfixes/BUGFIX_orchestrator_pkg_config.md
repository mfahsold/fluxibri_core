# Bugfix: Orchestrator pkg-config & Stale Image Cache Issue

**Date:** 2025-10-09 **Status:** ✅ RESOLVED **Severity:** Critical
(prevented orchestrator from starting)

# # Problem

The `orchestrator` service failed to start with the error:

    WriteLlamaEnv failed: exec: "pkg-config": executable file not found in $PATH

Despite multiple rebuilds, the error persisted because: 1. Missing
`pkg-config` in the Docker runtime image 2. Missing `ldconfig` call
after copying shared libraries 3. Docker build cache prevented new
Dockerfile changes from being applied 4. Docker Compose aggressively
cached image SHA256s, using stale images even after rebuilds

# # Root Cause Analysis

# ## 1. Missing Runtime Dependencies

The `infra/docker/orchestrator/Dockerfile` used a multi-stage build: -
**Build stage (`golang:1.25`)**: Had `pkg-config` for compilation -
**Runtime stage (`python:3.13-slim`)**: Missing `pkg-config` for runtime
environment checks - **Missing `ldconfig`**: Dynamic linker cache wasn't
updated after copying shared libraries from the build stage

# ## 2. Build Cache Issues

Even with `--force-build`, Docker BuildKit cached layers and didn't
rebuild changed Dockerfiles.

# ## 3. Image Registry Sync Issues

The local registry (`localhost:5000`) kept serving old images even after
new builds because: - `tagImagesAsLatest()` pulled/tagged/pushed, but
Docker Compose didn't pull fresh images - Docker Compose cached image
SHA256s and didn't respect `pull_policy` correctly

# # Solution

# ## 1. Fixed Dockerfile (`infra/docker/orchestrator/Dockerfile`)

Added `pkg-config` to runtime stage and `ldconfig` to update dynamic
linker cache:

``` dockerfile
# ---------- runtime stage ----------------------------------------------
FROM python:3.13-slim
RUN apt-get update && apt-get install -y pkg-config && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /usr/local /usr/local
COPY --from=build /usr/lib/libfaiss* /usr/lib/
COPY --from=build /usr/lib/*/libfaiss* /usr/lib/
COPY --from=build /usr/include/faiss /usr/include/faiss
COPY --from=build /app /app
COPY --from=gobuild /usr/local/bin/orchestrator /usr/local/bin/orchestrator
# Update dynamic linker cache so the binary can find shared libraries
RUN ldconfig
ENV PYTHONUNBUFFERED=1  \
    REDIS_URL=redis://redis:6379/0

ENTRYPOINT ["/usr/local/bin/orchestrator"]
```

# ## 2. Added `pull_policy: always` to docker-compose.yml

Added to ALL Fluxibri service definitions in
`deploy/compose/docker-compose.yml`:

``` yaml
services:
  orchestrator:
    profiles: ["controller", "single"]
    image: ${REGISTRY}/fluxibri-orchestrator:${TAG}
    pull_policy: always  # Always pull fresh images to avoid stale cached SHA256s
    build:
      context: ../..
      dockerfile: infra/docker/go/orchestrator.Dockerfile
```

Applied to: `orchestrator`, `api_server`, `retriever`, `worker_small`,
`worker_micro`, `worker_big`, `worker_pico`, `llama_server`,
`embed_server`, `latentreasoner`, `context_builder`, `energy_manager`.

# ## 3. Enhanced Build Workflow (`cmd/fluxibri/install_stack.go`)

Added explicit `docker compose pull` after tagging images:

``` go
if shouldRestart {
    // ... existing down command ...

    // CRITICAL: Pull fresh :latest images from registry after tagging
    // Docker Compose aggressively caches image SHA256s, so we must
    // explicitly pull to get the newly tagged images.
    if verbose {
        logger.Println("[up] Pulling fresh :latest images from registry…")
    }
    pullCmd := execCommand("docker", "compose", "-f", "deploy/compose/docker-compose.yml", "pull", "--ignore-pull-failures")
    pullCmd.Stdout = io.Discard
    pullCmd.Stderr = logger.Stderr()
    if err := pullCmd.Run(); err != nil {
        logger.Printf("[up] Warning: Some images failed to pull: %v\n", err)
        // Continue anyway - we'll use what's available
    }
}
```

# # Verification

# ## Before Fix

``` bash
docker logs orchestrator 2>&1 | grep pkg-config
# Output: WriteLlamaEnv failed: exec: "pkg-config": executable file not found in $PATH
```

# ## After Fix

``` bash
docker logs orchestrator 2>&1 | grep pkg-config
# Output: (no pkg-config errors)

docker logs orchestrator 2>&1 | tail -5
# Output: gRPC server listening on [::]:9000
```

✅ The `pkg-config` error is **completely resolved**.

# # Lessons Learned

1.  **Multi-stage Docker builds**: Always ensure runtime dependencies
    are present in the final stage, not just the build stage.
2.  **Dynamic linking**: Always run `ldconfig` after copying shared
    libraries to update the dynamic linker cache.
3.  **Build cache**: Use `--no-cache` for critical Dockerfile changes to
    ensure they're applied.
4.  **Docker Compose caching**: `pull_policy: always` alone isn't
    enough; must explicitly run `docker compose pull` after pushing new
    images.
5.  **Local registry workflow**: Ensure images are actually pushed to
    the registry and pulled by Compose, not just tagged locally.

# # Impact

-   **Before**: Orchestrator failed to start, blocking the entire
    Fluxibri stack
-   **After**: Orchestrator starts successfully, stack is operational
-   **Robustness**: Build-to-deploy pipeline now handles image updates
    correctly

# # Files Changed

-   `infra/docker/orchestrator/Dockerfile` - Added pkg-config + ldconfig
-   `deploy/compose/docker-compose.yml` - Added pull_policy: always to
    all services
-   `cmd/fluxibri/install_stack.go` - Added explicit docker compose pull
    step

# # Related Issues

This fix also prevents similar issues in other services (`worker_small`,
`worker_micro`, etc.) that use the same build pattern.

# # Next Steps

1.  ✅ pkg-config issue resolved
2.  🔄 Address Redis connection issue (separate problem)
3.  📝 Update AGENTS.md with build best practices
4.  🔄 Consider adding health checks to all services
