---
title: "Future Ideas (Frontier Concepts)"
summary: Long-range research directions for Fluxibri latent computing and orchestration.
updated: 2025-10-30
---

# Future Ideas

*A hummingbird dreams of future blossoms.*

# # Latent Space Computing --- Beyond Coconut

*The hummingbird learns to think without words, exploring richer
patterns in the silent space between tokens.*

**Context:** Phase LSC-01 to LSC-12 delivers core Coconut-based latent
reasoning (50-80% token reduction, maintained accuracy). These ideas
push toward AGI-scale reasoning efficiency and next-generation latent
capabilities.

**Research Foundation:** Meta's Coconut (arXiv:2412.06769, Dec 2024)
demonstrates continuous latent thoughts reduce tokens while improving
planning accuracy. Community validation: 182 posts, 3994 likes,
HackerNews 281 points. BFS-like emergent behavior without explicit
training.

# ## Advanced Latent Reasoning Techniques

-   **Latent Dynamics Models:** Extend Perceiver-lite with dynamics head
    for trajectory rollouts (inspired by Dreamer/MuZero). Predict next
    latent states for k steps, score with value head, return best path.
    Implementation: Add `DynamicsHead` module to
    `pkg/latent/perceiver.go` that takes current latent state + action
    embedding, outputs next state distribution. Train on synthetic
    planning tasks (DAG navigation, Sokoban). **Exit:**
    Planning-intensive tasks (ProsQA-style) show ≥30% accuracy boost
    vs. static Perceiver, emergent tree search behavior validated,
    trajectory rollout latency \<100ms per step.

-   **Cache Augmentation Integration:** Combine Coconut with offline
    coprocessor that optimizes KV cache (HuggingFace 2412.17747).
    Coprocessor augments cache with latent embeddings asynchronously,
    decoder remains frozen. Implementation: Deploy separate
    `cache_augmentation_service` that subscribes to generation streams,
    computes latent augmentations, publishes cache updates via Redis.
    Worker micro fetches augmented cache before decoding. **Exit:**
    Perplexity reduction + token reduction compound (e.g., 80% token
    reduction from Coconut + 15% perplexity drop from cache), latency
    unaffected (async operation), integration tests pass.

-   **Hybrid Latent-Language Reasoning:** Generate reasoning skeleton in
    language (e.g., "Step 1: Calculate X"), complete steps in latent
    space, decode latent checkpoints on-demand for explainability.
    Implementation: Modify orchestrator to alternate between language
    mode (skeleton generation) and latent mode (step execution). Add
    `decode_checkpoint` flag to Latent Reasoner RPC. **Exit:** Best of
    both worlds---explainability (users see skeleton) + efficiency
    (steps execute in latent space), debug mode shows latent → token
    decoding for each step, user satisfaction ≥8/10 on explainability
    surveys.

-   **Continuous Thought Pretraining:** Pretrain LLM with continuous
    thoughts from scratch (not just finetuning). Use synthetic CoT data
    from stronger models (e.g., GPT-4), gradually increase latent ratio
    during pretraining (stage 0: 100% language, stage 10: 80% latent).
    Training: Multi-stage curriculum over 100B tokens, optimizer reset
    every 10B tokens, c=1 initial → c=2 final. **Exit:** Better
    generalization across reasoning tasks (GSM8k, HotpotQA, ProsQA all
    improve ≥10% vs. finetuned baseline), reduced need for task-specific
    training, model checkpoints published under Apache 2.0 license.

-   **Latent Search Optimization:** Explicitly train value function for
    latent node scoring (currently implicit in Coconut). Use RL (PPO) or
    MCTS to optimize BFS-like exploration. Reward signal: distance to
    correct answer (dense) + correctness (sparse). Implementation: Add
    `ValueHead` to Perceiver-lite, train via policy gradient. Collect
    search traces during inference, use for offline training. **Exit:**
    Planning accuracy improves on hard cases (deep trees, many
    branches), search budget adaptable (k latent steps based on
    difficulty), value function correlation with ground truth \>0.85.

-   **Multimodal Latent Reasoning:** Extend to vision/audio---latent
    thoughts over image patches, audio frames. Perceiver-style
    cross-attention between modalities (text query → image patches +
    audio frames). Implementation: Add modality-specific encoders (CLIP
    for vision, Whisper embeddings for audio), project to shared latent
    space (256 dims), feed into Perceiver-lite. Train on VQA (Visual
    Question Answering) + audio captioning datasets. **Exit:**
    Multimodal reasoning tasks show token reduction + accuracy gain (VQA
    accuracy ≥75%, audio captioning CIDEr score ≥100), image/audio
    latent thoughts visualizable via t-SNE, cross-modal attention
    patterns interpretable.

-   **Energy-Aware Latent Scheduling:** Dynamic c (thoughts per step)
    based on real-time energy budget and task difficulty. Scale down c
    when battery low (c=1, fewer latent steps), scale up for hard
    queries (c=3, deeper exploration). Integration: Wire Honey Badger
    energy telemetry into Latent Reasoner, adjust `num_latent_steps` per
    request. **Exit:** Energy consumption adapts to context (e.g., 30%
    reduction on battery vs. plugged in), mobile deployment viable
    (tested on Snapdragon X Elite, runs 4 hours on battery), quality
    degradation graceful (accuracy drops \<5% at c=1 vs. c=2).

