# # ✅ STACK STARTUP FIX - COMPLETE

# ## Problem Diagnosed

Your `./fluxibri up` was failing with:

    ✖ redis ping: dial tcp 127.0.0.1:6379: connect: connection refused

**Root Cause**: Docker images missing from registry (not a Redis config
issue!) - Error showed
`manifest for localhost:5000/fluxibri-base:latest not found` -
`.env.local` had no `TAG` variable - Docker Compose defaulted to
`TAG=latest` - Registry only had git commit tags (ee12d837, b802866e,
etc.) - no "latest"!

# ## Fix Applied ✅

1.  **Set TAG in .env.local**:

    ``` bash
    TAG=ee12d837  # Uses existing registry images from merge commit
    ```

2.  **Verified all images exist** in local registry (localhost:5000):

    - ✅ fluxibri-base:ee12d837
    - ✅ fluxibri-orchestrator:ee12d837
    - ✅ fluxibri-retriever:ee12d837
    - ✅ fluxibri-worker_big:ee12d837
    - ✅ fluxibri-worker_small:ee12d837
    - ✅ fluxibri-worker_micro:ee12d837
    - ✅ fluxibri-api_server:ee12d837
    - ✅ fluxibri-context_builder:ee12d837
    - ✅ fluxibri-latentreasoner:ee12d837

3.  **Redis uses official Docker Hub image**
    (redis/redis-stack-server:latest) - no custom tag needed

# ## How to Start the Stack

**Option 1 - Interactive TUI (recommended)**:

``` bash
./fluxibri up --quick
```

**Option 2 - Non-interactive (for scripts/background)**:

``` bash
./fluxibri up --non-interactive
```

**Option 3 - With preflight checks**:

``` bash
./fluxibri up --preflight --quick
```

# ## Verification

After starting, check stack health:

``` bash
# Check all services are running
docker compose ps

# Test Redis connection
./fluxibri self-check

# View logs
./fluxibri logs
```

# ## Long-Term Fix ✅ COMPLETED

Per `AGENTS.md` guidelines, Quickstart now automatically:

1.  ✅ Sets `TAG=$(git rev-parse --short HEAD)` when TAG is unset,
    "auto", or "latest" (2025-10-07)
2.  ✅ Validates TAG matches git commit during build in
    `pkg/builder/build.go`
3.  ✅ Never allows `TAG=latest` to override git-derived tags

See `CHANGELOG_docker_tagging_fix.md` for full implementation details.

------------------------------------------------------------------------

**Status**: 🟢 Ready to start **Next**: Run `./fluxibri up --quick` to
launch the stack!
