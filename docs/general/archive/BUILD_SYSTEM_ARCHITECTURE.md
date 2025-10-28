# # Complete Architecture Diagram

    ┌─────────────────────────────────────────────────────────────────────────────┐
    │ USER ENTRY POINT                                                             │
    │ ./scripts/bootstrap/quickstart.sh --build-only                              │
    └─────────────────────────────────────────────────────────────────────────────┘
                                        │
                                        ▼
    ┌─────────────────────────────────────────────────────────────────────────────┐
    │ QUICKSTART ORCHESTRATOR                                                      │
    │ scripts/bootstrap/quickstart.sh                                             │
    │                                                                              │
    │ build_sources = [                                                           │
    │   scripts/quickstart/build.sh          ← Main build script                  │
    │   scripts/lib/build_helpers.sh         ← Framework (DRY source)             │
    │   scripts/quickstart/common.sh         ← Utilities                          │
    │   cmd/, pkg/, go.mod, go.sum, ...      ← Build inputs                       │
    │ ]                                                                            │
    │                                                                              │
    │ Change Detection Logic:                                                      │
    │   1. Check timestamps of all files in build_sources                        │
    │   2. If any file newer than .qs_build_stamp: rebuild needed                │
    │   3. If framework (build_helpers.sh) changed: build.sh rebinds it          │
    └─────────────────────────────────────────────────────────────────────────────┘
                                        │
                                        ▼ (rebuild triggered)
    ┌─────────────────────────────────────────────────────────────────────────────┐
    │ BUILD PHASE                                                                  │
    │ scripts/quickstart/build.sh                                                 │
    │                                                                              │
    │ #!/usr/bin/env bash                                                         │
    │ source "$(dirname)/common.sh"                                              │
    │ source "$(dirname)/viper_bridge.sh"                                        │
    │ source "$(dirname)/../lib/build_helpers.sh"  ← Import framework             │
    │                                                                              │
    │ # Now all framework functions available:                                   │
    │ # - build_log_*()                                                          │
    │ # - check_docker_health()                                                  │
    │ # - build_retry()                                                          │
    │ # - etc.                                                                   │
    │                                                                              │
    │ # Build stack images using framework:                                      │
    │ build_retry "$build_command" \                                             │
    │   --max-attempts 2 \                                                       │
    │   --initial-delay 5 \                                                      │
    │   --backoff-multiplier 2 \                                                 │
    │   --pre-check true \                                                       │
    │   --auto-recover true || return 1                                          │
    └─────────────────────────────────────────────────────────────────────────────┘
                                        │
                                        ▼ (uses framework for all operations)
    ┌─────────────────────────────────────────────────────────────────────────────┐
    │ BUILD HELPERS FRAMEWORK (SINGLE SOURCE OF TRUTH)                            │
    │ scripts/lib/build_helpers.sh                                                │
    │                                                                              │
    │ ┌───────────────────────────────────────────────────────────────────────┐   │
    │ │ LOGGING FUNCTIONS (5)                                                 │   │
    │ │ - build_log_info()     # ℹ️  info messages                           │   │
    │ │ - build_log_success()  # ✅ success messages                         │   │
    │ │ - build_log_warn()     # ⚠️  warning messages                        │   │
    │ │ - build_log_error()    # ❌ error messages                           │   │
    │ │ - build_log_debug()    # 🐛 debug messages (BUILD_DEBUG=1)          │   │
    │ └───────────────────────────────────────────────────────────────────────┘   │
    │                                                                              │
    │ ┌───────────────────────────────────────────────────────────────────────┐   │
    │ │ HEALTH CHECK FUNCTIONS (5)                                            │   │
    │ │ - check_docker_daemon()       # Is Docker running?                  │   │
    │ │ - check_buildx_builder()      # Is BuildX configured?              │   │
    │ │ - check_registry_health()     # Is registry reachable?             │   │
    │ │ - check_buildx_cache_health() # Is build cache accessible?         │   │
    │ │ - check_docker_health()       # Run all 4, return 0 if all pass    │   │
    │ └───────────────────────────────────────────────────────────────────────┘   │
    │                                                                              │
    │ ┌───────────────────────────────────────────────────────────────────────┐   │
    │ │ RECOVERY FUNCTIONS (4)                                                │   │
    │ │ - clean_buildx_cache()         # Prune all BuildX cache            │   │
    │ │ - clean_docker_system()        # Prune all unused Docker resources │   │
    │ │ - wait_for_registry_ready()    # Poll registry up to 30 attempts   │   │
    │ │ - print_recovery_instructions()# Print 6 manual recovery steps     │   │
    │ └───────────────────────────────────────────────────────────────────────┘   │
    │                                                                              │
    │ ┌───────────────────────────────────────────────────────────────────────┐   │
    │ │ MAIN RETRY ORCHESTRATOR (1)                                           │   │
    │ │                                                                       │   │
    │ │ build_retry() with features:                                         │   │
    │ │ • Pre-flight health checks (optional, default: enabled)             │   │
    │ │ • Execute build command                                             │   │
    │ │ • On failure: Apply automatic recovery (optional, default: enabled) │   │
    │ │ • Exponential backoff: 5s → 10s → 20s ... (configurable)           │   │
    │ │ • Configurable max attempts (default: 2)                           │   │
    │ │ • Clear error messages and recovery instructions on final failure   │   │
    │ └───────────────────────────────────────────────────────────────────────┘   │
    │                                                                              │
    │ All functions exported for use in scripts:                                  │
    │   export -f build_log_info build_log_success ... (all 17 functions)        │
    └─────────────────────────────────────────────────────────────────────────────┘
                                        │
                                        ▼ (framework runs build with retry/recovery)
    ┌─────────────────────────────────────────────────────────────────────────────┐
    │ BUILD EXECUTION FLOW                                                         │
    │                                                                              │
    │ Attempt 1:                                                                  │
    │ ├─ Pre-check: check_docker_health() ← All 4 checks pass?                  │
    │ ├─ Execute: docker buildx bake ...                                        │
    │ ├─ Success? → Done, return 0                                             │
    │ └─ Failure? → Attempt 2                                                  │
    │                                                                              │
    │ Attempt 2 (if auto-recover enabled):                                       │
    │ ├─ Recovery: clean_buildx_cache()                                         │
    │ ├─ Wait: wait_for_registry_ready() (5s timeout per attempt)              │
    │ ├─ Execute: docker buildx bake ...                                        │
    │ ├─ Success? → Done, return 0                                             │
    │ └─ Failure? → print_recovery_instructions() and return 1                 │
    │                                                                              │
    │ Exponential backoff between attempts:                                       │
    │   After Attempt 1 failure: sleep 5s (--initial-delay default)            │
    │   After Attempt 2 failure: sleep 10s (5 × 2, backoff multiplier)        │
    │   After Attempt 3 failure: sleep 20s (10 × 2)                           │
    └─────────────────────────────────────────────────────────────────────────────┘