-   **Latent Memory Consolidation:** Store successful latent plans in
    Warp-Core for reuse. When similar query arrives, retrieve cached
    latent plan, adapt via few-shot finetuning. Implementation: Extend
    panel store with `latent_plan_cache` (session_id → plan vector), add
    similarity search (cosine distance), cache hit triggers plan
    retrieval + micro-finetuning (10 gradient steps). **Exit:** Cache
    hit rate \>40% on recurring query patterns, latency drops 60% for
    cached queries (retrieval + adaptation faster than fresh
    generation), cache size \<1GB for 10k plans.

-   **Adversarial Latent Robustness:** Train latent reasoner to resist
    adversarial prompts in latent space (e.g., perturbations that flip
    latent plan semantics). Use adversarial training: generate
    adversarial latents via gradient ascent on loss, train model to
    maintain correct output despite perturbations. **Exit:** Robustness
    improves ≥30% vs. baseline on adversarial benchmark (e.g.,
    TextAttack adapted to latent space), latent plan confidence remains
    stable under perturbations (std dev \<0.05), security audit passes.

-   **Latent Dynamics Models (Post-Coconut):** Extend Perceiver-lite
    with dynamics head for trajectory rollouts (inspired by
    Dreamer/MuZero). Predict next latent states for k steps, score with
    value head, return best path. Implementation: Add `DynamicsHead`
    module integrating with existing perceiver.go architecture for
    k-step state prediction and trajectory optimization. **Exit:**
    Planning-intensive tasks show ≥30% accuracy boost vs. static
    Perceiver, emergent tree search behavior validated with trajectory
    rollout latency \<100ms per step, share learned indexing patterns
    with Warp-Core.

-   **Cache Augmentation Integration:** Combine Coconut with offline
    coprocessor that optimizes KV cache (HuggingFace 2412.17747).
    Coprocessor augments cache with latent embeddings asynchronously,
    decoder remains frozen. Leverage existing MemVid patterns for
    efficient latent-to-cache mappings. **Exit:** Perplexity reduction +
    token reduction compound (e.g., 80% token reduction from Coconut +
    15% perplexity drop from cache), latency unaffected (async
    operation), integration tests pass with existing Warp-Core telemetry
    infrastructure.

-   **Hybrid Latent-Language Reasoning:** Generate reasoning skeleton in
    language (e.g., "Step 1: Calculate X"), complete steps in latent
    space, decode latent checkpoints on-demand for explainability.
    Integrate with existing `LatentPlan` RPC for on-demand decoding.
    **Exit:** Best of both worlds---explainability (users see
    skeleton) + efficiency (steps execute in latent space), debug mode
    shows latent→token decoding for each step with user satisfaction
    ≥8/10 on explainability surveys.

-   **Continuous Thought Pretraining:** Pretrain LLM with continuous
    thoughts from scratch (not just finetuning). Use synthetic CoT data
    from stronger models (e.g., GPT-4), gradually increase latent ratio
    during pretraining (stage 0: 100% language, stage 10: 80% latent).
    Build on existing perceiver architectures. **Exit:** Better
    generalization across reasoning tasks (GSM8k, HotpotQA, ProsQA all
    improve ≥10% vs. finetuned baseline), reduced need for task-specific
    training, model checkpoints published under Apache 2.0 license.

-   **Energy-Aware Latent Scheduling:** Dynamic c (thoughts per step)
    based on real-time energy budget and task difficulty. Scale down c
    when battery low (c=1, fewer latent steps), scale up for hard
    queries (c=3, deeper exploration). Wire directly into existing Honey
    Badger energy telemetry from Warp-Core Energy domain. **Exit:**
    Energy consumption adapts to context (e.g., 30% reduction on battery
    vs. plugged in), mobile deployment viable (tested on Snapdragon X
    Elite, runs 4 hours on battery), quality degradation graceful
    (accuracy drops \<5% at c=1 vs. c=2).

-   **Multimodal Latent Reasoning (Post-Coconut):** Extend to
    vision/audio---latent thoughts over image patches, audio frames.
    Perceiver-style cross-attention between modalities (text query →
    image patches + audio frames). Integrate with existing multimodal
    components (VAD/NS, video processing). **Exit:** Multimodal
    reasoning tasks show token reduction + accuracy gain (VQA accuracy
    ≥75%, audio captioning CIDEr score ≥100), image/audio latent
    thoughts visualizable via t-SNE, cross-modal attention patterns
    interpretable with existing observability stack.

**Takeaway:** Latent reasoning is a paradigm shift---"think in vectors,
speak in tokens." Coconut is the foundation; these directions push
toward AGI-scale reasoning efficiency, multimodal intelligence, and
energy-aware deployment at scale.

**Community Validation:** Meta's Coconut garnered significant attention
(HackerNews 281 points, Reddit 227 upvotes, YouTube 71K views). Related
work (iCoT, Pause Tokens, Cache Augmentation) validates latent reasoning
as a production-ready research direction, not speculative future work.

