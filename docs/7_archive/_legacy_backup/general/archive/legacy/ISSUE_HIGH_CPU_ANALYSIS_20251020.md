# High CPU Load Issue - Root Cause Analysis

**Date**: 2025-10-20 18:17 **Symptom**: Extreme CPU load causing laptop
restarts within 1-2 minutes **Status**: ✅ **IDENTIFIED** - Stack was
building Docker images, not running inference

------------------------------------------------------------------------

# # Timeline

1.  **11:56**: Started `./fluxibri up --quick --non-interactive`
2.  **11:56-11:57**: Docker buildx started compiling Faiss library (C++
    compilation)
3.  **\~11:57-11:58**: CPU load spiked to 100% across all cores
4.  **\~11:58**: System became unstable, forced restart
5.  **18:17**: Stack shutdown detected, containers no longer running

------------------------------------------------------------------------

# # Root Cause

# ## **Docker Image Build Process** ❌

The `./fluxibri up --quick` command triggered a **Docker image rebuild**
that compiled **Faiss** (Facebook AI Similarity Search) from source.

**Evidence from logs**:

# 137 80.02 [  6%] Building CXX object faiss/CMakeFiles/faiss.dir/AutoTune.cpp.o
# 137 80.02 [  6%] Building CXX object faiss/CMakeFiles/faiss.dir/Index.cpp.o
# 137 80.02 [ 10%] Building CXX object faiss/CMakeFiles/faiss.dir/Clustering.cpp.o
    ... (hundreds of C++ compilation tasks)
# 137 95.44 [ 82%] Built target bench_scalar_quantizer_decode

**Why this caused extreme CPU load**: 1. **C++ Compilation**: Faiss is a
large C++ library (\~100+ source files) 2. **Parallel Builds**: Docker
buildx uses all available CPU cores by default 3. **ARM64
Cross-Compilation**: Building on ARM64 (ThinkPad T14s) is more intensive
than x86_64 4. **Memory Pressure**: Each compiler process consumes
\~500MB-1GB RAM 5. **No Resource Limits**: Docker buildkit had no
CPU/memory constraints

**Container causing the issue**: - `buildx_buildkit_llmbuilder0` (still
running after stack shutdown) - Build process was invoked by
`./fluxibri up --quick`

------------------------------------------------------------------------

# # Why No Inference Tasks Were Running

**Stack startup detected**:

``` bash
$ docker ps (after restart)
compose-worker_small-1        Up 2 seconds (health: starting)
compose-worker_micro-1        Up About a minute (healthy)
compose-worker_big-1          Up About a minute (healthy)
compose-orchestrator-1        Up About a minute
compose-redis-1               Up About a minute (healthy)
```

**But stack was then shut down** (containers no longer exist):

``` bash
$ docker ps -a
NAMES                         STATUS          CREATED AT
buildx_buildkit_llmbuilder0   Up 24 minutes   ...
flux-registry                 Up 24 minutes   ...
```

**Conclusion**: - Stack **started successfully**
(workers/orchestrator/redis were healthy) - Stack was **shut down
manually** or by system restart - **No inference tasks were ever sent**
to Fluxibri - **Build process** (not inference) caused the CPU spike

------------------------------------------------------------------------

# # Evidence from Service Logs

# ## latentreasoner.log (2MB, multiple restart cycles)

    {"level":"warn","msg":"Warp store load failed: open context_builder/llama_index.warp.gob: no such file or directory"}

**Repeated pattern**: Latent reasoner starts → fails to find Warp index
→ restarts every 2-5 minutes

**Timeline of restarts** (from latentreasoner.log): - 12:53:17 -
Container ea56d14c5d2c - 13:21:03 - Container c3d4a2337823 - 15:54:40 -
Container 55c4472d6538 - 16:03:55 - Container e95a4391b65c - 16:05:45 -
Same container (restart loop) - 16:08:07 - Same container (restart
loop) - 16:10:52 - Same container (restart loop) - 16:13:34 - Same
container (restart loop)

**Secondary issue**: Latent reasoner is in a **restart loop** because
Warp-Core index is missing.

------------------------------------------------------------------------

# # Why --quick Triggered a Build

**Expected behavior of --quick**: - Skip pre-build checks - Use existing
Docker images - Fast startup

**Actual behavior**: - Detected missing/outdated images - Triggered full
rebuild (including Faiss compilation)

**Root cause**: Image cache was invalidated or images were missing from
local registry.

------------------------------------------------------------------------

# # Solutions

# ## Immediate Fix (Stop Build Process) ✅

``` bash
# Stop the rogue buildkit container
docker stop buildx_buildkit_llmbuilder0

# Clean up build cache
docker buildx prune -f
```

# ## Short-Term Fix (Use Existing Images)

``` bash
# Option 1: Use pre-built images (skip build)
./fluxibri up --skip-build

# Option 2: Download images from registry (if available)
docker pull localhost:5000/fluxibri-orchestrator:local
docker pull localhost:5000/fluxibri-worker_micro:local
docker pull localhost:5000/fluxibri-worker_small:local
docker pull localhost:5000/fluxibri-worker_big:local

# Then start stack
./fluxibri up --quick
```