# # Data Flow

    User Command: ./scripts/bootstrap/quickstart.sh --build-only
            │
            ├─ Read build_sources timestamps
            ├─ Compare with .qs_build_stamp
            ├─ If any source changed (including build_helpers.sh):
            │  └─ Mark rebuild needed
            │
            └─ Call: scripts/quickstart/build.sh
                  │
                  ├─ Source build_helpers.sh
                  ├─ Call build_retry "$build_command" --options
                  │
                  └─ build_retry():
                     ├─ check_docker_health() [pre-check]
                     ├─ Execute build command
                     ├─ On failure: clean_buildx_cache()
                     ├─ On failure: wait_for_registry_ready()
                     ├─ On failure: Exponential backoff sleep
                     ├─ Retry execute
                     └─ On final failure: print_recovery_instructions()
                        └─ Return exit code to caller

# # DRY Principle Application

    BEFORE (Not DRY):
    ├─ build.sh: 47 lines of inline retry logic
    ├─ mitigate_docker_build.sh: 266 lines of separate script
    ├─ Scattered health checks
    ├─ Duplicated logging code
    └─ Hard to maintain (update logic in 2 places)

    AFTER (DRY):
    ├─ build.sh: 15 lines, calls build_retry()
    ├─ build_helpers.sh: 350+ lines, single framework
    ├─ Centralized health checks
    ├─ Unified logging
    ├─ Single source of truth (update in 1 place)
    └─ Reusable by all scripts

# # Extension Points

    To add a new health check:
            1. Define function in build_helpers.sh (5 lines)
            2. Add to check_docker_health() (5 lines)
            3. Automatically available to all consumers
            4. build.sh rebinds framework on next run
            5. quickstart.sh detects change and rebuilds

    To add new recovery strategy:
            1. Define function in build_helpers.sh (5-10 lines)
            2. Integrate into build_retry() (1-2 lines)
            3. Automatically applied to all builds
            4. All consumers get new recovery automatically

    To add new build command:
            1. In build.sh: build_retry "cmd" --options
            2. Automatically gets retry/recovery/logging
            3. No duplicate logic needed
            4. Consistent with all other builds

