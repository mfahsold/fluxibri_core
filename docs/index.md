---
title: Fluxibri — solar-powered local AI
description: Run AI on your own computers around household solar power — energy-gated text, vision, voice, durable tasks, local image and 3D pipelines, and multi-agent coding.
updated: 2026-12-23
---

<a id="fluxibri-solar-powered-local-ai-inference"></a>

# Fluxibri — solar-powered local AI

Run AI on the computers you already own, and let the house’s live solar,
battery and load decide **when** it is worth running. **Powergate** is the
single local admission and routing authority for a heterogeneous fleet of Mac,
Jetson, Snapdragon, Pi and specialist workers — fail-closed, inspectable, with
no cloud fallback, cluster control plane or runtime web UI.

!!! tip "Quickstart in 60 seconds"

    1. Clone the repository and start the simulated solar meter plus
       Powergate — no models, weights or API keys needed (the first run builds
       the Rust Powergate, so Cargo/Rust is required):

        ```bash
        git clone https://github.com/mfahsold/fluxibri_core.git
        cd fluxibri_core
        make up
        ```

    2. Ask the gate for the live energy decision and watch `decision.allowed`
       and `decision.reason` follow the simulated solar day:

        ```bash
        curl -fsS http://localhost:8091/power
        ```

    3. Stop the demo with `make down`. For the full local assistant, follow
       [Install on Apple Silicon](install.md#workstation-macos-apple-silicon)
       and the [household guide](guide.md).

<div class="grid cards" markdown>

-   :material-lightning-bolt:{ .lg .middle } **See every capability**

    Energy gate, MLX/GGUF text, vision, voice, memory, media and 3D pipelines,
    multi-agent swarm, ACP and MCP bridges.

    [Features and capabilities](features.md)

-   :material-weather-sunny:{ .lg .middle } **Try a solar day**

    Exercise the real admission policy with a simulated meter — no models,
    weights or API keys required.

    [Try the demo without models](#try-the-energy-policy-without-models)

-   :material-rocket-launch:{ .lg .middle } **Measure the fleet**

    Latest end-to-end campaign: Mac Unsloth MLX, Jetson CUDA, T14s NPU/CPU,
    Pi vision/voice, PxlTshirt pixel art, MFLUX and 3D.

    [Fleet campaign results](models.md#fleet-load-and-performance-campaign-2026-12-23)

-   :material-cube-outline:{ .lg .middle } **Fine-tune & promote**

    Opt-in household dataset export, Unsloth LoRA/QLoRA training, MLX/GGUF
    artifacts and hash-verified node promotion with rollback.

    [Unsloth workflow](unsloth-workflow.md)

-   :material-home-heart:{ .lg .middle } **Use Fluxibri at home**

    Ask by text or voice, queue background tasks, compare receipts, save
    notes and inspect the energy decision behind every request.

    [Household guide](guide.md)

-   :material-shield-check:{ .lg .middle } **Install or integrate**

    Set up an Apple Silicon Mac, attach Linux workers, or connect an app,
    editor or OpenAI-compatible client.

    [Install](install.md#workstation-macos-apple-silicon) · [Integration guide](integration-guide.md)

</div>

## What Fluxibri does

| Capability | What it gives you | Learn more |
|---|---|---|
| **Energy-gated routing (`rust-gate/`, `powergate/`)** | Fail-closed OpenAI-compatible gateway (`:8091`) that admits, defers or refuses work from live PV, load and battery signals. The production Rust gate uses Lean-proved dynamic fleet arbitration for nodes joining/dropping, slots, cold starts, latency and voice yield; the stdlib Python gate remains the tested reference and rollback path. | [Energy signals](power-signals.md) · [Architecture](architecture.md) · [Lean proofs](architecture.md#migration-architecture-rust-authority-with-python-reference-and-rollback) |
| **Unsloth Core MLX + GGUF fleet** | Unified Gemma 4 12B text+vision runs on bare-metal Unsloth Core MLX behind an on-demand proxy. Unsloth GGUF packs serve Jetson CUDA and T14s Hexagon/CPU; specialist Pi and Mac engines stay native behind the same worker contract. | [Fleet runtime map](operations.md#fleet-runtime-map-after-the-unsloth-core-migration) · [Models](models.md) |
| **Fine-tune → verify → promote** | Central opt-in export from durable sessions and feedback, LoRA/QLoRA on MLX, `artifact.json` with hashes, and verified GGUF promotion/rollback on node profiles. Pure promotion decisions are Lean-proved. | [Unsloth workflow](unsloth-workflow.md) · [Worker README](https://github.com/mfahsold/fluxibri_core/blob/main/workers/unsloth-text/README.md) |
| **Text, vision, documents & memory** | Interactive Q&A, local document inspection, cited web research with resumable dossiers, and two-tier local memory with review. | [Household guide](guide.md) · [Examples](user-journey.md) |
| **Fluxibri Voice (`voice/`)** | Split local ASR → brain → TTS across devices with adaptive speech tiers and energy-bounded voice grants. | [Talk to the house](guide.md#talk-to-the-house) |
| **Solar scheduler & durable tasks** | Queue background work (reports, receipt comparison, reflections) to run when a solar window opens, with crash-safe checkpoints. | [Tasks for later](guide.md#tasks-for-later) |
| **Local media & 3D** | MFLUX image generation/editing, Photo Booth, high-detail PxlTshirt pixel-art with RGBA cutouts, sprite sheets, isolated Sand3D/Blender GLB export and local 3D maps. | [Media pipelines](pixelart-pipeline.md) · [PxlTshirt workflow](pxltshirt-integration.md) · [3D operations](operations.md#run-the-optional-3d-worker) |
| **Multi-agent swarm** | Coordinated multi-file coding in isolated Git worktrees with verifier sign-off, experience extraction and strategic tool selection — routed through the same gate. | [Swarm architecture](architecture.md#the-multi-agent-swarm-path) · [Vision](vision.md) |
| **Clients & protocols** | Native Rust/AppKit macOS menu-bar app, voice-first terminal TUI/CLI (`fluxibri`), OpenAI API, ACP editor bridge, read-only MCP server and optional DeskDive desktop bridge. | [Implementation guide](integration-guide.md) · [Harness contract](harness-contract.md) |

## Measured on the fleet (2026-12-23)

End-to-end smoke/load campaign through Powergate on the reference fleet
(Apple M2 Pro 16 GB, Jetson Orin Nano Super, Snapdragon T14s, Raspberry Pi 5;
simulated plant; workers unloaded between stages):

| What ran | Result |
|---|---|
| Powergate control plane | p95 **0.54–0.83 ms**; `/power` 50 requests / 4 concurrent = **2,312 rps**, 0 errors |
| Mac Gemma 4 12B (Unsloth Core MLX) | cold load **11.8 s**; streaming first content **0.61 s**; vision **5.85 s**; long context 4,798 tokens **23.97 s** |
| Jetson Gemma 4 E2B (CUDA) | warm hard task **7.68 s** (~33 tok/s); first stream content **0.095 s**; 2 slots both `200` |
| T14s LFM3 / Qwen3-8B NPU / Qwen4-35B CPU | 256-token hard task **6.68 s** / **34.70 s** / **22.01 s**; structured tool calls on all lanes |
| Pi 5 vision / TTS / ASR | vision **0.755 s**; sanoTTS **0.524 s**, Phonon **1.275 s**; Vosk round trip **1.22 s** |
| PxlTshirt hi-detail pixel-art | 128-pixel grid → 2048×2048 RGB + RGBA cutout **0.436 s**; MFLUX 1024² **52.7 s** |
| Dust 3D + Sand3D | source **60.9 s**; isolated GLB/PNG render **3.6 s** |
| Full voice chain | ASR → gate/brain → TTS probe succeeded; correct transcript and reply audio |

Full conditions, failure-path checks and the known on-demand cold-start
context-count boundary are in the
[fleet campaign measurements](models.md#fleet-load-and-performance-campaign-2026-12-23).

## Try the energy policy without models

Use Git, Make, curl, Python 3.9+ and the Rust toolchain (Cargo) on any
computer without running Fluxibri services. These commands build the Rust
Powergate and start it with a simulated solar meter, without downloading
models, weights or keys:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Inspect `decision.allowed` and `decision.reason` as the simulated day moves
from surplus to night. Stop the demo with `make down`.
[Connect a real solar meter](power-signals.md) · [Install on Apple Silicon](install.md#workstation-macos-apple-silicon)

## Where it runs

The reference setup starts on an **Apple Silicon Mac** (Unsloth Core MLX for
unified text+vision, optional MLX pilot, MFLUX, pixel-art, CLI and app) and
attaches optional Linux workers:

- **NVIDIA Jetson** — Unsloth QAT GGUF on CUDA `llama.cpp`
- **Snapdragon ThinkPad T14s** — Hexagon NPU + on-demand ARM64 CPU `llama.cpp`
- **Raspberry Pi 5** — AX8850 NPU vision, Vosk ASR, sanoTTS/Phonon TTS
- **Specialist Mac workers** — MFLUX, XPixel pixel-art and Sand3D/Blender

Models, sessions, notes and telemetry stay on your hardware. Powergate decides
whether a request may run and where; workers own their runtimes and hardware.
[Install by device](install.md) · [Hardware and measurements](models.md) · [Resource footprint](resource-hotspots.md)

Use a plain local model server for a single always-powered endpoint, a home
automation platform for appliance control, or continuously available
infrastructure for hard deadlines. [Where Fluxibri fits](vision.md#where-fluxibri-fits)

<a id="integrate-a-client-or-worker"></a>

## Connect to the OpenAI-compatible API

- **HTTP API (`:8091`):** `/v1/chat/completions` (text, vision, `model3d`),
  `/v1/images/*` (generation, editing, sprite sheets), plus `GET /power`,
  `GET /channels` and token-count endpoints for context budgeting.
  [Harness contract](harness-contract.md)
- **Editor integration:** connect ACP-compatible editors through Powergate.
  [ACP bridge](harness-acp-bridge.md)
- **Read-only MCP:** expose power status, task queues and explicitly shared
  3D files over stdio (`fluxibri mcp`). [Harness contract](harness-contract.md)

## Status

**Fluxibri 0.0.3** is the released baseline (Rust macOS menu-bar app, shared
receipt tasks, adaptive speech, Photo Booth and optional 3D export). The
current `main` branch adds the Unsloth Core MLX migration for unified Gemma
text+vision, central opt-in fine-tuning data export, Unsloth MLX/GGUF artifact
manifests, hash-verified node promotion/rollback with Lean proofs, composable
media pipelines, multi-agent swarm experience extraction, and an incremental
production Rust Powergate (`rust-gate/`) with telemetry,
config/network-profile, fleet-scheduler, voice-grant, context-counted
inference proxy/SSE, structured gate logs and `/channels`/`/v1/models`/
`/network` parity work. Python `powergate/` remains the stdlib reference and
documented rollback gate. The default voice persona is the neutral
`default` prompt (displayed as Fluxibri Voice).
[Release 0.0.3](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.3) ·
[Status and roadmap](prd.md) ·
[Acceptance evidence](operations.md#acceptance-evidence) ·
[Decisions](decisions.md) ·
[Licenses](licenses.md)
