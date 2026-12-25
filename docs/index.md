---
title: Fluxibri — Solar-Powered Local AI
description: Private AI on your own computers, governed by live household solar power — clear overview & key facts for everyone, plus deep technical architecture for engineers.
updated: 2026-12-25
---

<a id="fluxibri-solar-powered-local-ai-inference"></a>

<div class="fx-hero">
  <div class="fx-hero-top">
    <img class="fx-hero-emblem" src="assets/logo.svg" alt="Fluxibri Solar Hummingbird emblem" width="76" height="76">
    <div class="fx-hero-heading">
      <div class="fx-eyebrow">☀ Solar-Aware Local AI · 100% On Your Hardware</div>
      <h1>Private AI that follows <span>your roof's sun</span>.</h1>
    </div>
  </div>
  <p class="fx-hero-lead">
    <strong>Fluxibri</strong> turns one Apple Silicon Mac — or a mixed home fleet of Mac, Jetson, Snapdragon NPU, and Raspberry Pi devices — into one private assistant and creative studio governed by live household solar power and battery reserve. <strong>Zero cloud fallback. Zero subscriptions. Verified in Lean 4.</strong>
  </p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#part-1-for-everyone-and-key-facts">Start with Overview &amp; Key Facts</a>
    <a class="fx-btn fx-btn-secondary" href="#part-2-deep-technical-architecture">Technical Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="vision/">Our Vision &amp; Thesis</a>
    <a class="fx-btn fx-btn-secondary" href="#try-the-energy-policy-without-models">60-Second Solar Demo</a>
  </div>
  <div class="fx-stats">
    <div class="fx-stat">
      <span class="fx-stat-value fx-amber">0 Cloud Calls</span>
      <span class="fx-stat-label">Fail-closed privacy; data stays home</span>
    </div>
    <div class="fx-stat">
      <span class="fx-stat-value">6.1 MB / 0.5 MiB</span>
      <span class="fx-stat-label">Rust Powergate &amp; static standby proxy RSS</span>
    </div>
    <div class="fx-stat">
      <span class="fx-stat-value">4 Silicon Runtimes</span>
      <span class="fx-stat-label">Native MLX, CUDA, Hexagon &amp; AX8850</span>
    </div>
    <div class="fx-stat">
      <span class="fx-stat-value fx-amber">7 Lean 4 Suites</span>
      <span class="fx-stat-label">Proved admission, routing &amp; rollback</span>
    </div>
  </div>
</div>

<div class="grid cards" markdown>

