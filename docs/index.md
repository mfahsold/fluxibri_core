---
title: Fluxibri — Solar-Powered Local AI
description: Private AI on your own computers, governed by live household solar power and battery reserve.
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
    <strong>Fluxibri</strong> turns one Apple Silicon Mac — or a mixed home fleet of ROCm GPU, Jetson, Snapdragon NPU, and Raspberry Pi nodes — into one private assistant, creative studio, and <strong>solar-burst research swarm</strong>. <strong>Zero cloud fallback. Zero subscriptions. Verified in Lean 4.</strong>
  </p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#why-we-built-fluxibri">Overview</a>
    <a class="fx-btn fx-btn-tech" href="#architecture-and-fleet">Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="benchmarks/">Benchmarks</a>
    <a class="fx-btn fx-btn-secondary" href="#try-the-energy-policy-without-models">60-Second Demo</a>
  </div>
  <div class="fx-stats">
    <div class="fx-stat">
      <span class="fx-stat-value fx-amber">0 Cloud Calls</span>
      <span class="fx-stat-label">Fail-closed privacy + URL guard</span>
    </div>
    <div class="fx-stat">
      <span class="fx-stat-value fx-mint">19/24 · 9.46 s</span>
      <span class="fx-stat-label">Live 6-way swarm (5.17&times; speedup)</span>
    </div>
    <div class="fx-stat">
      <span class="fx-stat-value fx-coral">3.6–10.6 s Burst</span>
      <span class="fx-stat-label">Cross-family verify (vs 145 s NPU)</span>
    </div>
    <div class="fx-stat">
      <span class="fx-stat-value">7 Lean 4 Suites</span>
      <span class="fx-stat-label">6.1 MB gate · 0.5 MiB proxy RSS</span>
    </div>
  </div>
</div>

<div class="fx-track-grid">
  <div class="fx-track-card fx-track-everyone">
    <div class="fx-track-kicker">Everyday Use</div>
    <div class="fx-track-title">At Home &amp; In the Studio</div>
    <p>Follow the sun across rooms: Ask, Voice, honest verified research, optional living EdgeEver notebooks, images, pixel-art, and 3D.</p>
    <div class="fx-track-links"><a href="guide/">Household guide</a> · <a href="user-journey/">Examples</a> · <a href="vision/">Vision</a></div>
  </div>
  <div class="fx-track-card fx-track-tech">
    <div class="fx-track-kicker">Engineering</div>
    <div class="fx-track-title">Systems, Swarm &amp; Telemetry</div>
    <p>Rust Powergate (<code>:8091</code>), non-waking <code>WarmProbe</code>, 3-stage burst swarm, upgraded <code>skill_eval.py</code>, prompt-free <code>ask.done</code> logs, and 7 Lean 4 proofs.</p>
    <div class="fx-track-links"><a href="architecture/">Architecture</a> · <a href="benchmarks/">Benchmarks</a> · <a href="models/">Models</a></div>
  </div>
</div>

![Fluxibri — Solar-Aware Local AI Overview](assets/blog/fluxibri-vision-hero.png)

## Why We Built Fluxibri

Cloud AI hides its electricity draw and sends private files to remote servers. Typical local AI pins heavy models awake 24/7 even at night. **Fluxibri matches AI effort to your roof's real energy:**

<div class="fx-solar-grid">
  <div class="fx-solar-card fx-sunny">
    <div class="fx-solar-title">☀ Sunny Hours — Full Fleet &amp; Burst Swarm</div>
    <p>Surplus power unlocks deep multimodal answers, 3-stage cross-family research bursts, room-to-room voice, local images/3D, and queued dossiers.</p>
  </div>
  <div class="fx-solar-card fx-clouds">
    <div class="fx-solar-title">⛅ Passing Clouds — Quiet Edge Silicon</div>
    <p>Everyday turns route to 5–20 W NPU or edge GPU hardware while heavy background tasks pause cleanly at confirmed checkpoints.</p>
  </div>
  <div class="fx-solar-card fx-night">
    <div class="fx-solar-title">🌙 Low Battery — Honest Protection</div>
    <p>Fluxibri tells you why heavy jobs wait and when to retry — never silently uploading private context to a cloud provider.</p>
  </div>
</div>

![How Fluxibri schedules AI across a 24-hour solar day](assets/blog/fluxibri-solar-day-decisions.png)

## Everyday Capabilities

<div class="grid cards" markdown>

-   :material-chat-processing-outline:{ .lg .middle } **Ask, Photos &amp; Honest Answers**

    Native **macOS menu-bar app** (live cold-start status, `/clear`, Markdown/LaTeX, Copy/Share) and CLI with `find_unverified_urls` link checks so guessed URLs are never passed off as facts.

    [Household guide](guide.md) · [Examples](user-journey.md)

