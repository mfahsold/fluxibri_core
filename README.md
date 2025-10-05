---
title: Fluxibri Core
summary: Fluxibri Core is the open-source heart of the Fluxibri platform, licensed under AGPL-3.0-or-later.
updated: 2025-10-05
---

# Fluxibri Core

Fluxibri Core is the open-source (AGPL-3.0-or-later) foundation of the Fluxibri platform. It provides the essential services for orchestrating language models, managing data, and enabling real-time voice interaction. This repository contains the gRPC/Protobuf definitions, orchestrator, STT/TTS services, WebRTC ingest, and reference server implementations.

As an AGPL-licensed project, any modifications to this software, when run on a network server, must be made available to the users of that server. For more details, see the [LICENSE](LICENSE) file and the [AGPL Compliance Primer](docs/compliance/AGPL_Compliance_Primer.md).

For commercial use cases, UI libraries, and domain-specific integrations, please see the `fluxi-integrations` repository, which is available under a separate commercial license.

## Architecture Overview

### System Architecture

```mermaid
graph TB
    User[👤 User/Application] --> API[🌐 API Server<br/>:8100]
    API --> Orch[🎯 Honey Badger<br/>Orchestrator<br/>:9000]

    Orch --> Ret[📚 Retriever<br/>:9001]
    Orch --> Web[🔍 Web Research<br/>SearxNG]
    Orch --> Latent[🧠 Latent Reasoner<br/>Activation Steering]
    Orch --> Voice[🎤 Voice Service<br/>:9002]

    Ret --> Warp[⚡ Warp-Core<br/>SIMD + GPU Decode]
    Ret --> Memvid[📹 Memvid<br/>MP4/AV1 Storage]
    Ret --> Redis[(💾 Redis<br/>Fallback)]

    Web --> Extract[📄 Content<br/>Extractor]
    Web --> Search[🔎 SearxNG<br/>Meta-Search]

    Orch --> Rerank[📊 Reranker<br/>RRF/ONNX/Overlap]
    Rerank --> Workers[⚙️ Workers<br/>Pico/Micro/Small/Big/Voice]

    Workers --> LLM[🤖 LLM Engine<br/>llama.cpp]
    Latent -.steering.-> LLM
    Voice --> STT[🎵 Whisper.cpp<br/>STT]
    Voice --> TTS[🗣️ Piper<br/>TTS]

    style Warp fill:#f9f,stroke:#333,stroke-width:2px
    style Latent fill:#ff9,stroke:#333,stroke-width:2px
    style Web fill:#9f9,stroke:#333,stroke-width:2px
    style Voice fill:#f99,stroke:#333,stroke-width:2px
    style Rerank fill:#9ff,stroke:#333,stroke-width:2px
```

### Data Flow

```mermaid
sequenceDiagram
    participant User
    participant API
    participant Orchestrator
    participant Retriever
    participant WebResearch
    participant Reranker
    participant LatentReasoner
    participant Worker
    participant Voice

    User->>API: POST /v1/chat/completions
    API->>Orchestrator: Ask(query)

    par Parallel Retrieval
        Orchestrator->>Retriever: Retrieve(query, k=10)
        Retriever->>Retriever: Warp-Core SIMD Search
        Retriever-->>Orchestrator: Local documents
    and Web Search (if triggered)
        Orchestrator->>WebResearch: Search(query)
        WebResearch->>WebResearch: SearxNG + Extract
        WebResearch-->>Orchestrator: Web results
    end

    Orchestrator->>Reranker: Rerank(query, docs)
    Reranker->>Reranker: RRF/ONNX Scoring
    Reranker-->>Orchestrator: Top-K ranked

    Orchestrator->>LatentReasoner: Advise(query)
    LatentReasoner-->>Orchestrator: Steering advice

    Orchestrator->>Worker: Generate(prompt + steering)
    Worker->>Worker: Apply steering to layers
    Worker-->>Orchestrator: Response tokens (stream)
    Orchestrator-->>API: Stream response
    API-->>User: SSE events

    Note over Voice: WebRTC STT/TTS Pipeline
    User->>Voice: WebRTC Audio Stream
    Voice->>STT: Whisper.cpp Transcription
    Voice->>TTS: Piper Synthesis
    Voice-->>User: Audio Response
```