-   :material-home-heart:{ .lg .middle } **Part 1 — For Everyone & Key Facts**

    Plain-language overview, how a solar AI day feels at home, everyday features, privacy guarantees, and where Fluxibri fits — no engineering background required.

    [Read Part 1](#part-1-for-everyone-and-key-facts) · [Household guide](guide.md) · [Everyday examples](user-journey.md)

-   :material-cpu-64-bit:{ .lg .middle } **Part 2 — Deep Technical Architecture**

    Rust Powergate (`:8091`), non-waking `WarmProbe`, native MLX/CUDA/Hexagon/AX8850 workers, 7 Lean 4 proof suites, open protocols, and live fleet benchmarks.

    [Jump to Part 2](#part-2-deep-technical-architecture) · [Architecture](architecture.md) · [Models & measurements](models.md)

</div>

![Fluxibri — Solar-Aware Local AI Overview](assets/blog/fluxibri-vision-hero.png)

---

<span class="fx-part-badge fx-part-everyone">Part 1 · Plain-Language Product Overview</span>

## Part 1: For Everyone and Key Facts

### Why We Built Fluxibri

Cloud AI sends your questions, family photos, financial documents, and voice recordings to remote data centers — hiding both privacy risks and electricity draw behind a subscription bill. Conventional local AI keeps your data private, yet treats wall power as infinite: heavy models stay pinned in memory day and night, draining wattage even when the sun has set.

**Fluxibri brings your AI into harmony with your home's real energy budget:**

<div class="fx-solar-grid">
  <div class="fx-solar-card fx-sunny">
    <div class="fx-solar-title">☀ Sunny Hours — Full Fleet Unlocked</div>
    <p>When rooftop panels produce surplus energy, Fluxibri unlocks everything: deep multimodal reasoning, natural room-to-room voice, local image and 3D creation, and queued research dossiers.</p>
  </div>
  <div class="fx-solar-card fx-clouds">
    <div class="fx-solar-title">⛅ Passing Clouds &amp; Evening — Agile &amp; Quiet</div>
    <p>Everyday questions route automatically to 5–20 W low-power hardware (NPU or compact edge GPU), while heavy background tasks pause safely at a checkpoint and resume when sunshine returns.</p>
  </div>
  <div class="fx-solar-card fx-night">
    <div class="fx-solar-title">🌙 Low Battery — Honest Protection</div>
    <p>When household reserves are protecting overnight baseload, Fluxibri tells you clearly when the next window opens — instead of secretly uploading private data to a cloud fallback.</p>
  </div>
</div>

![How Fluxibri schedules AI across a 24-hour solar day](assets/blog/fluxibri-solar-day-decisions.png)

### Key Facts at a Glance

| Key Fact | What It Means for Your Home or Studio |
|---|---|
| **100% Local & Private** | Chats, photos, PDFs, Office files, voice audio, and household notes stay on your hardware. Nothing touches the internet unless you explicitly ask for web search. |
| **Solar- & Battery-Governed** | Connects to your live solar/battery meter — or runs a built-in simulated solar day so you can experience every feature on a regular Mac or laptop right away. |
| **Starts on One Mac, Scales to a Fleet** | Runs cleanly on a single Apple Silicon Mac and optionally pools low-watt devices (Raspberry Pi 5, NVIDIA Jetson, Snapdragon ThinkPad) as one unified assistant. |
| **Sleeps Automatically** | Heavy AI weights wake on demand and unload when idle behind tiny Rust standby listeners, keeping standby RAM and power draw near zero. |
| **Open Source & Free (MIT)** | No account, no cloud API key, no monthly fee, and zero telemetry. |

### Current, Stable Everyday Features

<div class="grid cards" markdown>

-   :material-chat-processing-outline:{ .lg .middle } **Ask, Read & Compare**

    Ask everyday questions, inspect photos, read local PDFs, Office, and Markdown files, or compare two receipts from the **native macOS menu-bar app** (with Markdown/LaTeX & Copy/Share) or `fluxibri` terminal menu.

    [Household guide](guide.md) · [Everyday examples](user-journey.md)

-   :material-notebook-check-outline:{ .lg .middle } **Household Memory & Cited Dossiers**

    Keep reviewable household facts and past conversations (`fluxibri memory review`), and compile multi-section cited web research dossiers that checkpoint cleanly across solar pauses.

    [Memory & dossiers](features.md#3-text-vision-documents-research-dossiers-and-two-tier-memory)

-   :material-microphone-outline:{ .lg .middle } **Fluxibri Voice**

    Speak hands-free (`fluxibri voice`) with local speech recognition, language understanding, and natural German speech synthesis split cleanly across rooms and low-watt devices.

    [Talk to the house](guide.md#talk-to-the-house)

-   :material-weather-sunny-alert:{ .lg .middle } **Tasks for Sunny Hours**

    Queue non-urgent research reports, receipt checks, memory reviews, or 3D builds now; Fluxibri starts them automatically when rooftop solar surplus covers the job.

    [Tasks for later](guide.md#tasks-for-later)

-   :material-palette-outline:{ .lg .middle } **Images, Photo Booth & Print Pixel-Art**

    Generate and edit local images, snap stylized Photo Booth portraits (`/cheese`), and render print-ready 2048 px pixel-art with crisp transparent cutouts in under half a second.

    [Media pipelines](pixelart-pipeline.md) · [Print workflow](pxltshirt-integration.md)

-   :material-cube-scan:{ .lg .middle } **Validated 3D Objects & Offline Maps**

    Turn descriptions into verified `.glb` 3D models and PNG previews inside an isolated offline Blender container (`fluxibri 3d`), and explore local 3D city maps (`fluxibri map`).

    [Make a 3D design](guide.md#make-a-3d-design) · [Open a 3D map](guide.md#open-a-3d-map)

</div>

!!! tip "How Fluxibri fits alongside tools you may already use"

    - **Home Assistant** reads meters and switches physical appliances; **Fluxibri** reads energy telemetry to govern *AI compute* (and never actuates physical switches).
    - **Ollama / `llama.cpp` / MLX** serve models on one machine; **Fluxibri** adds the solar admission gate, dynamic multi-device routing, lazy standby proxies, voice leases, and durable solar task queues across them.
    - Read more in [Vision & product thesis](vision.md) and our essay [When Your AI Follows the Sun](blog/solar-aware-local-ai.md).

---

<span class="fx-part-badge fx-part-tech">Part 2 · Systems Engineering &amp; Verification</span>

## Part 2: Deep Technical Architecture

*Production architecture, runtime contracts, formal Lean 4 proofs, and measured benchmarks on `main`.*

### 1. Control Plane: Rust Powergate, Python Parity & Non-Waking `WarmProbe`

- **Single Decision Authority (`rust-gate/` on loopback `:8091`):** Production `fluxibri-gate --production` binary built with `cargo --locked` (**6.1 MB peak RSS / ~1.3 MiB idle RSS**, **3,768 rps** on `/power`, zero cloud or model-runtime SDKs). Evaluates live telemetry (`pv_w`, `load_w`, `battery_soc`, `grid_w`, tariff) and **fails closed** (`HTTP 503` / `429` + `Retry-After`) on stale, missing, or insufficient power.
- **Readable Reference & Instant Rollback (`powergate/`):** Dependency-free Python stdlib implementation kept in 100% behavioral parity by shared golden and randomized test suites (`make verify-rust`).
- **Dynamic Model-Pool Arbitration:** `MODEL_POOLS_JSON` candidates carry `quality_rank`, `floor`, and `role`. Both gates score candidates across capability, tool/vision requirements, tier `floor` (`X-Required-Tier: large` never downgrades to a `floor: "small"` worker), exact context-window token counting (`chat` / `responses` with peer overflow recounting), host contention, EWMA latency, circuit breakers, and Voice I/O yield.
- **Non-Waking `WarmProbe` & Explainable Logs:** A bounded, cached read-only `/healthz` probe (**1.4 ms median** across 50 concurrent calls) tracks real `backend_running` state without waking idle models. Prompt-free `gate.request` logs record `candidate_count`, `rejected`, `warm`, and `score`.
- **Bare-Metal Rust Standby Proxy (`workers/on-demand-rust/`, `fluxibri-on-demand`):** Minimal-dependency Rust proxy (**0.6–1.7 MiB RSS** on macOS arm64; **0.44–0.55 MiB RSS** static `aarch64-unknown-linux-musl` binary on every Linux ARM64 node — 11–37× smaller than Python) invoked directly by LaunchAgents and systemd units with SSE/chunked streaming, process-group idle reaping, and `POST /_fluxibri/unload` (`workers/on_demand.py` stays in parity as the zero-dependency Python fallback).

[Architecture & routing](architecture.md) · [Energy signals & policy](power-signals.md) · [Resource footprint](resource-hotspots.md)

### 2. Heterogeneous Native Silicon Workers & Verified Fine-Tuning

| Platform | Native Runtime | Stable Production Capabilities |
|---|---|---|
| **Apple Silicon Mac** | Unsloth Core MLX (`workers/unsloth-text/`), MFLUX (`:8094`), XPixel (`:8096`), isolated Docker Sand3D/Blender (`:8097`) | Unified Gemma 4 12B text + vision (`:8090`), local image generation/editing, 128–2048 px pixel-art & RGBA cutouts, validated GLB + PNG 3D export, `fluxibri-sessiond`, Powergate `:8091` |
| **NVIDIA Jetson Orin Nano** | CUDA `llama.cpp` | Fast 20 W interactive 4B text, voice brain & tool calling (Unsloth Qwen 3.5 4B `UD-Q4_K_XL` GGUF, `:8080`, two 16K slots) |
| **ThinkPad T14s (Snapdragon X Elite)** | Qualcomm Hexagon HTP v73 NPU + Oryon ARM64 CPU `llama.cpp` | 15 W NPU text (`qwen3.5-4b` 3-HTP `:8087`, `qwen3.5-9b` 4-HTP `:8098`) and on-demand `Qwen4-35B-A3B` (`AD-IQ2-Quality-v3`) MoE (`:8089`) |
| **Raspberry Pi 5** | Native Rust `fluxibri-ax-vision` + AX8850 PCIe NPU & CPU audio | Bare-metal 5 W single-turn vision (`ax-vision` `:8082`), Vosk German ASR (`:8086`), adaptive sanoTTS / Phonon TTS (`:8186` / `:8185`), Tarkh v2.4.1 `Qwen4-35B-A3B` DFlash2 CPU (`:8191`) |

- **Opt-In Fine-Tuning & Hash-Verified Promotion:** Export local opted-in session/feedback datasets (`scripts/unsloth_dataset.py`), train LoRA/QLoRA on MLX + export GGUF (`scripts/unsloth_train.py`), and promote to nodes with SHA-256 verification, sidecar backups, live contract qualification, and automatic rollback (`scripts/promote_unsloth_artifact.py`). [Unsloth workflow](unsloth-workflow.md)
- **Multi-Agent Coding Swarm (`harness/swarm.py`):** Coordinator plans multi-file work, parallel members execute in isolated Git worktrees through Powergate (`fleet` / `quiet`), and a verifier signs off while extracting reusable lessons into local memory. [Swarm architecture](architecture.md#the-multi-agent-swarm-path)

### 3. Formal Verification (7 Lean 4 Proof Suites)

Every core policy and state machine is formally proved in Lean 4 (`verification/`) and parity-checked against live Python and Rust code (`make verify-lean`):

- **Admission & Context Fitting** (`Powergate.lean`) · **Dynamic Multi-Node Fleet Dispatch & RAM Ceilings** (`FleetDispatch.lean`) · **Two-Tier Memory Packing** (`Memory.lean`) · **Multi-Agent Swarm Transitions** (`Swarm.lean`) · **Checkpointed Solar Task Receipts** (`ReceiptWork.lean`) · **Tool Capability Authorization** (`ToolAccess.lean`) · **Artifact Promotion & Atomic Rollback** (`ArtifactPromotion.lean`). [System invariants](invariants.md)

### 4. Measured Fleet & Control-Plane Benchmarks

![Measured fleet and Rust control-plane benchmarks](assets/blog/fluxibri-fleet-benchmarks.png)

| What Was Measured | Production Result |
|---|---|
| **Rust Powergate (`:8091`)** | **6.1 MB peak RSS** (vs 26.1 MB Python); `/power` **3,768 rps**, `/channels` **3,047 rps**, 0 errors |
| **Rust `fluxibri-on-demand` Proxy** | **0.6–1.7 MiB idle RSS** on macOS arm64 (vs 19.3 MiB Python); **0.44–0.55 MiB RSS** static musl on Linux arm64; 50-call `WarmProbe` **1.4 ms median** |
| **Mac M2 Pro — Gemma 4 12B (Unsloth MLX)** | Cold load **11.8 s**; warm TTFT **0.61 s**; vision **5.85 s**; 4,798-token context **23.97 s** |
| **Jetson Orin Nano — Qwen 3.5 4B (CUDA)** | **58.8 tok/s** prefill / **15.4 tok/s** decode (`UD-Q4_K_XL`, two 16K slots, ~920 MiB free RAM) |
| **ThinkPad T14s — Hexagon NPU & ARM64 MoE** | `qwen3.5-4b` NPU (**148.5 tok/s** prefill / **11.0 tok/s** decode, **~15 W**) + `qwen3.5-9b` NPU (**93.1 / 6.8 tok/s**) + `qwen4-35b-a3b` (`AD-IQ2-Quality-v3`) CPU (**12.9 tok/s**) |
| **Raspberry Pi 5 — Vision, Voice & Tarkh v2.4.1** | AX8850 vision **0.75 s** (**5 W**, `528 KiB` Rust worker RSS); Tarkh v2.4.1 `Qwen4-35B-A3B` **8.8–9.1 tok/s** (burst **19.2 tok/s** DFlash2); sanoTTS **0.524 s**; Vosk ASR **1.22 s** |
| **Mac Media & 3D Pipelines** | PxlTshirt 128 px → 2048² RGB + RGBA cutout **0.436 s**; MFLUX 1024² **52.7 s**; Sand3D GLB + PNG **3.6 s** |

Full benchmark methodology and per-host conditions: [Hardware, models & measurements](models.md).

## Try the energy policy without models

With Git, Make, `curl`, Python 3.9+, and Cargo (Rust) on any machine without running Fluxibri services, build the Rust Powergate + standby proxy and run a simulated solar day — **no model weights or API keys required**:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Watch `decision.allowed`, `decision.tier`, and `decision.reason` change across morning ramp, midday peak, passing clouds, and nightfall, then stop cleanly with `make down`.
[Connect a real solar meter](power-signals.md) · [Install on your devices](install.md#workstation-macos-apple-silicon)

<a id="integrate-a-client-or-worker"></a>

### 5. Open Integration Contracts (`:8091`, ACP & MCP)

- **OpenAI-Compatible HTTP (`:8091`):** `/v1/chat/completions` (text, vision, tools, `model3d`), `/v1/images/*` (generations, edits, sprite sheets), `/v1/session*` (voice grants), plus `GET /power`, `GET /channels`, `GET /network`, and `GET /healthz`. [Harness & API contract](harness-contract.md)
- **Editor Bridge (ACP):** Connect ACP-compatible code editors directly through Powergate (`fluxibri acp`). [ACP bridge](harness-acp-bridge.md)
- **Read-Only MCP Server & Desktop Bridge:** Native Rust MCP stdio server (`fluxibri mcp`) exposing power status, task queue, 3D artifact status, and optional DeskDive desktop control (`fluxibri desktop`). [Implementation & integration guide](integration-guide.md)
- **Governance & Decisions:** Architectural changes, formal invariants, and licensing are tracked in [Status & roadmap](prd.md), [Decisions](decisions.md), and [Licenses](licenses.md).
