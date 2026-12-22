# Fluxibri — solar-powered local AI

Fluxibri runs AI on your own computers and decides when there is enough spare
power to do the work. **Powergate** evaluates the household energy budget and
routes admitted requests across a local fleet of heterogeneous devices —
without cloud fallbacks, a cluster control plane, or a web UI.

[Website](https://mfahsold.github.io/fluxibri_core/) ·
[Features](docs/features.md) ·
[Solar demo](#try-the-energy-policy-without-models) ·
[Household guide](docs/guide.md) ·
[Implementation & integration guide](docs/integration-guide.md) ·
[Install on Apple Silicon](docs/install.md#workstation-macos-apple-silicon) ·
[Status and roadmap](docs/prd.md)

[![Python 3.9+](https://img.shields.io/badge/python-3.9%2B-3776AB)](powergate/)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

## Features at a glance

- **Solar-aware routing & energy gate (`powergate/`, `:8091`):** stdlib-only,
  fail-closed OpenAI-compatible gateway (`/v1/chat/completions`, `/v1/images/*`)
  that admits or defers requests from live PV, load, and battery telemetry
  (`/power`, `/channels`), with model pools, circuit breakers, and a Wh ledger.
  [Energy policy](docs/power-signals.md) · [Architecture](docs/architecture.md)
- **Text, vision, documents & household memory (`fluxibri/`, `harness/`):**
  interactive Q&A, local document and Office inspection, cited web research with
  resumable dossiers, and two-tier local memory (facts + episodes + review).
  [Household guide](docs/guide.md) · [Resume research](docs/operations.md#resume-research-and-writing-in-text-or-voice)
- **Fluxibri Voice (`voice/`):** split local ASR → brain → TTS across devices
  (e.g. Raspberry Pi audio + Jetson or Mac LLM) with adaptive speech tiers and
  energy-bounded voice grants (`fluxibri voice`).
  [Talk to the house](docs/guide.md#talk-to-the-house)
- **Solar scheduler & durable tasks (`harness/scheduler.py`):** background jobs
  (reports, memory reviews, receipt comparisons via `--receipts`) wait for solar
  surplus and a fitting time window, keeping checkpoints across pauses and
  restarts. [Tasks for later](docs/guide.md#tasks-for-later)
- **Local media & 3D pipelines (`workers/`, `fluxibri/pipeline.py`):** MFLUX
  image generation/editing (`:8094`), Photo Booth (`fluxibri photo`),
  composable pixel-art + sprite-sheet + RGBA cutout-layer worker (`:8096`),
  isolated Sand3D + Blender 3D export (`fluxibri 3d`, `:8097` → verified GLB +
  PNG), and local 3D maps (`fluxibri map`).
  [Media pipelines](docs/pixelart-pipeline.md)
- **Multi-agent swarm & recursive harnessing (`harness/swarm.py`):**
  coordinator plans multi-file work, parallel workers implement in isolated Git
  worktrees, and a verifier signs off — all routed through Powergate (`fleet` /
  `quiet`), with experience extraction, contrastive probes, and strategic tool
  selection. [Swarm architecture](docs/architecture.md#the-multi-agent-swarm-path)
- **Native clients & open protocols (`app/`, `clients/control/`, `bridges/`):**
  Rust/AppKit macOS menu-bar app, voice-first terminal TUI and CLI
  (`fluxibri`), OpenAI-compatible HTTP API, ACP editor bridge, read-only MCP
  server (`fluxibri mcp`), optional DeskDive desktop-control bridge
  (`fluxibri desktop`, Brain routed through Powergate), and fleet diagnostics
  (`fluxibri fleet`).
  [Full feature catalog](docs/features.md) · [Desktop bridge](docs/integration-guide.md#desktop-control-bridge-deskdive)

For one model on an always-powered computer, a plain model server is enough.
For appliance control, use a home automation platform. Work with firm deadlines
needs continuously available infrastructure. [Where Fluxibri fits](docs/vision.md#where-fluxibri-fits)

## Try the energy policy without models

With Git, Make, curl, and Python 3.9+ on a machine without running Fluxibri
services, run a simulated solar day against Powergate with no model downloads:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Watch `decision.allowed` and `decision.reason` change as the simulated clock
moves from sunlight to night, then stop with `make down`.
[What to look for in the solar demo](docs/index.md#try-the-energy-policy-without-models)

## Quickstart by goal

| I want to… | Start here |
|---|---|
| See every Fluxibri feature & port | [Features and capabilities](docs/features.md) · [Port convention](docs/architecture.md#port-convention) |
| Use an installation at home | [Household guide](docs/guide.md) · [Everyday examples](docs/user-journey.md) |
| Set up an Apple Silicon Mac + workers | [Install on your devices](docs/install.md#workstation-macos-apple-silicon) |
| Use image, pixel-art, or 3D workers | [Media pipelines](docs/pixelart-pipeline.md) · [Sand3D setup](workers/sand3d/README.md) |
| Connect an app, editor, or MCP client | [Implementation & integration guide](docs/integration-guide.md) · [Harness & API contract](docs/harness-contract.md) · [ACP editor bridge](docs/harness-acp-bridge.md) |
| Understand CLI, MCP and the Mac app | [Surfaces](docs/integration-guide.md#cli-mcp-and-mac-app-surfaces) · [Daily operation](docs/guide.md#daily-operation) |
| Inspect resource footprint & updates | [Resource footprint](docs/resource-hotspots.md) · [Operations & upgrades](docs/operations.md#upgrades) |

## Heterogeneous fleet and placement

Start with a Mac workstation and attach optional Linux workers (**NVIDIA
Jetson**, **Snapdragon ThinkPad**, **Raspberry Pi 5**) as needed. Each worker
speaks a small, inspectable HTTP contract (`/healthz`, `/v1/models`, capability
endpoints) and keeps its weights outside Git.
[Hardware and measurements](docs/models.md) · [Workers overview](workers/README.md)

Explore constraint-based placement on any checkout without touching live hosts:

```bash
python3 scripts/placement_report.py deploy/placement.example.json --explain
```

## Verification and operations

```bash
make verify-local  # Gate, harness, session, ACP, Rust gate parity, strings, links, and port checks
make verify        # Also verify voice runtime and build its native audio client
make verify-rust   # Run the experimental Rust gate tests and Python parity checks
make doctor-dev    # Isolated runtime with simulated plant and fixture worker
make doctor        # Check live installation and configured worker health
make release-audit # Compare remote worker checkout revisions with this one
```

## Repository layout

| Path | Responsibility |
|---|---|
| `powergate/` | Energy telemetry, admission policy, and model routing (Python stdlib only) |
| `fluxibri/` | Session service, turn planning, composable media pipelines, and terminal TUI |
| `harness/` | Interactive Ask, two-tier memory, solar scheduler, 3D runner, and multi-agent swarm |
| `voice/`, `app/`, `clients/control/`, `bin/fluxibri.py` | Voice runtime, native macOS menu-bar app, Rust control/MCP client, and CLI |
| `rust-gate/` | Experimental incremental Rust Powergate port with Python parity tests; not the production authority |
| `workers/`, `deploy/` | Replaceable workers (MLX, GGUF, MFLUX, pixel-art, Sand3D, NPU, TTS) and host profiles |
| `bridges/` | ACP editor bridge and local browser handoff |
| `docs/` | MkDocs Material site source (GitHub Pages), guides, architecture, and decisions |
| `archive/` | Retired upstream Haru implementation, license notices, and archived working papers |

## Status and license

[Fluxibri 0.0.3](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.3)
ships the Rust menu bar, shared receipt tasks, adaptive speech, Photo Booth,
and optional 3D export; the development branch adds composable media pipelines,
the Sand3D HTTP render worker, and multi-agent swarm experience extraction.
[Status and roadmap](docs/prd.md) · [Decisions](docs/decisions.md) · [Changelog](CHANGELOG.md)

Fluxibri's own gate, harness, and active voice runtime are MIT-licensed.
Archived code, upstream components, and model packs carry their own terms.
[MIT license](LICENSE) · [Licenses and attribution](docs/licenses.md)
