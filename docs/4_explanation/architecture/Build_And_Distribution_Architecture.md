---
title: ""
updated: 2026-01-09
---

A hummingbird maps the currents; caches are its thermals.

This document describes Fluxibri's build and distribution path: how
source turns into images, how caches accelerate the flow, and how
artifacts reach single‑node Docker and k3s clusters.

Takeaway: Bake builds all services with per‑target registry caches and
optional local caches; Compose and k3s manifests consume immutable tags.
The path scales to distributed clusters and remote registries per the
PRD.

Quick commands

-   Start registry once:
    `docker compose -f docker-compose.registry.yml up -d`
-   Set registry: `export REGISTRY=127.0.0.1:5050`
-   Ensure models: `fluxibri model ensure --verify-header`
-   Run read-only checks: `fluxibri up --preflight`
-   Build + start: `fluxibri up -v`

``` mermaid
flowchart LR
  subgraph Dev[Developer machine]
    SRC[Source code]
    QS[quickstart.sh]
    CLI[fluxibri CLI]
    TUI[fluxibri up (quick tests)]
    PRE[fluxibri up --preflight]
    LOGS[(logs/tui_preflight_*.log)]
    BK[Docker Buildx / Bake]
    LCache[(Local cache)]
  end

  subgraph REG[Registry]
    IMG[(Images: REGISTRY/repo:TAG)]
    RC[(Registry caches)]
  end

  subgraph RUNTIME[Runtime]
    DC[Docker Compose]
    K3S[k3s / Kubernetes]
  end

  SRC --> QS
  QS --> CLI
  CLI --> TUI
  TUI --> CLI
  CLI --> BK
  QS --> PRE
  PRE --> LOGS
  BK -- cache-to/from --> LCache
  BK -- cache-to/from --> RC
  BK -- push --> IMG
  DC -- pull --> IMG
  K3S -- pull --> IMG
```

Key decisions

-   Per‑target registry caches: `buildcache-<target>:<tag>` reduce
    contention and allow fine‑grained reuse.
-   `mode=min` for registry caches by default: faster, less I/O; CI can
    enable `mode=max` if needed.
-   Local cache optional: controlled via `CACHE_LOCAL=0/1` (default off)
    to avoid heavy disk I/O on dev laptops.
-   `llama-build` as cache context only: never pushes/pulls; referenced
    via `contexts = { llama-build = "target:llama-build" }`.
-   Compose delegates to Bake (`COMPOSE_BAKE=true`) to unify builds.
-   Quickstart normalises `.env`, builds llama.cpp, and runs
    `fluxibri up --preflight`, writing diagnostics to
    `logs/tui_preflight_*.log` so the main stack starts only after
    dependencies pass. The same environment loader (`config.LoadAll()`)
    powers Quickstart, the CLI, and the TUI, ensuring `.env`,
    `.env.local`, `config.toml`, and runtime overrides resolve in the
    documented precedence.
-   The TUI's **Run Unit Tests** action runs the Changed-only quick
    suite (`make test-quick` + stamp cache), matching Quickstart's
    incremental phase and keeping the edit ➝ verify loop consistent
    whether you stay in the terminal or the Bubble Tea UI.

Distributed considerations (PRD alignment)

-   Remote registry as the cache backbone: devs and CI share caches;
    mixed‑arch builds publish multi‑arch manifests.
-   Cluster nodes pull immutable images from the registry; node‑local
    caches are optional and controlled by image pull policies.
-   Roles via Compose profiles:
    - Controller: orchestrator, api_server, redis, llama_server,
        retriever.
    - Workers: worker_small, worker_micro, worker_big.
    - Single: union of controller + workers on one host. Use:
        `fluxibri up --role controller` (or
        `--role workers --controller <host>`).
-   Build coordinator (in progress): schedule Bake targets across
    workers; publish Prom metrics to surface bottlenecks.
    - First steps: minimal HTTP coordinator `cmd/build_coordinator`
        with `/v1/jobs` (submit) and `/v1/status` (poll) using the
        existing builder; Prometheus metrics via `pkg/metrics`
        (`build_jobs_total`, `build_duration_seconds`).
    - Next steps: adopt gRPC with streaming logs/cancel; worker agents
        executing targeted subsets (labels/platform); per‑target cache
        metrics via BuildKit progress; Redis Streams for fair
        scheduling.

Profiles (future work)

-   `fast-path`: registry caches only, provenance off (default dev).
-   `full-cache`: local+registry caches, provenance on (CI).
-   `ci-light`: registry cache `mode=min`, no local cache, slim
    attestations.

Remote Execution (gold standard)

The hummingbird drafts a jetstream; REAPI makes it steady.

-   Goal: Execute builds/tests remotely via Bazel Remote Execution API
    (REAPI) with a shared Remote Cache. Deterministic, scalable,
    architecture‑agnostic.
-   Components: Bazel client; Remote Cache; Remote Execution
    scheduler/workers (e.g., Buildbarn/Buildfarm). Toolchains
    containerised per platform.
-   Integration hooks:
    - Orchestrator as external scheduler: translates Fluxibri jobs →
        REAPI Operations; labels/constraints for arch/locality; streams
        logs/status.
    - Honeybadger policy: budgets and SLOs shape placement (arch,
        cache affinity), throttling (cgroups), and time windows; cost =
        f(ETA, energy, queueAge, cacheHit).
-   First step: enable Remote Cache only (Bazel without RE) for
    immediate gains; add RE later for full offload.
-   Discovery & security: overlay network (WireGuard/Tailscale), mTLS
    between components; static seeds or Consul/etcd TTL heartbeats for
    node presence; no L2 broadcast in coworking LANs.

Dynamic Discovery (overlay) Wings flick; nodes find each other by pulse
and key.

-   Identity: overlay pubkey + labels (arch, cores, mem, tags).
-   Buildx node attach: `infra/nodes.yaml` supports
    `endpoint: ssh://user@host` for secure builder federation over the
    overlay (no Docker TCP ports exposed).
-   Discovery modes:
    - Static list: `infra/nodes.yaml` (simple, stable).
    - Registry: Consul/etcd/Redis with TTL heartbeats; metrics
        (CPU/RAM, cache hit, energy) included.
    - Gossip: Serf/SWIM over overlay; one seed node bootstraps.
-   Transport: gRPC over overlay; mTLS (SPIFFE optional); strict port
    allow‑list.
-   Scheduling: central coordinator assigns jobs per labels/metrics;
    preemption/backoff; cache‑affinity to minimise cold starts;
    energy‑aware throttling for Pi vs. laptop.

Takeaway: Near‑metal robustness comes from an authenticated overlay,
explicit discovery, and a clear execution API (REAPI).
Orchestrator/Honeybadger sit above as policy and placement---Fluxibri's
wings with a headwind budget.
