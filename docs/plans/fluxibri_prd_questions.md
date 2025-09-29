---
title: Fluxibri PRD Question Set
summary: Consolidated questions to scope, design, and validate the Fluxibri PRD.
updated: 2025-09-29
---

*A small hummingbird circles the scope; we dive into specifics.*

**Vision & Scope**
- Vision: What concrete promise does Fluxibri make (local, private, energy‑efficient) and how will we verify it?
- Answer: these are the 3 core promises yes, we want to verify it with energy usage measurement mechanisms and local llm model installations and usage and optimizing the llm models and RAG for local installation on various machine sizes and plattforms. 
- Target state: Which tasks must Fluxibri reliably support in 12–18 months (not just experimental)?
- Answer: reliable energy management, bare-metal resource optimization of GPU and CPU interference, lokal RAG, multiple LLM use-cases and MoE LLM concept. 
- Out‑of‑scope: Which use cases are explicitly excluded from early releases?
- Answer: out of scope is a comprehensive UI. Fluxibri is the plattform for AI services, it can be accessed via Cline in VS Code or CLI. 

**Users & Use Cases**
- Primary users: Who are the core users (makers, SMB IT, research, edge/IoT) and their jobs‑to‑be‑done?
- Answer:makers, SMB, edge AI, these are very valuable primary users, but prosumers are a good fit as well, as well as creative people who like to have the peace of mind on not wasintgenergy for cloud AI and losing the privacy of their ideas. 
- Priority flows: Which 3–5 end‑to‑end workflows (local RAG, batch answers, chat assistant, evaluation) are highest priority?
- Answer: Priority from 1 (high) to low (3): 2. local RAG, 1. llm MoE distributed interference orchestration (GPU/CPU on various hardware in the network), 3. Fluxibri CLI, 3. Cline Integration
- Offline modes: Which operations must work fully offline and with what degradation rules?
- Answer: Only interference (CPU, GPU need to be offline, crawling and internet research modules are optional), Plugins and API access (i.e. Office 365, etc.) are optional aswell

**Value & Success**
- Value KPIs: Which metrics define success (e.g., Recall@10, P90 latency, tokens/Joule, time saved)?
- Answer:
  - Energy efficiency: Joules/token and Joules/request per tier stay within ±10% of eco/balanced/performance baselines while Honey Badger honours ENERGY_MODE and Energy Manager inputs.
  - Cluster availability: NodeRegistry retains ≥99.5% of active workers across 24 h soak runs; disconnected workers rejoin within 60 s via keepalive/backoff defaults.
  - Workload fit: ≥95% of scheduled jobs land on preferred tiers/backends for their declared role (voice, chat, code, science) when cache state permits.
  - Build throughput: Distributed build coordinator completes multi-arch images in ≤1.2× the single-node baseline while streaming logs and cancellation events to operators.
- Release gates: What quantitative thresholds are release‑blocking (e.g., P90<1.5s, Recall@10≥0.85 on reference corpus)?
- Answer:
  - Registry hardening: default keepalive/backoff parameters plus health probes show <0.5% false evictions under simulated packet loss, and observability surfaces heartbeat lag within 30 s.
  - Overlay discovery: WireGuard/Tailscale bootstrap with Consul/etcd TTL heartbeats recovers from overlay loss by falling back to infra/nodes.yaml without manual edits; failover completes in <3 min.
  - Scheduler policies: voice/chat/code/science profiles pass integration tests that assert tier selection, cache warm routing, and backend compatibility in ≥19/20 seeded scenarios.
  - Build coordinator: gRPC streaming and cancel support deliver build status to at least two remote workers with <2 s lag and abort jobs cleanly across agents when requested.

**System & Architecture**
- Platforms: Which hardware is officially supported (Ubuntu amd64, Raspberry Pi 5/arm64, Jetson, RTX GPUs)?
- Answer: MVP: Ubuntu, Raspi 5, RTX/AMD CPUs, secondary jetson or similar devices
- Deployments: Which deployment modes are first‑class (devstack/Docker Compose, bare‑metal CLI; Kubernetes later)?
- Answer: Bare-metal CLI (fluxibri up) stays primary, but multi-node Compose stacks with role profiles (--role controller|workers|single) graduate to first-class support. Optional overlay bootstrapping (WireGuard/Tailscale) ships for distributed fleets, while Kubernetes remains a later milestone once the registry/gossip primitives settle.
- Interfaces: Which APIs/protocols are stable for external use (gRPC, Redis‑Stack, WebUI) and which remain internal?
- Answer: Externally supported: Fast-HTTP API plus CLI/TUI entry points. Stable internal APIs include NodeRegistry gRPC (RegisterNode, Heartbeat, UpdateHardwareInfo, HealthCheck), build coordinator streaming RPCs, and Honey Badger scheduling endpoints. Redis stays orchestration glue; WebRTC is internal until multi-party UX stabilises.

**Warp‑Core Retrieval**
- Storage design: Do we standardize on YCbCr storage (MP4 frames) + √N context tree, and do we keep FAISS/Parquet as fallback?
- Answer: yes i would like to implement and make Warp-Core default, I stil lsearch for an fallback alternative, which makes sense for Fluxibri until Warp-Core is ready
- Durability: What durability/rebuild strategy applies for the MP4 store (index rebuild, checksums, backups, compaction)?
- Answer: i need to work on this still, make suggestions
- Quality tiers: When do we switch from Y‑only to Y+CbCr (heuristics/thresholds, recall targets, energy budget coupling)?
- Answer: i need to still work on this answer

