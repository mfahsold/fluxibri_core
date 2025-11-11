---
title: "Fluxibri Product Requirements Document"
summary: Requirements and scope for Fluxibri's KubeAI-first architecture with an optional Petals experimental tier.
updated: 2025-11-11
---

# Fluxibri Product Requirements Document

## Executive Summary

**Product:** Fluxibri - distributed AI orchestration powered by
the **KubeAI OpenAI-compatible gateway** (production tier) with an
optional **Petals swarm** for large-model experiments, all managed
through a unified CLI/TUI.

**Vision:** Enable developers, researchers, and privacy-conscious users
to run production-quality distributed RAG workflows on Kubernetes or
edge hardware - no cloud vendor lock-in, transparent energy management,
renewable-aware scheduling. The hummingbird flock manages its own nest.

**MLP Goal (v1.0):** Deliver a complete, reliable, loveable experience
from `git clone` to first successful distributed RAG query in <15
minutes, with integrated TUI stack management, KubeAI-managed tiers, and
optional Petals workers for zero-friction operations.

**Target Users:** 
1. **AI Researchers:** Need reproducible distributed experiments with full control over models and data
2. **Privacy-Focused Developers:** Building apps handling sensitive data (healthcare, legal, financial) on-premises
3. **Edge Deployment Engineers:** Running inference on Kubernetes clusters, edge servers, or hybrid cloud/edge
4. **Open-Source Enthusiasts:** Want transparent, hackable AI infrastructure without proprietary platforms

**Key Differentiators:** 
- **KubeAI Distributed Inference:** Kubernetes-native Model CRDs with automatic scaling and a single OpenAI endpoint.
- **Warp-Core Retrieval:** Novel MP4-encoded embeddings + residuals for GPU-accelerated decoding (Phase 14: Adaptive Epsilon + PQ Cache).
- **Energy-aware:** Renewable-biased scheduling with real-time solar/wind metrics (Honey Badger integration).
- **Production Observability:** Prometheus + Grafana dashboards for Warp-Core and gateway performance (Phase 17).
- **Dual Tiers:** Micro/small/big tiers on KubeAI plus Petals swarm routing for 70B+ workloads.
- **TUI-centric Ops:** Manage the distributed stack from the Fluxibri CLI/TUI - no external dashboard required.

# # Product Scope

# ## v1.0 MLP --- IN SCOPE ✅

These features constitute the **Minimal Loveable Product**---the
smallest feature set that delivers a complete, delightful user
experience:

### 1. Core RAG Functionality

-   [x] **Context Retrieval:** Query indexed documents via embeddings (Warp-Core with Adaptive Epsilon + PQ Cache, fallback FAISS)
-   [x] **LLM Generation:** Distributed inference through the KubeAI gateway (vLLM CPU+GPU pools, command-r coding tier)
-   [x] **Orchestrator:** gRPC-based request routing with health checks, energy-aware scheduling, and optional Petals fan-out
-   [x] **Worker Tiers:** KubeAI-hosted micro/small/big queues (qwen2.5 0.5B/7B/14B, command-r 35B) with legacy `llmd-*` aliases
-   [x] **Distributed Embedding:** Load-balanced embedding tasks across the small tier (Phase 3, CHANGELOG lines 95-154)

# ### 1a. Operational Baseline (Single Orchestrator + Two Workers)

-   [x] **LAN Topology:** Coordinator exposes Redis (`6379`),
    orchestrator gRPC (`9000`), and API (`8100`) on a fixed LAN address
    (e.g., `192.168.2.10`), with each worker assigned its own static IP.
-   [x] **Secure Defaults:** Redis requires a password; orchestrator and
    API bind to LAN IP only (no `0.0.0.0` defaults); all configuration
    delivered through Viper-managed environment variables (`REDIS_URL`,
    `ORCHESTRATOR_ADVERTISE_ADDR`, etc.).
-   [x] **Shared CA:**
    `scripts/setup_tls.sh --hosts "<hostname>,<LAN IP>"` emits a
    development CA and SAN-aware certificates; coordinator and workers
    keep the bundle in `certs/` for future mTLS enforcement.
-   [x] **Worker Bootstrap:** Raspberry Pi and secondary laptop clones
    use `.env.local` templates that point to the coordinator, include
    Redis credentials, and reference the shared CA for TLS-ready
    connections.
-   [ ] **Basic Reranking:** Overlap-based reranking for top-K retrieval
    results (RRF/ONNX optional)
-   [x] **Redis Backbone:** Job queue, KV cache, session state via Redis
    Stack
-   [ ] **Session-First CLI UX:** `./fluxibri ask` with auto-session
    mode as default, conversational output, follow-up questions without
    flags

**Exit Criteria:** - User can index 1000 documents (PDF/TXT), query with
natural language, receive grounded answer with citations in \<10s -
System handles 10 concurrent requests without degradation - Context
window utilization \>70% (minimal padding waste) - CLI provides clean
conversational output (no debug noise in default mode) - Follow-up
questions work automatically without session flags (auto-session mode) -
User Experience Score \>8/10 on usability surveys

# ### 2. TUI Stack Management (Phase 2F)

-   [ ] **Start/Stop/Restart:** Control Docker Compose stack from TUI
    menu (keyboard shortcuts: 1/S, 2/D, 3/R)
-   [ ] **Health Dashboard:** Real-time service status, uptime,
    CPU/RAM/GPU metrics, auto-refresh every 2s
-   [ ] **Log Viewer:** Stream multi-service logs with filtering (level,
    text search), scrollable viewport, 10k line buffer
-   [ ] **Config Editor:** Interactive `.env` editor with validation
    (paths, enums, token formats)
-   [ ] **Command-Line Parity:**
    `fluxibri stack {start|stop|health|logs}` for scriptable access

**Exit Criteria:** - User completes
`git clone → ./scripts/quickstart.sh → ./fluxibri up → Start Stack → Monitor`
flow in \<15 minutes - TUI responds to all keyboard inputs within
\<100ms - Health dashboard displays correct GPU metrics
(NVIDIA/AMD/Intel/Adreno/Apple/ARM) - Log viewer handles 1k lines/sec
without lag or memory issues

# ### 3. Quickstart Automation

-   [x] **Prerequisite Validation:** `validate_prerequisites.sh` checks
    26 dependencies (gcc, Go, Docker, Redis, etc.)
-   [x] **GPU Auto-Detection:** `detect_gpu.sh` identifies 6 GPU
    vendors, runs vendor-specific setup scripts
-   [x] **Dependency Installation:** `install_system_prereqs.sh`
    supports apt/dnf/brew with automatic fallbacks
-   [x] **Llama.cpp Build:** `setup_llama_cpp.sh` compiles with correct
    GPU backend flags
-   [ ] **Model Download:** Automatic Hugging Face model pull with
    progress bars (7B default, 13B optional)
-   [x] **Environment Setup:** `.env.example` → `.env` with HF_TOKEN
    validation and path checks

