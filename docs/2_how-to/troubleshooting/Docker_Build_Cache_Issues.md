---
title: "Docker Build Cache Issues - Diagnosis and Resolution"
updated: 2026-01-09
---

# Docker Build Cache Issues - Diagnosis and Resolution

# # Problem Statement

When code changes are made to Go source files (e.g.,
`pkg/orchestrator/query_complexity.go`), the new code may not appear in
running containers even after rebuild and restart. This occurs due to
Docker's layered caching system and improper cache invalidation.

# # Root Cause Analysis

# ## Docker's Build Cache Mechanism

Docker builds images in layers, with each instruction in a Dockerfile
creating a new layer:

``` dockerfile
FROM golang:1.25                    # Layer 1 (base)
WORKDIR /src                        # Layer 2
COPY go.mod go.sum ./               # Layer 3
RUN go mod download                 # Layer 4 (dependencies)
COPY cmd/orchestrator ./cmd/orch... # Layer 5 (source code)
COPY pkg ./pkg                      # Layer 6 (source code)
RUN go build ...                    # Layer 7 (compilation)
```

**Key Principle**: When a layer changes, **all subsequent layers must be
rebuilt**. However, Docker caches layers aggressively to speed up
builds.

# ## Why Cache Invalidation Fails in Fluxibri

1.  **BuildKit Cache Registry**: `docker-bake.hcl` uses `cache-from` and
    `cache-to` with local cache directories:

    ``` hcl
    cache-from = ["type=local,src=${CACHE_DIR}/orchestrator"]
    cache-to   = ["type=local,dest=${CACHE_DIR}/orchestrator,mode=max"]
    ```

2.  **Image TAG Mismatch**: The `.env` file sets `TAG=latest`, but
    `prepare.sh` overrides with git hash:

    ``` bash
# prepare.sh line 97-110
    current_tag=$(git rev-parse --short HEAD)
    export TAG="$current_tag"
    ```

3.  **Compose Pull Behavior**: `docker compose pull` only fetches if the
    local image digest differs from the registry. When TAG=latest but
    the actual image has a different tag (e.g., `5f40754d`), confusion
    arises.

4.  **Multi-Layer Problem**:

    - Quickstart builds with TAG=`5f40754d` (git hash)
    - Pushes to registry as
        `localhost:5000/fluxibri-orchestrator:5f40754d` AND `:latest`
    - Compose file uses `:latest` from `.env`
    - Local Docker daemon may cache `:latest` pointing to OLD image
        digest
    - `docker compose pull orchestrator` sees `:latest` already exists
        locally → skips pull
    - `docker compose up -d --force-recreate` uses the cached (old)
        `:latest` image

# # Diagnostic Commands

# ## 1. Check Image Tags in Registry

``` bash
curl -s http://localhost:5000/v2/fluxibri-orchestrator/tags/list | jq '.tags'
```

Expected output:

``` json
{
  "tags": ["5f40754d", "cca757a8", "latest", ...]
}
```

# ## 2. Verify Local Image Digest

``` bash
docker images localhost:5000/fluxibri-orchestrator --digests
```

Check if `:latest` digest matches the git hash tag digest.

# ## 3. Check Running Container's Image

``` bash
docker inspect compose-orchestrator-1 | grep -E "Created|Image"
```

Shows when container was created and which image digest it's using.

# ## 4. Verify Build Timestamp

``` bash
# Check when image was built
docker inspect localhost:5000/fluxibri-orchestrator:latest | jq '.[0].Created'

# Check when container started
docker inspect compose-orchestrator-1 | jq '.[0].State.StartedAt'
```

# ## 5. Test Code Change Propagation

``` bash
# Add a log statement to source code, rebuild, check logs
docker logs compose-orchestrator-1 2>&1 | grep "YOUR_TEST_LOG_MESSAGE"
```

# # Resolution Strategy

# ## Immediate Fix: Force Pull New Image

**Option A: Pull by Specific Tag (Recommended)**

``` bash
# 1. Rebuild with --no-cache and --push
cd /home/matthias/fluxibri_core
docker buildx bake orchestrator --no-cache --push

# 2. Force pull the specific git hash tag
TAG=$(git rev-parse --short HEAD)
docker pull localhost:5000/fluxibri-orchestrator:$TAG

# 3. Tag it as latest locally
docker tag localhost:5000/fluxibri-orchestrator:$TAG \
           localhost:5000/fluxibri-orchestrator:latest

# 4. Restart container
docker compose -f deploy/compose/simple-compose.yml up -d --force-recreate orchestrator
```