**Implementation Priority:** After LSC-12 completes (core Coconut),
prioritize based on user feedback and energy telemetry. Likely order:
Cache Augmentation (low-hanging fruit, async) → Energy-Aware Scheduling
(aligns with Honey Badger) → Hybrid Latent-Language (UX win) → Dynamics
Models (research-heavy).

------------------------------------------------------------------------

# # FluxibrTakeaway: Keep today's env and CLI stable; add new `PIPER_*`/`VAD_*` keys as features land, and route CLI transcribes to the dedicated `VoiceService`.

# # Takeaway

Invest in VAD/NS/AEC front‑end, streaming gRPC, and a clean split
between voice (audio) and kiosk (domain). This preserves offline‑first
strengths while cutting round‑trip time and reducing coupling so
multiple "counters" (Cafe/Kiosk/Foodtruck) can adopt the same reliable
kitchen.

------------------------------------------------------------------------

# # TUI Advanced Management Features (Phase 2G+)

*When the nest grows, the hummingbird learns to watch many branches at
once.*

**Context:** Phase 2F delivers core TUI stack management
(start/stop/monitor/logs). These ideas extend that foundation for
advanced users, distributed deployments, and production operations.

# ## Distributed Multi-Node Monitoring

*One dashboard, many nests across the forest.*

-   **Cluster View Dashboard:** Aggregate health metrics from 5+
    Fluxibri nodes via SSH or Tailscale tunnels; show per-node
    CPU/GPU/memory with unified color-coded status (green=healthy,
    yellow=degraded, red=down); support drill-down to individual node
    logs/config.
-   **Remote Stack Control:** Issue start/stop/restart commands to
    remote nodes from local TUI; confirm actions with 2-factor prompt
    (e.g., "Type node name to confirm shutdown"); stream progress
    updates back to local terminal.