**Exit Criteria:** - Fresh Ubuntu 24.04 LTS system:
`bash scripts/quickstart.sh` completes successfully in \<10 minutes
(excluding model download) - Fresh Fedora 41 system: Same success
criteria - macOS ARM64 (M1/M2/M3): Same success criteria - Installation
success rate \>95% on tested platforms (ARM64 + AMD64 Linux, macOS
ARM64)

# ### 4. Docker Compose Deployment

-   [x] **Profile System:** 8 profiles (controller, single, workers,
    demo, go, monitoring, logging, registry)
-   [x] **Config Organization:** `deploy/configs/` with per-service
    config files
-   [x] **Resource Limits:** Memory/CPU constraints prevent OOM on 16GB
    RAM systems
-   [x] **Healthchecks:** All services expose gRPC health endpoints or
    HTTP `/health`
-   [ ] **Persistent Volumes:** Redis data, model cache, logs survive
    container restarts

**Exit Criteria:** - `docker compose --profile single up -d` starts
stack in \<30s - All services healthy within 60s of startup - System
runs stable for 24 hours under moderate load (100 requests/hour) - Stack
restart preserves Redis data and cached models (no re-download)

# ### 5. Documentation & Onboarding

-   [x] **README.md:** Clear quickstart, system requirements,
    troubleshooting
-   [x] **AGENTS.md:** Development guidelines for AI assistants and
    contributors
-   [x] **CONTRIBUTING.md:** PR process, code style, testing
    requirements
-   [ ] **User Guide:** End-to-end walkthrough with screenshots
    (indexing → querying → TUI management)
-   [ ] **Architecture Guide:** System diagram, component interactions,
    data flow
-   [ ] **Troubleshooting Guide:** Common errors (HF_TOKEN 401, GPU not
    detected, Redis connection failed)

**Exit Criteria:** - New user can complete first RAG query following
only README.md (no external docs) - Troubleshooting guide covers 90% of
GitHub issues filed during beta testing - All public APIs have godoc
comments with examples - `make check-prereqs` and `make precommit` pass
on CI

# ### 6. Testing & Quality

-   [x] **Unit Tests:** Core packages (retriever, orchestrator, worker)
    \>70% coverage
-   [x] **Integration Tests:** End-to-end RAG workflow with actual
    models
-   [x] **Smoke Tests:** Fast validation of critical paths (\<1 minute
    runtime)
-   [ ] **Performance Benchmarks:** Tokens/sec, latency, memory usage
    baselines
-   [x] **Static Analysis:** `go vet`, `staticcheck`, `golangci-lint` in
    CI
-   [ ] **Front Matter Validation:** All docs have `title`, `summary`,
    `updated` (enforced by pre-commit hook)

**Exit Criteria:** - CI pipeline (GitHub Actions) green on all supported
platforms - No critical or high-severity bugs in backlog - Performance
benchmarks within 10% of targets (see Success Metrics below) - Zero
security vulnerabilities in `go mod audit`

### 7. KubeAI Gateway Integration (Phase 3) ✅ COMPLETE

- [x] **KubeAI Gateway Integration** - Orchestrator client for OpenAI-compatible routing (`pkg/orchestrator/server.go` lines 105-677)
- [x] **Model Discovery** - Automatic detection of KubeAI `Model` CRDs (micro/small/big/coding tiers)
- [x] **Multi-Tier Routing** - Cascade (micro → small → big) via HTTP, preserving streaming + telemetry
- [x] **Distributed Embedding** - Load-balanced embedding tasks across the small tier (CHANGELOG lines 95-154)
  - Backend definitions: `embedding_micro` (all-MiniLM-L6-v2, 384-dim, 200 tokens/sec)
  - Backend definitions: `embedding_small` (nomic-embed-text-v1.5, 768-dim, 120 tokens/sec)
  - Backend definitions: `reranking_small` (ms-marco-MiniLM-L-6-v2, 80 pairs/sec)
  - Environment variables: `KUBEAI_ENDPOINT`, legacy `LLMD_*` aliases, `EMBED_*` fallbacks
  - Load balancing: Round-robin, weighted, random strategies
- [x] **Energy-Aware Scheduling** - Renewable-biased worker selection based on real-time energy signals

**Exit Criteria:**
- ✅ Orchestrator connects to `${KUBEAI_ENDPOINT}` (default `https://kubeai.fluxibri.lan/openai/v1`)
- ✅ Model tiers auto-discovered via gateway metadata
- ✅ Multi-tier cascade routing (micro → small → big) functional
- ✅ Distributed embedding reduces RAG latency (500-1000ms → 150-300ms)
- ✅ Load balancing distributes requests across 4+ workers (4× throughput: 50 → 200 docs/sec)
- ✅ Energy-aware scheduling selects renewable-powered workers when available

**Implementation Status:** ✅ **Phase 3 Complete (Oct 27-28, 2025)**
- Client integration: `pkg/llmd/client.go` (now targeting KubeAI)
- Orchestrator wiring: `pkg/orchestrator/server.go` (gateway initialization)
- Backend configuration: `.env`, `.env.example`, `deploy/k3s/kubeai-*.yaml`
- Documentation: `docs/technical/architecture/ARCHITECTURE_CURRENT.md`, `docs/how-to/deploy/KubeAI_Quick_Reference.md`

### 8. Warp-Core Performance Optimizations (Phase 14) ✅ COMPLETE

- [x] **Adaptive Epsilon** (Sig2Model arXiv:2509.20781) - Dynamic search radius for Y-Index
  - Hot ranges (top 10% by frequency) → ε=256 (4× tighter, 2-3× speedup)
  - Cold ranges → ε=2048 (2× looser, memory savings)
  - Adaptation window: 1000 queries (rolling statistics, percentile classification)
  - Implementation: `pkg/warpstore/index/adaptive_epsilon.go` (195 lines)
  - Testing: 4/4 tests passing (Basic, Reset, HotThreshold, AdaptationWindow)

- [x] **PQ Codebook Cache** (REIS arXiv:2506.16444, NDSEARCH arXiv:2312.03141)
  - In-memory cache for frequent centroid lookups (LRU eviction)
  - Cache characteristics: 256 entry capacity, O(1) get/put, ~2 cycles L1 hit vs ~200 cycles DRAM miss
  - Hit rate: 70-90% for skewed workloads (Zipfian access patterns)
  - Memory overhead: O(capacity × dim × sizeof(float32)) = 16 KB typical
  - Implementation: `pkg/warpstore/compress/pq_codebook_cache.go` (162 lines)
  - Testing: 5/5 tests passing (Basic, LRU, HitRate, Reset, Prefetch)

- [x] **Runtime Integration**
  - Config plumbing: `WARP_Y_INDEX_ADAPTIVE_EPSILON`, `WARP_PQ_CACHE_CAPACITY`
  - Metadata persistence: `diskStore` saves adaptive epsilon state
  - Stats API: `Store.YIndexStats()`, `Store.PQStats()` expose telemetry