# # Key Principles

    ✅ DRY (Don't Repeat Yourself)
       └─ Single source of truth: build_helpers.sh

    ✅ KISS (Keep It Simple, Stupid)
       └─ Declarative: build_retry() vs inline loops

    ✅ Modular
       ├─ build_helpers.sh: Framework
       ├─ build.sh: Consumer (uses framework)
       └─ quickstart.sh: Orchestrator (tracks dependencies)

    ✅ Maintainable
       ├─ One file to update for all builds
       ├─ Changes auto-detect via quickstart
       └─ No manual cache invalidation

    ✅ Extensible
       ├─ Add check: 10 lines (function + integration)
       ├─ Add recovery: 5 lines
       ├─ Add build step: 1 line (build_retry call)
       └─ All done in one place

    ✅ Reliable
       ├─ Auto-retry with exponential backoff
       ├─ Pre-flight health checks
       ├─ Automatic recovery strategies
       └─ Clear error messages + recovery instructions

# # HTTP-First Backend Integration

The DRY build system now supports HTTP-first architecture with
intelligent backend selection:

    ┌─────────────────────────────────────────────────────────────────────────────┐
    │ BACKEND SELECTION LOGIC (October 2025)                                     │
    │                                                                              │
    │ FLUXIBRI_BACKEND=localai  ← Default: HTTP-first with LocalAI                │
    │   ├── LocalAI (primary)   ← OpenAI-compatible API, multi-backend support    │
    │   ├── Ollama (secondary)  ← CPU-optimized, lightweight models              │
    │   └── llama.cpp (legacy)  ← CGO workers, disabled by default               │
    │                                                                              │
    │ Build System Impact:                                                         │
    │   - No CGO compilation by default (faster builds)                           │
    │   - HTTP client integration in orchestrator                                 │
    │   - Docker Compose services for LocalAI/Ollama                              │
    │   - Virtual worker registration for HTTP backends                          │
    └─────────────────────────────────────────────────────────────────────────────┘

# ## Backend Configuration in Build System

**Environment Variables** (from `.env.models` fragment):

``` bash
# Primary backend selection
FLUXIBRI_BACKEND=localai  # localai|ollama|llama.cpp

# LocalAI configuration (HTTP-first primary)
LOCALAI_IMAGE=localai/localai:v3.0.0
LOCALAI_URL=http://localhost:8080
LOCALAI_MODEL=gpt-3.5-turbo

# Ollama configuration (HTTP-first secondary)
OLLAMA_IMAGE=ollama/ollama:latest
OLLAMA_URL=http://localhost:11434
OLLAMA_MODEL=qwen2.5:0.5b

# Worker tier backend mapping
WORKER_MICRO_BACKEND=ollama   # Lightweight CPU inference
WORKER_SMALL_BACKEND=localai  # Balanced performance
WORKER_BIG_BACKEND=localai    # GPU-accelerated models
```

**Build-Time Decisions**: - `FLUXIBRI_BACKEND=llama.cpp`: Enables CGO
compilation, builds llama.cpp static libraries -
`FLUXIBRI_BACKEND=localai|ollama`: Skips CGO, builds HTTP clients only -
Docker images include appropriate backend services based on
configuration

# ## Virtual Worker Registration

HTTP backends are registered as virtual workers in the orchestrator:

``` go
// HTTP backends appear as regular workers to the cascade system
// - "http-localai-big" (tier: big, backend: localai)
// - "http-ollama-small" (tier: small, backend: ollama)
// - "http-ollama-micro" (tier: micro, backend: ollama)
```

This enables seamless routing between HTTP and CGO backends without code
changes.

# # See Also

-   `scripts/lib/build_helpers.sh` - Framework implementation
-   `scripts/quickstart/build.sh` - Usage example with HTTP backend
    logic
-   `scripts/bootstrap/quickstart.sh` - Change detection and backend
    setup
-   `BUILD_FRAMEWORK_INTEGRATION.md` - Wiring documentation
-   `BUILD_HELPERS_QUICK_REFERENCE.md` - Quick reference
-   `REFACTOR_BUILD_HELPERS_DRY.md` - Technical details
-   `docs/technical/architecture/LocalAI_Integration_Architecture.md` -
    HTTP backend architecture