### Key Features

**🚀 Current Major Systems**

**Warp-Core Retrieval** (`pkg/warpstore`)
- SIMD-optimized vector store with YCbCr compression and √N tree indexing
- GPU-accelerated refinement with NV12 MP4 frame storage
- SIFT1M benchmarking with 23 ANN-Benchmarks compatible metrics
- 8-16× faster distance computation, 128× memory compression

**Latent Space Computing** (`pkg/latent`)
- Continuous reasoning in hidden-state space (LSC-01)
- Vector-based thinking with panel stores and k-NN navigation
- 50-80% token reduction while maintaining accuracy
- Johnson-Lindenstrauss projection and clustering

**Voice Services** (`pkg/voice*`)
- WebRTC-enabled STT/TTS pipeline with Whisper.cpp and Piper TTS
- Silero VAD for streaming voice activity detection
- Multi-language support with LibreTranslate integration
- Real-time audio processing with <1.5s P90 latency

**Web Research** (`pkg/webresearch`)
- Privacy-respecting metasearch with Brave/SearxNG (WEB-01)
- Intelligent content extraction with readability algorithms
- Focus-mode integration for sentence-level ranking
- Citation metadata and planner tooling

**Honey Badger Orchestrator** (`pkg/orchestrator`)
- Energy-aware scheduler with latent reasoning and prompt preprocessing
- Multi-worker coordination (pico/micro/small/big/voice tiers)
- Power budget management with NVML/Level Zero telemetry
- Session continuity with Redis-backed conversation memory

**Memvid** (`pkg/memvid`)
- Hardware-accelerated video encoding for embedding storage
- NV12 frame encoding with MP4/AV1 container support
- Delta storage with LSM-style compaction for high-throughput ingestion
- CUDA/QSV/VAAPI hardware decode support

**Advanced Reranking**
- RRF (Reciprocal Rank Fusion) for multi-source fusion
- ONNX cross-encoder for deep semantic scoring
- Hybrid two-stage reranking with provider selection

**Production-Ready Infrastructure**
- gRPC-based microservices with health monitoring
- Redis backbone with result caching and session memory
- Flight recorder tracing and cooperative ops monitoring
- Comprehensive benchmarking framework with energy profiling

See [Latent Reasoning System Guide](docs/technical/guides/Latent_Reasoning_System.md), [Web Research Integration](docs/technical/guides/Web_Research_Integration.md), [Reranking Integration](docs/technical/guides/Reranking_Integration.md), and [Warp-Core Integration Guide](docs/technical/guides/Warp_Core_Integration_Guide.md) for detailed documentation.

## Warp-Core Retrieval & Performance

*A brief wingbeat reveals the engine inside.* Fluxibri stores embeddings in a
compressed **Warp-Core**: PCA splits each vector into a single Y channel and two
Cb/Cr residuals. The residuals live as MP4 frames so the GPU can decode them on
demand. A √N context tree keeps only summaries hot while the **Honey Badger**
supervisor balances GPU time against power budgets.

**🚀 Performance Achievements (2025-10-02)**
- **8-16× faster distance computation** via SIMD optimizations (AVX-512, AVX2, ARM NEON)
- **128× memory compression** with YCbCr + MP4 encoding
- **100% GPU decode elimination** with Product Quantization (OPQ + AVQ)
- **5,115× energy efficiency improvement** (30.7 mJ → 0.006 mJ per query)
- **7,117 inserts/s** with streaming PCA + delta storage
- **95% Recall@10** maintained across all optimization levels

**Key Components:**
- **SIMD Distance Dispatch** (`pkg/warpstore/distance/simd`): Runtime CPU-adaptive vectorization
- **Object Pooling** (`pkg/warpstore/pools`): Zero-allocation hot paths for PCA and vectors
- **LRU CbCr Cache** (`pkg/warpstore/cache`): Bounded memory usage with 18× reduction
- **SIFT1M Benchmarking** (`scripts/download_sift1m.sh`): Real-world ANN evaluation with 23 metrics
- **Online Product Quantization** (`pkg/warpstore/online_pq`): Incremental codebook updates
- **Anisotropic Vector Quantization** (`pkg/warpstore/avq`): Per-dimension scale optimization