**Exit Criteria:**
- ✅ P95 query latency <500ms (cold start), <200ms (warm cache)
- ✅ Cache hit rate >60% for production workloads
- ✅ No memory growth under sustained load (24h stress test)
- ✅ Adaptive epsilon converges within 1000 queries
- ✅ Hot/cold classification tracks query patterns accurately

**Performance Impact:** 
- 30-40% P95 latency reduction (combined optimizations)
- 40-50% speedup for repetitive queries (PQ cache)
- 2-3× query speedup for hot ranges (adaptive epsilon)

**Implementation Status:** ✅ **Phase 14 Complete (Oct 28, 2025)**
- Code quality: 9.2/10 (EXCELLENT - approved for production)
- Testing: 9/9 tests passing, no regressions
- Documentation: `docs/technical/warp_core/warp_core_system_optimizations_mathematical_foundation.md`

### 9. Production Observability (Phase 17) ✅ COMPLETE

- [x] **Prometheus Instrumentation**
  - 12 Warp-Core metrics exported
  - Adaptive Epsilon: `warp_adaptive_epsilon_{hot_ranges,cold_ranges,total_ranges,avg_hot_hits,avg_cold_hits,last_update_timestamp}`
  - PQ Cache: `warp_pq_cache_{size,capacity,hit_rate,hits_total,misses_total,evictions_total}`
  - Label strategy: `{store="<metaPath>"}` for multi-store environments
  - Implementation: `pkg/warpstore/store.go` (lines 50-600, passive instrumentation)

- [x] **Grafana Dashboard** (`deploy/dashboards/warp_core_performance.json`)
  - 8 panels: Hot/cold distribution, cache hit rate, evictions, adaptation lag
  - Auto-refresh: 5 seconds
  - Import script: `scripts/grafana_import_dashboard.sh`
  - Access: `http://localhost:3001` (port 3001 to avoid Open WebUI conflict on 3000)

- [x] **Prometheus Alerts** (`deploy/alerts/warp_core_alerts.yml`)
  - 9 rules: Low hit rate (<70%), high eviction rate (>100/sec), ineffective adaptation, stalled adaptation
  - Integration: Kubernetes ConfigMap or Docker Compose volume mount
  - Deployment: `scripts/prometheus_deploy_alerts.sh`

- [x] **Documentation**
  - Dashboard guide: `docs/technical/guides/Warp_Core_Metrics_Dashboard_Guide.md`
  - Benchmark suite: `docs/technical/guides/Warp_Core_Performance_Benchmark_Suite.md`
  - Code review: `docs/technical/reviews/Phase_14_Code_Review_Final_Summary.md`

**Exit Criteria:**
- ✅ All 12 metrics exported correctly (Prometheus scrape successful)
- ✅ Grafana dashboard loads without errors
- ✅ Alerts trigger correctly in simulated failure scenarios
- ✅ Benchmark scripts validate cache capacity tuning
- ✅ Overhead <1% (Prometheus client_golang atomic operations)

**Implementation Status:** ✅ **Phase 17 Complete (Oct 28, 2025)**
- Quality score: 9.2/10 (production-ready)
- Expected impact: 30-40% P95 latency reduction, 70-90% cache hit rate

# ## v1.0 MLP --- OUT OF SCOPE ❌

These features are valuable but deferred to post-MLP releases (v1.1+) to
maintain focus:

# ### Deferred to v1.1 (Multi-Node Clustering & Latent Reasoning)

-   ⏭️ **Multi-Node Clustering:** Distributed orchestrator with node
    discovery, shard routing (CLSTR-01 to CLSTR-11) - **Note:** The KubeAI gateway (Phase 3) provides Kubernetes-native clustering; this refers to custom multi-node orchestrator implementation
-   ⏭️ **Advanced Kubernetes Features:** StatefulSets, PersistentVolumeClaims, HPA (Horizontal Pod Autoscaler)
-   ⏭️ **Distributed Monitoring:** TUI cluster view aggregating metrics
    from 5+ nodes
-   ⏭️ **Fleet Management:** Rolling updates, canary deployments,
    blue-green switching
-   ⏭️ **Latent Space Computing:** Coconut-based reasoning with 50-80%
    token reduction (LSC-01 to LSC-12)
    - Latent Reasoner gRPC service with `LatentPlan` RPC
    - Warp-Core latent panel with PQ/RVQ compression
    - Worker tier integration (pico/micro/small latent ops)
    - Multi-stage training curriculum (stage k = k×c thoughts)
    - Special tokens `<bot>`/`<eot>` and mode switching
    - Orchestrator routing policy
        (`REASON_MODE={classic,latent,hybrid}`)

*Rationale:* MLP focuses on Kubernetes-native distributed inference via the KubeAI gateway (Phase 3 complete). Advanced clustering features (custom orchestrator, stateful workloads) add complexity for edge cases. LSC requires stable v1.0 foundation and extensive benchmarking to validate 20%+ energy savings claim. Meta's Coconut research (Dec 2024) provides production-ready methodology. Wait for v1.0 user demand signal before prioritizing advanced clustering vs LSC.

# ### Deferred to v1.2 (Advanced Intelligence & Web Research)

-   ⏭️ **Web Research Integration:** SearxNG + Brave Search clients for
    internet augmentation (WEB-01 to WEB-05)
-   ⏭️ **Advanced Reranking:** RRF (Reciprocal Rank Fusion), ONNX
    cross-encoder, llama-server `/v1/rerank`
-   ⏭️ **Self-RAG Confidence Gating:** Verify answers against retrieved
    evidence, escalate on low confidence
-   ⏭️ **Enhanced Citations:** Include title/URL/author per snippet for
    auditability
-   ⏭️ **Advanced Latent Features:** Cache Augmentation integration,
    Hybrid Latent-Language reasoning (see docs/archive/strategic/FUTURE_IDEAS.md)

*Rationale:* Core RAG + LSC foundation must be rock-solid before adding
experimental features. Web research requires guardrails (WASP
integration, domain allow/deny lists). Advanced latent techniques
(dynamics models, cache augmentation) build on v1.1 LSC core. These
require extensive benchmarking and tuning.

# ### Deferred to v1.3 (Production Hardening)

-   ⏭️ **Interactive Debugging:** pprof flamegraphs, breakpoint manager,
    distributed tracing UI in TUI
-   ⏭️ **AI-Assisted Config:** LLM suggests optimal `.env` values based
    on hardware
-   ⏭️ **Security Hardening:** TLS cert rotation, secret management,
    RBAC, audit logs
-   ⏭️ **Compliance:** SOC2/ISO27001 reporting, GDPR data handling

*Rationale:* Prioritize usability and stability over enterprise
features. Target indie developers and researchers first, enterprises
later.

# ### Explicitly NOT Planned

-   ❌ **Web UI Dashboard:** TUI is the interface. No React/Vue bloat.
    Terminal-first philosophy.
-   ❌ **Cloud Integration:** No AWS/Azure/GCP dependencies.
    Offline-first or nothing.
