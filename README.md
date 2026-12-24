# Fluxibri — Solar-Powered Local AI

Fluxibri runs AI privately on the computers in your home and aligns heavy compute with your household's live solar power and battery reserve — with **zero cloud fallback, zero API subscriptions, and zero data leaving your hardware**.

[Website & Docs](https://mfahsold.github.io/fluxibri_core/) ·
[Part 1: Overview & Key Facts](#part-1-for-everyone-and-key-facts) ·
[Part 2: Deep Technical Architecture](#part-2-deep-technical-architecture) ·
[Product Essay](https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/) ·
[Household Guide](docs/guide.md) ·
[Install](docs/install.md#workstation-macos-apple-silicon)

[![Rust Powergate](https://img.shields.io/badge/Powergate-Rust%20%2B%20Python%20parity-dea584)](rust-gate/)
[![Lean 4 Proofs](https://img.shields.io/badge/Lean%204-7%20verified%20suites-6b4fbb)](verification/)
[![Unsloth Core MLX](https://img.shields.io/badge/Unsloth%20Core-MLX%20%2B%20GGUF-1a7f64)](workers/unsloth-text/)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

![Fluxibri — Solar-Aware Local AI Overview](docs/assets/blog/fluxibri-vision-hero.png)

---

## Part 1: For Everyone and Key Facts

### The Idea in Plain Language

Cloud AI hides electricity use and personal data behind remote servers. Conventional local AI keeps everything private, but usually assumes unlimited wall power — keeping power-hungry models awake 24/7 even at night or when the house battery is low.

**Fluxibri connects local AI to your home's real energy rhythm:**

- **When the sun is shining**, Fluxibri unlocks your full local fleet — answering complex questions, speaking aloud, generating images or 3D models, and working through queued research reports on free rooftop surplus.
- **When clouds pass or evening arrives**, quick everyday questions still run on quiet, low-watt hardware, while heavy background jobs pause automatically at a safe checkpoint and resume when sunlight returns.
- **When energy is genuinely too low**, Fluxibri tells you honestly when the next solar window opens — instead of secretly uploading your private data to a cloud provider.

![How Fluxibri schedules AI across a 24-hour solar day](docs/assets/blog/fluxibri-solar-day-decisions.png)

### Key Facts at a Glance

| Fact | What It Means in Practice |
|---|---|
| **100% Local & Private** | Conversations, photos, documents, voice audio, and household notes stay on your own machines. Nothing leaves your home unless you explicitly ask for web search. |
| **Solar- & Battery-Aware** | Reads live solar generation, household load, and battery level (or a built-in simulated solar day if you don't have a smart meter yet). |
| **Starts on One Mac, Scales Across Devices** | Works out of the box on a single Apple Silicon Mac, and can pool optional low-power devices (Raspberry Pi 5, NVIDIA Jetson, Snapdragon laptop) as one system. |
| **Sleeps When Idle** | Heavy AI models load on demand and unload automatically when idle, keeping standby memory and power draw near zero. |
| **Open & Free (MIT License)** | No account, no cloud key, no telemetry, and no vendor lock-in. |

### Stable Everyday Capabilities

- **Ask, Read & Compare (`Ask` & Local Documents):** Ask everyday questions, analyze photos, inspect local PDFs, Markdown, and Office documents, or compare two receipts — from the native **macOS menu-bar app** (with Markdown/LaTeX rendering and Copy/Share actions) or the terminal menu (`fluxibri`). [Household guide](docs/guide.md)
- **Household Memory & Cited Research Dossiers:** Remembers durable household facts and past episodes that you can review or edit at any time, and compiles multi-section web research dossiers with source citations. [Everyday examples](docs/user-journey.md)
- **Fluxibri Voice:** Hands-free local voice assistant (`fluxibri voice`) that splits listening, thinking, and speaking across your devices — for example, a silent Raspberry Pi microphone/speaker in the living room paired with your Mac or mini-PC. [Talk to the house](docs/guide.md#talk-to-the-house)
- **Tasks for Sunny Hours:** Queue non-urgent work (long research reports, receipt checks, memory reviews, 3D exports) now; Fluxibri starts them automatically when solar surplus covers the job and resumes cleanly across interruptions. [Tasks for later](docs/guide.md#tasks-for-later)
- **Local Creative Studio (Images, Pixel-Art & 3D):** Generate and edit images locally, use the Mac Photo Booth (`fluxibri photo`), create print-ready high-resolution pixel-art with transparent cutouts, export validated 3D objects (`fluxibri 3d` → `.glb` + preview), and explore offline 3D maps (`fluxibri map`). [Media pipelines](docs/pixelart-pipeline.md)

### Where Fluxibri Fits — and Where It Does Not

- **Great fit:** Households, studios, and developers who want private, self-hosted AI across one or more personal computers and want compute to respect solar surplus and battery reserves.
- **Not the right tool:** Controlling physical smart-home switches/appliances (use Home Assistant), serving a single tiny model 24/7 on grid power (use a plain model server), or workloads with strict 24/7 cloud-SLA deadlines. [Vision & boundaries](docs/vision.md#where-fluxibri-fits)

---

## Part 2: Deep Technical Architecture

*This section covers the production architecture, runtime contracts, formal verification suites, and measured benchmarks on `main`.*

### 1. Architectural Principles & Single Decision Authority

Fluxibri deliberately avoids a distributed cluster orchestrator or runtime web dashboard. Responsibilities are strictly partitioned behind local HTTP and Unix-socket contracts:

1. **Powergate (`rust-gate/` on loopback `:8091`) — Production Admission & Routing Authority:**
   - Single-binary Rust service (`fluxibri-gate --production`, locked `Cargo.lock`, zero cloud or model-runtime SDKs, **6.1 MB peak RSS / ~1.3 MiB idle RSS**).
   - Evaluates live plant telemetry (`pv_w`, `load_w`, `battery_soc`, `grid_w`, tariff) with strict staleness guards. Missing, malformed, or insufficient power signals **fail closed** (`HTTP 503` / `429` with `Retry-After` and machine-readable error codes).
   - Separates `interactive` requests (admitted on solar surplus, bounded battery buffer, or cheap tariff) from `background` batch jobs (solar surplus only, capped by a daily Wh ledger).
   - Issues, renews, and revokes time-bounded voice leases (`/v1/session`, `/v1/session/renew`, `/v1/session/end`) with image-render exclusivity and active-draw accounting.
   - **Dependency-free Python Reference & Rollback (`powergate/`):** Kept in 100% behavioral parity via shared golden and randomized tests (`make verify-rust`) for immediate auditability and one-command rollback.
2. **Dynamic Model-Pool Arbitration & Non-Waking `WarmProbe`:**
   - Resolves logical aliases (`fleet`, `small`, `large`, `swarm`, `agent`, `quiet`, `vision:*`, `image:*`) dynamically across configured `MODEL_POOLS_JSON` candidates.
   - Scores candidates by capability, tool/vision support, tier `floor` (`X-Required-Tier: large` never silently downgrades to a `floor: "small"` worker), exact context-window token counting (`chat` and `responses` counters with automatic peer recount on overflow), host contention, `quality_rank`, EWMA latency, circuit-breaker health, and Voice I/O yield.
   - Tracks real `backend_running` state on lazy workers through a bounded, cached read-only `/healthz` `WarmProbe` (**1.4 ms median** under 50-request concurrency) that never wakes a sleeping model.
   - Emits bounded, prompt-free `gate.request` / `gate.forward` / `gate.session` logs recording `candidate_count`, `rejected`, `warm`, and `score`.
3. **Rust On-Demand Worker Proxy (`workers/on-demand-rust/`, `fluxibri-on-demand`):**
   - Minimal-dependency Rust standby proxy (**0.6–1.7 MiB RSS** on macOS arm64; **0.44–0.55 MiB RSS** static musl on Linux arm64 — 11–30× smaller than a Python interpreter) with full HTTP, SSE, and chunked-transfer streaming, process-group idle reaping, target-redacted logs, and `POST /_fluxibri/unload`.
   - macOS LaunchAgents and Linux ARM64 systemd units execute `fluxibri-on-demand` directly (cross-compiled as zero-dependency static `aarch64-unknown-linux-musl` binaries via `make build-linux-arm64` so edge nodes need no Rust toolchain); `workers/on_demand.py` remains in 100% parity as a dependency-free stdlib fallback.

### 2. Heterogeneous Native Silicon Fleet

Instead of forcing disparate hardware into a lowest-common-denominator container runtime, every worker speaks a uniform HTTP contract (`/healthz`, `/v1/models`, `/v1/chat/completions` or `/v1/images/*`) while targeting native acceleration:

| Node | Silicon & Runtime | Production Role |
|---|---|---|
| **Workstation (Apple Silicon Mac)** | Unsloth Core MLX (`workers/unsloth-text/`), MFLUX (`:8094`), XPixel (`:8096`), isolated Docker Sand3D/Blender (`:8097`) | Unified Gemma 4 12B text + vision (`:8090`), local image generation/editing, composable 128–2048 px pixel-art & RGBA cutouts, validated GLB 3D export, `fluxibri-sessiond`, and Powergate `:8091` |
| **NVIDIA Jetson Orin Nano** | CUDA `llama.cpp` (`deploy/hosts/jetson/`) | Low-watt fast 4B text & tool calling (Unsloth Qwen 3.5 4B UD-Q4_K_XL GGUF, `:8080`, 20 W budget) |
| **ThinkPad T14s Gen 6 (Snapdragon X Elite)** | Qualcomm Hexagon HTP v73 NPU + ARM64 CPU `llama.cpp` (`deploy/hosts/t14s/`) | Ultra-efficient 15 W NPU text (`qwen3.5-4b` `:8087`, `qwen3.5-9b` `:8098`) and on-demand 35B-A3B MoE reasoning (`:8089`) |
| **Raspberry Pi 5** | Native Rust `fluxibri-ax-vision` + AX8850 PCIe NPU & CPU audio (`deploy/hosts/pi5/`) | Bare-metal 5 W single-turn vision (`ax-vision` `:8082`), Vosk German ASR (`:8086`), adaptive sanoTTS / Phonon TTS (`:8186` / `:8185`), and Tarkh v2.4.1 `Qwen4-35B-A3B` DFlash2 CPU text (`:8191`) |

### 3. Formal Verification with Lean 4 (`verification/`)

Critical admission, scheduling, and state-transition invariants are specified and proved in **seven Lean 4 proof suites** and continuously cross-checked against the live Python and Rust implementations (`make verify-lean`):

- **`Powergate.lean`** — Energy admission monotonicity, staleness refusal, battery floor safety, and context-window fitting (1,130 parity cases).
- **`FleetDispatch.lean`** — Dynamic multi-node routing, tier budget bounds, host RAM/VRAM ceiling safety, and warm/contention scoring (528 dynamic multi-node cases).
- **`Memory.lean`** — Two-tier household memory packing budgets and item validity (6,943 cases).
- **`Swarm.lean`** — Multi-agent coordinator/worker/verifier state-machine termination and transition safety (3,456 cases / 70,272 transitions).
- **`ReceiptWork.lean`** — Durable checkpointed task lifecycle across solar `503`/`429` deferrals (256 cases / 7,936 transitions).
- **`ToolAccess.lean`** — Read/write/external tool capability authorization boundaries (640 cases).
- **`ArtifactPromotion.lean`** — Hash-verified model promotion, qualification failure handling, and atomic sidecar rollback (144 cases).

### 4. Durable Harness, Multi-Agent Swarm & Verified Fine-Tuning

- **Session Broker & Clients (`fluxibri/`, `app/`, `clients/control/`, `bridges/`):** `fluxibri-sessiond` owns durable conversations, voice session orchestration, and task queues over `~/.fluxibri/session.sock`, shared by the native Rust/AppKit macOS menu-bar app, terminal TUI/CLI, OpenAI HTTP clients, **ACP editor bridge** (`fluxibri acp`), **read-only Rust MCP stdio server** (`fluxibri mcp`), and optional **DeskDive desktop bridge** (`fluxibri desktop`).
- **Multi-Agent Coding Swarm (`harness/swarm.py`):** Decomposes multi-file engineering tasks across isolated Git worktrees (`coordinator → parallel worktree members → verifier`), routing every turn through Powergate (`fleet` / `quiet`) and extracting structured lessons into local memory.
- **Opt-In Fine-Tuning & Hash-Verified Promotion (`docs/unsloth-workflow.md`):** Exports explicitly opted-in local conversations/feedback (`scripts/unsloth_dataset.py`, hashes/counts only in manifests), trains LoRA/QLoRA adapters on Unsloth MLX with optional GGUF export (`scripts/unsloth_train.py`), and promotes packs to local or remote nodes with SHA-256 verification, backup sidecars, live qualification, and automatic rollback (`scripts/promote_unsloth_artifact.py`).

### 5. Measured Production Benchmarks

Measured on the reference four-node fleet (Apple M2 Pro 16 GB, Jetson Orin Nano Super, Snapdragon X Elite T14s, Raspberry Pi 5; simulated solar plant; competing resident workers unloaded on 16 GB workstation):

![Measured fleet and Rust control-plane benchmarks](docs/assets/blog/fluxibri-fleet-benchmarks.png)

| Subsystem / Node | Measured Result |
|---|---|
| **Rust Powergate (`fluxibri-gate`, `:8091`)** | **6.1 MB peak RSS** (vs 26.1 MB Python); `/power` **3,768 rps**, `/channels` **3,047 rps** (50 req / 4 concurrent, 0 errors) |
| **Rust Standby Proxy (`fluxibri-on-demand`)** | **0.6–1.7 MiB idle RSS** on macOS arm64 (vs 19.3 MiB Python); **0.44–0.55 MiB RSS** static musl on Linux arm64; 50-call `WarmProbe` burst **1.4 ms median**, 0 false wakes |
| **Mac M2 Pro — Gemma 4 12B (Unsloth MLX)** | Cold load **11.8 s**; warm TTFT **0.61 s**; multimodal vision **5.85 s**; 4,798-token context **23.97 s** |
| **Jetson Orin Nano — Qwen 3.5 4B (CUDA)** | **58.8 tok/s** prefill / **15.4 tok/s** decode (`UD-Q4_K_XL`, 16K ctx, 2 concurrent slots, ~920 MiB free unified RAM) |
| **ThinkPad T14s — Hexagon HTP v73 NPU & CPU** | `qwen3.5-4b` NPU (**148.5 tok/s** prefill / **11.0 tok/s** decode, **~15 W**) + `qwen3.5-9b` NPU (**93.1 tok/s** prefill / **6.8 tok/s** decode) + `qwen4-35b-a3b` (`AD-IQ2-Quality-v3`) CPU MoE (**12.9 tok/s**) with structured tool calls |
| **Raspberry Pi 5 — Vision, Voice & Tarkh v2.4.1** | AX8850 vision **0.75 s** (**5 W**, `528 KiB` Rust worker RSS); Tarkh v2.4.1 `Qwen4-35B-A3B` **8.8–9.1 tok/s** (burst **19.2 tok/s** DFlash2); sanoTTS **0.524 s**; Vosk ASR **1.22 s** |
| **Local Media & 3D Pipelines (Mac)** | PxlTshirt 128 px → 2048² RGB + RGBA cutout **0.436 s**; MFLUX 1024² **52.7 s**; isolated Sand3D GLB + PNG render **3.6 s** |

Full test conditions and hardware profiles: [docs/models.md](docs/models.md) · [docs/resource-hotspots.md](docs/resource-hotspots.md).

### Try the Energy Policy Without Models

With Git, Make, `curl`, Python 3.9+, and Cargo (Rust) on any computer, build `fluxibri-gate` and `fluxibri-on-demand` and run a simulated solar day with **zero model downloads**:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Watch `decision.allowed`, `decision.tier`, and `decision.reason` shift across simulated sunlight, clouds, and nightfall, then stop cleanly with `make down`.
[Solar demo walkthrough](docs/index.md#try-the-energy-policy-without-models) · [Full installation guide](docs/install.md#workstation-macos-apple-silicon)

### Verification, Operations & Repository Map

```bash
make verify-local  # Python gate, harness, session, ACP, Rust gate & proxy parity, strings, links, ports
make verify-lean   # All 7 Lean 4 formal proof suites + Python/Lean parity checkers
make verify        # Full Mac verification including Fluxibri Voice runtime and native Swift audio client
make doctor-dev    # Isolated end-to-end chain with simulated solar plant and fixture worker
make doctor        # Live health check across Powergate, sessiond, scheduler, and configured fleet channels
make release-audit # Verify deployed commit stamps across all configured remote Linux hosts
```

| Path | Responsibility |
|---|---|
| `rust-gate/` | Production Rust Powergate decision & routing authority on loopback `:8091` |
| `powergate/` | Dependency-free Python stdlib reference & immediate rollback gate (parity-tested with `rust-gate/`) |
| `workers/on-demand-rust/`, `workers/` | Rust `fluxibri-on-demand` standby proxy, `on_demand.py` launcher/fallback, and native workers (Unsloth MLX, MFLUX, XPixel, Sand3D, Pi NPU, TTS) |
| `fluxibri/` | `fluxibri-sessiond` broker, turn planning, composable media pipelines, artifact-promotion policy, and terminal TUI |
| `harness/` | Interactive `ask.py`, two-tier household memory, solar background scheduler, and multi-agent Git-worktree swarm |
| `voice/`, `app/`, `clients/control/`, `bridges/` | Split ASR→LLM→TTS runtime, native macOS menu-bar app, Rust socket/MCP client, ACP editor bridge, and browser handoff |
| `verification/` | Lean 4 specifications, formal proofs, and Python/Lean parity verifiers |
| `deploy/`, `scripts/` | Declarative host profiles (`workstation`, `jetson`, `t14s`, `pi5`), idempotent installers, doctor, release audit, and Unsloth tooling |
| `docs/`, `mkdocs.yml` | GitHub Pages documentation site (MkDocs Material), guides, architecture, and ADR log ([docs/decisions.md](docs/decisions.md)) |
| `archive/` | Retired legacy components and superseded working papers (never imported by the production runtime) |

### License

Fluxibri's gate, standby proxy, harness, session service, native clients, and active voice runtime are **MIT-licensed**. Third-party model weights and upstream components carry their respective licenses.
[MIT License](LICENSE) · [Third-party licenses & attribution](docs/licenses.md) · [Changelog](CHANGELOG.md)