Read the [Warp-Core Short Overview](docs/technical/concepts/Warp_Core_Short_Overview.md)
for details. For rollout steps and build tags, consult the
[Warp-Core Integration Guide](docs/technical/guides/Warp_Core_Integration_Guide.md).
For a hands-on hardware decode probe (CUDA), see
[Memvid CUDA HW Decode PoC](docs/technical/guides/Memvid_HW_Decode_PoC.md)
and build the tiny CLI with:

`CGO_ENABLED=1 go build -tags memvid_cuda ./cmd/memvid_hwprobe`

For the formal model, hypotheses, and validation plan, see
[Warp‑Core Formal Model & Validation](docs/technical/concepts/Warp_Core_Formal_Model_and_Validation.md).
You can sanity‑check recall on synthetic data with the lightweight benchmark CLI:

`go run ./cmd/warpbench -n 2000 -q 200 -dim 768 -k 10 -inflate 2`

To call Warp‑Core over gRPC, run the retriever with Warp enabled and use the tiny client:

`CTX_STORE=warp go run -tags warp_core ./cmd/retriever`

`go run ./cmd/warpclient -addr 127.0.0.1:9001 -q "warp core prototype" -k 5`

For WebRTC data‑channel streaming design and gRPC access details, see
`docs/technical/guides/Warp_Core_gRPC_and_WebRTC_Access.md`.

### Conservative Prototype Roadmap

The Warp-Core rollout follows six guarded phases so RedisSearch remains a safe
fallback while the new store matures:

1. **Persistent Memvid store** – build `pkg/warpstore`, encode embeddings into
   Y plus Cb/Cr residual video frames, and fall back automatically when
   decoding fails.
2. **Context selection & compression** – rank on the Y index, refine only the
   most relevant chunks, and prune longer histories via periodic summaries.
3. **KV cache & prompt routing** – warm supported model caches before
   generation and gate Warp-Core usage behind deterministic routing rules.
4. **Dynamic offloading** – let Pebble/Honey Badger pick CPU vs GPU refinement
   under energy budgets while logging data for future RL policies.
5. **Tool adapters & memory agents** – expose Warp-Core through orchestrator
   flags, LangChain/LlamaIndex shims, and long-term memory APIs.
6. **Benchmarks & rollout gates** – automate recall@K, latency, and
   tokens-per-joule tracking before promoting Warp-Core to the default path.

See `docs/plans/Warp_Core_Prototype_Conservative_Development_Plan.md` for the
engineering checklist and
`docs/plans/Warp_Core_Prototype_Conservative_Plan.md` for the companion
rollout narrative.

## Observability & Cooperative Ops

Fluxibri now ships guardrails for running cooperatively managed clusters instead of one-off hobby nodes.

- `fluxibri monitor` opens a Bubble Tea dashboard powered by the new `pkg/healthdash` collector, polling gRPC health probes for orchestrator, retriever, Honey Badger, and the voice worker. Run it in tmux for live tails or embed the collector in your own service and scrape the `health_status` Prometheus gauge for Grafana.
- Runtime tracing graduates from experiments to first-class tooling. Set `ENABLE_FLIGHT_RECORDER=1` before launching services and call `fluxibri flight dump --out trace.out` to capture Go 1.25 flight recorder snapshots for post-mortems without leaving the node.
- The lightweight `pkg/fluxicollab` hub is available to broadcast energy nudges or maintenance notices across workers; embed it inside orchestrator add-ons to keep kiosk UIs and CLI sessions aligned as the cooperative features roll out.
- Model caches stay in lockstep through the FluxShare mount. Quickstart prepares `/mnt/fluxibri-models`, and the distributed setup docs cover Samba/NFS recipes so Pi clusters, desktop GPUs, and edge kiosks reuse the same weights.
- Documentation itself is now part of the tooling chain: the FluxiDesk desktop app renders this repository offline, giving co-op members a consistent onboarding story.