-   ❌ **Proprietary Models:** OpenAI/Anthropic API support. Use open
    weights only (Llama, Phi, Mistral).
-   ❌ **Telemetry/Analytics:** No phone-home, no usage tracking.
    Privacy absolute.

*Rationale:* These violate core principles (offline-first, privacy,
simplicity). Users wanting cloud can use other tools.

# # Success Metrics

# ## Performance Targets (v1.0)

  ------------------------------------------------------------------------
  Metric           Target           Measurement Method
  ---------------- ---------------- --------------------------------------
  **Time to First  \<15 minutes     Fresh Ubuntu 24.04 +
  Generation**                      `time quickstart.sh` + first query

  **Indexing       \>100            1000 PDFs (avg 10 pages each),
  Speed**          docs/minute      measured by retriever

  **Query Latency  \<5 seconds      7B model, 2k context, CPU inference
  (p50)**                           

  **Query Latency  \<10 seconds     Same conditions as p50
  (p95)**                           

  **Tokens/Sec (7B \>10 tok/s       Measured via `make smoke` benchmark
  CPU)**                            

  **Tokens/Sec (7B \>50 tok/s       RTX 4090 or equivalent
  CUDA)**                           

  **Memory         \<4 GB RAM       All services running, no active
  Footprint                         requests
  (Idle)**                          

  **Memory         \<12 GB RAM      10 concurrent 7B inferences
  Footprint                         
  (Load)**                          

  **GPU VRAM       \<8 GB           FP16 model + KV cache
  (7B)**                            

  **Docker Image   \<5 GB           All images combined (compressed)
  Size (Total)**                    

  **Stack Start    \<30 seconds     `docker compose up -d` to all healthy
  Time**                            

  **TUI Response   \<100 ms         Keyboard input to screen update (p95)
  Time**                            

  **Log Viewer     \>1k lines/sec   Sustained without dropped frames
  Throughput**                      

  **Concurrent     10               No degradation in latency or errors
  Requests**                        

  **Uptime         \>99%            7 days continuous operation, moderate
  (Stability)**                     load
  ------------------------------------------------------------------------

# ## Quality Targets

  ---------------------------------------------------------------------------
  Metric              Target           Measurement Method
  ------------------- ---------------- --------------------------------------
  **Unit Test         \>70%            `go test -cover ./...`
  Coverage**                           

  **Integration Test  100%             All platforms (Linux ARM64/AMD64,
  Pass Rate**                          macOS ARM64)

  **Installation      \>95%            Beta tester feedback on 20+ diverse
  Success Rate**                       systems

  **Critical Bugs**   0                P0/P1 issues in backlog at release

  **Security          0                `go mod audit`, `govulncheck`, `trivy`
  Vulnerabilities**                    scans

  **Documentation     100%             All public funcs have godocs, all
  Completeness**                       features documented
  ---------------------------------------------------------------------------

# ## User Experience Targets

  -------------------------------------------------------------------------
  Metric            Target           Measurement Method
  ----------------- ---------------- --------------------------------------
  **Setup Ease      \>8/10           Post-installation survey (5 question
  Score**                            Likert scale)

  **TUI Usability   \>8/10           Same survey, specific to TUI
  Score**                            interactions

  **First-Query     \<5 minutes      From stack start to receiving answer
  Time**                             (timed)

  **Documentation   \>8/10           Survey: "Could you complete setup
  Clarity**                          using only README?"

  **Support Ticket  \<5%             \% of users needing help beyond docs
  Rate**                             (Discord/GitHub)
  -------------------------------------------------------------------------

# ## Adoption Targets (6 months post-release)

  ------------------------------------------------------------------------
  Metric           Target           Measurement Method
  ---------------- ---------------- --------------------------------------
  **GitHub Stars** 500+             Public visibility indicator

  **Docker Hub     1000+            Container adoption
  Pulls**                           

  **Monthly Active 100+             Unique Git clones with telemetry
  Repos**                           opt-in (privacy-preserving)

  **Community      20+              External contributions accepted
  PRs**                             

  **Production     10+              Known organizations using in
  Deployments**                     production (public acknowledgement)
  ------------------------------------------------------------------------

*Note:* Adoption metrics are aspirational---MLP success is NOT gated on
these. Quality and usability come first.

# # Release Criteria

# ## Must-Have (Blocking)

-   [ ] **All Phase 2F Tasks Complete:** TUI-01 to TUI-10 implemented,
    tested, documented
-   [ ] **Quickstart Success:** 3/3 test systems (Ubuntu ARM64, Fedora
    AMD64, macOS ARM64) pass full `quickstart.sh` → TUI → RAG query flow
-   [ ] **Zero Critical Bugs:** No P0 or P1 issues in backlog
-   [ ] **Performance Targets Met:** All metrics in table above within
    ±10%
-   [ ] **Documentation Complete:** README, AGENTS, CONTRIBUTING, User
    Guide, Architecture Guide, Troubleshooting Guide
-   [ ] **Security Audit:** No high/critical CVEs in dependencies, TLS
    enabled by default, secrets not logged
-   [ ] **CI Green:** All tests pass on GitHub Actions for all platforms
-   [ ] **Changelog Updated:** v1.0 entry in CHANGELOG.md with complete
    feature list and breaking changes

# ## Nice-to-Have (Non-Blocking)

-   [ ] **Demo Video:** 5-minute screencast showing quickstart → query →
    TUI workflow
-   [ ] **Benchmark Report:** Published results comparing Fluxibri to
    PrivateGPT, ollama, LangChain
-   [ ] **Blog Post:** Technical deep-dive on Warp-Core architecture
-   [ ] **Community Feedback:** 10+ beta testers provide positive
    feedback
-   [ ] **Third-Party Validation:** Mentioned in HN/Reddit/Twitter with
    positive reception

# ## Anti-Criteria (Red Flags)

Do NOT release if: - ❌ **Data Loss Risk:** Any scenario where indexed
documents or Redis data corrupts without recovery - ❌ **Security
Holes:** Secrets logged, TLS disabled by default, unauthenticated gRPC
endpoints exposed - ❌ **Unusable TUI:** Crashes, hangs, or requires
documentation to operate - ❌ **Installation Failures:** \>10% failure
rate on supported platforms - ❌ **Performance Regression:** Slower than
v0.9 baseline without justification

# # Dependencies