**Honey Badger Orchestrator**
- Objective: What’s the primary scheduling objective (energy budget, latency SLA, cost) and the tie‑break order?
- Answer: energy budget is the highest priority, if not enough energy is available for the task the user need to be informed or the task needs to be paused, skipped or canceled. the user can decide on what to do if the renewable energy is not available and electricity need to be bought from the net
- Telemetry: Which metrics are collected (NVML power, mJ/token, temperature, RAM) and how do they influence decisions?
- Answer: Registry heartbeats carry tier, cache warmness, backend labels, Joules/token, GPU watt draw, temperature bands, and uptime. Honey Badger weights ENERGY_MODE plus telemetry to prioritise eco workers during deficits, promote performance tiers when voice/chat latency nears P95, and exports Prometheus counters (flux_nodes_active, flux_tokens_per_joule, flux_scheduler_profile_active).
- Faults: What recovery/retry policy applies for worker crashes or GPU overload (backoff, circuit breaker, task reroute)?
- Answer: gRPC keepalive/backoff defaults detect dead workers within ~60 s, mark nodes degraded, and reroute queued jobs to warm peers. TTL eviction (Redis/Consul) clears stale entries, while the scheduler retries once per backend tier before emitting a DEGRADED event; circuit breakers cap consecutive failures per node and require a passing health probe before re-entry.

**Models & Quality**
- Defaults: Which base/micro models ship out‑of‑the‑box (e.g., Gemma‑3n E2B) and with what licenses?
- Answer: we could make a updated research on best fitting models
- Evaluation: Which datasets/benchmarks run continuously (HotpotQA, NQ, MS MARCO) and which test tags (`unit`, `integration`, `benchmark`) apply?
- Answer: i have not yet a idea on what this is, please make suggestions

**Security & Privacy**
- Data boundaries: What data can be processed locally vs. external; is “strictly local” a hard requirement for defaults?
- Answer: local storage is always the primary target
- Secrets/TLS: What are the minimum defaults for TLS and secrets (Redis password, gRPC certificates) in dev and prod?
- Answer: i do not yet have anaswers for this question, make suggestions
- PII/GDPR: What deletion, logging, and consent requirements must be met, and where are they enforced?
- Answer: a lokal installation does not need this, but make suggestions for handling this. 

**UX & Configuration**
- Interfaces: Which UIs are primary (CLI, WebUI demo server, API) and which remain developer‑only?
- Answer: CLI and Cline in VS Code, a web ui will be available when these two points are done
- Config surface: Which `.env`/CLI flags are stable and user‑facing (e.g., `MICRO_MODEL_REPO`, `REDIS_*`, `--start-model-server`)?
- Answer: Stabilise `FLUXIBRI_OVERLAY_PROVIDER`, `FLUXIBRI_REGISTRY_BACKEND` (redis|consul|file), `ENERGY_MODE`, `SCHEDULER_PROFILE`, `BUILD_COORDINATOR_ENDPOINT`, and `QUICKSTART_STACK_PLATFORMS`. CLI exposes `fluxibri nodes list|watch`, `fluxibri orchestrator set-scheduling <profile>`, and `fluxibri energy budget --set` for runtime control.
- Onboarding: What is the “happy path” (Quickstart, `setup_fluxibri.sh`, `devstack`) and how do we measure friction?
- Answer: the root readme is the single point of truth and happy path

**Distribution & DevOps**
- Installation: Which installation methods are supported (scripted setup, container images, package managers later)?
- Answer: lokal installation with go scripts and shell scripts. later: formal installation setup wizard
- Quality gates: Which CI checks are mandatory (`pre-commit`, lint, `CGO_ENABLED=1 go test -tags llama`, coverage thresholds)?
- Answer: Require `make precommit`, `make test` (llama tag when hardware permits), plus integration suites that simulate registry failover, scheduler profile routing, overlay loss, and build coordinator cancel flows. Canary cluster smoke tests must pass before promoting images.
- Multi‑arch: Which build matrices (amd64/arm64) and artifacts do we publish and where (registry, releases)?
- Answer: Publish amd64 and arm64 images with role-specific tags (controller, worker, build-agent). The distributed build coordinator drives Buildx across joined workers, pushing immutable digests to the internal registry; release bundles include overlay bootstrap manifests and Consul schemas.

**Legal & Governance**
- Licensing: What license applies to code/models/weights and which third‑party licenses are sensitive?
- Answer: make usefull suggestions, atm i consider open source
- Branding/docs: Which Brand Vision and Writing Style Guide rules are mandatory for user‑facing content?
- answer there are some branding topics available. 

**Risks & Roadmap**
- Key risks: What technical risks (GPU decode path, √N tree scaling, Redis bottlenecks) and their mitigations?
- Answer: Risks include registry churn under flaky networks (mitigate with health probes and gossip fallback), overlay bootstrap complexity (ship scripted enrolment plus rollback to LAN-only nodes.yaml), scheduler misrouting when telemetry is stale (guard with expiry timestamps and conservative fallbacks), and build coordinator overload (rate-limit concurrent jobs and enforce cancel watchdogs). Redis saturation is offset by optional Consul/etcd backends and Prometheus capacity alerts.
- Milestones: What phases lead to GA (MVP → Beta → 1.0) with clear exit criteria?
- Answer:
  1. Registry hardening MVP: keepalive/backoff defaults, heartbeat metadata expansion, CLI `nodes list`, dashboard coverage; soak tests show <0.5% false evictions.
  2. Overlay discovery Beta: WireGuard/Tailscale bootstrap, Consul/etcd TTL heartbeats, documented fallback to `infra/nodes.yaml`, scheduler profiles exercised on a three-node canary.
  3. Scheduler & build coordinator release: role-aware scheduling with energy feedback, gRPC streaming build coordinator (cancel + platform labels), multi-node operations guide published, CI integration tests for disconnects/build cancels green.

*Takeaway: Answering these items yields a crisp PRD with measurable goals, explicit scope, and a testable delivery plan.*
