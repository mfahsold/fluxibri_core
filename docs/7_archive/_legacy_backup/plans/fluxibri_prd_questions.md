---
title: Fluxibri PRD Question Set
summary: Consolidated que**Models &**Security & Privacy**
- Data boundaries: What data can be processed locally vs. external; is "strictly local" a hard requirement for defaults?
- Answer: local storage is always the primary target
- Secrets/TLS: What are the minimum defaults for TLS and secrets (Redis password, gRPC certificates) in dev and prod?
- Answer: In standard dev environment, Fluxibri runs locally and "air-gapped", yet we establish security defaults. TLS is optionally supported for external APIs: gRPC server can be started with a certificate via configuration (intended for production deployments, including mTLS support for mutual authentication). In local Docker Compose setup, we forego TLS by default but only allow connections within the local network. Secrets like passwords and API keys are never hardcoded in code but read from .env. We auto-generate a strong random password for Redis during `fluxibri up`, distributed to all components in the compose setup. This password is stored in local .env, preventing foreign services from accessing. For production operation, we recommend setting own passwords/credentials and activating TLS for Redis—our stack is compatible with Redis TLS/ACL if an external Redis cluster is used. Similarly: If Fluxibri runs distributed across multiple nodes, communication should occur via VPN (WireGuard/Tailscale) or TLS-secured channels; we offer configuration options (e.g., certificate paths via ENV variables) and document this in the Deployment Guide. Overall motto: "Secure by default" where possible—secure defaults without user effort—and "Configurability" for stronger security in sensitive environments. Our quickstart auto-generates self-signed TLS certificates when absent and WORKER_INSECURE is not set, writing GRPC_CERT_FILE, GRPC_KEY_FILE, GRPC_CA_FILE, TLS_CERT, TLS_KEY entries to .env.local so Dev Up launches with secure defaults.
- PII/GDPR: What deletion, logging, and consent requirements must be met, and where are they enforced?
- Answer: Since Fluxibri primarily runs locally, personally identifiable data generally remains on user's machine—an advantage for Privacy by Design. Nonetheless, we observe data protection principles: Logging is implemented so sensitive content (like complete user prompts or answers) is not written to persistent logs by default, unless user activates verbose logging for debugging. Conversations are held in Redis store, which is volatile—a stack restart clears chat history by default. For use cases where longer-term storage is desired (e.g., chat history persistence), we provide clear deletion functions: e.g., a command `fluxibri purge history` that removes all stored chats/embeddings to honor right to be forgotten. When Fluxibri is deployed in enterprise environments, administrator can configure retention duration for data (e.g., automatic deletion after X days of inactivity). Additionally, all external integrations (e.g., web search, plugin access) are designed so no secret data leakage occurs—user must consciously enable such features and agree that content leaves local system. We verify GDPR compliance such that no unwanted personal data is collected or forwarded. Telemetry/metric data we collect (performance, utilization) contains no PII. Should an update check or similar be implemented in future, it happens anonymously. In summary: In default configuration, Fluxibri works completely offline and stores data only locally. For scenarios where certain data is collected (feedback loops, bug reports), we obtain consent and offer transparent options to view or delete this data. This ensures Fluxibri complies with Privacy by Default and Privacy by Design principles—a central promise to users in a locally installed AI solution.y**
- Defaults: Which base/micro models ship out‑of‑the‑box (e.g., Gemma‑3n E2B) and with what licenses?
- Answer: Out-of-the-box, Fluxibri ships with proven open-source models covering common use cases. Planned are at least two model sizes: (1) A small base model (~7B parameters) like Mistral 7B (Apache 2.0 licensed) for efficient CPU inference and general answers—serves as pico/micro tier, runnable on devices without high-end GPU. (2) A larger model (~13-20B parameters), e.g., Llama 2 13B Chat (Meta license, allows local use) for more complex conversations and higher answer quality—functions as small tier, optionally loaded when sufficient RAM/GPU available. Additionally, we evaluate specialized models for specific roles: e.g., code-tuned LLM (like CodeLlama 7B) for programming queries, or knowledge-focused models for scientific questions (WizardLM or similar). These could serve as big tier or on-demand loading. All pre-installed models are either open source or freely usable; for models with more restrictive licenses (e.g., Llama 2), our installer guides users through conditions and optionally handles Model Hub download without violating licenses. Important: AGPL compatibility is maintained—we distribute only models whose licenses permit this (Apache, MIT, etc.), while providing integration support for others (user downloads them). These default models cover the most common use cases (everyday chat, technical inquiries, coding) directly. Future: Mixture-of-Experts approaches are planned where multiple specialized models process a request in parallel—but in MVP we rely on the above single models per request, intelligently selected by the scheduler.
- Evaluation: Which datasets/benchmarks run continuously (HotpotQA, NQ, MS MARCO) and which test tags (`unit`, `integration`, `benchmark`) apply?
- Answer: Continuous evaluation of system quality occurs on multiple levels. We establish automated tests and benchmarks for retrieval and generation: (1) Retrieval performance: We use datasets like BEIR (Benchmark of IR), specifically MS MARCO for passage retrieval and Natural Questions (NQ) for Q&A, to regularly measure metrics like Recall@K, Precision@K, and MRR (Mean Reciprocal Rank). Goal: e.g., Recall@10 ≥ 85% on our reference documents. These tests run in a special benchmark test suite as they are extensive. Additionally, we have integration tests with smaller dummy datasets to ensure e.g., a known question finds its corresponding document in top results (regression test for retriever). (2) Generation quality: For end-to-end quality we leverage datasets like HotpotQA (for multihop reasoning) and our own collected chat transcripts. Here we evaluate metrics like factual accuracy/hallucination rate, e.g., via exact match on factual questions or manual review. Metrics like BLEU, ROUGE, BERTScore are used to evaluate changes to prompting or models. Since these generative metrics don't cover everything, we also rely on user feedback and (planned) a small-scale RLHF-like loop to incorporate qualitative feedback. We structure our tests by schema: unit tests check individual modules (e.g., embedding output correct, reranker score monotonic), integration tests check components together (e.g., retriever+reranker with mini-index), and end-to-end/benchmark tests check entire system under realistic conditions. The latter run approximately nightly to observe trends (e.g., whether a change increases answer latency or degrades hit accuracy). Important: reproducibility—since ANNs and LLMs can have stochastic effects, we fix random seeds where possible to keep results comparable. Evaluation results serve as release gates (as partially defined in PRD)—certain metric thresholds must be met before a release qualifies as "stable". Example: we want P90 latencies < 1.5s for simple prompt-answer interaction and Recall@5 > 80% on our knowledge base test set as minimum requirements. Overall, this evaluation concept ensures the system is optimized not just subjectively but also objectively at the right levers, and any quality problems are caught early.s to scope, design, and validate the Fluxibri PRD.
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
- Answer: We standardize on the YCbCr + √N approach as default for Warp-Core, with RediSearch as lexical fallback until Warp-Core reaches production stability. For persistenc: After each successful index build, we generate secure snapshots (.warp metadata + separate checksums for critical index components, currently implemented for Y-channel). On retriever startup, checksums are validated—if corruption is detected, the system automatically falls back to the last backup index or triggers a rebuild. We implement periodic compaction in the Memvid store: embedded video frames (especially delta frames) are regularly merged into MP4 to prevent fragmentation. Backup files (e.g., index_backup.warp) are created before major updates to prevent data loss. These measures ensure the vector store is robust against crashes and data errors: corrupted indices are detected and can be quickly replaced or reconstructed. Incremental delta ingest is planned: only changed files trigger re-embedding, with checksum comparison to detect modifications.
- Quality tiers: When do we switch from Y‑only to Y+CbCr (heuristics/thresholds, recall targets, energy budget coupling)?
- Answer: We use a heuristic approach to switch between fast Y-only retrieval and full Y+CbCr refinement based on context. Default: search runs on luminance channel (Y) which is extremely fast and delivers ~98% of relevant results. Chroma decoding of top-K candidates activates when high precision is required or sufficient resources are available. Triggers: In Performance mode (ENERGY_MODE=performance) or with complex questions, orchestrator always activates full refinement path for maximum answer quality. In Eco mode, system stays at Y-only unless initial hits are uncertain. A confidence score threshold (or distance) of top results influences the decision: if best hit is below ~0.8 similarity, we skip refinement (answer seems clear); if hits are scattered, we run refinement to potentially extract hidden relevant info from chroma signal. This switching is dynamically controlled by Honey Badger via NVML sampler: real-time power budget flows in—if sufficient GPU budget is free, we allow refinement; during bottlenecks or risk of exceeding watt budget, we stay at Y-only. This adaptive strategy achieves a good compromise: fast results without full decompression in most cases, and highest precision through additional detail evaluation in critical cases.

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
