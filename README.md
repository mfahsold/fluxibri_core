# Fluxibri — solar-powered local AI

Fluxibri runs AI on your own computers and decides when there is enough spare
power to do the work. **Powergate** evaluates the household energy budget and
routes admitted requests across a heterogeneous local fleet — without cloud
fallbacks, a cluster control plane or a runtime web UI.

[Website](https://mfahsold.github.io/fluxibri_core/) ·
[Features](docs/features.md) ·
[Fleet measurements](docs/models.md#fleet-load-and-performance-campaign-2026-12-23) ·
[Solar demo](#try-the-energy-policy-without-models) ·
[Household guide](docs/guide.md) ·
[Install](docs/install.md#workstation-macos-apple-silicon) ·
[Status](docs/prd.md)

[![Python 3.9+](https://img.shields.io/badge/python-3.9%2B-3776AB)](powergate/)
[![Lean 4 proofs](https://img.shields.io/badge/Lean%204-proved%20decisions-6b4fbb)](verification/)
[![Unsloth Core MLX](https://img.shields.io/badge/Unsloth%20Core-MLX%20%2B%20GGUF-1a7f64)](workers/unsloth-text/)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

## Latest on `main`

- **Unsloth Core MLX powers the Mac worker.** Unified Gemma 4 12B text+vision
  runs on bare-metal Unsloth Core behind the on-demand proxy, preserving
  streaming, tools, `logit_bias`, inline vision and exact context token counts.
- **One fine-tuning and artifact path.** Export an opt-in dataset from durable
  local sessions and feedback, train LoRA/QLoRA on MLX, export GGUF for
  Jetson/T14s, and promote with local/remote hash checks, backup sidecars and
  automatic rollback on qualification failure.
- **More custom decisions formally checked.** Lean 4 proofs cover policy,
  fleet scheduling, memory packing, swarm, tool access, receipts and the new
  artifact promotion/rollback policy; Python/Lean parity runs over fixed
  golden and randomized cases.
- **Measured on the reference fleet.** A full campaign covered Mac MLX,
  Jetson CUDA, T14s NPU/CPU, Pi vision/ASR/TTS, PxlTshirt pixel-art, MFLUX
  image generation/editing, Sand3D 3D export, tools, streaming, long context
  and failure paths. See [the results](docs/models.md#fleet-load-and-performance-campaign-2026-12-23).

## Features at a glance

- **Solar-aware routing & energy gate (`powergate/`, `:8091`):** stdlib-only,
  fail-closed OpenAI-compatible gateway (`/v1/chat/completions`,
  `/v1/images/*`, token counting) that admits or defers requests from live PV,
  load and battery telemetry (`/power`, `/channels`), with model pools, circuit
  breakers and a Wh ledger. Lean-verified dynamic fleet arbitration handles
  nodes joining/dropping, slots, cold starts, latency and voice yield.
  [Energy policy](docs/power-signals.md) · [Architecture](docs/architecture.md) ·
  [Lean proofs](docs/architecture.md#migration-architecture-rust-authority-with-python-reference-and-rollback)
- **Unified MLX worker + Unsloth fleet workflow (`workers/unsloth-text/`):**
  Mac Gemma 4 12B text+vision on Unsloth Core MLX; optional Llama 1B pilot;
  Jetson CUDA and T14s Hexagon/CPU serve Unsloth GGUF packs. The worker separates
  a stdlib-only Fluxibri contract from the Unsloth/MLX vendor adapter.
  [Worker setup](workers/unsloth-text/README.md) ·
  [Fleet runtime map](docs/operations.md#fleet-runtime-map-after-the-unsloth-core-migration)
- **Fine-tuning data and verified artifact promotion:** central opt-in dataset
  export from `~/.fluxibri/state` (counts/hashes only in manifests), MLX
  LoRA/QLoRA + GGUF export (`scripts/unsloth_train.py`), and
  `scripts/promote_unsloth_artifact.py` with hash-verified upload, backup,
  contract qualification and rollback. Promotion/rollback decisions are Lean
  proved in `verification/ArtifactPromotion.lean`.
  [Operations](docs/operations.md#run-the-unsloth-core-mlx-workers-unified-gemma-text-pilot)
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
  surplus and a fitting window, keeping checkpoints across pauses and restarts.
  [Tasks for later](docs/guide.md#tasks-for-later)
- **Local media & 3D pipelines (`workers/`, `fluxibri/pipeline.py`):** MFLUX
  image generation/editing (`:8094`), Photo Booth (`fluxibri photo`),
  composable high-detail PxlTshirt pixel-art (up to 2048 native grid / 5120 px
  target) + sprite-sheet + RGBA cutout
  worker (`:8096`), isolated Sand3D + Blender 3D export (`fluxibri 3d`,
  `:8097` → verified GLB + PNG), and local 3D maps (`fluxibri map`).
  [Media pipelines](docs/pixelart-pipeline.md)
- **Multi-agent swarm & recursive harnessing (`harness/swarm.py`):**
  coordinator plans multi-file work, parallel workers implement in isolated Git
  worktrees, and a verifier signs off — all routed through Powergate (`fleet` /
  `quiet`), with experience extraction, contrastive probes, and strategic tool
  selection. [Swarm architecture](docs/architecture.md#the-multi-agent-swarm-path)
- **Native clients & open protocols (`app/`, `clients/control/`, `bridges/`):**
  Rust/AppKit macOS menu-bar app, voice-first terminal TUI/CLI (`fluxibri`),
  OpenAI-compatible HTTP API, ACP editor bridge, read-only MCP server
  (`fluxibri mcp`), optional DeskDive desktop-control bridge (`fluxibri desktop`,
  Brain routed through Powergate), and fleet diagnostics (`fluxibri fleet`).
  [Full feature catalog](docs/features.md) · [Desktop bridge](docs/integration-guide.md#desktop-control-bridge-deskdive)

For one model on an always-powered computer, a plain model server is enough.
For appliance control, use a home automation platform. Work with firm deadlines
needs continuously available infrastructure. [Where Fluxibri fits](docs/vision.md#where-fluxibri-fits)

## Measured on the reference fleet

End-to-end campaign through Powergate on **2026-12-23** with the reference
Apple M2 Pro 16 GB, Jetson Orin Nano Super, Snapdragon T14s and Raspberry Pi 5
(simulated plant; workers unloaded between stages):

| Test | Result |
|---|---|
| Powergate control plane | p95 **0.54–0.83 ms**; `/power` 50 req / 4 concurrent = **2,312 rps**, 0 errors |
| Mac Gemma 4 12B (Unsloth Core MLX) | cold load **11.8 s**; streaming first content **0.61 s**; vision **5.85 s**; 4,798-token context **23.97 s** |
| Jetson Gemma 4 E2B (CUDA) | warm hard task **7.68 s** (~33 tok/s); first stream content **0.095 s**; 2 slots both `200` |
| T14s LFM3 / Qwen3-8B NPU / Qwen4-35B CPU | 256-token hard task **6.68 s** / **34.70 s** / **22.01 s**; structured tool calls on all lanes |
| Pi 5 vision / TTS / ASR | vision **0.755 s**; sanoTTS **0.524 s**, Phonon **1.275 s**; Vosk round trip **1.22 s** |
| PxlTshirt hi-detail pixel-art / MFLUX | 128-pixel grid → 2048×2048 RGB + RGBA cutout **0.436 s**; MFLUX 1024² **52.7 s** |
| Dust 3D + Sand3D | source **60.9 s**; isolated GLB/PNG render **3.6 s** |
| Full voice chain | ASR → gate/brain → TTS succeeded with correct transcript and reply audio |
| Production refusals | background `503 background_wait` in 13 ms; vision `503 insufficient_surplus` in 2 ms |

[Full conditions, failure-path checks and the known cold-start context-count
boundary](docs/models.md#fleet-load-and-performance-campaign-2026-12-23).

## Try the energy policy without models

With Git, Make, curl, Python 3.9+ and the Rust toolchain (Cargo) on a machine
without running Fluxibri services, run a simulated solar day against the Rust
Powergate with no model downloads:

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
| See every feature & port | [Features and capabilities](docs/features.md) · [Port convention](docs/architecture.md#port-convention) |
| Use an installation at home | [Household guide](docs/guide.md) · [Everyday examples](docs/user-journey.md) |
| Set up an Apple Silicon Mac + workers | [Install on your devices](docs/install.md#workstation-macos-apple-silicon) |
| Run or fine-tune local text models | [Unsloth workflow](docs/unsloth-workflow.md) · [Unsloth Core worker](workers/unsloth-text/README.md) · [Operations](docs/operations.md#run-the-unsloth-core-mlx-workers-unified-gemma-text-pilot) |
| Use image, pixel-art or 3D workers | [Media pipelines](docs/pixelart-pipeline.md) · [PxlTshirt print workflow](docs/pxltshirt-integration.md) · [Sand3D setup](workers/sand3d/README.md) |
| Connect an app, editor or MCP client | [Implementation guide](docs/integration-guide.md) · [Harness & API contract](docs/harness-contract.md) · [ACP bridge](docs/harness-acp-bridge.md) |
| Understand CLI, MCP and the Mac app | [Surfaces](docs/integration-guide.md#cli-mcp-and-mac-app-surfaces) · [Daily operation](docs/guide.md#daily-operation) |
| Inspect footprint, measurements & updates | [Resource footprint](docs/resource-hotspots.md) · [Models](docs/models.md) · [Operations & upgrades](docs/operations.md#upgrades) |

## Heterogeneous fleet and placement

Start with a Mac workstation and attach optional Linux workers (**NVIDIA
Jetson**, **Snapdragon ThinkPad**, **Raspberry Pi 5**) as needed. Each worker
speaks a small, inspectable HTTP contract (`/healthz`, `/v1/models`, capability
endpoints), runs behind `workers/on_demand.py` where appropriate, and keeps its
weights outside Git.
[Hardware and measurements](docs/models.md) · [Workers overview](workers/README.md)

Explore constraint-based placement on any checkout without touching live hosts:

```bash
python3 scripts/placement_report.py deploy/placement.example.json --explain
```

## Verification and operations

```bash
make verify-local  # Gate, harness, session, ACP, Rust gate parity, strings, links and port checks
make verify-lean   # Lean proofs and Python/Lean parity for policy, fleet, memory, swarm, receipts and artifacts
make verify        # Also verify voice runtime and build its native audio client
make verify-rust   # Run Rust Powergate tests and Python parity checks
make doctor-dev    # Isolated runtime with simulated plant and fixture worker
make doctor        # Check live installation and configured worker health
make release-audit # Compare remote worker checkout revisions with this one
```

## Repository layout

| Path | Responsibility |
|---|---|
| `powergate/` | Energy telemetry, admission policy, and model routing (Python stdlib only) |
| `fluxibri/` | Session service, turn planning, artifact-promotion policy, composable media pipelines and terminal TUI |
| `harness/` | Interactive Ask, two-tier memory, solar scheduler, 3D runner and multi-agent swarm |
| `voice/`, `app/`, `clients/control/`, `bin/fluxibri.py` | Voice runtime, native macOS menu-bar app, Rust control/MCP client and CLI |
| `rust-gate/` | Production Rust Powergate authority on loopback `:8091` with Python parity tests, gate logs, context-counted inference proxy/SSE, model-slot reservations, voice grants and documented rollback to `powergate/` |
| `workers/`, `deploy/` | Replaceable workers (Unsloth/MLX, llama.cpp GGUF, MFLUX, pixel-art, Sand3D, NPU, TTS), on-demand proxy and host profiles |
| `verification/` | Lean 4 specifications, theorems and Python/Lean parity checkers |
| `bridges/` | ACP editor bridge and local browser handoff |
| `docs/`, `docs_overrides/`, `mkdocs.yml` | MkDocs Material site source (GitHub Pages), guides, architecture and decisions |
| `archive/` | Retired upstream Haru implementation, license notices and archived working papers |

## Status and license

**Fluxibri 0.0.3** is the released baseline (Rust menu bar, shared receipt
tasks, adaptive speech, Photo Booth and optional 3D export). The current `main`
branch adds the Unsloth Core MLX migration, central opt-in fine-tuning dataset
export, Unsloth MLX/GGUF artifact manifests, verified node promotion/rollback
with Lean proofs, composable media pipelines, the Sand3D HTTP render worker and
multi-agent swarm experience extraction.
[Status and roadmap](docs/prd.md) · [Decisions](docs/decisions.md) ·
[Changelog](CHANGELOG.md)

Fluxibri's own gate, harness, session service and active voice runtime are
MIT-licensed. Archived code, upstream components and model packs carry their
own terms.
[MIT license](LICENSE) · [Licenses and attribution](docs/licenses.md)