-   **Latency Heatmap:** Visualize inter-node gRPC latency as a matrix
    (orchestrator↔retriever, retriever↔workers); highlight slow links
    \>100ms; suggest network optimizations (e.g., "Enable TCP BBR on
    node-03").
-   **Fleet Upgrades:** Orchestrate rolling updates across cluster:
    select nodes → pull new images → drain connections → restart →
    health check → proceed to next node. Show progress bar with
    estimated completion time.

**Implementation Notes:** - Extend `pkg/stack.Controller` with
`ClusterMode` that wraps SSH/Tailscale clients - Reuse existing health
dashboard components, multiplex data streams - Store node inventory in
`~/.config/fluxibri/nodes.yaml` with SSH keys/Tailscale IPs - Leverage
existing `detect_gpu.sh` for per-node GPU capability discovery

# ## Kubernetes Integration

*Container orchestration meets hummingbird agility.*

-   **K8s Backend:** Implement `pkg/stack/kubernetes.go` supporting
    `kubectl apply -f deploy/k8s/` manifests; parse
    `kubectl get pods --output json` for status; tail logs via
    `kubectl logs -f <pod>`.
-   **Namespace Selector:** TUI dropdown to switch between namespaces
    (fluxibri-dev, fluxibri-prod); show pod counts and resource quotas
    per namespace.
-   **Pod Shell Access:** Spawn interactive
    `kubectl exec -it <pod> -- /bin/bash` session from TUI logs view
    (keybind: Shift+E for "Execute"); preserve terminal state when
    returning to TUI.
-   **Helm Chart Wizard:** Guided TUI flow to
    `helm install fluxibri ./deploy/helm` with value overrides (replica
    counts, resource limits, ingress config); validate values before
    applying.
-   **Service Mesh Integration:** Display Istio/Linkerd service graph in
    TUI: nodes=pods, edges=gRPC calls, color=latency/error rate; click
    node to view detailed metrics.

**Implementation Notes:** - Depend on `k8s.io/client-go` for native
Kubernetes API access - Support both in-cluster (ServiceAccount) and
external (kubeconfig) authentication - Reuse log viewer component, swap
Docker backend for K8s log streaming - Add `scripts/deploy_k8s.sh` to
generate manifests from templates

# ## Interactive Debugging & Profiling

*Peer into the hummingbird's heartbeat without disturbing the flight.*

-   **Process Inspector:** Select service → view live goroutine stacks,
    memory allocations, CPU profiles; keybind: `P` for profile, `G` for
    goroutines, `M` for memory.
-   **Profiler UI:** Embed `pprof` flamegraph visualization in TUI using
    `tcell` canvas; zoom/pan with arrow keys; export SVG with `E` key;
    auto-refresh every 5s.
-   **Breakpoint Manager:** Set conditional breakpoints on specific gRPC
    methods (e.g., "pause when RetrieveContext latency \>500ms"); TUI
    pauses, shows request/response JSON, allows resume/abort.
-   **Distributed Tracing View:** Query Jaeger/Zipkin for traces
    matching search term (e.g., "job_id:abc123"); render timeline with
    span durations; highlight critical path in red.
-   **Slow Query Analyzer:** Detect Redis commands \>10ms, show
    `SLOWLOG GET` output in TUI; suggest index additions or pipeline
    optimizations.
-   **Error Replay:** Capture failed requests to local
    `logs/errors/<timestamp>.json`; TUI loads and allows re-execution
    with modified parameters (e.g., adjust prompt, change model).

**Implementation Notes:** - Integrate `net/http/pprof` handlers, expose
on `localhost:6060` when `ENABLE_PPROF=true` - Parse `pprof` protobuf
output, render as TUI canvas using `github.com/gdamore/tcell` - Require
Jaeger/Zipkin for tracing (optional dependency, graceful fallback if
unavailable) - Store error payloads in structured JSON, validate before
replay to prevent injection

# ## AI-Assisted Configuration

*The hummingbird whispers: "Try this nectar blend instead."*

-   **Smart .env Editor:** LLM analyzes current `.env` + system specs
    (GPU memory, CPU cores, disk space) → suggests optimal values for
    `WORKER_THREADS`, `KV_CACHE_SIZE`, `MODEL_PARALLEL`; show
    before/after diff, allow accept/reject per-suggestion.
-   **Hardware Detection Tuning:** After running `detect_gpu.sh`, TUI
    proposes GPU-specific flags (e.g., "NVIDIA A100 detected → enable
    Flash Attention, set batch size=64"); explain reasoning in tooltip.
-   **Conflict Validator:** Highlight incompatible setting combinations
    (e.g., `ENABLE_KV_CACHE=1` + `MODEL_PARALLEL=4` on single GPU warns
    "KV cache sharing unsupported with tensor parallel"); link to docs
    explaining fix.
-   **Benchmark-Driven Recommendations:** After running
    `dev_test_bench.sh --bench`, TUI parses results, suggests "Increase
    WORKER_POOL_SIZE to 8 (detected CPU throttling at current 4)";
    re-run benchmark to validate improvement.
-   **Profile Presets:** Ship curated `.env` profiles for common
    scenarios: "Laptop (CPU-only, low memory)", "Workstation (RTX 4090,
    64GB RAM)", "Server (8xA100, NVLink)"; TUI wizard applies preset +
    prompts for missing values (HF_TOKEN, Redis password).

**Implementation Notes:** - Embed small LLM (e.g., Phi-3 quantized) for
local inference, or call `llm_service` endpoint - Parse `.env` with
regex, validate against JSON schema defining constraints (min/max,
dependencies) - Store validation rules in
`deploy/configs/env_schema.json` - Capture `nvidia-smi`, `lscpu`,
`free -h` output, pass to LLM as context for recommendations

# ## Performance Profiling Dashboard

*See where the hummingbird hesitates, optimize the path.*

-   **Real-Time Metrics:** Charted line graphs for tokens/sec,
    requests/sec, GPU utilization, memory usage; zoom to 1m/5m/1h/1d
    windows; keybind: `1`-`4` to toggle views.
-   **Hot Path Identification:** Highlight top 10 slowest functions from
    CPU profiler; show `self time` vs `cumulative time`; click function
    → jump to source file (if available locally).
-   **Memory Leak Detector:** Track Go heap growth over time; alert when
    RSS increases \>500MB in 5 minutes without corresponding workload;
    suggest `GOGC` tuning or identify leaking goroutines.
-   **Comparative Benchmarking:** Load two benchmark result JSON files
    (e.g., before/after optimization); show side-by-side diff of
    latency, throughput, memory; highlight regressions in red.
-   **Energy Efficiency View:** When Honey Badger telemetry available,
    chart Joules/token over time; correlate with GPU clock speed and
    power limit; suggest undervolting or dynamic scaling policies.

**Implementation Notes:** - Integrate Prometheus Go client, scrape
metrics from `/metrics` endpoints - Render time-series charts with
`github.com/gizak/termui` or custom TUI canvas - Parse
`go tool pprof -top` output, format for TUI display - Support exporting
charts as PNG/SVG via `F12` key (requires `gnuplot` or `matplotlib`
backend)

# ## Advanced Log Management

*Filter the chirps, find the song.*

-   **Log Aggregation:** When cluster mode enabled, merge logs from all
    nodes into single stream; color-code by node (node-01=green,
    node-02=blue); filter `node:<name>` to isolate.
-   **Anomaly Detection:** Highlight unusual log patterns (e.g., sudden
    spike in `ERROR` lines, repeated `connection refused`); keybind: `A`
    to toggle anomaly overlay.
-   **Correlation View:** Show logs from all services involved in single
    request (trace ID); vertical timeline with synchronized scroll;
    click log line → highlight corresponding entry in other services.
-   **Log Export & Redaction:** Save filtered logs to file
    (`logs/export_<timestamp>.log`); auto-redact sensitive data (API
    keys, emails, IPs) before export; support regex-based custom
    redaction rules.
-   **Log Replay:** Load historical log file into TUI viewer; play back
    at original speed or 2x/10x; pause/resume; useful for post-mortem
    analysis.

**Implementation Notes:** - Extend log viewer to accept multiple input
streams (channels per node) - Implement LRU cache for log lines across
services (keyed by trace ID) - Use `github.com/dlclark/regexp2` for
advanced regex with backreferences (redaction) - Store log files
compressed with `gzip` to save disk space

# ## Security & Compliance

*Even hummingbirds lock the nest at night.*

-   **TLS Certificate Manager:** List all TLS certs in `certs/` dir;
    show expiry dates; highlight certs expiring \<30 days; button to
    regenerate self-signed or renew Let's Encrypt.
-   **Secret Rotation:** Detect secrets in `.env` (HF_TOKEN, Redis
    password, API keys); prompt to rotate every 90 days; generate new
    random values, update `.env`, restart affected services.
-   **Audit Log Viewer:** Show all TUI actions (start/stop stack, config
    changes, user logins) in chronological list; export to JSONL for
    SIEM integration.
-   **Role-Based Access:** Support multi-user TUI with roles (admin=full
    access, operator=start/stop only, viewer=read-only); authenticate
    via LDAP/OIDC or local password file.
-   **Compliance Reports:** Generate PDF summary of stack
    configuration + audit logs for SOC2/ISO27001; include checksums of
    binaries, list of open ports, TLS versions used.

**Implementation Notes:** - Integrate `acme/autocert` for Let's Encrypt
automation - Use `bcrypt` for local password hashing, `go-ldap` for
directory auth - Append audit events to `logs/audit.jsonl` with
structured fields (timestamp, user, action, result) - Generate PDFs with
`github.com/jung-kurt/gofpdf` or invoke `wkhtmltopdf`

# ## Developer Experience Enhancements

*Make the hummingbird's tools joyful to wield.*

-   **CLI Parity:** All TUI actions available as
    `fluxibri stack <command>` for scripting; support `--json` output
    for CI/CD integration; examples:
    `fluxibri stack start --profile workers`,
    `fluxibri stack health --json | jq .healthy`.
-   **Watch Mode:** `fluxibri stack watch` continuously displays health
    dashboard in terminal; auto-refresh every 2s; useful for monitoring
    during development.
-   **Notification Hooks:** Trigger webhooks or desktop notifications on
    events (stack started, service crashed, GPU overheating); configure
    in `~/.config/fluxibri/hooks.yaml`.
-   **Plugin System:** Load custom TUI panels from
    `~/.config/fluxibri/plugins/*.so` (Go plugins); example:
    company-specific compliance checker, cost estimator.
-   **Theme Customization:** Ship 5 color themes (default, nord,
    dracula, solarized, gruvbox); configurable in
    `~/.config/fluxibri/theme.toml`; live preview in settings menu.
-   **Contextual Help:** Keybind `?` shows help overlay specific to
    current screen; include examples and links to docs; searchable with
    `/` key.

**Implementation Notes:** - Factor TUI logic into `pkg/tui` library,
expose public API for CLI commands - Use `github.com/spf13/cobra` for
CLI structure, `--json` flag enables JSON output - Desktop notifications
via `github.com/gen2brain/beeep` (cross-platform) - Go plugin system
requires `CGO_ENABLED=1` and matching Go versions (document
limitations) - Store themes as TOML with color hex codes, parse with
`github.com/BurntSushi/toml`

# # Takeaway --- TUI Evolution Path

**Phase 2F (Current):** Core stack management---local start/stop, health
dashboard, log viewer---delivers MLP usability.

**Phase 2G (Short-term):** Distributed monitoring + K8s backend enable
production deployments; AI-assisted config reduces friction for new
users.

**Phase 2H+ (Long-term):** Advanced debugging, performance profiling,
security hardening make Fluxibri TUI a production-grade operations
center---comparable to Kubernetes Dashboard or Grafana, but
offline-first and integrated with the RAG workflow.

**Philosophy:** Start simple (local Docker Compose), progressively
enhance without breaking existing workflows. Every feature must pass
"can I use this over SSH on a remote Raspberry Pi?" test---no bloat,
graceful degradation when dependencies unavailable.eakeasy Fusion
*Iridescent wings whisper of new harmonies.*

-   **Predictive energy duet** -- feed Honey Badger solar telemetry and
    tariff forecasts so mode switches pre-empt power dips and swing GPU
    nodes online only when the flock can spare the watts.
-   **Multimodal worker roost** -- add vision and diffusion workers that
    plug into the existing gRPC fabric, letting voice flows branch into
    image or sensor-based responses without new orchestration code.
-   **Voice kit packaging** -- publish the Speakeasy-derived voice
    worker plus kiosk reference manifests as a reusable bundle so other
    verticals can adopt Fluxibri audio UX quickly.
-   **Datachannel humming** -- shuttle `TranscriptEvent` payloads and
    TTS markers over a resilient WebRTC data channel so kiosks stay
    reactive even when media tracks hiccup.
-   **Edge device enlistment** -- prototype Android/Mac joiners that can
    register as opportunistic workers, donating cycles when on trusted
    Wi-Fi and healthy battery levels.
-   **Developer flight school** -- ship a Fluxibri SDK with gRPC stubs,
    sample apps, and energy-aware coding guides so partners can build
    domain services atop the shared cluster.
-   **Warp-Core WASM retriever bridge** -- compile a lightweight Memvid
    query client to WebAssembly so browser agents can fetch long-term
    context offline-first and sync deltas when connected.

Takeaway: Investing in energy-astute orchestration, resilient kiosk
streaming, multimodal services, and approachable kits keeps the merged
ecosystem agile for future products.

-   **Meaningful friction puzzle** -- small challenge before posting to
    discourage bots.

-   **Accessible modal controls** -- add focus trapping and Escape key
    handling to `GuestbookModal` for better keyboard navigation.

-   **Pixel graffiti jams** -- 24h themed events to spark return visits.

-   **"Stamp" signature layer** -- optional mini NFT or hashed sticker
    per entry.

-   **Decentral seed** -- experiment with a JSON + PNG bundle so other
    PxlGb instances can sync.

-   **Ethical onboarding** -- manifesto screen clarifying community
    expectations.

-   **Long-term open protocol** -- explore federation between multiple
    guestbooks.

-   **Noise controls for shader** -- expose frequency and animation
    speed knobs for the new displacement noise.

-   **Headless WebGL harness** -- wire up a lightweight WebGL context so
    shader workers can be unit-tested without skips.

-   **Passphrase generator** -- offer optional strong passphrase
    generation with `autocomplete="new-password"` for improved security.

-   **Subresource integrity for third-party scripts** -- consider
    pinning or proxying hCaptcha assets to reduce the trust surface.

-   **Exponential reconnect backoff** -- reduce server load during
    repeated SSE failures.

-   **Cross-origin isolation diagnostics** -- expose a small UI
    indicator or e2e test that asserts `self.crossOriginIsolated` stays
    true and reports misconfigurations.

-   **COEP `require-corp` evaluation** -- explore switching from
    `credentialless` to `require-corp` once third-party assets can be
    served with proper CORS or CORP headers.

-   **Minimal shader test page** -- provide a standalone `/test-shader`
    route that runs the worker in isolation for easier debugging.

-   **Test-friendly texture pipeline** -- offer a stub or WASM-based
    `toktx` alternative so CI can run without native binaries.

-   **Lightweight SvelteKit API layer** -- mirror additional Go
    endpoints in-memory so the frontend can run entirely without the Go
    service during prototypes.

-   **Automated dependency audits** -- depcheck runs in CI; consider
    removing `node_modules` from version control to slim the repo.

-   **Regular dependency freshness checks** -- schedule `npm outdated`
    in CI to surface update opportunities early.

-   **Network preflight diagnostics** -- scriptable checks for proxy,
    certificate and general connectivity to surface issues before
    dependency installs.

-   **pnpm workspaces** -- explore migrating from npm to pnpm workspaces
    to streamline local package linking.

-   **Pixel image moderation** -- apply open-source NSFW detection to
    pixel uploads before storage.

-   **WebGL capability telemetry** -- record which WebGL versions
    clients support to guide adaptive rendering and a future WebGPU
    rollout.

# # Voice Pipeline --- Research & Roadmap

*A bright chorus learns to listen better, sooner, clearer.*

This section distils an end‑to‑end plan to harden and extend Fluxibri's
offline‑first voice handling for LLM applications, informed by current
code, CLI/TUI affordances and broad research across STT/VAD/NS/AEC/TTS.

# ## Current Snapshot (in‑repo)

*Tiny wings map today's roost before new perches.* - STT backend:
whisper.cpp via a minimal process wrapper. - Code:
`pkg/voice/whisper_mini.go:13` (config), `pkg/voice/pipeline.go:12`
(normalisation and callout). - Env: `WHISPER_BIN`, `WHISPER_MODEL_PATH`,
`WHISPER_THREADS`, `WHISPER_ARGS`. - Audio normalisation: ffmpeg to
`16 kHz` mono WAV when inputs differ. - Code: `pkg/voice/pipeline.go:48`
(ffmpeg path), `pkg/voice/pipeline.go:103` (conversion args). - Env:
`FFMPEG_BIN`, `VOICE_SAMPLE_RATE` (default 16000), `VOICE_CHANNELS`
(default 1), `FLUXIBRI_TMP`. - Transcript repair (optional): lightweight
LLM corrector. - Code: `pkg/voice/corrector_llm.go:12` (env),
`pkg/voice/corrector_llm.go:46` (service init),
`pkg/voice/corrector_llm.go:73` (Generate). - Env:
`VOICE_CORRECTOR=llm|none`, `VOICE_CORRECTOR_MODEL_PATH` (falls back to
`SMALL_MODEL_PATH`), `VOICE_CORRECTOR_PROMPT`,
`VOICE_CORRECTOR_MAX_TOKENS`. - Wake events: file‑based watcher;
surfaces last wake timestamp and events. - Code:
`pkg/voice/wake_watcher.go:19` (env `VOICE_WAKE_FILE`),
`pkg/voice/status.go:41` (reported fields). - Status & ops: CLI prints a
probe; TUI panel watches readiness. - CLI: `cmd/fluxibri/main.go:1862`
adds `voice` command with `status|transcribe`. - Flags: `--json`,
`--watch`, `--refresh`, `--lang`, `--prompt`, `--sample-rate`,
`--channels`, `--timeout`. - TUI: `cmd/fluxibri/tui_voice.go:70` renders
Voice Status with issues list and wake info. - Worker: Redis stream
consumer executes the pipeline and streams segments. - Code:
`cmd/worker_voice/main.go:20` (entry), `pkg/voiceworker/worker.go:20`
(queue/env), `pkg/voiceworker/worker.go:240` (segment streaming).

Takeaway: STT runs via whisper.cpp with ffmpeg pre‑processing, optional
LLM correction and a wake‑file watcher; operators get CLI/TUI status and
a `transcribe` CLI that currently calls the orchestrator's
`LLMService.Transcribe` with a local path.

# ## Internet Research Highlights

*New flowers for clearer songs and faster returns.* - VAD (voice
activity detection) - Silero VAD (ONNX) --- fast, CPU‑friendly, robust;
ideal for 20--30 ms chunk gating before STT. Ref: snakers4/silero‑vad. -
WebRTC VAD --- tiny, C‑based; complements AEC/NS pipelines when we adopt
WebRTC audio processing. - Noise suppression & AGC - RNNoise --- neural
denoiser that runs in real‑time on CPUs; pairs well with VAD. Ref:
xiph/rnnoise. - WebRTC NS + AGC --- battle‑tested DSP for far‑field
mics; improves endpointing and STT stability. - Echo cancellation
(AEC) - WebRTC AEC3 --- modern echo canceller suitable for kiosk
speakers near mics; reduces feedback loops for confirmation TTS. - STT
engines & modes - whisper.cpp --- keep for offline CPU; prefer
base/small quantised GGML/GGUF on ARM with threads pinned. -
Faster‑Whisper (CTranslate2) --- optional GPU/AVX2 acceleration and
streaming APIs when a beefier node is available. - Distil‑Whisper ---
smaller models for low‑latency commands; evaluate accuracy loss for
home‑automation phrase sets. - TTS engines - Piper --- fast, local, many
voices (e.g., `de_DE`); stream WAV chunks for immediate playback. Ref:
OHF‑Voice/piper1‑gpl. - XTTS‑v2 / Kokoro --- consider for multilingual,
higher‑fidelity voices on GPU nodes. - Diarisation & speakers -
pyannote.audio --- accurate but heavier; keep as optional batch step;
prefer light heuristics (energy + VAD) for kiosk single‑speaker. -
Streaming - Chunked STT (VAD‑gated) yields partial transcripts within
\~150--300 ms; prefer duplex gRPC for live UI.

Takeaway: Add low‑overhead VAD/NS/AEC front‑end, keep whisper.cpp for
offline STT, adopt Piper for TTS, and expose streaming RPCs so kiosks
react instantly while full transcripts finish.

# ## Proposed Module Structure

*A modular trellis lets each bloom grow freely.* - `pkg/voice` -
`stt/whispercpp` --- current wrapper, evolve to support partials and
word timestamps. - `vad/silero` --- ONNX Runtime driver + ring buffer
API; fallback to WebRTC VAD. - `noise/rnnoise` --- optional NS stage;
build tags to disable on tiny targets. - `aec/webrtc` --- AEC3 hook
(speaker reference optional). - `tts/piper` --- local synthesis with
streamable WAV output. - `stream` --- chunking, backpressure and partial
aggregation utilities. - `service` --- gRPC server plumbing (health,
streaming, unary endpoints). - `pkg/kiosk` (domain) - `menu` --- items,
options, pricing hooks. - `parse` --- grammar‑first parser + LLM
fallback. - `session` --- conversation state for clarifications. - `pos`
--- integration shims (POS/KDS/receipt).

Takeaway: Keep audio DSP and STT/TTS in `pkg/voice/*` and move domain
logic into `pkg/kiosk/*` so UI/transport remains thin and replaceable.

# ## gRPC Interfaces (first pass)

*A clear dialect for swift exchanges.*

Augment `proto/fluxibri/voice/voice.proto` with streaming endpoints
while keeping existing unary methods:

``` proto
service VoiceService {
  // Existing
  rpc TranscribeAudio(TranscribeAudioRequest) returns (TranscribeAudioResponse);
  rpc SynthesizeSpeech(SynthesizeSpeechRequest) returns (SynthesizeSpeechResponse);
  rpc ProcessVoiceOrder(ProcessVoiceOrderRequest) returns (ProcessVoiceOrderResponse);
  rpc Health(HealthRequest) returns (HealthResponse);

  // New: low-latency streaming
  rpc TranscribeStream(stream AudioChunk) returns (stream TranscriptEvent);
  rpc SynthesizeStream(SynthesizeSpeechRequest) returns (stream AudioChunk);
  rpc WakeEvents(WakeEventsRequest) returns (stream WakeEvent);
}

message AudioChunk { bytes data = 1; int64 seq = 2; bool last = 3; int32 sample_rate_hz = 4; int32 channels = 5; }
message TranscriptEvent { string text = 1; bool final = 2; float start = 3; float end = 4; }
message WakeEventsRequest { bool since_last = 1; }
message WakeEvent { int64 unix_ms = 1; string source = 2; string kind = 3; }
```

Migration notes: - Map `fluxibri voice transcribe` from orchestrator
`LLMService.Transcribe` (path‑based) to `VoiceService.TranscribeAudio`
(blob‑based) to remove remote path coupling. - Expose
`VoiceService.Health` inside the API server at `/v1/audio/status`
(already referenced) and mirror it in the TUI.

Takeaway: Stream transcripts and audio; keep unary calls for batch jobs;
unify health and move file‑path transcribes to binary-safe blobs.

# ## Cafe/Kiosk/Foodtruck Modularisation Plan

*Many counters, one calm kitchen behind the wall.*

Objective: decouple UI and device‑level audio from inference and domain
logic, then replace ad‑hoc "kiosk" code with stable Fluxibri gRPC
services.

Phases - P0 Wiring --- adopt the new `VoiceService` from clients (CLI,
kiosk app). Keep current Redis job flow behind the server for
continuity. - P1 Parse Service --- add
`KioskParser.ParseOrder(transcript, locale)` with a grammar‑first parser
and confidence gating; fall back to LLM when needed. - P2 Menu/Pricing
--- factor `MenuService` (CRUD, availability) and `PricingService` (tax,
offers) so `ProcessVoiceOrder` composes them. - P3 TTS Confirm --- route
confirmations to `VoiceService.Synthesize(…)/SynthesizeStream(…)` with
AEC active on kiosks. - P4 POS/KDS Shims --- create narrow adapters for
common POS systems and a local KDS stub for demos. - P5 Observability
--- emit per‑stage latency, ASR confidence and wake‑to‑speech metrics;
surface in the TUI.

Service boundaries - `VoiceService` --- STT/TTS/VAD health; optional
streaming. - `KioskParser` --- transcript→items with confidences, plus
clarifying prompts. - `MenuService` --- snapshot menus by `location_id`;
diff events for out‑of‑stock. - `OrderService` --- orchestrates
parse→confirm→submit and persists sessions.

Takeaway: Break kiosk flows into small, composable services; start by
swapping STT/TTS to `VoiceService`, then slide parsing/menu/pricing
behind gRPC so frontend apps remain simple.

# ## Configuration Matrix (env & CLI)

*Operators get clear knobs, birds keep flying.* - STT env:
`WHISPER_BIN`, `WHISPER_MODEL_PATH`, `WHISPER_THREADS`, `WHISPER_ARGS`,
`VOICE_STT_BACKEND`. - Audio env: `FFMPEG_BIN`, `VOICE_SAMPLE_RATE`,
`VOICE_CHANNELS`, `FLUXIBRI_TMP`. - Corrector env: `VOICE_CORRECTOR`,
`VOICE_CORRECTOR_MODEL_PATH`, `VOICE_CORRECTOR_PROMPT`,
`VOICE_CORRECTOR_MAX_TOKENS`, fallback `SMALL_MODEL_PATH`. - Wake env:
`VOICE_WAKE_FILE`. - Worker env: `VOICE_QUEUE`, `REDIS_HOST`,
`REDIS_PORT`, `REDIS_DB`, `REDIS_PASSWORD`, `WORKER_NAME`. - CLI:
`fluxibri voice status [--json|--watch --refresh N]`;
`fluxibri voice transcribe <audio.wav> [--lang --prompt --sample-rate --channels --timeout]`.

Takeaway: Keep today's env and CLI stable; add new `PIPER_*`/`VAD_*`
keys as features land, and route CLI transcribes to the dedicated
`VoiceService`.

# # Takeaway

Invest in VAD/NS/AEC front‑end, streaming gRPC, and a clean split
between voice (audio) and kiosk (domain). This preserves offline‑first
strengths while cutting round‑trip time and reducing coupling so
multiple "counters" (Cafe/Kiosk/Foodtruck) can adopt the same reliable
kitchen.

# ## Testing Strategy Refresh (Fluxibri & Warp-Core)

*Ship fast locally, earn confidence system-wide.*

Initial focus (keep it simple): - Add `make test-unit` that runs
`go test ./pkg/... ./cmd/...` with `TEST_PROFILE=pure` (no Docker, no
GPU); wire it into pre-commit + PR CI. - Schedule a nightly
`make test-integration` that boots the existing docker-compose stack
(Redis, llama stubs, SearxNG) and runs integration suites only; publish
the log summary so failures are visible without scrolling. - Produce a
short `docs/testing/TESTING_STRATEGY.md` stub describing the two
commands, required tooling, and expected runtime (≤10 min) so
contributors know the baseline.

Future expansion ideas: - Introduce a `TEST_PROFILE=gpu` lane (weekly)
for nvJPEG fused decode, latent reasoner ONNX paths, and CUDA/FFmpeg
sanity checks; reuse existing build tags. - Capture key Prometheus
counters during integration runs (e.g., `WarpNVJPEGFusedCalls`,
`WarpTauAdjust`) and assert on them using in-memory registries to catch
behavioural regressions. - Store recall/QPS benchmark deltas under
`docs/technical/benchmarks/` and compare against the previous run to
flag performance regressions automatically.