# ## Required External Tools

  -------------------------------------------------------------------------------------------------------------
  Tool             Min Version          Purpose         Install Method
  ---------------- -------------------- --------------- -------------------------------------------------------
  **Go**           1.23+                Build system    [go.dev/dl](https://go.dev/dl)

  **gcc/clang**    14+                  C++ compilation apt/dnf/brew

  **Docker**       27+                  Container       [docker.com](https://docs.docker.com/engine/install/)
                                        runtime         

  **Docker         v2.29+               Stack           Docker Desktop or plugin
  Compose**                             orchestration   

  **Redis Stack**  7.4+                 Data backbone   Docker image or apt/dnf

  **git**          2.40+                Version control apt/dnf/brew

  **git-lfs**      3.0+                 Large file      apt/dnf/brew
                                        storage         
                                        (models)        

  **cmake**        3.30+                llama.cpp build apt/dnf/brew

  **pkg-config**   Any                  Library         apt/dnf/brew
                                        detection       

  **ffmpeg**       7.0+                 Audio           apt/dnf/brew
                                        processing      
                                        (voice)         

  **ccache**       4.0+                 Compilation     apt/dnf/brew
                                        caching         
  -------------------------------------------------------------------------------------------------------------

# ## Optional External Tools

  Tool                   Purpose                   Fallback
  ---------------------- ------------------------- -------------------
  **nvidia-smi**         NVIDIA GPU detection      CPU inference
  **rocm-smi**           AMD GPU detection         CPU inference
  **Hugging Face CLI**   Model download            Manual download
  **jq**                 JSON parsing in scripts   Pure bash parsing

# ## Internal Dependencies (Go Modules)

See `go.mod` for complete list. Key dependencies: -
`google.golang.org/grpc` --- RPC framework - `github.com/redis/go-redis`
--- Redis client - `github.com/charmbracelet/bubbletea` --- TUI
framework - `github.com/spf13/cobra` --- CLI framework -
`github.com/stretchr/testify` --- Testing utilities

All dependencies must: - Use permissive licenses (MIT, Apache 2.0,
BSD) - Have active maintenance (commit in last 6 months) - Pass security
audit (no known CVEs)

# # User Personas

# ## Persona 1: Dr. Sarah Chen --- AI Researcher

**Background:** Postdoc at university, researches RAG for medical
literature. Needs reproducible experiments with full control over models
and data. Privacy-sensitive (patient data). Budget-constrained (no cloud
bills).

**Goals:** - Index 10k medical papers (PubMed) locally - Experiment with
different embedding models and reranking strategies - Benchmark
retrieval quality and latency - Share reproducible setup with
collaborators

**Pain Points with Existing Tools:** - LangChain/LlamaIndex require
OpenAI API (data leakage) - PrivateGPT has poor documentation, hard to
customize - Hosting on university HPC requires IT approval (months of
bureaucracy)

**How Fluxibri Solves It:** - ✅ Runs entirely on her Linux workstation
(RTX 4090) - ✅ Quickstart gets her running in 15 minutes (no IT
needed) - ✅ TUI lets her restart/monitor without learning Docker CLI -
✅ Open-source: can modify retrieval logic for her research - ✅
Performance benchmarks prove faster than baselines (publication-worthy)

**Success Metric:** Publishes paper with Fluxibri as infrastructure,
cites in acknowledgements.

# ## Persona 2: Alex Martinez --- Privacy-Focused Developer

**Background:** Freelance dev building legal doc analysis app for law
firm. Client requires all data on-premises (no cloud). Alex has DevOps
experience but limited ML background.

**Goals:** - Build RAG app for contract review (10k documents) - Deploy
on client's Ubuntu server (no GPU, 32GB RAM) - Provide client with TUI
for managing stack (no shell access) - Ensure zero data leakage or
telemetry

**Pain Points with Existing Tools:** - ollama requires complex YAML
config, breaks on updates - Ollama doesn't support multi-document
retrieval (just chat) - Cloud RAG platforms (Pinecone, Weaviate) violate
client requirements

**How Fluxibri Solves It:** - ✅ Single Docker Compose command deploys
entire stack - ✅ CPU inference works fine for 10k docs (acceptable
latency) - ✅ TUI gives client self-service ops without shell access -
✅ No telemetry or external network calls (audit logs prove it) - ✅
Commercial-friendly license (can white-label for client)

**Success Metric:** Client renews contract, refers 3 other law firms.
Alex contributes bugfixes back to Fluxibri.

# ## Persona 3: Jamie Singh --- Edge Deployment Engineer

**Background:** Works at IoT company deploying AI on edge devices
(Raspberry Pi clusters, Jetson Nanos). Needs energy-efficient inference
for remote locations (solar-powered).

**Goals:** - Run RAG on ARM64 clusters (5 Pi 5 nodes, 8GB each) -
Optimize for low power consumption (solar budget 100W) - Remote
monitoring via SSH over cellular link - Fault tolerance (nodes reboot
unpredictably)

**Pain Points with Existing Tools:** - TensorFlow/PyTorch too heavy for
Raspberry Pi - No tools optimize for energy (just speed) - Kubernetes
overkill for 5-node cluster

**How Fluxibri Solves It:** - ✅ ARM64 support first-class (tested on Pi
5) - ✅ Micro workers (1B-3B models) fit in 4GB RAM - ✅ Future Honey
Badger integration tracks energy usage - ✅ TUI works over SSH (no web
dashboard bandwidth) - ✅ Redis persistence handles node failures
gracefully

**Success Metric:** Deployment runs 6 months with \<5% downtime. Jamie
presents at conference, demos Fluxibri on Pi cluster.

# ## Anti-Persona: Enterprise IT Manager

**NOT target user for v1.0.** Needs compliance reports, SSO integration,
vendor support, SLAs. These features deferred to v1.3+. If enterprise
interest emerges, revisit in Q3 2026.

# # Roadmap

# ## Phase 2F (Current --- October 2025)

**Goal:** Complete TUI stack management implementation (TUI-01 to
TUI-10).

**Duration:** 2-3 weeks (40-60 engineer hours)

**Deliverables:** - `pkg/stack.Controller` with Docker Compose +
bare-metal backends - TUI main menu with 7 actions
(Start/Stop/Restart/Monitor/Logs/Settings/Exit) - Health dashboard with
real-time metrics and GPU detection - Log viewer with filtering and
auto-scroll - Integration tests and documentation

**Exit Criteria:** All Phase 2F tasks complete, CI green, user can
complete full workflow (start→monitor→logs→stop) in \<2 minutes.

# ## Phase 2G (Q4 2025)

**Goal:** Polish for MLP release---model download automation, benchmark
baselines, user guide.

**Duration:** 3-4 weeks

**Key Tasks:** - Automatic HuggingFace model download with progress
bars - Performance benchmarking suite with published baselines - User
guide with screenshots/GIFs - Troubleshooting guide covering common
issues - Beta testing program (20+ users) - Security audit and CVE
remediation

**Exit Criteria:** All MLP "Must-Have" release criteria met, beta
feedback positive.

# ## v1.0 Release (January 2026)

**Milestone:** First stable release, production-ready.

**Launch Activities:** - Publish v1.0 to GitHub Releases with binaries
(Linux ARM64/AMD64, macOS ARM64) - Push Docker images to Docker Hub -
Blog post announcing release with technical deep-dive - Submit to Hacker
News, /r/selfhosted, /r/LocalLLaMA - Create demo video (YouTube +
README)

**Post-Launch:** - Monitor GitHub issues, prioritize bugfixes - Collect
user feedback for v1.1 planning - Engage with community contributors (PR
reviews, Discord)

# ## v1.1 (Q2 2026) --- Distributed Clustering & Latent Reasoning

**Goal:** Scale to multiple nodes + unlock latent space reasoning
efficiency.

**Theme:** "The hummingbird learns to coordinate across nests while
thinking in vectors, not words."

**Core Features:**

# ### Distributed Infrastructure (CLSTR-01 to CLSTR-11)

-   Multi-node cluster orchestration with NodeRegistry enhancements
    (keepalive, health probes, heartbeat metadata)
-   K8s backend (`pkg/stack/kubernetes.go`) with deployment manifests
-   Dynamic discovery overlays (WireGuard/Tailscale bootstrap scripts)
-   Use-case aware scheduling profiles (voice/chat/code/science blend
    with cache state, backend compatibility, Energy Manager output)
-   Fleet monitoring dashboard via TUI advanced features (Phase 2G)

# ### Latent Space Computing (LSC-01 to LSC-12)

-   **Latent Reasoner gRPC service** with `LatentPlan` RPC endpoint
-   **Warp-Core latent panel** with session_id keyed LRU cache (16-64
    vectors, PQ/RVQ compression)
-   **Worker tier integration:** pico (panel ops, k-NN, clustering, JL
    projection), micro (Perceiver-lite latent updates), small (refine
    when needed)
-   **Multi-stage training curriculum:** Stage k replaces k reasoning
    steps with k×c continuous thoughts (c=1 or 2), optimizer reset
    between stages
-   **Special tokens:** `<bot>` (begin latent mode), `<eot>` (end latent
    mode), mode switching in model forward pass
-   **Orchestrator routing policy:**
    `REASON_MODE={classic,latent,hybrid}` with confidence-based
    escalation

**Success Metrics (LSC-specific):** - ≥30% token reduction vs baseline
CoT on reasoning tasks (GSM8k, ProntoQA, ProsQA benchmarks) - ≥20%
Joules/answer reduction (critical for edge deployment and Honey Badger
energy-aware workflows) - Maintained or improved accuracy (baseline=CoT,
target=≥CoT on GSM8k, \>CoT on planning tasks) - p50 latency ≤ CoT, p90
latency ≤ 1.5× CoT - Recall@10 after PQ quantization \>0.95 (validate
compressed embeddings maintain quality) - BFS-like emergent behavior
validated on planning-intensive tasks (ProsQA-style DAG navigation)

**Research Foundation:** - **Meta's Coconut** (arXiv:2412.06769, Dec
2024): LLMs reason in continuous latent space using "Chain of Continuous
Thought" - **Benchmark Results:** 50-80% token reduction with
maintained/improved accuracy on GSM8k, ProntoQA, ProsQA - **Emergent
Behavior:** BFS-like exploration without explicit training, progressive
pruning, implicit value function - **Community Validation:** 182 posts,
3994 likes, HackerNews 281 points, Reddit 227 upvotes - **Related
Work:** iCoT (Deng et al. 2024), Pause Tokens (Goyal et al. 2023),
Perceiver/Perceiver IO (Jaegle et al. 2021), Cache Augmentation (Liu et
al. 2024)

**Rationale:** - **Distributed:** Users with multi-GPU clusters request
this. Foundation in v1.0 (single-node) must be solid first. - **LSC:**
Energy efficiency is Fluxibri's core mission. 50-80% token reduction
directly translates to energy savings. Meta's research (Dec 2024)
demonstrates production-readiness. Aligns with Honey Badger energy-aware
scheduling and edge deployment goals.

# ## v1.2 (Q3 2026) --- Advanced Intelligence & Web Research

**Goal:** Experimental features for power users---advanced reranking,
web research, self-verification.

**Theme:** "The hummingbird explores beyond the local garden, verifying
facts from distant flowers."

**Key Features:** - **Web Research Integration:** SearxNG + Brave Search
clients, robots-aware fetcher, Readability + trafilatura extraction,
BM25 focus-mode snippets with citations (WEB-01 to WEB-05) - **Advanced
Reranking:** RRF (Reciprocal Rank Fusion), ONNX cross-encoder (CPU/GPU
paths), llama-server `/v1/rerank` endpoint integration - **Self-RAG
Confidence Gating:** Verify answers against retrieved evidence, escalate
to big-tier workers on low confidence/coverage, persist EscalationMeta
for CLI/TUI surfaces (AGNT-13) - **Enhanced Citations:** Include
title/URL/author per snippet so outputs remain auditable across UI
clients (AGNT-14) - **Advanced Latent Reasoning:** Cache Augmentation
integration, Hybrid Latent-Language reasoning (see docs/archive/strategic/FUTURE_IDEAS.md)

**Rationale:** Core RAG proven stable in v1.0-1.1. Now experiment with
cutting-edge techniques. LSC foundation enables energy-aware web
research (defer fetches during low battery, prioritize cached results).

# ## v1.3 (Q4 2026) --- Production Hardening

**Goal:** Enterprise features for production deployments---security,
compliance, debugging.

**Key Features:** - Interactive debugging (pprof flamegraphs,
breakpoints, tracing) - AI-assisted configuration - TLS cert rotation,
secret management, RBAC - SOC2/ISO27001 compliance reporting

**Rationale:** Early adopters now deploying at scale. Address production
pain points.

# ## v2.0 (2027+) --- Multimodal & Edge

**Vision:** Extend beyond text RAG---images, audio, video. Optimize for
edge devices (phones, IoT).

**Speculative Features:** - Vision workers (image embeddings, OCR) -
Diffusion workers (Stable Diffusion for image generation) - Voice
pipeline hardening (Silero VAD, Piper TTS, diarization) - WASM retriever
(browser-based offline RAG) - Android/iOS opportunistic workers

**Philosophy:** Stay true to offline-first, privacy-preserving
principles. No cloud creep.

# # Risks & Mitigations

# ## Risk 1: Hardware Fragmentation

**Description:** ARM64/AMD64/macOS/6 GPU vendors = 12+ test matrix
permutations. CI can't cover all.

**Impact:** HIGH --- Installation failures on untested hardware damage
reputation.

**Mitigation:** - Prioritize Ubuntu 24.04 LTS (most common Linux) and
macOS ARM64 (developer workstations) - Beta testing program targets
diverse hardware (AMD GPU, Intel Arc, Raspberry Pi) - Graceful
fallbacks: GPU detection fails → CPU inference, Redis unreachable →
local cache - `validate_prerequisites.sh` catches 90% of issues before
build

**Residual Risk:** MEDIUM --- Exotic hardware (older Adreno, Mali) may
fail. Document as "community-supported."

# ## Risk 2: Dependency Breakage

**Description:** llama.cpp, Docker, HuggingFace CLI change APIs without
warning.

**Impact:** MEDIUM --- Quickstart breaks, users can't install.

**Mitigation:** - Pin llama.cpp to specific commit in `go.work`, test
upgrades in CI before merge - Use Docker Compose v2 (stable API), avoid
experimental features - HF CLI: prefer `hf` over deprecated
`huggingface-cli`, handle both for backwards compat - Monthly dependency
audit: `go mod tidy`, `trivy scan`, update pinned versions

**Residual Risk:** LOW --- Monitoring + fast patches keep breakage
window small.

# ## Risk 3: TUI Complexity Bloat

**Description:** Feature creep turns TUI into unnavigable maze (à la
Kubernetes Dashboard).

**Impact:** MEDIUM --- Users abandon TUI, revert to CLI or competitor
tools.

**Mitigation:** - Strict scope control: MLP TUI has 7 actions max, defer
advanced features to Phase 2G+ - User testing: 3+ non-developers must
complete workflow without asking questions - "Can I use this over SSH on
a Pi?" test: reject features requiring high bandwidth or GUI - Document
keyboard shortcuts prominently, contextual help with `?` key

**Residual Risk:** LOW --- Philosophy of simplicity baked into PRD.

# ## Risk 4: Performance Misses Targets

**Description:** 7B model on CPU achieves 5 tok/s, not 10 tok/s target.

**Impact:** HIGH --- Slow inference makes product unusable for
real-world tasks.

**Mitigation:** - Benchmark early (Phase 2F), adjust targets if needed
(document reasoning) - Optimize hot paths: KV cache, batch processing,
quantization (Q4_K_M by default) - Recommend hardware minimums in
README: "For \<10s latency, use 16GB RAM + RTX 3060 or better" - Provide
micro workers (1B-3B) as fast alternative to 7B for simple queries

**Residual Risk:** MEDIUM --- Physics limits of CPU inference. If
targets unrealistic, revise PRD transparently.

# ## Risk 5: Community Adoption Stalls

**Description:** Launch gets no traction, GitHub stars stay \<100.

**Impact:** LOW --- Product still valuable for target personas, but
harder to sustain maintenance.

**Mitigation:** - Target niche first: r/LocalLLaMA, r/selfhosted, Hacker
News "Show HN" - Differentiate clearly: "Offline-first RAG with TUI" vs
generic "local AI" - Engage early adopters: Discord server, respond to
issues within 24 hours - Publish benchmarks comparing to PrivateGPT,
ollama, LangChain (objective data) - Contribute to upstream projects
(llama.cpp, Bubble Tea) to build goodwill

**Residual Risk:** LOW --- Even without viral growth, 100 happy users is
success for MLP.

# # Open Questions

# ## Q1: Should v1.0 support Windows?

**Context:** Windows has WSL2 (Linux environment), Docker Desktop.
Native Windows adds complexity (different shells, path separators, no
GPU auto-detection).

**Options:** - A) Support WSL2 only (document in README) - B) Full
Windows support (native PowerShell, batch scripts) - C) Defer to v1.1,
assess user demand

