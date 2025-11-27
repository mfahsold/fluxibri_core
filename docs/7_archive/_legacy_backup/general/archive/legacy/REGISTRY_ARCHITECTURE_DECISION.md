# Registry Architecture Decision

# # Context

During quickstart development, we encountered Docker Hub outages (HTTP
503) that blocked image builds. This raised the question: **Should
Fluxibri mirror Docker Hub images to a local registry?**

# # Decision: NO Registry Mirroring (Keep It Simple)

**Fluxibri uses Docker Hub directly for base images, with local Docker
cache for offline builds.**

# ## Rationale

1.  **Docker Already Caches**: Docker's image cache automatically stores
    pulled images locally
2.  **Simpler Architecture**: No registry mirror setup/maintenance
    needed
3.  **Standard Docker Workflow**: Follows Docker's design - base images
    from Hub, custom images in local registry
4.  **Offline-Capable**: Once base images are pulled, they're cached
    indefinitely
5.  **Minimal External Dependencies**: Only needs Docker Hub during
    initial pull

# ## Architecture

    ┌─────────────────────────────────────────────────────────────┐
    │ Fluxibri Build Process                                      │
    ├─────────────────────────────────────────────────────────────┤
    │                                                             │
    │  ┌──────────────┐    ┌─────────────┐    ┌──────────────┐  │
    │  │ Docker Hub   │───▶│ Docker      │───▶│ Local        │  │
    │  │              │    │ Image Cache │    │ Registry     │  │
    │  │ - golang:1.25│    │ (auto)      │    │ :5000        │  │
    │  │ - python:... │    │             │    │              │  │
    │  │ - debian:... │    │  Cached:    │    │  Fluxibri:   │  │
    │  └──────────────┘    │  golang:1.25│    │  orchestrator│  │
    │                      │  python:... │    │  retriever   │  │
    │                      │  debian:... │    │  workers     │  │
    │                      └─────────────┘    └──────────────┘  │
    │                                                            │
    │  Pull once ────▶ Cache forever ────▶ Build repeatedly     │
    │                                                            │
    └────────────────────────────────────────────────────────────┘

# ## Image Flow

1.  **Base Images** (from Docker Hub):
    - `FROM golang:1.25` → Docker pulls from hub.docker.com → Cached
        in Docker
    - `FROM python:3.13-slim` → Docker pulls from hub.docker.com →
        Cached in Docker
    - `FROM debian:12-slim` → Docker pulls from hub.docker.com →
        Cached in Docker
2.  **Fluxibri Images** (to Local Registry):
    - `fluxibri-orchestrator:latest` → Built with docker buildx →
        Pushed to localhost:5000
    - `fluxibri-retriever:latest` → Built with docker buildx → Pushed
        to localhost:5000
    - `fluxibri-worker_*:latest` → Built with docker buildx → Pushed
        to localhost:5000

# ## What About Docker Hub Outages?

**October 20, 2025 Incident**: Docker Hub experienced a full service
disruption (503 errors) caused by "issues with one of our cloud service
providers." This affected: - Docker Hub Registry - Docker
Authentication - Docker Hub Web Services - All related services

**Our Response**:

1.  **Short-term**: Wait for Docker Hub to recover (typically \< 6
    hours)
2.  **Offline Builds**: If base images are already cached, builds work
    offline
3.  **Air-Gapped Environments**: Advanced users can enable registry
    mirroring with `ENABLE_DOCKERHUB_MIRROR=1`

# ## Advanced: Air-Gapped Installations

For completely offline/air-gapped environments, users can:

**Option 1: Pre-cache Base Images**

``` bash
# On internet-connected machine
docker pull golang:1.25
docker pull python:3.13-slim
docker pull debian:12-slim
docker pull gcr.io/distroless/base-debian12

# Save to tar
docker save -o base-images.tar \
  golang:1.25 \
  python:3.13-slim \
  debian:12-slim \
  gcr.io/distroless/base-debian12

# On air-gapped machine
docker load -i base-images.tar
```