**Option B: Pull with Compose + Force Recreate**

``` bash
# Set explicit TAG in .env.local
echo "TAG=$(git rev-parse --short HEAD)" > .env.local

# Pull and recreate
docker compose -f deploy/compose/simple-compose.yml pull orchestrator
docker compose -f deploy/compose/simple-compose.yml up -d --force-recreate orchestrator
```

**Option C: Full Stack Restart (Nuclear Option)**

``` bash
./fluxibri down
./fluxibri up --quick
```

# ## Long-Term Fix: Robust Build Pipeline

Based on Docker best practices and research, implement these changes:

# ### 1. **Always Use Git Hash Tags (DONE)**

The `prepare.sh` script already does this correctly:

``` bash
current_tag=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
export TAG="$current_tag"
```

✅ **Keep this behavior** - ensures each build has a unique, traceable
tag.

# ### 2. **Fix TAG Handling in Compose**

**Problem**: `.env` has `TAG=latest`, which conflicts with `prepare.sh`
setting `TAG=<git-hash>`.

**Solution**: Remove `TAG=latest` from `.env`, let `prepare.sh` set it:

``` bash
# In .env, REMOVE this line:
# TAG=latest

# In .env.example, add comment:
# TAG is auto-set to git hash by prepare.sh
# Override in .env.local only for specific deployments
```

# ### 3. **Add Build Verification Step**

Add post-build verification to `scripts/quickstart/build.sh`:

``` bash
verify_image_in_registry() {
  local service="$1"
  local tag="${TAG:-latest}"
  local registry="${REGISTRY:-localhost:5000}"

  flux_log_info "Verifying image ${registry}/fluxibri-${service}:${tag} in registry..."

# Check registry has the tag
  if ! curl -sf "http://${registry}/v2/fluxibri-${service}/manifests/${tag}" >/dev/null; then
    flux_log_error "Image ${service}:${tag} not found in registry!"
    return 1
  fi

# Pull the image to verify it's accessible
  if ! docker pull "${registry}/fluxibri-${service}:${tag}" >/dev/null 2>&1; then
    flux_log_error "Failed to pull ${service}:${tag} from registry!"
    return 1
  fi

  flux_log_success "✓ Image ${service}:${tag} verified in registry"
}

# After docker buildx bake:
for service in orchestrator api_server retriever worker_small worker_micro worker_big; do
  verify_image_in_registry "$service"
done
```

# ### 4. **Implement Smart Cache Invalidation**

Add `--no-cache` flag for specific layers when source code changes:

``` bash
# In build.sh, add detection of source changes
detect_source_changes() {
  local service="$1"
  local cache_stamp=".buildx-cache/${service}/source.stamp"

# Create hash of all Go source files for this service
  local current_hash
  current_hash=$(find cmd/"$service" pkg -name "*.go" -type f -exec sha256sum {} \; | \
                 sha256sum | cut -d' ' -f1)

  if [[ -f "$cache_stamp" ]]; then
    local cached_hash
    cached_hash=$(cat "$cache_stamp")
    if [[ "$current_hash" != "$cached_hash" ]]; then
      flux_log_info "Source code changed for $service, invalidating cache"
      echo "$current_hash" > "$cache_stamp"
      return 0  # Changed
    fi
  else
    echo "$current_hash" > "$cache_stamp"
    return 0  # First build
  fi

  return 1  # No change
}

# Use it:
if detect_source_changes "orchestrator" || (( force == 1 )); then
  docker buildx bake orchestrator --no-cache --push
else
  docker buildx bake orchestrator --push
fi
```

# ### 5. **Add Compose Deployment Helper**

Create `scripts/deploy_service.sh` for safe service updates:

``` bash
# !/usr/bin/env bash
# Deploy a single service with proper cache invalidation
set -euo pipefail

service="$1"
compose_file="${2:-deploy/compose/simple-compose.yml}"

TAG=$(git rev-parse --short HEAD)
REGISTRY="${REGISTRY:-localhost:5000}"

echo "🔄 Deploying ${service}:${TAG}..."

# 1. Rebuild with no cache
docker buildx bake "$service" --no-cache --push

# 2. Verify in registry
curl -sf "http://${REGISTRY}/v2/fluxibri-${service}/manifests/${TAG}" || {
  echo "❌ Image not in registry!"
  exit 1
}

# 3. Pull explicit tag
docker pull "${REGISTRY}/fluxibri-${service}:${TAG}"

# 4. Update .env.local with current TAG
echo "TAG=${TAG}" > .env.local

# 5. Restart service
docker compose -f "$compose_file" up -d --force-recreate "$service"

# 6. Verify it started
sleep 2
docker ps | grep "$service" || {
  echo "❌ Service failed to start!"
  docker logs "compose-${service}-1" --tail 50
  exit 1
}

echo "✅ ${service} deployed successfully with tag ${TAG}"
```