## Quickstart

*A swift wingbeat prepares your workspace.*

### 5‑Minute Demo: Hello Orchestrator
- One command, no prompts; starts a lightweight dev stack (BitNet stub) and asks the orchestrator a question, then shuts down cleanly:
  - `bash scripts/examples/hello_orchestrator.sh`

### Getting Started (TUI)
- Provision once (delegates to Dev‑Container/Makefile when available; installs Go/prereqs only when the doctor fails):
  - `bash scripts/quickstart.sh`
  - Follow up with `./fluxibri up` when you want to operate the stack (or pass `--launch` to Quickstart if you really want to chain provisioning and launch).
- Easiest interactive path (Go vorhanden):
  - `go run ./cmd/fluxibri up`
- Ein-Kommando-Start inklusive Preflight und Quick Up:
  - `make tui-preflight` schreibt Ergebnisse nach `logs/tui_preflight_*.log`
  - `go run ./cmd/fluxibri up --preflight --quick`
  - Mit bereits gebautem Binary: `./fluxibri up --preflight --quick`

Nutze `--preflight-only`, wenn du nur die Vorbereitung fahren möchtest, oder `--quick`, um das Menü zu überspringen und direkt den Quick-Up-Flug zu starten.
Fehlschläge verlinken direkt auf `./scripts/quickstart.sh --prepare-only` bzw. `--build-only`, damit du fehlende Artefakte schnell nachziehen kannst.

Standard ist jetzt eine schlanke Delegation: `scripts/quickstart.sh` führt zuerst `scripts/doctor.sh` aus und nutzt anschließend Dev‑Container (falls vorhanden) oder Makefile‑Tasks. Fehlen grundlegende Tools, fällt Quickstart auf die integrierte Pipeline mit automatischer Installation zurück (inkl. Go‑Toolchain, C/C++‑Buildtools, Redis, ffmpeg, libcurl, Git/LFS). Ein vorhandener System‑Redis (redis‑stack-server) wird wiederverwendet; andernfalls startet Quickstart optional einen Container und setzt `REDIS_PORT` in `.env.local`.

> Hinweis (empfohlen): System‑Redis mit Passwort
>
> Für lokale Installationen empfehlen wir den systemweiten Dienst `redis-stack-server` mit gesetztem Passwort. Setze `REDIS_PASSWORD` in `.env` und führe `bash scripts/quickstart.sh` aus — das Skript erkennt den Dienst und bietet an, `requirepass` in der System‑Konfiguration zu setzen. Anschließend authentisiert die CLI automatisch über `REDIS_PASSWORD` (Self‑Check, Services, Tools). Das ist sicherer und energieeffizient, da kein zusätzlicher Container erforderlich ist.



--8<-- "docs/snippets/quickstart_commands.md"
For local clusters with self-signed certificates pass `--insecure` to the worker binaries.
Head over to [Dev Up Workflow](docs/technical/guides/Dev_Up_Workflow.md) for a detailed walkthrough. Quickstart already runs `mise settings add idiomatic_version_file_enable_tools python` so the version-file warning never chirps. Other helpers like `scripts/setup_llama_cpp.sh` and `scripts/install_go_local.sh` call the same command before continuing.
For a fully automated local setup simply run `bash scripts/quickstart.sh` after cloning. The helper installs all prerequisites, fetches submodules, pulls the latest `llama.cpp` revision and checks it via `go run ./cmd/check_llama_env`. When the check fails it advises rebuilding with `scripts/setup_llama_cpp.sh --force` before running the unit tests. Quickstart now stops after provisioning; run `./fluxibri up` (or `go run ./cmd/fluxibri up`) once artefacts are ready to start the development stack. It also creates `local_env/llama_env.sh` with the required CGO flags so subsequent builds link correctly. Existing Go installations are reused when they meet the required version and the Redis keyring is only added once. Set `FETCH_LATEST_LLAMA=0` to keep the pinned version. When Go is installed by `scripts/install_go_local.sh` the initial `go test` run from that script is reused so Quickstart skips a second test pass. Quickstart ensures Redis is available by reusing an existing system service on the configured port, or by starting a container on a free port and persisting `REDIS_PORT` in `.env.local`.