-   :material-lightning-bolt-outline:{ .lg .middle } **Solar-Burst Research &amp; Living Notebooks**

    At `>= 500 W` surplus, complex public lookups run across heterogeneous workers (`draft -> cross-family verify -> synth`, **3.6–10.6 s**) and optionally export to **EdgeEver** MCP notebooks (`@fluxibri` comments, AGPL-isolated).

    [Capabilities](features.md#3-text-vision-documents-research-dossiers-and-two-tier-memory)

-   :material-microphone-outline:{ .lg .middle } **Fluxibri Voice**

    Hands-free local ASR → LLM → TTS split cleanly across low-watt room nodes and fast home GPUs (`fluxibri voice`).

    [Talk to the house](guide.md#talk-to-the-house)

-   :material-weather-sunny-alert:{ .lg .middle } **Solar Task Queue**

    Queue research reports, receipt comparisons, memory reviews, or 3D builds to run automatically when rooftop surplus covers the job.

    [Tasks for later](guide.md#tasks-for-later)

-   :material-palette-outline:{ .lg .middle } **Images, Photo Booth &amp; Pixel-Art**

    Generate/edit local images, snap `/cheese` portraits, and create print-ready 2048 px transparent RGBA pixel-art in under 0.5 s.

    [Media pipelines](pixelart-pipeline.md)

-   :material-cube-scan:{ .lg .middle } **Validated 3D &amp; Offline Maps**

    Export verified `.glb` 3D objects from an isolated Blender container (`fluxibri 3d`) and explore offline 3D maps (`fluxibri map`).

    [Make a 3D design](guide.md#make-a-3d-design)

</div>

!!! tip "Alongside tools you may already use"

    - **Home Assistant** switches physical appliances; **Fluxibri** governs *AI compute* from energy telemetry.
    - **Ollama / `llama.cpp` / MLX** serve one node; **Fluxibri** adds solar admission, multi-host swarm routing, lazy standby proxies, honest URL guards, voice leases, and durable queues across them.
    - Read [Vision &amp; thesis](vision.md) and [When Your AI Follows the Sun](blog/solar-aware-local-ai.md).

<div class="fx-section-break"></div>

<a id="architecture-and-fleet"></a>

## Architecture &amp; Fleet

### 1. Control Plane, Burst Swarm &amp; Telemetry

- **Rust Powergate (`rust-gate/`, `:8091`):** Production `fluxibri-gate --production` (**6.1 MB peak RSS / ~1.3 MiB idle**, **3,768 rps** `/power`, fail-closed `503`/`429`), live cold-start `active` tracking in `GET /channels`, non-waking `WarmProbe` (**1.4 ms median**), and 100 % parity Python fallback (`powergate/`).
- **Bare-Metal Rust Standby Proxy (`workers/on-demand-rust/`):** **0.6–1.7 MiB RSS** (macOS) and **0.44–0.55 MiB RSS** static `aarch64-unknown-linux-musl` (Linux arm64) with SSE/chunked streaming and idle process-group reaping.
- **3-Stage Solar-Burst Swarm (`harness/burst_swarm.py`):** Runs `rocm` draft → cross-family `text:gemma-4-12B` verifier → `rocm` synth with `host_group` eviction guards, thread-safe parallel search (`SourceCollector`), and optional fail-safe EdgeEver export (`fluxibri/edgeever_bridge.py`).
- **Prompt-Free Telemetry &amp; Upgraded Skill Eval:** `ask.py` logs zero-PII `ask.done` events (`fluxibri/routing_evidence.py`, opt-out `FLUXIBRI_ASK_LOG=0`) merged by `scripts/stats.py` (`served_channels`, p50 latency, swarm-burst runs, unverified-URL flags, workspace notes). `harness/skill_eval.py` rejects hallucinated URLs, adds best-effort `estimated_energy_wh` (never confused with metered `energy_wh: null`), and summarizes `with_skill` vs `without_skill` pass-rate deltas.

### 2. Heterogeneous Native Silicon Workers

| Platform | Native Runtime | Production Role |
|---|---|---|
| **GPU Server (`fluxibri-server`)** | ROCm 7.2.4 `llama.cpp` (`gfx1100`) | RX 7900 XT (20 GiB VRAM), `qwen3.5-9b-unimerge` Q8_0 (`:8088`, two 16K `q8_0` slots, ~6 W idle) |
| **Apple Silicon Mac** | Unsloth MLX, Metal `llama.cpp`, MFLUX, XPixel, Sand3D | Unified `Gemma 4 12B` text + vision (`:8090`), `SmolSwarm-9B` (`:8095`), images/print/3D, `fluxibri-sessiond`, Powergate `:8091` |
| **NVIDIA Jetson Orin Nano** | CUDA `llama.cpp` | `qwen3.5-2b-unimerge` Q8_0 (`:8080`, two 8K `q8_0` slots, 20 W budget) |
| **ThinkPad T14s (Snapdragon X Elite)** | Hexagon HTP v73 NPU + Oryon CPU | `qwen3.5-4b` NPU (`:8087`), `qwen3.5-9b` NPU (`:8098`, 4-cycle zero-leak), `Qwen4-35B-A3B` MoE (`:8089`) |
| **Raspberry Pi 5 (Edge I/O)** | Rust `fluxibri-ax-vision` + AX8850 &amp; CPU audio | 5 W vision (`:8082`), Vosk German ASR (`:8086`), sanoTTS / Phonon (`:8186` / `:8185`) |
| **Raspberry Pi 5 (Worker)** | Tarkh v2.4.1 ARM64 | Dedicated 16 GiB `Qwen4-35B-A3B` + DFlash2 (`:8191`, ~27 W burst) |

### 3. Seven Lean 4 Formal Proof Suites

`Powergate.lean` · `FleetDispatch.lean` · `Memory.lean` · `Swarm.lean` · `ReceiptWork.lean` · `ToolAccess.lean` · `ArtifactPromotion.lean` — all parity-verified against live Python &amp; Rust via `make verify-lean`. [System invariants](invariants.md)

### 4. Measured Fleet &amp; Control-Plane Benchmarks

![Measured fleet and Rust control-plane benchmarks](assets/blog/fluxibri-fleet-benchmarks.png)

| What Was Measured | Production Result |
|---|---|
| **Rust Powergate (`:8091`)** | **6.1 MB peak RSS**; `/power` **3,768 rps**, `/channels` **3,047 rps**, 0 errors |
| **Rust `fluxibri-on-demand` Proxy** | **0.6–1.7 MiB RSS** (macOS) / **0.44–0.55 MiB** (static Linux arm64); `WarmProbe` **1.4 ms median** |
| **3-Stage Solar-Burst Swarm** | `rocm` draft/synth **3.6–10.6 s** (vs **145.5 s** `t14s-npu:9b`), cross-family `text:gemma-4-12B` verifier |
| **`fluxibri-server` — Uni-Merge 9B Q8_0** | **73.5 tok/s** decode / **3,038 tok/s** prefill; **18/24 (75 %)**, **0.52 s** p50, **0.0359 Wh/req** |
| **Mac M2 Pro — MLX &amp; Metal** | Gemma 4 12B **22.9 tok/s** (0.37 s TTFT, 5.85 s vision); `SmolSwarm-9B` **26.3 tok/s** (0.13 s TTFT) |
| **Jetson Orin Nano — Uni-Merge 2B Q8_0** | **36.1 tok/s** decode / **1,479 tok/s** prefill; **15/24 (63 %)**, **1.47 s** p50, **0.0081 Wh/req** |
| **ThinkPad T14s — Hexagon NPU &amp; MoE** | `4B` NPU **148.5 / 11.0 tok/s**; `9B` NPU **93.1 / 6.8 tok/s** (0 leaks); `35B-A3B` **12.9 tok/s** warm |
| **Raspberry Pi 5 — Edge I/O &amp; Tarkh** | AX8850 **0.75 s** (5 W); sanoTTS **0.524 s**; Vosk **1.22 s**; Tarkh `35B-A3B` **9.7 tok/s** (**19.2** burst) |
| **Live Swarm (`model: "swarm"`, `c=6`)** | **19/24 (79 %)** in **9.46 s** (**5.17&times; speedup**, p50 **1.51 s**, **0/24 errors**) |
| **Mac Media &amp; 3D Pipelines** | PxlTshirt 2048² RGBA **0.436 s**; MFLUX 1024² **52.7 s**; Sand3D GLB + PNG **3.6 s** |

Deep dive: [Benchmarks &amp; model selection](benchmarks.md) · [Models &amp; hardware](models.md) · [Unsloth workflow](unsloth-workflow.md).

## Try the energy policy without models

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Stop cleanly with `make down`. [Connect a real solar meter](power-signals.md) · [Install](install.md#workstation-macos-apple-silicon)

### 5. Open Integration Contracts (`:8091`, ACP &amp; MCP)

- **OpenAI-Compatible HTTP (`:8091`):** `/v1/chat/completions`, `/v1/images/*`, `/v1/session*`, `/power`, `/channels` (including `active`), `/network`, `/healthz`. [API contract](harness-contract.md)
- **Bridges &amp; Notebooks:** ACP editor bridge (`fluxibri acp`), read-only Rust MCP server (`fluxibri mcp`), optional DeskDive bridge (`fluxibri desktop`), and optional external EdgeEver MCP workspace (`deploy/optional/edgeever/`). [Integration guide](integration-guide.md) · [Decisions](decisions.md) · [Licenses](licenses.md)
