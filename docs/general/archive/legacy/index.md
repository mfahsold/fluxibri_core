# Fluxibri Documentation

*A tiny hummingbird hovers over your keyboard, eager to share its
knowledge.*

Fluxibri orchestrates small language model workers on everyday hardware.
The flock now folds in the voice pipeline so offline kiosks can whisper,
translate and answer while staying energy-aware.

This page is the canonical root for all documentation. Each area below
links to its own index so you always land on the latest overview first.

Start with the [Quickstart section](../README.md#quickstart) in the
repository root to see the stack in action. The [Guides
Overview](technical/guides/README.md) lists all how‑to documents.

This folder is the single source of truth for all project documentation.
Automated LLM agents should read [AGENTS.md](../AGENTS.md) first to
understand how the expanded test policy and documentation guidelines are
handled.

# # Key Information Sources

-   **Repository Root README** ([../README.md](../README.md)) -
    Canonical steps for preparing, building and starting Fluxibri on
    amd64 and arm64
-   **Configuration System** - The CLI loads configuration via a
    lightweight `config` package based on Viper. Use `config.DocsRoot()`
    to obtain this path programmatically
-   **Business Planning** - All business planning lives in
    `docs/business`, repository no longer has a separate `private_docs`
    area
-   **Strategy Overview** - [Fluxibri Business
    Vision](business/strategy/Fluxibri_Business_Vision.md)
-   **Writing Standards** - [Writing Style
    Guide](technical/guides/Writing_Style_Guide.md) for consistent tone
-   **Brand Guidelines** - [Fluxibri Brand
    Vision](business/marketing/Flux_Brand_Vision.md) ([English
    translation](business/marketing/Flux_Brand_Vision_EN.md))
-   **Language Policy** - All documents, unless explicit translations of
    outreach or marketing material, **must be written in English** \##
    Documentation Access

The docs render beautifully in the **FluxiDesk desktop app**. Start it
from the project root:

``` bash
cd FluxiDesk
task dev
```

If the `task` command is missing, install it via Go:

``` bash
go install github.com/go-task/task/v3/cmd/task@latest
```

or fall back to a quick preview via **MkDocs**:

``` bash
mkdocs serve
```

The Material theme powers both views, so colours and menus match. See
[Technical Onboarding](onboarding/Collaborator_Onboarding.md) if you run
into issues with the toolchain.

# # New Diátaxis Structure

As of Oct 2025, we're implementing a Diátaxis-organized documentation
system:

-   **[How-to Guides](how-to/)** - Operational task completion for daily
    work
-   **[Reference](reference/)** - Technical specifications and specs
-   **[Explanation](explanation/)** - Big picture understanding

See [Documentation Diátaxis
Strategy](technical/guides/Documentation_Diataxis_Strategy.md) for the
complete plan.

# # What is Fluxibri?

Fluxibri is a local‑first LLM stack that aims for low maintenance and
minimal energy use. Your data stays private and the stack runs on the
power you already have---ideally from a small balcony or rooftop solar
array. Our long‑term goal is a self‑sustaining system that provides
modern LLM capabilities without cloud dependencies. We want you to keep
full control over your AI workloads while the software schedules heavy
tasks when solar energy is abundant.

# ## Project goals

-   **Zero cloud lock‑in** -- all models run locally and only fetch
    updates when you allow it.
-   **Energy‑aware orchestration** -- the Go orchestrator wakes large
    workers only when extra power is available or electricity is cheap.
-   **Simple maintenance** -- small binaries and clear configuration
    keep the system easy to manage on single nodes or small clusters.
-   **Latest stable libraries** -- Fluxibri upgrades dependencies as
    soon as new stable versions appear, falling back only when a release
    does not work on all target platforms.
-   **Voice-first kiosks** -- the voice services add speech-to-text,
    translation and friendly TTS loops to support Fluxi Kiosk and future
    multimodal pilots even when the network sleeps.

# ## 🚀 Current Major Systems (2025-10-09)

**[Warp-Core
Retrieval](technical/concepts/Warp_Core_Short_Overview.md)**
(`pkg/warpstore`)

**Latent Space Computing** (`pkg/latent`) - Continuous reasoning in
hidden-state space (LSC-01) - Vector-based thinking with panel stores
and k-NN navigation - 50-80% token reduction while maintaining
accuracy - Johnson-Lindenstrauss projection and clustering

**Voice Services** (`pkg/voice*`) - WebRTC-enabled STT/TTS pipeline with
Whisper.cpp and Piper TTS - Silero VAD for streaming voice activity
detection - Multi-language support with LibreTranslate integration -
Real-time audio processing with \<1.5s P90 latency

**Web Research** (`pkg/webresearch`) - Privacy-respecting metasearch
with Brave/SearxNG (WEB-01) - Intelligent content extraction with
readability algorithms - Focus-mode integration for sentence-level
ranking - Citation metadata and planner tooling

**Honey Badger Orchestrator** (`pkg/orchestrator`) - Energy-aware
scheduler with latent reasoning and prompt preprocessing - Multi-worker
coordination (pico/micro/small/big/voice tiers) - Power budget
management with NVML/Level Zero telemetry - Session continuity with
Redis-backed conversation memory

**Memvid** (`pkg/memvid`) - Hardware-accelerated video encoding for
embedding storage - NV12 frame encoding with MP4/AV1 container support -
Delta storage with LSM-style compaction for high-throughput ingestion -
CUDA/QSV/VAAPI hardware decode support

**Enhanced Configuration System** (`pkg/config`) - Structured
configuration with type safety and validation - Comprehensive error
reporting with actionable suggestions - Backward compatibility with
existing string-based access - Auto-generated documentation from struct
definitions - Environment variable mapping with nested configuration
support

# ## Cooperative Features

-   **HealthDash telemetry** -- scrape the new `health_status` gauge or
    open the `fluxibri monitor` TUI to track orchestrator, retriever,
    Honey Badger, and voice services in real time. The `pkg/healthdash`
    collector is documented in
    [technical/guides/Monitoring.md](technical/guides/Monitoring.md).
-   **Flight recorder traces** -- enable `ENABLE_FLIGHT_RECORDER=1` when
    starting services and capture on-demand traces with
    `fluxibri flight dump --out trace.out`. Export them into your
    observability stack or attach them to cooperative root-cause
    reports.
-   **Fluxicollab broadcasts** -- embed the `pkg/fluxicollab` hub in
    custom workers to broadcast maintenance messages, energy alerts, or
    prompt-of-the-day updates across kiosk and CLI clients.
-   **FluxShare everywhere** -- Quickstart and distributed setup samples
    mount `/mnt/fluxibri-models` automatically, so Pi clusters, GPU
    towers, and kiosk deployments reuse cached models instead of racing
    to download them individually.
-   **Focus Mode context packs** -- Enable `FOCUS_MODE_SENTENCES=1` to
    shrink prompts to the highest scoring sentences, paired with
    optional cross-encoder reranking for higher fidelity without waking
    bigger workers unnecessarily.
-   **Prompt pre-processor & session memory** -- Turn on
    `PROMPT_PREPROCESSOR=1` so the orchestrator shares tool plans and
    retrieval hints with workers; pair it with conversation IDs to reuse
    Redis/Warp session caches across CLI, kiosk, and API flows. Der
    CLI-Befehl `fluxibri ask` startet standardmäßig stateless -- gib
    `--session <id>` an, wenn du Verlauf und Session-Memory nutzen
    möchtest.
-   **Web research runway** -- Follow the new [Web Research MVP
    plan](technical/plans/Web_Research_MVP_Plan.md) to wire Brave
    Search + SearxNG context into Warp-Core with citations, focus packs,
    and vendor resilience baked in.
-   **FluxiDesk docs app** -- launch `FluxiDesk` → `task dev` for an
    offline-first documentation reader that mirrors this hierarchy with
    live search and theming.

# ## Why Fluxibri?

-   **Energy‑aware processing** -- tasks adapt to solar, battery and
    price data so even a small PV system keeps the stack responsive on
    low-power hardware.
-   **Cloudless design** -- everything works locally; the cloud is only
    an optional add‑on.
-   **Modular agents** -- each part can restart or upgrade without
    downtime thanks to a loosely coupled gRPC architecture.
-   **Honey Badger budgeting** -- a simple CLI push
    (`fluxibri energy budget --set`) reins in power draw so bigger
    workers only wake when the flock has watts to spare.

--8\<-- "snippets/fluxshare_network.md" \## Quickstart

*A quick wingbeat prepares the build.*

Run the helper before any Go command. The snippet below is the
authoritative source for the setup commands used across all guides:

--8\<-- "snippets/quickstart_commands.md"

All output from these scripts goes to `logs/fluxi.log`. Check this file
when a step fails.

For a one-shot setup run `fluxibri devstack --build`. The command builds
all containers and launches the services in a single go. See [Dev Up
Workflow](technical/guides/Dev_Up_Workflow.md) for details.
Alternatively, `fluxibri up` runs a preflight, ensures models and starts
the stack via the TUI.

# ## Micro worker default

*A miniature hum is enough.* The micro worker ships with the Gemma-3n
E2B weights. Override `MICRO_MODEL_REPO` and `MICRO_MODEL_PATH` in
`.env` when you want a different tiny model.

``` bash
MICRO_MODEL_REPO=myuser/other-gemma
MICRO_MODEL_PATH=${MODEL_CACHE}/other-gemma/other-gemma-Q4_K_M.gguf
```

Then continue with the [Onboarding Overview](onboarding/README.md) when
you need a custom build or cross‑compilation. The [CLI
Quickstart](technical/guides/CLI_Quickstart.md) dives into advanced
commands and optional features.

# # Indexes

-   Technical: technical/README.md --- concepts, guides, apps, tools,
    research
-   Business: business/README.md --- marketing, strategy, finance,
    community PV
-   Onboarding: onboarding/README.md --- getting started flow
-   General: general/README.md --- backlog, status, background notes
-   Plans: plans/README.md --- scoped plans and questions
-   Status: general/status/README.md --- reports and developer logs

# # Folder layout

Each major area has its own directory so you can browse without starting
the doc server:

-   `onboarding/` -- short PDFs and Markdown guides for new
    contributors.
-   `technical/` -- how‑tos, concepts and benchmark notes.
-   `business/` -- Fluxibri keeps all cooperative plans
    here---`marketing/`, `strategy/`, `finance/` and more.
-   `general/` -- roadmap, backlog and status archives.
-   `assets/` -- images and CSS used by the doc server.

# # Use Cases and Personas

The example workflows live under
[use_cases/](technical/use_cases/README.md). The short overview of
target personas in [Personas
Overview](technical/use_cases/Personas_Overview.md) links back to the
marketing playbook for more background. The collection now covers a
[Solo Document Archive](technical/use_cases/Solo_Document_Archive.md), a
[Shared Model Registry](technical/use_cases/Shared_Model_Registry.md), a
[Research Assistant](technical/use_cases/Research_Assistant.md), a
[Legal Assistant](technical/use_cases/Legal_Assistant.md), a [Sensitive
Data Hub](technical/use_cases/Sensitive_Data_Hub.md), an [Edge Artisan
Workshop](technical/use_cases/Edge_Artisan_Workshop.md) and a [Mobile
Event Booth](technical/use_cases/Mobile_Event_Booth.md), a [Data Science
Notebook](technical/use_cases/Data_Science_Notebook.md). \## Build the
Docs

The desktop app bundles the docs for offline reading. Launch it from the
`FluxiDesk` folder:

``` bash
cd FluxiDesk
task dev
```

For a lighter preview run the Material theme directly:

``` bash
mkdocs serve
```

Custom styling lives in `docs/assets/css/custom.css`. Edit the file and
refresh the app or MkDocs to see new shades.

See [Documentation Build Guide](technical/guides/Documentation_Build.md)
for more detail.

        +--------------+     +---------+
        |ContextBuild  |---->|  Redis  |
        +-------------+     +------+

# # Contents

# ## Business

All marketing and financial docs live in the `docs/business` folder. The
consolidated Marketing Playbook and other planning notes used to reside
in `private_docs/business`, but that directory has been removed.
Nerdtime article drafts live in `docs/business/nerdtime`; see
[business/nerdtime/README.md](business/nerdtime/README.md) for an
overview. If you want to help, proofread or translate the drafts and
submit a pull request. Open tasks are listed in that folder. - [Fluxibri
SWOT Analysis](business/marketing/FluxibriSwot.md) - [SWOT 2025
Update](business/marketing/FluxibriSWOT_2025_EN.md) - [Business
Backlog](business/strategy/Business_Backlog.md) - [Finance Planning
Overview](business/finance/README.md)

# ## Concepts

-   [Concepts Overview](technical/concepts/README.md)
-   [Workshop concept](technical/concepts/WorkshopConcept.md)
-   [Alpha Evolve workshop](technical/concepts/AlphaEvolveWorkshop.md)
-   [Future features & security
    roadmap](technical/concepts/FutureFeatures.md)
-   [Future Ideas](FutureIdeas.md)
-   [Backchannel how-to](technical/concepts/Backchannel.md)
-   [Deep Research](technical/concepts/Deep_Research.md)
-   [Interactive Doc
    Assistant](technical/concepts/Interactive_Doc_Assistant.md)
-   [APIFetcher Service](technical/concepts/APIFetcher.md)
-   [Plugin architecture](technical/concepts/Plugin_Architecture.md)
-   [Orchestrator overview](technical/guides/Orchestrator.md)
-   [Deployment overview](technical/concepts/DeploymentSetup.md)
-   [MP4 vector store](technical/concepts/MemvidVectorStore.md)
-   [GPU backends](technical/concepts/GPU_Backend_Options.md)
-   [Graph-RAG YCbCr
    MVP](technical/concepts/Graph_RAG_YCbCr_Architecture.md)
-   [Fluxibri MVP Extension
    v0.3](technical/concepts/Fluxibri_MVP_Extension_v0.3.md)
-   [Monitoring](technical/guides/Monitoring.md)

**🚀 Current Major Systems**

-   **[Warp-Core
    Retrieval](technical/concepts/Warp_Core_Short_Overview.md)** - See
    linked reference for comprehensive system overview
-   **[Latent Space
    Computing](technical/concepts/Latent_Space_Computing.md)** -
    Vector-based reasoning in hidden-state space
-   **[Latent Panel](technical/concepts/Latent_Panel.md)** -
    Session-scoped vector memory with LRU caching
-   **[Warp-Core
    Performance](technical/concepts/Warp_Core_Performance.md)** -
    Benchmarking and optimization details
-   **[Memvid Vector Store](technical/concepts/MemvidVectorStore.md)** -
    Hardware-accelerated video encoding for embeddings \### Guides See
    [Guides Overview](technical/guides/README.md) for a structured list
    of how-to documents. The quickstart is ideal for new users, while
    the build and operations guides cover advanced details.

# ## CLI reference

See the compact CLI overview at `technical/guides/CLI_Reference.md` and
the static CLI reference under
`technical/reference/generated/cli/README.md` for common commands and
full flags: - Health check: `fluxibri self-check` - Ask the
orchestrator: `fluxibri ask "…"` - Stack start (TUI): `fluxibri up` (use
`--non-interactive` for headless) - Backend override:
`fluxibri devstack --backend llama|bitnet` - Energy mode + Wake-on-LAN
helpers - **Warp-Core benchmarks**:
`go test -tags warp_core ./tests/warp_performance_test.go` or
`cmd/warpbench` - **SIFT1M dataset**: `scripts/download_sift1m.sh` for
ANN benchmarking with real-world data - **Voice pipeline**:
`fluxibri voice transcribe <file.wav>` or configure WebRTC with
`VOICE_WEBRTC_ENABLED=true` - **Update backlog**: Mark completed items
with `✔` in `docs/general/backlog.md`

The Node Registry guide now links directly to [Hardware
Inventory](technical/guides/HardwareInventory.md) so you can capture
system specs right after checking `UpdateHardwareInfo`. A short note
right below the API list highlights this cross-reference for quick
access. The [Monitoring guide](technical/guides/Monitoring.md) shows how
to load `infra/monitoring/energy.rules.yml` in Prometheus so sharp
increases in power consumption trigger an alert. The [Precommit
Hooks](technical/guides/Precommit_Hooks.md) page lists the automated
checks that run before each commit. The [Security Best
Practices](technical/guides/Security_Best_Practices.md) note details
TLS, environment variables and secret storage. The [Context Builder
Workflow](technical/guides/Context_Builder_Workflow.md) shows how the
index is prepared and queried before each prompt. \### Projects -
[Nerdtime](business/nerdtime/README.md) -- a standalone side project
covering Go and C++ bindings. See the [Channel
Plan](business/nerdtime/Channel_Plan.md) for rollout details.

# ## Roadmap

-   [Development roadmap](general/roadmap.md)
-   [Go Module Updates](general/roadmap.md#go-module-updates) -- keeping
    dependencies current
-   [Documentation backlog](general/backlog.md) -- central table of open
    tasks \### Archive
-   [Roadmap archive](general/archive/roadmap_archive.md)
-   [Status archive](general/archive/status_archive.md)
-   [Project status
    2025-06-05](general/status/status_update_2025-06-05.md) \###
    Configuration

On a **Raspberry Pi 5**, using `--threads 6` (or `WORKER_THREADS=6`) for
the small worker provides a good compromise between speed and power
consumption. Both workers fall back to `runtime.NumCPU()` threads when
`WORKER_THREADS` is unset or `0`. Set `WORKER_NAME` to override the
default binary name when registering with the orchestrator. The [Node
Registry
guide](technical/guides/NodeRegistry.md#worker-auto-registration) shows
the code snippet.

# # Generate Document Index

The full instructions for the `gen_doc_index` CLI live in [Documentation
Structure](Documentation_Structure.md#document-index). Run the command
whenever documentation changes so the pre-commit hook finds an
up-to-date `docs_index.json`.

# # Distributed build {#verteiltes-build}

Container images can be built locally or distributed across hosts. See
[Multi-Arch Build](technical/guides/Multi_Arch_Build.md) for the short
workflow and the helper commands. The older script
`scripts/build_everything.sh` is kept for reference only.

Further notes can be found in the guide
[technical/guides/LocalContainerRegistry.md](technical/guides/LocalContainerRegistry.md#verteiltes-build).
For a container-based cross compiler that handles CGO automatically, see
[Xgo Cross Compile](technical/guides/Xgo_Cross_Compile.md).

# # Enable RediSearch {#redissearch}

The optional `RedisSearchEmbeddingCache` relies on the RediSearch module
for Redis. `fluxibri up` can launch a container automatically, but you
may also start it manually:

``` bash
docker pull redis/redis-stack-server:latest
docker run -d --name redis-stack \
  -v "$(pwd)/redis_data:/data" \
  -p 6379:6379 \
  --health-cmd="redis-cli ping" --health-interval=10s \
  redis/redis-stack-server:latest
```

The health check waits for `PONG` before other services proceed. A
persistent `redis_data/` directory keeps your indexes between runs. Use
the official `redis/redis-stack-server` image in all environments -- it
already bundles the RediSearch module. `fluxibri devstack --build`
compiles the images once and `fluxibri up` then reuses them.

replaces the previous Python implementation.

# # ONNX Runtime

Fluxibri defaults to the `llama.cpp` backend when `FLUXIBRI_BACKEND` is
unset. Use the ONNX runtime only when explicitly enabled, which requires
`libonnxruntime.so`. Install the library via

``` bash
sudo apt-get install onnxruntime onnxruntime-dev
# or on newer releases: sudo apt-get install libonnxruntime-dev
```

When the packages are unavailable, run `scripts/setup_onnxruntime.sh`.
The script will download the wheel with
`pip --user --break-system-packages` and attempt to place the library
under `/usr/local/lib`. When that directory is not writable, it falls
back to `$HOME/.local/lib`. `fluxibri devstack --build` and
`fluxibri up` call the helper automatically when `libonnxruntime.so` is
missing. If the library ends up in `$HOME/.local/lib` the dev startup
now runs `go run ./cmd/loadenv` once and sources `local_env/onnx_env.sh`
to update `LD_LIBRARY_PATH` automatically, so manual installation is
rarely needed. When the ONNX backend is in use, the setup script also
adds a `onnxruntime.so` symlink for compatibility with the Go bindings.
The detection now checks `$HOME/.local/lib` as well, so later runs do
not complain when the library resides there.

# # Support

For bug reports or questions see the [Support
Workflow](general/Support_Workflow.md). The page lists our issue tracker
and contact address.