Usage:

``` bash
# Deploy orchestrator
./scripts/deploy_service.sh orchestrator

# Deploy with custom compose file
./scripts/deploy_service.sh api_server deploy/compose/docker-compose.yml
```

# # Best Practices Going Forward

# ## 1. **Always Use Explicit Tags for Builds**

``` bash
# GOOD: Use git hash
TAG=$(git rev-parse --short HEAD) docker buildx bake orchestrator --push

# BAD: Use "latest"
TAG=latest docker buildx bake orchestrator --push
```

# ## 2. **Verify After Every Build**

``` bash
# After building, ALWAYS verify:
TAG=$(git rev-parse --short HEAD)
docker pull localhost:5000/fluxibri-orchestrator:$TAG
docker inspect localhost:5000/fluxibri-orchestrator:$TAG | jq '.[0].Created'
```

# ## 3. **Use --no-cache for Critical Changes**

When modifying core logic (complexity algorithms, routing, steering),
always use `--no-cache`:

``` bash
docker buildx bake orchestrator --no-cache --push
```

# ## 4. **Separate Development and Production Workflows**

**Development** (local iteration):

``` bash
# Fast rebuilds with cache
./scripts/quickstart.sh --build-only

# Restart changed services
docker compose up -d --force-recreate orchestrator
```

**Production** (deploy to staging/production):

``` bash
# Always rebuild from scratch
./scripts/deploy_service.sh orchestrator

# Or full stack
./fluxibri down
./scripts/quickstart.sh --force-build --prebuild-all
./fluxibri up --quick
```

# ## 5. **Monitor Image Registry**

Periodically clean old tags:

``` bash
# List all tags
curl -s http://localhost:5000/v2/fluxibri-orchestrator/tags/list | jq '.tags'

# Delete old tags (keep last 10 git hashes + latest)
# (Add cleanup script if registry grows large)
```

# # Debugging Checklist

When code changes don't appear in running containers:

-   [ ] **Check TAG in .env.local**: `grep TAG .env.local`
-   [ ] **Verify git hash**: `git rev-parse --short HEAD`
-   [ ] **Check registry tags**:
    `curl -s http://localhost:5000/v2/fluxibri-orchestrator/tags/list | jq`
-   [ ] **Inspect container image**:
    `docker inspect compose-orchestrator-1 | grep Image`
-   [ ] **Check container creation time**:
    `docker inspect compose-orchestrator-1 | jq '.[0].Created'`
-   [ ] **Verify build succeeded**:
    `docker buildx bake orchestrator --no-cache --push 2>&1 | grep DONE`
-   [ ] **Force pull new image**:
    `docker pull localhost:5000/fluxibri-orchestrator:$(git rev-parse --short HEAD)`
-   [ ] **Recreate container**:
    `docker compose up -d --force-recreate orchestrator`
-   [ ] **Test code change**: Look for new log messages, behavior
    changes

# # Implementation Plan

# ## Phase 1: Immediate Fix (Now)

-   [x] Document the problem
-   [ ] Fix current orchestrator deployment (use deploy script below)
-   [ ] Test math query classification works

# ## Phase 2: Build System Improvements (Next PR)

-   [ ] Remove `TAG=latest` from `.env`
-   [ ] Add build verification to `build.sh`
-   [ ] Create `deploy_service.sh` helper script
-   [ ] Add source change detection

# ## Phase 3: CI/CD Integration (Future)

-   [ ] Add pre-push hook to verify images
-   [ ] Automate tag cleanup in registry
-   [ ] Add image scanning before deployment

# # References

-   Docker Build Cache Documentation:
    https://docs.docker.com/build/cache/
-   Docker Compose Production Guide:
    https://docs.docker.com/compose/production/
-   BuildKit Cache Best Practices:
    https://docs.docker.com/build/cache/backends/
-   Fluxibri `AGENTS.md`: Build configuration and Docker tagging rules
