---
title: "Build Optimization & Refactor Plan"
summary: "Roadmap to faster, sturdier builds"
updated: 2025-09-06
---
On swift wings we trim the air; fewer gusts, more glide.

This plan aligns build improvements with the PRD. It prioritises cache stability, image size, and developer velocity while keeping the pipeline simple.

Takeaway: Bias toward registry-backed caches, unify Bake/Compose usage, and make heavy targets lean and predictable.

Phase 1 — Stabilise caches (Done / In flight)
- ✔ Pre-create Buildx cache layout + index stubs in CLI builder.
- ✔ Default to registry caches when `REGISTRY` is set; auto `CACHE_TAG=cache`.
- ✔ Move `worker_micro` to Bake + image pull in Compose.
- ✔ Keep `llama-build` as `cacheonly` Buildx context (no remote pulls/pushes).

Phase 2 — Simplify knobs (Short term)
- Add `CACHE_LOCAL=0/1` to disable local caches per run (defaults to 1 on SSD, 0 on slow disks/CI).
- Add `COMPOSE_BAKE=true` presets so Compose always delegates to Bake with the right contexts.
- Bake profiles: `fast-path` (registry cache only), `full-cache` (local+registry), `ci-light` (no local cache, reduced attestations).

Phase 3 — Image size & speed (Short term)
- Base images: adopt minimal distroless per service, split tooling into separate layers for dev vs. runtime.
- Layer reuse: deduplicate common Go toolchain stages across services.
- Disable attestations by default in dev to shave export time; keep in CI.

Phase 4 — Concurrency & resources (Mid term)
- Per-target concurrency: tune Bake to limit parallel heavy exports.
- BuildKit config: expose memory/GC tuning via env for disk‑bound machines.
- Metrics: export cache hit/miss, export times, and bytes written; provide Grafana board.

Phase 5 — DX & Docs (Mid term)
- Single `fluxibri build profile <name>` to apply presets.
- Expand Build Performance Guide with realistic benchmarks and knobs per hardware class.
- Samples for remote shared registry caches across a k3s dev cluster.