### 🚀 **NEW: Fully Automated Installation**

For a completely hands-free installation on a fresh Ubuntu system, use:

```bash
# Automatic dependency installation + full setup (provision only)
./scripts/quickstart.sh

# Optional: chain provisioning and TUI launch in one command
./scripts/quickstart.sh --launch

# Just install dependencies (no build/test/launch)
./scripts/quickstart.sh --prepare-only
```

This will automatically:
- ✅ Detect and install missing system packages
- ✅ Set up Go toolchain and build tools
- ✅ Configure Redis and required services
- ✅ Build llama.cpp and Fluxibri binaries
- ✅ Leave you ready to launch the TUI manually (`./fluxibri up`)

Need to opt out? Add `--no-install` to keep Quickstart read-only. See [Quickstart Installation Guide](docs/technical/guides/Quickstart_Installation_Guide.md) for detailed documentation.

Prefer a thin bootstrap? Use the new doctor/delegation path:

```bash
# Run read-only checks
./scripts/doctor.sh

# Delegate to reproducible environment
./scripts/quickstart.sh --delegate   # uses devcontainer if available, else Makefile tasks
```

Quickstart now invokes `scripts/bootstrap/install_system_prereqs.sh` so cmake, build toolchains, ccache, Redis (with RediSearch), libcurl headers, ffmpeg, git, and git-lfs are present. It also provisions Whisper Mini automatically (binary + compact GGML model) so voice pipelines work out of the box. Preview the package manager actions without touching your system via:

```bash
./scripts/bootstrap/install_system_prereqs.sh --dry-run
```

New essentials:
- Health check: `fluxibri self-check` validates Redis, Retriever and Orchestrator reachability.
- Ask: `fluxibri ask "Question"` queries the orchestrator directly for quick demos.
- Backend override: `fluxibri devstack --backend llama|bitnet` toggles GPU/CPU paths locally (BitNet draft requires `-tags=bitnet`).
 - TUI: `fluxibri up` opens an interactive Bubble Tea menu by default; pass `--non-interactive` or set `FLUXIBRI_NONINTERACTIVE=1` for headless mode.

Warp-Core notes:
- Set `CTX_STORE=warp` to enable the Warp-Core retriever path. Devstack now builds a Warp-Core index alongside the JSON context snapshot automatically during startup. Quickstart installs the Memvid prerequisites (FFmpeg, libqrencode, ZBar) so residual video frames can be encoded/decoded.

### Chat TUI (Standalone)
*A hummingbird chats in your terminal.*
- Start the local API: `fluxibri api server` (or bring everything up with `fluxibri up`).
- Run the chat UI: `go run ./cmd/chatui`
- Configure a custom API base via `OPENAI_API_BASE` (default `http://127.0.0.1:8100/v1`). Optional `OPENAI_API_KEY` is accepted but not required locally.
  - Debugging: `FLUXIBRI_TUI_DEBUG=1` writes Bubble Tea logs to `logs/chatui_debug.log`.
  - No alt-screen: `FLUXIBRI_TUI_NO_ALTSCREEN=1` to keep output on the main screen.

### Cline / OpenAI-compatible Integration
*One endpoint, many tools.*
- Base URL: `http://127.0.0.1:8100/v1`
- API Key: any placeholder (e.g., `fluxibri`)
- Endpoints supported: `/v1/chat/completions` (streams via SSE), `/v1/embeddings`, `/v1/audio/transcriptions`
Point your client (e.g., Cline) to that base URL and key to use Fluxibri locally.

*A final flutter verifies the setup.* Run `bash scripts/setup_fluxibri.sh` to install prerequisites, download the test models and run the smoke test.

You can also start from scratch with `fluxibri devstack --build`. This command builds all container images and launches the services in one step. See [Dev Up Workflow](docs/technical/guides/Dev_Up_Workflow.md) for a detailed walkthrough.
Add `--start-model-server` to launch the demo server.
Run `git submodule sync --recursive` if you see path errors after switching branches.

