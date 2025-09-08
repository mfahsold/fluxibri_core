---
title: "Build & Distribution Architecture"
summary: "From source to running services across nodes"
updated: 2025-09-06
---
A hummingbird maps the currents; caches are its thermals.

This document describes Fluxibri’s build and distribution path: how source turns into images, how caches accelerate the flow, and how artifacts reach single‑node Docker and k3s clusters.

Takeaway: Bake builds all services with per‑target registry caches and optional local caches; Compose and k3s manifests consume immutable tags. The path scales to distributed clusters and remote registries per the PRD.

Quick commands
- Start registry once: `docker compose -f docker-compose.registry.yml up -d`
- Set registry: `export REGISTRY=127.0.0.1:5050`
- Ensure models: `fluxibri model ensure --verify-header`
- Build + start: `fluxibri up -v`

```mermaid
flowchart LR
  subgraph Dev[Developer Machine]
    SRC[Source Code]
    CLI[fluxibri CLI]
    BK[Docker Buildx]
    LCache[(Local Cache)]
  end

  subgraph REG[Registry]
    IMG[(Images: REGISTRY/repo:TAG)]
    RC[(Registry Caches)]
  end

  subgraph RUNTIME[Runtime]
    DC[Docker Compose]
    K3S[k3s / Kubernetes]
  end

  SRC --> CLI --> BK
  BK -- cache-to/from --> LCache
  BK -- cache-to/from --> RC
  BK -- push --> IMG
  DC -- pull --> IMG
  K3S -- pull --> IMG
```

Key decisions
- Per‑target registry caches: `buildcache-<target>:<tag>` reduce contention and allow fine‑grained reuse.
- `mode=min` for registry caches by default: faster, less I/O; CI can enable `mode=max` if needed.
- Local cache optional: controlled via `CACHE_LOCAL=0/1` (default off) to avoid heavy disk I/O on dev laptops.
- `llama-build` as cache context only: never pushes/pulls; referenced via `contexts = { llama-build = "target:llama-build" }`.
- Compose delegates to Bake (`COMPOSE_BAKE=true`) to unify builds.

Distributed considerations (PRD alignment)
- Remote registry as the cache backbone: devs and CI share caches; mixed‑arch builds publish multi‑arch manifests.
- Cluster nodes pull immutable images from the registry; node‑local caches are optional and controlled by image pull policies.
- Build coordinator (in progress): schedule Bake targets across workers; publish Prom metrics to surface bottlenecks.
  - First steps: minimal HTTP coordinator `cmd/build_coordinator` with `/v1/jobs` (submit) and `/v1/status` (poll) using the existing builder; Prometheus metrics via `pkg/metrics` (`build_jobs_total`, `build_duration_seconds`).
  - Next steps: adopt gRPC with streaming logs/cancel; worker agents executing targeted subsets (labels/platform); per‑target cache metrics via BuildKit progress; Redis Streams for fair scheduling.

Profiles (future work)
- `fast-path`: registry caches only, provenance off (default dev).
- `full-cache`: local+registry caches, provenance on (CI).
- `ci-light`: registry cache `mode=min`, no local cache, slim attestations.
