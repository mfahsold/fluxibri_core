---
title: Fluxibri — solar-powered local AI
description: Run AI on your own computers around household solar power — energy-gated text, vision, voice, durable tasks, local image and 3D pipelines, and multi-agent coding.
updated: 2026-12-23
---

<a id="fluxibri-solar-powered-local-ai-inference"></a>

# Fluxibri — solar-powered local AI

Fluxibri runs AI on your own computers and decides when there is enough spare
power to do the work. **Powergate** evaluates the household energy budget and
routes admitted requests across a local fleet of heterogeneous devices —
without cloud fallbacks or a cluster control plane.

<div class="grid cards" markdown>

-   **Explore all features**

    Energy gate, voice, memory, media/3D pipelines, multi-agent swarm, and bridges.

    [Features and capabilities](features.md)

-   **Try a solar day**

    Exercise the energy policy with a simulated meter — no model downloads required.

    [Try the demo without models](#try-the-energy-policy-without-models)

-   **Use Fluxibri at home**

    Ask by text or voice, queue background tasks, compare receipts, or save notes.

    [Household guide](guide.md)

-   **Install or integrate**

    Set up an Apple Silicon Mac, add Linux workers, or connect an app or editor.

    [Install](install.md#workstation-macos-apple-silicon) · [Implementation guide](integration-guide.md) · [Integrate](#connect-to-the-openai-compatible-api)

</div>

## What Fluxibri does

| Capability | What it gives you | Learn more |
|---|---|---|
| **Energy-gated routing (`powergate/`)** | Stdlib-only, fail-closed OpenAI-compatible gateway (`:8091`) that admits or defers work from live PV, load, and battery signals. | [Energy signals](power-signals.md) · [Architecture](architecture.md) |
| **Text, vision & household memory** | Interactive Q&A, local document inspection, cited web research with resumable dossiers, and two-tier local memory with review. | [Household guide](guide.md) · [Examples](user-journey.md) |
| **Fluxibri Voice (`voice/`)** | Split local ASR → brain → TTS across devices with adaptive speech tiers and energy-bounded voice grants. | [Talk to the house](guide.md#talk-to-the-house) |
| **Solar scheduler & durable tasks** | Queue background work (reports, receipt comparison, reflections) to run automatically when a solar window opens. | [Tasks for later](guide.md#tasks-for-later) |
| **Local media & 3D pipelines** | MFLUX image generation/editing, Photo Booth, composable pixel-art + RGBA cutout layers, isolated Sand3D/Blender GLB export, and local 3D maps. | [Media pipelines](pixelart-pipeline.md) · [3D operations](operations.md#run-the-optional-3d-worker) |
| **Multi-agent swarm** | Coordinated multi-file coding in isolated Git worktrees with verifier sign-off, experience extraction, and strategic tool selection — routed through the same gate. | [Architecture](architecture.md#the-multi-agent-swarm-path) · [Vision](vision.md) |
| **Clients & protocols** | Native Rust/AppKit macOS menu-bar app, voice-first terminal TUI/CLI (`fluxibri`), OpenAI API, ACP editor bridge, and read-only MCP server. | [Implementation guide](integration-guide.md) · [Harness contract](harness-contract.md) · [ACP bridge](harness-acp-bridge.md) |

## Try the energy policy without models

Use Git, Make, curl, and Python 3.9+ on any computer without running Fluxibri
services. These commands start a simulated solar meter and Powergate without
downloading any models:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Inspect `decision.allowed` and `decision.reason` as the simulated day moves
from surplus to night. Stop the demo with `make down`.
[Connect a real solar meter](power-signals.md) · [Install on Apple Silicon](install.md#workstation-macos-apple-silicon)

## Where it runs and when to use something else

The reference setup starts on an **Apple Silicon Mac** and scales with optional
Linux workers (**NVIDIA Jetson**, **Snapdragon ThinkPad**, **Raspberry Pi 5**)
for text, vision, audio, image, and 3D rendering. Models and notes stay on your
hardware.
[Install by device](install.md) · [Hardware and measurements](models.md) · [Resource footprint](resource-hotspots.md)

Use a plain local model server for a single always-powered endpoint, a home
automation platform for appliance control, or continuously available
infrastructure for hard deadlines. [Where Fluxibri fits](vision.md#where-fluxibri-fits)

<a id="integrate-a-client-or-worker"></a>

## Connect to the OpenAI-compatible API

- **HTTP API (`:8091`):** `/v1/chat/completions` (text, vision, `model3d`),
  `/v1/images/*` (generation, editing, sprite sheets), plus `GET /power` and
  `GET /channels`. [Harness contract](harness-contract.md)
- **Editor integration:** connect ACP-compatible editors through Powergate.
  [ACP bridge](harness-acp-bridge.md)
- **Read-only MCP:** expose power status, task queues, and explicitly shared
  3D files over stdio (`fluxibri mcp`). [Harness contract](harness-contract.md)

## Status

**Fluxibri 0.0.3** ships the Rust macOS menu-bar app, shared receipt tasks,
adaptive speech, Photo Booth, and optional 3D export; the development branch
adds composable media pipelines, the Sand3D HTTP render worker, multi-agent
swarm experience extraction, and an incremental experimental Rust gate
(`rust-gate/`) with telemetry, config, fleet-scheduler and voice-grant parity.
Python Powergate remains the production authority. Optional experiments
include the default-off Webxtract article extractor and the isolated Pokka
speech worker.
[Release 0.0.3](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.3) ·
[Status and roadmap](prd.md) ·
[Acceptance evidence](operations.md#acceptance-evidence) ·
[Decisions](decisions.md) ·
[Licenses](licenses.md)