**Recommendation:** Option A. WSL2 covers 90% of Windows users, avoids
3x testing matrix. Revisit if Windows native requests exceed 20% of
issues.

**Decision Owner:** @mfahsold

**Decision Deadline:** Before Phase 2G kickoff (November 2025)

# ## Q2: Default model size---7B or 13B?

**Context:** 7B fits in 8GB VRAM, faster startup, lower quality. 13B
better quality, requires 16GB VRAM, slower.

**Options:** - A) 7B default (Llama 3.2), 13B optional flag - B) 13B
default (Llama 3.3), 7B fallback for low-memory systems - C) Wizard
during quickstart asks user to choose based on hardware

**Recommendation:** Option A. Optimize for "works everywhere" over "best
quality." Power users can upgrade to 13B manually.

**Decision Owner:** @mfahsold

**Decision Deadline:** Before model download automation (Phase 2G)

# ## Q3: Should TUI support mouse input?

**Context:** Bubble Tea supports mouse (clicking menu items, scrolling
logs). Keyboard-only is faster for power users, mouse friendlier for
beginners.

**Options:** - A) Keyboard-only (terminal purist approach) - B) Mouse
optional, keyboard shortcuts primary - C) Mouse required for some
actions (e.g., clicking checkboxes)

**Recommendation:** Option B. Enable mouse by default, but ensure all
actions have keyboard shortcuts. Best of both worlds.