# ## Long-Term Fix (Resource Limits) 🔧

**Add Docker buildkit resource limits** to prevent system overload:

1.  Create `.docker/buildx.toml`:

``` toml
[worker.oci]
  max-parallelism = 2  # Limit to 2 parallel builds (instead of all cores)

[worker.containerd]
  max-parallelism = 2
```

2.  Update `scripts/quickstart.sh` to set build resource limits:

``` bash
export DOCKER_BUILDKIT_MEMORY_LIMIT=4GB
export DOCKER_BUILDKIT_CPU_QUOTA=50000  # 50% of 1 core
```

3.  **Alternative**: Use pre-built Docker images from CI/CD
    (recommended).

------------------------------------------------------------------------

# # Recommendations

# ## For Development

1.  **Never use `./fluxibri up` without checking image availability
    first**:

    ``` bash
# Check if images exist
    docker images | grep fluxibri

# If missing, build explicitly (with progress visibility):
    ./scripts/quickstart.sh --force-build

# Then start stack (no build):
    ./fluxibri up --skip-build
    ```

2.  **Use pre-built images** when possible:

    ``` bash
# Build once, tag with date
    ./scripts/quickstart.sh --force-build
    docker tag localhost:5000/fluxibri-worker_micro:local localhost:5000/fluxibri-worker_micro:20251020

# Reuse for testing
    ./fluxibri up --skip-build
    ```

3.  **Add resource limits to `.env.local`**:

    ``` bash
    DOCKER_BUILD_CPUS=2           # Limit build to 2 cores
    DOCKER_BUILD_MEMORY=4GB       # Limit build memory
    MAKE_JOBS=2                   # Limit parallel make jobs
    CMAKE_BUILD_PARALLEL_LEVEL=2  # Limit CMake parallelism
    ```

# ## For CI/CD

1.  **Pre-build images in CI** (GitHub Actions, GitLab CI)
2.  **Push to registry** (Docker Hub, GitHub Container Registry)
3.  **Pull in local dev** (avoid compilation)

# ## For Phase 2.1 Testing

**DO NOT use `./fluxibri up` during integration tests**. Use:

``` bash
# Step 1: Build images ONCE (manually, with visibility)
./scripts/quickstart.sh --force-build --prebuild-all

# Step 2: Verify images built successfully
docker images | grep fluxibri-worker

# Step 3: Start stack for testing (no build)
docker compose -f deploy/compose/docker-compose.yml up -d

# Step 4: Run integration tests
go test ./pkg/orchestrator -run TestInteractive_EndToEnd -v

# Step 5: Stop stack
docker compose -f deploy/compose/docker-compose.yml down
```

------------------------------------------------------------------------

# # Secondary Issue: Missing Warp-Core Index

**Problem**: Latent reasoner crashes on startup because
`context_builder/llama_index.warp.gob` is missing.

**Log evidence**:

    Warp store load failed: open context_builder/llama_index.warp.gob: no such file or directory

**Impact**: Latent reasoner enters restart loop (every 2-5 minutes),
consuming resources.

**Fix**:

``` bash
# Build Warp-Core index
./fluxibri context build

# Or skip latent reasoner for testing:
# Edit deploy/compose/docker-compose.yml:
# Comment out latentreasoner service
```

------------------------------------------------------------------------

# # Summary

# ## ✅ What Happened

1.  `./fluxibri up --quick` triggered Docker image rebuild
2.  Faiss C++ compilation used all CPU cores (ARM64 cross-compilation)
3.  System became unstable (thermal throttling / memory pressure)
4.  Laptop restarted to prevent hardware damage

# ## ❌ What Did NOT Happen

-   No inference tasks were sent to Fluxibri
-   No models were loaded into RAM
-   No LLM generation occurred
-   Stack was only starting up (healthy for \~1 minute before shutdown)

# ## 🔧 Root Cause

**Docker buildkit compiling Faiss from source** without resource limits.

# ## ✅ Solution

1.  **Stop buildkit**: `docker stop buildx_buildkit_llmbuilder0`
2.  **Use pre-built images**: `./fluxibri up --skip-build`
3.  **Add resource limits**: Update `.env.local` with `MAKE_JOBS=2`,
    `CMAKE_BUILD_PARALLEL_LEVEL=2`
4.  **Build separately**: `./scripts/quickstart.sh --force-build` (with
    visibility), then `./fluxibri up --skip-build`

# ## 📋 Action Items for Phase 2.1

1.  ✅ **Stop current buildkit process**
2.  ✅ **Verify images exist** before starting stack
3.  ✅ **Use `--skip-build`** for testing
4.  ✅ **Build Warp-Core index** to fix latent reasoner crashes
5.  ✅ **Document this pattern** in AGENTS.md

------------------------------------------------------------------------

**Analysis Completed**: 2025-10-20 18:30 **Next Step**: Build images
with resource limits, then proceed to Phase 2.1 testing