## Required Tool Versions

*Tiny feathers check our tools.* Verify these minimum versions before you start:

| Tool | Version | Docs |
| ---- | ------- | ---- |
| **Go** | **≥1.25.0** | [Go Programming Language](https://golang.org/) |
| GCC | ≥11 | [GNU GCC](https://gcc.gnu.org/)|
| Clang | ≥15 | [Clang](https://clang.llvm.org/) |
| CMake | ≥3.18 | [CMake](https://cmake.org/) |
| ShellCheck | ≥0.9 | [ShellCheck](https://www.shellcheck.net/) |

*Takeaway: a matching toolkit keeps the build smooth.*

### Micro worker default
*A miniature hum is enough.* The micro worker ships with the Gemma-3n E2B weights. Set `MICRO_MODEL_REPO` and `MICRO_MODEL_PATH` in `.env` to fetch or point at a different model.

```bash
MICRO_MODEL_REPO=myuser/other-gemma
MICRO_MODEL_PATH=${MODEL_CACHE}/other-gemma/other-gemma-Q4_K_M.gguf
```

The helper now calls `scripts/check_prereqs.sh` after installing dependencies.
It verifies that `pre-commit` is available and installs it with `pipx` if the package manager has none.
Missing tools like `ffmpeg` or Docker are reported there, so manual package installation is rarely needed. Ensure `BIG_MODEL_PATH` points to a real `.gguf` file before starting the stack.
*Tiny wingbeats compile the library for you.* If you prefer manual control, initialise the submodule and build the bindings with:

```bash
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
scripts/setup_llama_cpp.sh --arch amd64,arm64
## Updating
Run `scripts/update_llama.sh` to pull the latest pinned commit and rebuild `libllama.a`. The script also tidies `go.sum`.
```
`git submodule sync` refreshes the path from `.gitmodules` so no pathspec errors flutter in.

This step compiles the vendored sources under `third_party/llama.cpp/build/<arch>`
and installs a `llama.pc` file. Pass `--install-prefix` to place the headers and
archives elsewhere:
Verify that `libllama.a` and its ggml archives appear in this folder after the
run. Otherwise rerun the script with `--force`.
`setup_llama_cpp.sh` prints the correct `PKG_CONFIG_PATH` line and writes
`local_env/llama_env.sh`. Source the file so Go resolves all CGO flags
automatically. When you pass multiple architectures the file sets
`PKG_CONFIG_PATH` for the first entry. Manual `CGO_*` variables are no longer
required.

```bash
export PKG_CONFIG_PATH="$(pwd)/third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
```
CI runners append the module path so pkg-config resolves bundled files:
```bash
export PKG_CONFIG_PATH="$(go env GOPATH)/pkg/mod/pkgconfig:$(pkg-config --variable pc_path pkg-config)"
```

The helper now creates `local_env/llama_env.sh` for you so every shell finds the
pkg-config data:

```bash
scripts/setup_llama_cpp.sh --arch amd64,arm64
source local_env/llama_env.sh
export BUILDX_BAKE_ENTITLEMENTS_FS=0
```

Verify the library with:

```bash
go run ./cmd/check_llama_env
```
When the command reports missing symbols, rebuild with `--force` and regenerate `llama_env.sh`.

Before running the unit tests verify the environment with:

```bash
make check-prereqs
```
This ensures the compiled libraries are available and Redis is reachable (system service or container). `scripts/check_prereqs.sh` builds the helper on demand so no prebuilt binary is required. When multiple architectures were built `check_prereqs` validates each set of libraries.

### Build llama examples

Run the helper to compile `llama-cli` and other examples:

```bash
scripts/build/build_llama_examples.sh
```

Once built, test a tiny model locally:

```bash
scripts/extras/run_small_model.sh
```

### Local build flags

All Go commands must enable the Llama backend. Use `CGO_ENABLED=1` and the `llama` build tag when building or testing locally:

```bash
CGO_ENABLED=1 go build -tags llama ./cmd/fluxibri
CGO_ENABLED=1 go test -tags llama ./...
```


### Troubleshooting failing tests

*A stuck hummingbird rarely finds missing nectar.* When `go test` aborts with `cannot find -llama` or `pkg-config` errors,
rebuild the bindings and export the pkg-config path:

```bash
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
export PKG_CONFIG_PATH="$(pwd)/third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
source local_env/llama_env.sh
export BUILDX_BAKE_ENTITLEMENTS_FS=0
```

Missing tools such as `ffmpeg`, `docker` or `pkg-config` also cause failures. Run `./fluxibri install --yes` or see
[Check Prerequisites](docs/technical/guides/Check_Prerequisites.md) for the full list.
The default `go test ./...` run focuses on fast unit coverage (no ffmpeg builds, no Docker side-effects).
Use the new smoke harness when you need the full end-to-end checks:

```bash
./scripts/test_smoke.sh           # runs `-tags smoke` and memvid integration suites
go test -tags memvid_integration ./pkg/memvid   # mp4/ffmpeg pipeline only
```

`scripts/test_smoke.sh` wraps the previously slow buildx + ffmpeg flows so CI and developers can opt in explicitly.
If gRPC TLS errors appear, generate certificates with `scripts/ops/setup_tls.sh` (see [Environment](docs/technical/guides/Environment.md#grpc-server)).

More CGO tips live in the [Troubleshooting guide](docs/technical/guides/Troubleshooting.md#cgo-binding-issues).

### Redis connection issues

*A flurry of requests can overwhelm our tiny wings.* When Redis logs `pool timeout` errors during tests or heavy workloads, increase the pool size:

```bash
REDIS_POOL_SIZE=50
REDIS_POOL_TIMEOUT_MS=2000
```

Bare‑Metal ist der Standard: Dev‑Up nutzt einen bereits laufenden Redis und startet ansonsten einen lokalen Prozess oder weicht auf freie Ports aus. Der Compose‑Weg (`fluxibri devstack`) sucht einen Container namens `redis-stack`. Setze `REDIS_CONTAINER_NAME`, wenn du einen anderen Namen verwendest.

Apply these settings in `.env` and restart the stack so each client picks up the new limits.

See [LlamaCPP Setup](docs/technical/guides/LlamaCPP_Setup.md) for more background on cross-compiling.

### Platform notes

*A chirp points to the full nest.*

The detailed Ubuntu and Raspberry Pi instructions moved to [Dev Up Workflow](docs/technical/guides/Dev_Up_Workflow.md). Follow that guide when preparing a new machine.

## Multi-Architecture Builds

*A hummingbird hovers across CPUs.* Run `fluxibri build -p linux/amd64` on x86_64 hosts and `fluxibri build -p linux/arm64` on ARM boards. For both at once execute `docker buildx bake --set '*.platform=linux/amd64,linux/arm64' --push`. See [Multi-Arch Registry Build](docs/technical/guides/MultiArch_Registry_Build.md) for the full workflow.
Before building ensure the submodule is initialized:

```bash
git submodule update --init third_party/llama.cpp
```


--8<-- "docs/snippets/fluxshare_network.md"

## Monitoring

*Tiny pulses reveal the hummingbird's heartbeat.*

Each service exposes Prometheus metrics when `PROM_PORT` is set. Browse `http://localhost:$PROM_PORT/metrics` in your browser. Integration tests override the variable with `PROM_PORT=0` to pick a free port automatically.

## Licensing

*Open wings, clear paths.*

Fluxibri’s core is open source under the Apache License 2.0. Optional Business‑tier modules are commercially licensed, with a Non‑Profit License (NPL) for eligible organisations.

- Core license: `LICENSE` (Apache‑2.0)
- Notice: `NOTICE`
- Overview: `docs/business/strategy/Licensing_Overview.md`
- Non‑Profit policy: `docs/business/strategy/NonProfit_License_Policy.md`
- Third‑party notices: `THIRD_PARTY_NOTICES.md`

Takeaway: Use the permissive OSS core freely; apply for NPL or a Business license when you need advanced modules.