**Decision Owner:** TUI implementer (Phase 2F)

**Decision Deadline:** Before TUI-04 implementation

# # Appendix A: Competitive Analysis

  -----------------------------------------------------------------------------------------------
  Feature             Fluxibri v1.0       PrivateGPT     ollama     LangChain       Ollama
  ------------------- ------------------- -------------- ----------- --------------- ------------
  **Offline-first**   ✅ Full             ⚠️ Partial     ⚠️ Partial  ❌              ✅ Full
                                          (model                     Cloud-centric   
                                          download)                                  

  **TUI Ops**         ✅ Integrated       ❌ CLI only    ❌ Web UI   ❌ None         ❌ CLI only

  **GPU Auto-detect** ✅ 6 vendors        ⚠️ CUDA only   ⚠️ CUDA     ❌ Manual       ✅ CUDA/ROCm
                                                         only                        

  **Multi-doc RAG**   ✅ Native           ✅ Native      ❌ Chat     ✅ Via          ❌ Chat only
                                                         only        LlamaIndex      

  **ARM64 Support**   ✅ First-class      ⚠️             ❌ No       ⚠️ Via Docker   ✅ Native
                                          Experimental                               

  **Quickstart Time** ✅ \<15 min         ⚠️ 30 min      ⚠️ 45 min   ❌ Hours        ✅ \<10 min
                                                         (config                     
                                                         hell)                       

  **Modular Workers** ✅                  ❌ Monolithic  ⚠️ Via      ⚠️ Custom       ❌
                      Micro/Small/Voice                  templates                   Monolithic

  **Energy-aware**    ⏳ Future (Honey    ❌ No          ❌ No       ❌ No           ❌ No
                      Badger)                                                        

  **Warp-Core         ✅ Novel            ❌ FAISS       ❌ FAISS    ⚠️ Pluggable    ❌ N/A
  Retrieval**                                                                        

  **License**         ✅ Apache 2.0       ✅ Apache 2.0  ✅ MIT      ✅ MIT          ✅ MIT

  **Maturity**        🆕 MLP (v1.0)       🟢 Stable      🟡 Beta     🟢 Stable       🟢 Stable
  -----------------------------------------------------------------------------------------------

**Key Differentiators:** 1. **Integrated TUI:** Only Fluxibri provides
full stack management in terminal (no web bloat) 2. **Hardware
Flexibility:** 6 GPU vendors + ARM64 + CPU fallback = works everywhere
3. **Quickstart UX:** Fastest time-to-first-query in category (\<15 min
vs 30-45 min competitors) 4. **Modular Workers:** Tier-specific
optimization (micro/small/voice) vs monolithic inference

**Competitive Positioning:** "The ollama killer---faster setup, broader
hardware support, better ops UX."

