<p align="left">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/fluxibri-wordmark-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/brand/fluxibri-wordmark-light.svg">
    <img alt="Fluxibri — Solar-Powered Local AI" src="docs/assets/brand/fluxibri-wordmark-light.svg" width="540">
  </picture>
</p>

# Fluxibri — Private Local AI That Follows Your Roof's Sun

Fluxibri turns the computers in your home into one private, solar-aware AI assistant and creative studio. It aligns compute with your household's live photovoltaic generation and battery reserve — with **zero cloud fallback, zero API subscriptions, and zero private data leaving your hardware**.

[Website & Docs](https://mfahsold.github.io/fluxibri_core/) ·
[Part 1: Overview & Key Facts](#part-1-for-everyone-and-key-facts) ·
[Part 2: Deep Technical Architecture](#part-2-deep-technical-architecture) ·
[Vision & Thesis](docs/vision.md) ·
[Product Essay](https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/) ·
[Household Guide](docs/guide.md) ·
[Install](docs/install.md#workstation-macos-apple-silicon)

[![Rust Powergate](https://img.shields.io/badge/Powergate-Rust%20%2B%20Python%20parity-00b89c?style=flat-square&labelColor=051820)](rust-gate/)
[![Live Swarm](https://img.shields.io/badge/Swarm%20c%3D6-19%2F24%20%C2%B7%209.46%20s%20%C2%B7%200%20err-00d4ff?style=flat-square&labelColor=051820)](docs/index.md#4-measured-fleet-control-plane-benchmarks)
[![Lean 4 Proofs](https://img.shields.io/badge/Lean%204-7%20verified%20suites-ffbe0b?style=flat-square&labelColor=051820)](verification/)
[![Native Silicon](https://img.shields.io/badge/Silicon-ROCm%20%C2%B7%20MLX%20%C2%B7%20CUDA%20%C2%B7%20Hexagon%20%C2%B7%20AX8850-a855f7?style=flat-square&labelColor=051820)](docs/models.md)
[![License: MIT](https://img.shields.io/badge/license-MIT-00e696?style=flat-square&labelColor=051820)](LICENSE)

| Choose Your Path | Start Here |
|---|---|
| **For everyone & households** *(no coding background needed)* | [Part 1: Plain-Language Overview](#part-1-for-everyone-and-key-facts) · [Household Guide](docs/guide.md) · [Everyday Examples](docs/user-journey.md) · [Vision](docs/vision.md) |
| **For engineers & integrators** *(architecture, APIs, proofs, benchmarks)* | [Part 2: Technical Architecture](#part-2-deep-technical-architecture) · [Architecture](docs/architecture.md) · [Benchmarks](docs/benchmarks.md) · [Models](docs/models.md) · [API Contract](docs/harness-contract.md) |

![Fluxibri — Solar-Aware Local AI Overview](docs/assets/blog/fluxibri-vision-hero.png)

---

## Part 1: For Everyone and Key Facts

### Why Fluxibri Exists

Cloud AI hides both its electricity draw and your private documents inside remote data centers. Typical self-hosted AI keeps data at home, yet assumes unlimited grid power — keeping heavy models awake 24/7 even after sunset or when the house battery is guarding overnight baseload.

**Fluxibri connects local AI directly to your home's real energy rhythm:**

- **Sunny hours (rooftop surplus):** Your full local fleet unlocks — deep multimodal answers, spoken room-to-room conversation, image & 3D creation, and long research dossiers run on free solar surplus.
- **Passing clouds or evening:** Quick everyday questions route automatically to quiet, low-watt hardware (5–20 W), while heavy background tasks pause cleanly at a saved checkpoint and resume when sunlight returns.
- **Low battery at night:** Fluxibri tells you honestly why heavy work is waiting and when to retry — instead of silently sending your private files to a cloud provider.

![How Fluxibri schedules AI across a 24-hour solar day](docs/assets/blog/fluxibri-solar-day-decisions.png)

### Key Facts at a Glance

| Fact | What It Means in Everyday Use |
|---|---|
| **100% Local & Private** | Conversations, photos, PDFs, Office documents, voice audio, and household notes stay on your own machines. Nothing touches the internet unless you explicitly ask for web search. |
| **Solar- & Battery-Aware** | Reads live solar generation, household load, and battery state — or runs a built-in simulated solar day if you want to try everything before connecting a smart meter. |
| **One Mac to a Home Fleet** | Works out of the box on one Apple Silicon Mac and optionally pools low-power companions (Raspberry Pi 5, NVIDIA Jetson, Snapdragon laptop) into one seamless assistant. |
| **Near-Zero Standby Draw** | Heavy AI models wake on demand behind sub-megabyte Rust standby proxies and unload automatically when idle, keeping machines cool and silent. |
| **Open & Free (MIT License)** | No accounts, no monthly fees, no API keys, no telemetry, and no vendor lock-in. |

### Current, Stable Product Capabilities

- **Ask, Read & Compare (`Ask` & Local Documents):** Ask everyday questions, inspect photos, read local PDFs, Markdown, and Office files, or compare two receipts side by side — from the native **macOS menu-bar app** (streaming progress, Markdown/LaTeX answers, Copy/Share) or the `fluxibri` terminal menu. [Household guide](docs/guide.md)
- **Household Memory & Cited Research Dossiers:** Keeps reviewable household facts and past episodes (`fluxibri memory review`), and compiles multi-section cited web research dossiers that survive solar pauses. [Everyday examples](docs/user-journey.md)
- **Fluxibri Voice:** Hands-free local voice assistant (`fluxibri voice`) that splits listening, thinking, and speaking across your devices — such as a 5 W Raspberry Pi microphone/speaker in the living room paired with an edge GPU or Mac. [Talk to the house](docs/guide.md#talk-to-the-house)
- **Tasks for Sunny Hours:** Queue non-urgent reports, receipt checks, memory reviews, or 3D jobs; Fluxibri starts them automatically when rooftop surplus covers the work and resumes from confirmed checkpoints. [Tasks for later](docs/guide.md#tasks-for-later)
- **Local Creative Studio (Images, Pixel-Art, 3D & Maps):** Generate and edit local images, take stylized Photo Booth portraits (`fluxibri photo` or `/cheese`), create print-ready 2048 px pixel-art with transparent cutouts, export validated `.glb` 3D objects (`fluxibri 3d`), and explore offline 3D maps (`fluxibri map`). [Media pipelines](docs/pixelart-pipeline.md)

### Where Fluxibri Fits — and Where It Does Not

| Need | Recommended Tool |
|---|---|
| **Private AI across one or more home devices governed by solar & battery power** | **Fluxibri** |
| **Switching physical smart-home relays, heaters, or wallboxes** | **Home Assistant** or your inverter EMS (Fluxibri governs *compute*, never physical appliances) |
| **Serving one model 24/7 on flat-rate grid power** | **MLX / `llama-server` / Ollama** directly |
| **Hard 24/7 cloud SLAs or multi-tenant SaaS hosting** | **Continuously powered server infrastructure** |

Full product thesis and deliberate boundaries: [Vision & product thesis](docs/vision.md).

---

> **End of Plain-Language Overview — Technical Reference Below**
>
> If you just want to use Fluxibri at home, stop here and open the [Household Guide](docs/guide.md) or [Everyday Examples](docs/user-journey.md). Everything below documents the Rust control plane, silicon fleet, Lean 4 proofs, and benchmarks.

## Part 2: Deep Technical Architecture

*Production architecture, verified runtime contracts, formal proofs, and measured benchmarks on `main`.*

### 1. Control Plane & Single Decision Authority

Fluxibri avoids distributed cluster orchestrators and runtime web dashboards. Responsibilities are partitioned behind crisp local HTTP and Unix-socket seams:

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
3. **Bare-Metal Rust Standby Proxy (`workers/on-demand-rust/`, `fluxibri-on-demand`):**
   - Minimal-dependency Rust standby proxy (**0.6–1.7 MiB RSS** on macOS arm64; **0.44–0.55 MiB RSS** static `aarch64-unknown-linux-musl` on Linux arm64 — 11–37× smaller than a Python interpreter) with HTTP, SSE, and chunked-transfer streaming, process-group idle reaping, target-redacted logs, and `POST /_fluxibri/unload`.
   - macOS LaunchAgents and Linux ARM64 systemd units execute `fluxibri-on-demand` directly (cross-compiled via `make build-linux-arm64` so edge nodes need no Rust toolchain); `workers/on_demand.py` remains in 100% parity as a dependency-free stdlib fallback.

### 2. Heterogeneous Native Silicon Fleet

Every worker speaks a uniform HTTP contract (`/healthz`, `/v1/models`, `/v1/chat/completions` or `/v1/images/*`) while targeting native silicon acceleration:

| Node | Silicon & Runtime | Production Role |
|---|---|---|
| **GPU Server (`fluxibri-server`)** | ROCm 7.2.4 `llama.cpp` (`gfx1100`, `deploy/hosts/fluxibri-server/`) | High-throughput burst node: Ryzen 7 7800X3D + Radeon RX 7900 XT (20 GiB VRAM), `Uni-Merge-Qwen3.5-9B-DomainMix-16in1-Q8_0` (`qwen3.5-9b-unimerge`, `:8088`, two 16K `q8_0` KV slots, ~6 W GPU idle; `gemma-4-12B-it-Q8_0` kept for rollback) |
| **Workstation (Apple Silicon Mac)** | Unsloth Core MLX (`workers/unsloth-text/`), Metal `llama.cpp` (`:8095`), MFLUX (`:8094`), XPixel (`:8096`), isolated Docker Sand3D/Blender (`:8097`) | Unified Gemma 4 12B text + vision (`:8090`), `SmolSwarm-9B` (`:8095`), local image/print generation & RGBA cutouts, validated GLB 3D export, `fluxibri-sessiond`, and Powergate `:8091` |
| **NVIDIA Jetson Orin Nano** | CUDA `llama.cpp` (`deploy/hosts/jetson/`) | Low-watt fast text, voice brain & tool calling (`Uni-Merge-Qwen3.5-2B-DomainMix-16in1-Q8_0`, `qwen3.5-2b-unimerge`, `:8080`, two 8K `q8_0` KV slots, 20 W budget; `qwen3.5-4b` kept for rollback) |
| **ThinkPad T14s Gen 6 (Snapdragon X Elite)** | Qualcomm Hexagon HTP v73 NPU + Oryon ARM64 CPU `llama.cpp` (`deploy/hosts/t14s/`) | Ultra-efficient 15 W NPU text (`qwen3.5-4b` 3-HTP `:8087`, `qwen3.5-9b` 4-HTP `:8098`), `Qwen4-35B-A3B` (`AD-IQ2-Quality-v3`) MoE (`:8089`) & Dust 9B (`:8096`) with idle sibling release handoff |
| **Raspberry Pi 5 (Edge I/O)** | Native Rust `fluxibri-ax-vision` + AX8850 PCIe NPU & CPU audio (`deploy/hosts/pi5/`) | Bare-metal 5 W single-turn vision (`ax-vision` `:8082`), Vosk German ASR (`:8086`), and adaptive sanoTTS / Phonon TTS (`:8186` / `:8185`) |
| **Raspberry Pi 5 (Dedicated Worker)** | Tarkh v2.4.1 ARM64 (`deploy/hosts/pi5-worker/`) | Standalone 16 GiB Cortex-A76 speculative MoE node running `Qwen4-35B-A3B` + DFlash2 (`:8191`, ~27 W burst, isolated from voice I/O) |

### 3. Formal Verification with Lean 4 (`verification/`)

Critical admission, scheduling, and state-transition invariants are specified and proved in **seven Lean 4 proof suites** and continuously cross-checked against live Python and Rust code (`make verify-lean`):

- **`Powergate.lean`** — Energy admission monotonicity, staleness refusal, battery floor safety, and context-window fitting (1,130 parity cases).
- **`FleetDispatch.lean`** — Dynamic multi-node routing, tier budget bounds, host RAM/VRAM ceiling safety, and warm/contention scoring (528 dynamic multi-node cases).
- **`Memory.lean`** — Two-tier household memory packing budgets and item validity (6,943 cases).
- **`Swarm.lean`** — Multi-agent coordinator/worker/verifier state-machine termination and transition safety (3,456 cases / 70,272 transitions).
- **`ReceiptWork.lean`** — Durable checkpointed task lifecycle across solar `503`/`429` deferrals (256 cases / 7,936 transitions).
- **`ToolAccess.lean`** — Read/write/external tool capability authorization boundaries (640 cases).
- **`ArtifactPromotion.lean`** — Hash-verified model promotion, qualification failure handling, and atomic sidecar rollback (144 cases).

### 4. Durable Harness, Multi-Agent Swarm & Verified Fine-Tuning

- **Session Broker & Native Clients (`fluxibri/`, `app/`, `clients/control/`, `bridges/`):** `fluxibri-sessiond` owns durable conversations, voice session orchestration, and task queues over `~/.fluxibri/session.sock`, shared by the native Rust/AppKit macOS menu-bar app, terminal TUI/CLI, OpenAI HTTP clients, **ACP editor bridge** (`fluxibri acp`), **read-only Rust MCP stdio server** (`fluxibri mcp`), and optional **DeskDive desktop bridge** (`fluxibri desktop`).
- **Multi-Agent Coding Swarm (`harness/swarm.py`):** Decomposes multi-file engineering tasks across isolated Git worktrees (`coordinator → parallel worktree members → verifier`), routing every turn through Powergate (`fleet` / `quiet`) and extracting structured lessons into local memory.
- **Opt-In Fine-Tuning & Hash-Verified Promotion (`docs/unsloth-workflow.md`):** Exports explicitly opted-in local conversations/feedback (`scripts/unsloth_dataset.py`, hashes/counts only in manifests), trains LoRA/QLoRA adapters on Unsloth MLX with optional GGUF export (`scripts/unsloth_train.py`), and promotes packs to local or remote nodes with SHA-256 verification, backup sidecars, live qualification, and automatic rollback (`scripts/promote_unsloth_artifact.py`).

### 5. Measured Production Benchmarks

Measured on the live six-node fleet (ROCm RX 7900 XT server, Apple M2 Pro 16 GB, Jetson Orin Nano Super, Snapdragon X Elite T14s, dual Raspberry Pi 5; simulated solar plant; competing resident workers unloaded on 16 GB workstation; refreshed 2026-12-25):

![Measured fleet and Rust control-plane benchmarks](docs/assets/blog/fluxibri-fleet-benchmarks.png)

| Subsystem / Node | Measured Result |
|---|---|
| **Rust Powergate (`fluxibri-gate`, `:8091`)** | **6.1 MB peak RSS** (vs 26.1 MB Python); `/power` **3,768 rps**, `/channels` **3,047 rps** (50 req / 4 concurrent, 0 errors) |
| **Rust Standby Proxy (`fluxibri-on-demand`)** | **0.6–1.7 MiB idle RSS** on macOS arm64 (vs 19.3 MiB Python); **0.44–0.55 MiB RSS** static musl on Linux arm64; 50-call `WarmProbe` burst **1.4 ms median**, 0 false wakes |
| **`fluxibri-server` — Uni-Merge 9B DomainMix Q8_0 (ROCm 7.2.4)** | **73.5 tok/s** decode / **3,038 tok/s** 3K prefill; **18/24 (75 %)** eval, **0.52 s** p50, **0.0359 Wh/req**; **~6 W** idle / **249 W** burst |
| **Mac M2 Pro — MLX & Metal (`16 GiB`)** | Gemma 4 12B MLX **22.9 tok/s** (**0.37 s** warm TTFT, **5.85 s** vision); `SmolSwarm-9B` Metal **26.3 tok/s** (**0.13 s** warm TTFT) |
| **Jetson Orin Nano — Uni-Merge 2B DomainMix Q8_0 (CUDA)** | **36.1 tok/s** decode / **1,479 tok/s** 3K prefill; **15/24 (63 %)** eval, **1.47 s** p50, **0.0081 Wh/req**, **3.1 GiB** RAM |
| **ThinkPad T14s — Hexagon HTP v73 NPU & CPU** | `qwen3.5-4b` NPU (**148.5 tok/s** prefill / **11.0 tok/s** decode, **~15 W**); `qwen3.5-9b` NPU (**93.1 / 6.8 tok/s**; 4-cycle `fastrpc3.ko` fix: **6.95–6.99 tok/s**, 0 leaks); `qwen4-35b-a3b` CPU MoE (**12.9 tok/s** warm baseline; **4.0 tok/s** cold-mmap under swarm) |
| **Raspberry Pi 5 — Edge I/O & Tarkh v2.4.1 Worker** | AX8850 vision **0.75 s** (**5 W**, `528 KiB` Rust RSS); sanoTTS **0.524 s**; Vosk ASR **1.22 s**; dedicated `pi-worker` Tarkh v2.4.1 `Qwen4-35B-A3B` **9.7 tok/s** warm (**0.26 s** TTFT, DFlash2 burst **19.2 tok/s**) |
| **Live Swarm (`model: "swarm"`, `c=6`, 24 tasks)** | **19/24 (79 %)** in **9.46 s** (**5.17× speedup**, p50 **1.51 s**, **0/24 errors**; routed `rocm: 15`, `jetson: 5`, `pi-worker: 3`, `text: 1`) |
| **Local Media & 3D Pipelines (Mac)** | PxlTshirt 128 px → 2048² RGB + RGBA cutout **0.436 s**; MFLUX 1024² **52.7 s**; isolated Sand3D GLB + PNG render **3.6 s** |

Full benchmark methodology, before/after live swarm tables, randomized A/B model evaluations, `t14s` FastRPC stability results, and mathematical model selection: [docs/benchmarks.md](docs/benchmarks.md) · [docs/models.md](docs/models.md) · [docs/resource-hotspots.md](docs/resource-hotspots.md).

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
| `workers/on-demand-rust/`, `workers/` | Rust `fluxibri-on-demand` standby proxy, `fluxibri-ax-vision`, `on_demand.py` fallback, and native workers (Unsloth MLX, MFLUX, XPixel, Sand3D, TTS) |
| `fluxibri/` | `fluxibri-sessiond` broker, turn planning, composable media pipelines, artifact-promotion policy, and terminal TUI |
| `harness/` | Interactive `ask.py`, two-tier household memory, solar background scheduler, and multi-agent Git-worktree swarm |
| `voice/`, `app/`, `clients/control/`, `bridges/` | Split ASR→LLM→TTS runtime, native macOS menu-bar app, Rust socket/MCP client, ACP editor bridge, and browser handoff |
| `verification/` | Lean 4 specifications, formal proofs, and Python/Lean parity verifiers |
| `deploy/`, `scripts/` | Declarative host profiles (`workstation`, `fluxibri-server`, `jetson`, `t14s`, `pi5`, `pi5-worker`), idempotent installers, brand asset generator, doctor, and Unsloth tooling |
| `docs/`, `mkdocs.yml` | GitHub Pages documentation site (MkDocs Material), guides, architecture, and ADR log ([docs/decisions.md](docs/decisions.md)) |
| `archive/` | Retired legacy components and superseded working papers (never imported by the production runtime) |

### License

Fluxibri's gate, standby proxy, harness, session service, native clients, and active voice runtime are **MIT-licensed**. Third-party model weights and upstream components carry their respective licenses.
[MIT License](LICENSE) · [Third-party licenses & attribution](docs/licenses.md) · [Changelog](CHANGELOG.md)
