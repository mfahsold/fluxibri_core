---
title: "Docker Build Patterns"
updated: 2026-01-09
---

# Docker Build Patterns

This guide documents the canonical Dockerfile patterns used in Fluxibri,
derived from lessons learned during the embed_server implementation
(TUI-13).

# # Table of Contents

-   [Guiding Principles](#guiding-principles)
-   [Canonical Multi-Stage Pattern](#canonical-multi-stage-pattern)
-   [Pattern Comparison](#pattern-comparison)
-   [Anti-Patterns to Avoid](#anti-patterns-to-avoid)
-   [Integration with Build System](#integration-with-build-system)
-   [Testing and Verification](#testing-and-verification)

# # Guiding Principles

# ## 12-Factor App Configuration

Based on [The Twelve-Factor App](https://12factor.net/config): -
**Config in environment**: All configuration via environment variables,
never hardcoded - **Strict separation**: Config varies across deploys,
code does not - **No grouped environments**: Each variable is
orthogonal, independently managed per deploy

# ## Docker Compose Best Practices

From [Docker's official
guidelines](https://docs.docker.com/compose/environment-variables/best-practices/): -
**Understand precedence**: Shell \> .env.local \> .env \> Dockerfile
ENV - **Use specific env files**: Different .env files for dev/test/prod
as needed - **Command line overrides**: Support runtime configuration
changes - **Handle sensitive data**: Use Docker secrets for production
credentials

# ## Shell Script Style

Following [Google Shell Style
Guide](https://google.github.io/styleguide/shellguide.html): - **Maximum
line length**: 80 characters - **Function comments**: Document globals,
arguments, outputs, returns - **Use local variables**: Avoid polluting
global namespace - **Check return values**: Always validate command
execution

# # Canonical Multi-Stage Pattern

This pattern is used by `embed_server`, `retriever`, `orchestrator`, and
other core services.

# ## Complete Example

``` dockerfile
# syntax=docker/dockerfile:1.4
# Multi-stage build for Fluxibri gRPC service
# Pattern: golang:1.25 → debian:12-slim (or gcr.io/distroless)
# Size: ~120-150MB for typical service

# ============================================================================
# Build Stage: Compile Go binary with cache mounts
# ============================================================================
FROM golang:1.25 AS build
WORKDIR /src

# Copy dependency manifests first (better layer caching)
COPY go.mod go.sum ./

# Download dependencies with cache mount
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download

# Copy application source
COPY cmd ./cmd
COPY pkg ./pkg
COPY internal ./internal
COPY proto ./proto

# Build binary with optimizations
# -tags: Build tags for conditional compilation
# -trimpath: Remove file system paths from binary (reproducible builds)
# -ldflags "-w -s": Strip debug info and symbol table (smaller binary)
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=1 go build \
    -tags "embed_grpc,onnx" \
    -trimpath \
    -ldflags "-w -s" \
    -o /usr/local/bin/service_name \
    ./cmd/service_name

# ============================================================================
# Runtime Stage: Minimal production image
# ============================================================================
FROM debian:12-slim

# Install runtime dependencies only
# ca-certificates: Required for HTTPS/TLS
# curl: Health checks and debugging
RUN apt-get update && \
    apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    && rm -rf /var/lib/apt/lists/*

# Environment variables (NO hardcoded values)
# Format: VAR_NAME="" for required vars (must be set at runtime)
# Format: VAR_NAME="default" for optional vars with sensible defaults
ENV SERVICE_ADDR="" \
    SERVICE_INSECURE="0" \
    LOG_LEVEL="info" \
    LD_LIBRARY_PATH="/usr/local/lib:/usr/lib/aarch64-linux-gnu:/lib/aarch64-linux-gnu"

# Copy binary from build stage
COPY --from=build /usr/local/bin/service_name /usr/local/bin/service_name

# Health check (adjust command for your service)
HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --retries=3 \
    CMD pgrep -f service_name || exit 1

# Expose service port (documentation only, doesn't open ports)
EXPOSE 8125

# Entrypoint (not CMD, for consistency with canonical pattern)
ENTRYPOINT ["/usr/local/bin/service_name"]
```

# ## Pattern Breakdown

# ### 1. Build Stage Design

**Base Image Selection**:

``` dockerfile
FROM golang:1.25 AS build
```

-   ✅ Use official golang image (includes Go toolchain, git, build
    tools)
-   ✅ Pin major.minor version (1.25), not latest
-   ✅ Name stage with `AS build` for clarity

**Dependency Management**:

``` dockerfile
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
```

-   ✅ Copy dependency files first (better caching)
-   ✅ Use cache mounts for go modules (faster rebuilds)
-   ✅ Separate layer from source copy

**Source Organization**:

``` dockerfile
COPY cmd ./cmd
COPY pkg ./pkg
COPY internal ./internal
COPY proto ./proto
```

-   ✅ Copy only required directories
-   ❌ DON'T: `COPY . .` (copies unnecessary files, breaks caching)
-   ✅ Explicit paths make dependencies clear

**Build Optimization**:

``` dockerfile
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=1 go build -tags "embed_grpc,onnx" -trimpath -ldflags "-w -s"
```

-   ✅ Cache mounts: 10-100× faster rebuilds
-   ✅ `-trimpath`: Reproducible builds (no filesystem paths)
-   ✅ `-ldflags "-w -s"`: 30-40% smaller binaries
-   ✅ Build tags: Conditional compilation support

# ### 2. Runtime Stage Design

**Base Image Selection**:

``` dockerfile
FROM debian:12-slim
```

-   ✅ debian:12-slim: \~80MB base, good compatibility
-   ✅ Alternative: `gcr.io/distroless/base-debian12` (\~20MB, no shell)
-   ❌ AVOID: alpine (musl libc compatibility issues with CGO)

**Dependency Installation**:

``` dockerfile
RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates curl && \
    rm -rf /var/lib/apt/lists/*
```

-   ✅ `--no-install-recommends`: Install only required packages
-   ✅ `rm -rf /var/lib/apt/lists/*`: Clean cache (smaller image)
-   ✅ Single RUN command: Fewer layers

**Environment Variables**:

``` dockerfile
ENV SERVICE_ADDR="" \
    SERVICE_INSECURE="0"
```

-   ✅ Empty string `""`: Required variable (must be set at runtime)
-   ✅ Default value `"0"`: Optional with sensible default
-   ❌ NEVER: Hardcoded production values (breaks 12-factor)

**Binary Deployment**:

``` dockerfile
COPY --from=build /usr/local/bin/service_name /usr/local/bin/service_name
```

-   ✅ Copy from named stage `--from=build`
-   ✅ Install to `/usr/local/bin` (standard location)
-   ❌ DON'T: Volume mount binaries (see Anti-Patterns)

# ### 3. Metadata and Health

**Health Check**:

``` dockerfile
HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --retries=3 \
    CMD pgrep -f service_name || exit 1
```

-   ✅ `--start-period`: Grace period for startup
-   ✅ `--retries=3`: Multiple attempts before marking unhealthy
-   ✅ `pgrep -f`: Process-based check (works with mTLS)
-   ⚠️ Alternative: `curl localhost:port/health` (requires HTTP health
    endpoint)

**Port Exposure**:

``` dockerfile
EXPOSE 8125
```

-   ✅ Documents intended port (doesn't actually open it)
-   ✅ Required for automatic port mapping tools

**Entrypoint vs CMD**:

``` dockerfile
ENTRYPOINT ["/usr/local/bin/service_name"]
```

-   ✅ Use ENTRYPOINT for main binary (canonical pattern)
-   ✅ Arguments passed via CMD or docker run args
-   ✅ Consistent with retriever/orchestrator pattern

# # Pattern Comparison

# ## Service Type Matrix

  --------------------------------------------------------------------------------------------
  Service Type     Base Runtime             Size        CGO   Build Tags     Example
  ---------------- ------------------------ ----------- ----- -------------- -----------------
  **gRPC Service** debian:12-slim           120-150MB   Yes   embed_grpc     embed_server,
                                                                             orchestrator

  **HTTP API**     gcr.io/distroless/base   50-80MB     No    \-             api_server

  **CLI Tool**     debian:12-slim           100-130MB   Yes   llama          context_builder

  **Worker         python:3.13-slim         400-600MB   Yes   llama,vulkan   worker_small,
  (llama.cpp)**                                                              worker_big
  --------------------------------------------------------------------------------------------

# ## Build Stage Variants

# ### Variant A: Simple Go Binary (No CGO)

``` dockerfile
FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /usr/local/bin/app ./cmd/app

FROM gcr.io/distroless/static-debian12
COPY --from=build /usr/local/bin/app /usr/local/bin/app
ENTRYPOINT ["/usr/local/bin/app"]
```

-   ✅ Smallest size (\~20MB runtime)
-   ✅ No libc dependencies
-   ❌ No shell (debugging harder)

# ### Variant B: Go Binary with CGO (C Libraries)

``` dockerfile
FROM golang:1.25 AS build
WORKDIR /src
# ... dependency management ...
RUN --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=1 go build -tags "embed_grpc,onnx" -o /usr/local/bin/app ./cmd/app

FROM debian:12-slim
RUN apt-get update && apt-get install -y libonnxruntime1.22.0 && rm -rf /var/lib/apt/lists/*
COPY --from=build /usr/local/bin/app /usr/local/bin/app
ENTRYPOINT ["/usr/local/bin/app"]
```

-   ✅ C library support (ONNX, SQLite, etc.)
-   ✅ Shell available for debugging
-   ⚠️ Larger size (\~120MB runtime)

# ### Variant C: Multi-Binary Service

``` dockerfile
FROM golang:1.25 AS build
WORKDIR /src
# Build multiple binaries
RUN --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go build -o /usr/local/bin/worker ./cmd/worker
RUN --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go build -o /usr/local/bin/scheduler ./cmd/scheduler

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/worker /usr/local/bin/worker
COPY --from=build /usr/local/bin/scheduler /usr/local/bin/scheduler
# Use CMD for default binary, allow override
ENTRYPOINT ["/usr/local/bin/worker"]
CMD ["--help"]
```

-   ✅ Single image for related services
-   ✅ Override binary: `docker run image /usr/local/bin/scheduler`

# # Anti-Patterns to Avoid

# ## ❌ Anti-Pattern 1: Volume-Mounting Binaries

**Problem** (from TUI-13):

``` yaml
# docker-compose.yml (WRONG)
services:
  embed_server:
    image: fluxibri-base
    volumes:
      - ../../embed_server:/app/embed_server:ro  # ❌ BAD!
    command: /app/embed_server --addr 0.0.0.0:8125
```

**Why This Fails**: 1. Docker creates `/app/embed_server` as directory
if file doesn't exist 2. Once created as directory, can't mount file
there (type mismatch) 3. Error: "Is a directory: permission denied" 4.
Fragile: Depends on build order, host filesystem state 5. Not cacheable:
Volume mount invalidates Docker layer caching 6. Not portable: Binary
may be wrong architecture (amd64 vs arm64)

**Solution**:

``` dockerfile
# Dockerfile (CORRECT)
FROM golang:1.25 AS build
RUN go build -o /usr/local/bin/embed_server ./cmd/embed_server

FROM debian:12-slim
COPY --from=build /usr/local/bin/embed_server /usr/local/bin/embed_server
ENTRYPOINT ["/usr/local/bin/embed_server"]
```

``` yaml
# docker-compose.yml (CORRECT)
services:
  embed_server:
    image: localhost:5000/fluxibri-embed_server:${TAG}
# No volume mount needed - binary baked into image
    command: ["--addr", "0.0.0.0:8125"]
```

**Benefits**: - ✅ Immutable: Binary always at known path - ✅
Cacheable: Docker layer caching works - ✅ Testable: Can verify image
independently - ✅ Portable: Works on any Docker host

# ## ❌ Anti-Pattern 2: Hardcoded Configuration

**Problem**:

``` dockerfile
# Dockerfile (WRONG)
ENV DATABASE_URL="postgres://prod-db:5432/myapp" # ❌ BAD!
ENV API_KEY="sk-1234567890abcdef"                 # ❌ BAD!
ENV LOG_LEVEL="debug"                             # ❌ BAD!
```

**Why This Fails**: - Violates 12-factor config (config in code, not
environment) - Requires rebuilding image for config changes - Leaks
secrets (visible in image layers, docker inspect) - Can't deploy same
image to dev/staging/prod

**Solution**:

``` dockerfile
# Dockerfile (CORRECT)
# Empty string = required variable, must be set at runtime
ENV DATABASE_URL="" \
    API_KEY="" \
    LOG_LEVEL="info"  # Default for optional var
```

``` yaml
# docker-compose.yml (CORRECT)
services:
  app:
    env_file:
      - ../../.env
      - ../../.env.local
    environment:
      DATABASE_URL: "postgres://dev-db:5432/myapp"  # Override for containers
      LOG_LEVEL: "${LOG_LEVEL:-info}"               # Use from .env with fallback
```

**Benefits**: - ✅ Same image for all environments - ✅ Secrets stay in
environment, not image - ✅ Configuration hierarchy: ENV \> .env.local
\> .env \> Dockerfile ENV

# ## ❌ Anti-Pattern 3: Missing Cache Mounts

**Problem**:

``` dockerfile
# Dockerfile (SLOW - no caching)
FROM golang:1.25
COPY . .
RUN go mod download  # ❌ Downloads every build
RUN go build ./cmd/app
```

**Why This Fails**: - Every code change invalidates `go mod download`
layer - Rebuilds download gigabytes of dependencies (30-60s) - CI/CD
builds waste resources and time

**Solution**:

``` dockerfile
# Dockerfile (FAST - with cache mounts)
FROM golang:1.25
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build ./cmd/app
```

**Benefits**: - ✅ First build: \~60s - ✅ Subsequent builds (code
changes): \~5-10s (10-100× faster) - ✅ CI/CD: Cache persists across
builds (with registry cache)

# ## ❌ Anti-Pattern 4: Bloated Runtime Images

**Problem**:

``` dockerfile
# Dockerfile (BLOATED - 800MB+)
FROM golang:1.25
COPY app /usr/local/bin/app
ENTRYPOINT ["/usr/local/bin/app"]
```

**Why This Fails**: - golang:1.25 is 800MB+ (includes compiler, git,
build tools) - Binary only needs libc and runtime dependencies - Larger
images: slower pulls, more attack surface

**Solution**:

``` dockerfile
# Multi-stage build (LEAN - 120MB)
FROM golang:1.25 AS build
RUN go build -o /usr/local/bin/app ./cmd/app

FROM debian:12-slim
COPY --from=build /usr/local/bin/app /usr/local/bin/app
ENTRYPOINT ["/usr/local/bin/app"]
```

**Size Comparison**: \| Pattern \| Size \| Reduction \|
\|---------\|------\|-----------\| \| golang:1.25 \| 800MB \| - \| \|
Multi-stage (debian:12-slim) \| 120MB \| 85% \| \| Multi-stage
(distroless) \| 50MB \| 94% \|

# ## ❌ Anti-Pattern 5: Unclear Data vs Binary Directories

**Problem** (from context_builder confusion):

``` bash
# Repository structure
./context_builder/          # Data directory (documents, index files)
./context_builder_bin       # Binary (confusing naming)

# CLI usage confusion
./context_builder           # Error: "Is a directory"
```

**Why This Fails**: - Naming collision: directory and binary both called
"context_builder" - CLI expects binary, gets data directory - User
confusion: "Where is the binary?"

**Solution Options**:

Option 1: Separate directories

``` bash
# Repository structure
./data/context_builder/     # Data directory
./bin/context_builder       # Binary
```

Option 2: Docker-only binary

``` bash
# Repository structure
./context_builder/          # Data directory only
# Binary only exists in Docker image: /usr/local/bin/context_builder
# CLI uses: docker compose exec service_name /usr/local/bin/context_builder
```

Option 3: Clear naming convention

``` bash
# Repository structure
./context_builder/          # Data directory
./context_builder.bin       # Binary (unambiguous)
```

# # Integration with Build System

# ## docker-bake.hcl Configuration

Following DRY/KISS principles from AGENTS.md:

``` hcl
# docker-bake.hcl
variable "TAG" { default = "latest" }
variable "REGISTRY" { default = "localhost:5000" }
variable "CACHE_DIR" { default = ".buildx-cache" }
variable "CACHE_REGISTRY" { default = "" }

# Canonical target pattern
target "service_name" {
# Cache configuration (local + optional registry)
  cache-from = concat(
    ["type=local,src=${CACHE_DIR}/service_name"],
    CACHE_REGISTRY != "" ? [
      "type=registry,ref=${CACHE_REGISTRY}/buildcache-service_name:${TAG}"
    ] : []
  )
  cache-to = concat(
    ["type=local,dest=${CACHE_DIR}/service_name,mode=max"],
    CACHE_REGISTRY != "" ? [
      "type=registry,ref=${CACHE_REGISTRY}/buildcache-service_name:${TAG},mode=min"
    ] : []
  )

# Build configuration
  dockerfile = "infra/docker/service_name/Dockerfile"
  context = "."
  tags = ["${REGISTRY}/fluxibri-service_name:${TAG}"]

# Optional: entitlements for network/security
  entitlements = []

# Optional: build provenance metadata
  provenance = false
}
```

**Best Practices**: - ✅ Use variables for all registry/tag
configuration - ✅ Support both local and registry caching - ✅ Use
`mode=max` for local cache (complete) - ✅ Use `mode=min` for registry
cache (smaller) - ✅ Consistent naming: `fluxibri-<service_name>`

# ## pkg/builder/build.go Integration

``` go
// pkg/builder/build.go
package builder

var (
    // Cache targets: services requiring cache management
    cacheTargets = []string{
        "base", "llama-build",
        "orchestrator", "api_server", "retriever",
        "embed_server", "context_builder",  // Add new services here
        "worker_small", "worker_micro", "worker_big",
        "energy_manager",
    }

    // Core services: must validate in registry after build
    coreServices = []string{
        "fluxibri-orchestrator",
        "fluxibri-retriever",
        "fluxibri-api_server",
        "fluxibri-embed_server",  // Add new services here
        "fluxibri-worker_big",
        "fluxibri-worker_small",
    }
)

// ValidateImages checks registry for expected images
func ValidateImages(registry, tag string) error {
    for _, svc := range coreServices {
        image := fmt.Sprintf("%s/%s:%s", registry, svc, tag)
        if err := checkImageExists(image); err != nil {
            return fmt.Errorf("image %s not found: %w", image, err)
        }
    }
    return nil
}
```

**Best Practices**: - ✅ Centralized service lists (DRY principle) - ✅
Post-build validation (catches missing images) - ✅ Clear separation:
cache targets vs core services

# # Testing and Verification

# ## 1. Build Verification

``` bash
# Build single service
export TAG=$(git rev-parse --short HEAD)
export REGISTRY=localhost:5000
docker buildx bake service_name --load

# Verify image exists
docker images | grep service_name

# Expected output:
# localhost:5000/fluxibri-service_name  <tag>  <hash>  120MB
```

# ## 2. Binary Verification

``` bash
# Test binary works inside container
docker run --rm localhost:5000/fluxibri-service_name:$TAG --help

# Expected output:
# Usage of /usr/local/bin/service_name:
# -addr string    listen address (default ":8125")
# -insecure       disable TLS
```

# ## 3. Environment Variable Validation

``` bash
# Check ENV defaults
docker inspect localhost:5000/fluxibri-service_name:$TAG | jq '.[0].Config.Env'

# Expected output:
# [
# "SERVICE_ADDR=",
# "SERVICE_INSECURE=0",
# "LOG_LEVEL=info"
# ]
```

# ## 4. Layer Size Analysis

``` bash
# Analyze layer sizes
docker history localhost:5000/fluxibri-service_name:$TAG

# Look for:
# - Build stage layers: should be cached (0B size on rebuild)
# - Runtime stage: ca-certificates (~10MB), binary (~30-40MB)
# - Total: 120-150MB for typical gRPC service
```

# ## 5. Cache Effectiveness Test

``` bash
# Clean build
docker buildx bake service_name --no-cache --load
# Note build time (e.g., 60s)

# Make small code change
echo "// comment" >> pkg/service/handler.go

# Rebuild with cache
docker buildx bake service_name --load
# Should be ~5-10s (10× faster)
```

# ## 6. Multi-Architecture Build

``` bash
# Build for both amd64 and arm64
docker buildx bake service_name \
  --set service_name.platform=linux/amd64,linux/arm64 \
  --push

# Verify manifest
docker buildx imagetools inspect localhost:5000/fluxibri-service_name:$TAG
```

# ## 7. Integration Test with Stack

``` bash
# Build all images
./scripts/quickstart.sh --force-build --prebuild-all

# Start stack
./fluxibri up --quick

# Verify service started
docker logs compose-service_name-1 | grep "listening on"

# End-to-end test
./fluxibri ask "test query"
```

# # Checklist for New Services

When adding a new service following this pattern:

# ## Dockerfile

-   [ ] Uses `# syntax=docker/dockerfile:1.4` header
-   [ ] Multi-stage: `golang:1.25 AS build` → `debian:12-slim`
-   [ ] Cache mounts: `--mount=type=cache,target=/go/pkg/mod`
-   [ ] No hardcoded values (all ENV vars)
-   [ ] Build optimizations: `-trimpath -ldflags "-w -s"`
-   [ ] Health check with appropriate command
-   [ ] ENTRYPOINT (not CMD) for main binary

# ## docker-bake.hcl

-   [ ] Added to default group targets
-   [ ] Cache configuration (local + registry)
-   [ ] Correct dockerfile path
-   [ ] Consistent naming: `${REGISTRY}/fluxibri-<service>:${TAG}`

# ## pkg/builder/build.go

-   [ ] Added to `cacheTargets` array
-   [ ] Added to `coreServices` array (if core service)

# ## docker-compose.yml

-   [ ] Uses image (not volume-mounted binary)
-   [ ] env_file includes `.env` and `.env.local`
-   [ ] Environment overrides for container networking
-   [ ] Health check configured

# ## Documentation

-   [ ] Added to architecture diagrams
-   [ ] Environment variables documented in .env.example
-   [ ] Troubleshooting section added

# ## Testing

-   [ ] Build verification (`docker buildx bake`)
-   [ ] Binary verification (`docker run --rm ... --help`)
-   [ ] Integration test with full stack
-   [ ] Cache effectiveness validated (rebuild \<10s)

# # References

-   [The Twelve-Factor App - Config](https://12factor.net/config)
-   [Docker Compose Best
    Practices](https://docs.docker.com/compose/environment-variables/best-practices/)
-   [Google Shell Style
    Guide](https://google.github.io/styleguide/shellguide.html)
-   [Dockerfile Best
    Practices](https://docs.docker.com/develop/develop-images/dockerfile_best-practices/)
-   [BuildKit Cache
    Mounts](https://docs.docker.com/build/cache/optimize/)
-   [Multi-Stage
    Builds](https://docs.docker.com/build/building/multi-stage/)

# # Lessons Learned

# ## From TUI-13 (embed_server)

**Problem**: Binary not built, volume mount created directory instead of
file.

**Root Cause**: 1. Volume mount tried to mount file on directory (type
mismatch) 2. Design flaw: Volume-mounting binaries is fragile

**Solution**: 1. Bake binary into Docker image (immutable, cacheable,
testable) 2. Remove volume mount entirely 3. Follow canonical
multi-stage pattern

**Impact**: - ✅ Build time: \~9s (with cache) - ✅ Image size: 128MB -
✅ No startup errors - ✅ Works identically across all environments

**Documentation**: See `docs/general/backlog.md` (TUI-13) for complete
analysis.

------------------------------------------------------------------------

**Last Updated**: 2025-10-17 **Authors**: GitHub Copilot, Fluxibri Team
**Version**: 1.0.0