# # Appendix B: Technical Architecture (High-Level)

``` mermaid
graph TB
    User[👤 User] -->|CLI/TUI| Fluxibri[Fluxibri Binary]
    Fluxibri -->|gRPC| Orchestrator[Orchestrator Service]
    Orchestrator -->|gRPC| Retriever[Retriever Service]
    Orchestrator -->|gRPC| WorkerSmall[Small Worker Pool]
    Orchestrator -->|gRPC| WorkerMicro[Micro Worker Pool]
    Orchestrator -->|gRPC| WorkerVoice[Voice Worker Pool]

    Retriever -->|Query| WarpCore[Warp-Core Index]
    WarpCore -->|MP4 Decode| GPU[GPU/CPU]

    WorkerSmall -->|Inference| Llama[llama.cpp]
    WorkerMicro -->|Inference| Llama
    WorkerVoice -->|STT| Whisper[whisper.cpp]

    Orchestrator -->|Pub/Sub| Redis[Redis Stack]
    Retriever -->|Cache| Redis
    WorkerSmall -->|Job Queue| Redis

    Fluxibri -->|Stack Control| Docker[Docker Compose]
    Docker -->|Manage| Orchestrator
    Docker -->|Manage| Retriever
    Docker -->|Manage| WorkerSmall
    Docker -->|Manage| WorkerMicro
    Docker -->|Manage| WorkerVoice
    Docker -->|Manage| Redis

    style Fluxibri fill:#4CAF50
    style Orchestrator fill:#2196F3
    style Retriever fill:#FF9800
    style Redis fill:#F44336
    style WarpCore fill:#9C27B0
```

**Data Flow (RAG Query):** 1. User submits query via TUI/CLI → Fluxibri
binary 2. Fluxibri calls `orchestrator.ProcessQuery` via gRPC 3.
Orchestrator calls `retriever.RetrieveContext` with query embedding 4.
Retriever decodes Warp-Core MP4 index on GPU, returns top-K chunks 5.
Orchestrator selects worker tier (small/micro) based on load 6.
Orchestrator enqueues job to Redis, worker claims it 7. Worker runs
llama.cpp inference with retrieved context 8. Worker publishes result to
Redis, orchestrator returns to Fluxibri 9. Fluxibri displays answer in
TUI with citations

**Component Responsibilities:** - **Fluxibri Binary:** CLI/TUI, stack
control, config validation - **Orchestrator:** Request routing, worker
selection, load balancing - **Retriever:** Embedding search, Warp-Core
GPU decode, reranking - **Workers:** LLM inference (small=7B-13B,
micro=1B-3B, voice=Whisper) - **Redis:** Job queue, KV cache, session
state, metrics - **Docker Compose:** Service orchestration, networking,
volume management

# # Appendix C: Changelog Template

``` markdown
# Changelog

# # [Unreleased]

# ## Added
- Phase 2F TUI stack management (TUI-01 to TUI-10)
- Health dashboard with GPU metrics
- Log viewer with multi-service filtering
- Docker Compose backend for stack control
- Bare-metal backend for process management
- Quickstart script with GPU auto-detection
- Prerequisite validation (26 checks)

# ## Changed
- Updated Bubble Tea to v0.24+
- Migrated to Docker Compose v2 profile system
- Reorganized configs to deploy/configs/

# ## Fixed
- HF_TOKEN masking in validation output
- GPU detection false-negative warnings
- Validation script hang with set -euo pipefail

# ## Security
- TLS enabled by default for gRPC
- Secrets redacted from logs
- `go mod audit` passes (zero CVEs)

# # [1.0.0] - 2026-01-XX

# ## Release Notes
Fluxibri v1.0 MLP - First stable release!

- ✅ Complete RAG workflow (index → query → generate)
- ✅ TUI stack management (start/stop/monitor/logs)
- ✅ GPU support (NVIDIA/AMD/Intel/Adreno/Apple/ARM)
- ✅ ARM64 + AMD64 Linux + macOS support
- ✅ Quickstart automation (<15 min setup)
- ✅ Docker Compose deployment
- ✅ Comprehensive documentation

**Installation:** `git clone && bash scripts/quickstart.sh`

**Upgrade from v0.9:** See [MIGRATION.md](MIGRATION.md)

**Known Issues:** See [GitHub Issues](https://github.com/mfahsold/fluxibri/issues)

**Benchmarks:** [Performance Report](docs/technical/benchmarks/v1.0_baseline.md)
```

# # Appendix D: Definition of Done (DoD)

All v1.0 MLP tasks must meet these criteria before marking complete:

# ## Code Quality

-   [ ] Compiles cleanly (`go build -tags llama ./...`)
-   [ ] Passes `go vet`, `staticcheck`, `golangci-lint`
-   [ ] No commented-out code (except TODO annotations)
-   [ ] Follows [CONTRIBUTING.md](CONTRIBUTING.md) style guide
-   [ ] No hardcoded secrets or credentials

# ## Testing

-   [ ] Unit tests written for new functions (\>70% coverage target)
-   [ ] Integration tests pass on CI (Linux ARM64/AMD64, macOS ARM64)
-   [ ] Smoke tests validate critical paths
-   [ ] Manual testing on 2+ platforms (dev + beta tester)

# ## Documentation

-   [ ] All public functions have godoc comments with examples
-   [ ] Feature documented in user-facing guide (README or docs/)
-   [ ] CHANGELOG.md updated with \[Unreleased\] entry
-   [ ] Markdown front matter present (`title`, `summary`, `updated`)
-   [ ] Breaking changes documented in MIGRATION.md (if applicable)

# ## Security

-   [ ] No new CVEs introduced (`go mod audit`)
-   [ ] Secrets handled securely (env vars, not files)
-   [ ] TLS enabled for network services (gRPC, HTTP)
-   [ ] Input validation prevents injection (SQL, command, path
    traversal)

# ## Performance

-   [ ] Benchmarks run (`go test -bench .`), no regressions \>10%
-   [ ] Memory profiling confirms no leaks (`go test -memprofile`)
-   [ ] Latency targets met (see Success Metrics table)

# ## User Experience

-   [ ] Feature accessible via TUI or CLI (not buried in config)
-   [ ] Error messages actionable (tell user what to fix, not just
    "failed")
-   [ ] Keyboard shortcuts documented in help text
-   [ ] Graceful degradation if dependencies unavailable (e.g., GPU)

# ## CI/CD

-   [ ] GitHub Actions workflow green on all platforms
-   [ ] Pre-commit hooks pass (`make precommit`)
-   [ ] Docker images build successfully (`make docker-build`)
-   [ ] Release artifacts generated (`make release`)

------------------------------------------------------------------------

**Document Owner:** @mfahsold **Last Reviewed:** 2025-10-01 **Next
Review:** After Phase 2F completion (November 2025) **Status:** 📋
Active --- Guiding MLP development

------------------------------------------------------------------------

*The hummingbird knows where it's going.*