**Option 2: Enable Registry Mirroring** (for repeated offline builds)

``` bash
# 1. Populate local registry once (while online)
export ENABLE_DOCKERHUB_MIRROR=1
./scripts/bootstrap/quickstart.sh --force-build

# 2. Future builds use local mirror (offline-capable)
./scripts/bootstrap/quickstart.sh
```

# # Rejected Alternatives

# ## Alternative 1: Always Mirror Docker Hub

**Rejected because**: - Adds complexity (registry mirror setup,
prepopulation logic, failure handling) - Creates false sense of
offline-capability (still needs Docker Hub for initial pull) -
Maintenance burden (keeping mirror in sync) - Slower first-time builds
(extra registry push/pull)

# ## Alternative 2: Build Custom Base Images

**Rejected because**: - Reinventing the wheel (golang:1.25,
python:3.13-slim are well-maintained) - Security burden (tracking CVEs,
updating images) - Build time overhead (compiling Go, Python from
scratch) - Breaking standard Docker conventions

# ## Alternative 3: Vendor Everything

**Rejected because**: - Massive repository size (base images are 100s of
MB) - Git doesn't handle large binaries well - Defeats purpose of Docker
layering/caching

# # Implementation

# ## Current Behavior (Simplified)

``` bash
# scripts/quickstart/build.sh

# SIMPLIFIED APPROACH: No registry mirroring needed for local development
# - Docker caches base images automatically (golang:1.25, python:3.13-slim)
# - Local registry (localhost:5000) is ONLY for storing built Fluxibri images
# - BuildKit pulls base images from Docker Hub as needed (or uses Docker's cache)

if [[ "${ENABLE_DOCKERHUB_MIRROR:-0}" == "1" ]]; then
  flux_log_info "Setting up BuildKit registry mirror (ENABLE_DOCKERHUB_MIRROR=1)"
  qs_setup_buildkit_registry_mirror
else
  flux_log_info "⏭ Skipping registry mirror setup (using Docker Hub directly)"
  flux_log_info "   Base images will be pulled from Docker Hub and cached locally"
  flux_log_info "   Set ENABLE_DOCKERHUB_MIRROR=1 if you need offline/air-gapped builds"
fi
```

# ## Local Registry Purpose

The local registry at `localhost:5000` is used **only** for: 1. Storing
built Fluxibri images (orchestrator, workers, retriever, etc.) 2.
Enabling multi-platform builds (arm64 + amd64) 3. Simulating production
registry behavior in development

It is **NOT** used for: - Mirroring Docker Hub - Caching base images -
Offline builds (Docker's cache handles this)

# # Consequences

# ## Positive

-   ✅ Simple, standard Docker workflow
-   ✅ No registry mirror maintenance
-   ✅ Automatic caching via Docker
-   ✅ Offline builds work after first pull
-   ✅ Follows Docker best practices

# ## Negative

-   ⚠️ Requires Docker Hub connectivity for initial build
-   ⚠️ Vulnerable to Docker Hub outages (rare, but happens)
-   ⚠️ Air-gapped setups require manual preparation

# ## Mitigation

-   Document air-gapped installation procedure
-   Provide `ENABLE_DOCKERHUB_MIRROR=1` option for advanced users
-   Quickstart detects Docker Hub outages and provides helpful error
    messages

# # References

-   Docker Hub incident (2025-10-20): https://www.dockerstatus.com/
-   Docker Hub rate limits:
    https://docs.docker.com/docker-hub/download-rate-limit/
-   BuildKit registry mirror docs:
    https://docs.docker.com/build/buildkit/configure/#registry-mirror
-   Docker image caching: https://docs.docker.com/build/cache/

# # Related Files

-   `scripts/quickstart/build.sh` - Build orchestration (simplified, no
    mirroring)
-   `docker-compose.registry.yml` - Local registry for Fluxibri images
    only
-   `.env.example` - Configuration for ENABLE_DOCKERHUB_MIRROR flag
-   `DOCKER_HUB_OUTAGE_2025-10-20.md` - Incident report
