---
title: Features and capabilities
description: Complete overview of Fluxibri's features — solar-aware routing, text and vision, voice, durable tasks, local media and 3D pipelines, multi-agent swarm, and client integrations.
updated: 2026-12-23
---

# Features and capabilities

Fluxibri turns a heterogeneous set of local computers into one energy-aware AI
system. **Powergate** decides when the household energy budget can pay for a
request and routes it to an eligible local worker; the **harness**, **session
service**, and **workers** provide everyday tools, media pipelines, and
multi-agent coding on top of that contract.

## 1. Solar-aware routing and energy gate (`powergate/`)

- **Single local gateway** on `:8091`, written in pure Python standard library
  with zero third-party dependencies so the decision layer stays auditable.
- **Fail-closed admission:** missing, stale, or insufficient solar/battery
  signals always return an explicit refusal (`503` or `429` with `Retry-After`)
  rather than silently falling back to a cloud API.
- **Job classes:** separates `interactive` work (allowed on solar surplus or a
  bounded battery buffer / cheap tariff) from `background` batch work (solar
  surplus only, subject to a daily Wh cap).
- **Dynamic multi-device routing & Lean-verified arbitration:** resolves
  logical routes (`swarm` across all live text nodes, `agent`, `fleet`, `quiet`,
  `image:*`, `vision:*`, `channel:model`) across heterogeneous hosts with zero
  static per-node reservations. Powergate's Lean 4-verified scheduler
  (`powergate/fleet_scheduler.py`, `verification/FleetDispatch.lean`) handles
  dynamic node join/drop, automatic worker scaling (`auto_concurrency`),
  slot limits, cold-start `on_demand` spillover, EWMA latency steering,
  circuit breakers, and dynamic Voice I/O yield on remote audio boards.
- **Inspection endpoints:** `GET /power` (live verdict, trend, next solar
  window), `GET /channels` (advertised models, inflight slots, Wh ledger),
  `GET /healthz`, and `GET /network`.
- **Experimental Rust gate (`rust-gate/`):** incremental port with real
  exporter telemetry and freshness, production config/network-profile/policy
  parity, fleet scheduler parity, HTTP voice session grants, gated inference
  proxying with model-slot reservations, SSE streaming and `chat`/`responses`
  context counting/peer fitting, plus `/channels`, `/v1/models`, `/network`
  and `/healthz`. An isolated cutover/rollback drill is recorded; it remains
  explicitly isolated (`--experimental`, loopback only, never on `:8091`);
  Python Powergate remains the production authority.

See [Energy signals and policy](power-signals.md) and
[Architecture and routing](architecture.md).

## 2. Text, vision, documents, and household memory (`fluxibri/`, `harness/`)

- **Interactive Q&A and vision:** ask text or image questions from the macOS
  menu bar, terminal menu, or CLI (`fluxibri "…"`), with persistent
  conversation history and answer-source receipts.
- **Two-tier household memory:** durable facts plus recalled episodes stored
  locally in SQLite/JSONL, with explicit review proposals (`fluxibri memory
  review`), consolidation, and private `--memory-only` recall.
- **Local documents:** inspect local text, Markdown, PDF, and optional Office
  documents (`documents.roots`) without uploading files to external services.
- **Cited web research & swarm dossiers:** optional self-hosted SearXNG
  (`:8092`) or public web search with source citations, saved household notes,
  parallel Fleet swarm section waves, and checkpointed long dossiers
  (configurable up to 200,000 words / 256 sections via **More → Settings →
  Dossiers & Swarm…** or directly in chat). The default-off
  `FLUXIBRI_WEB_EXTRACTOR=webxtract` experiment can supply article text from
  a locally installed Webxtract 0.0.2 package and falls back to the existing
  extractors on absence, error or non-article output.
- **Receipt comparison:** attach two receipts (`fluxibri task --receipts` or
  the Tasks UI) to extract and compare totals and due dates with durable
  checkpoints across solar pauses.

See [Household guide](guide.md) and [Everyday examples](user-journey.md).

## 3. Fluxibri Voice (`voice/`)

- **Split local pipeline:** composes speech recognition (ASR, e.g. Vosk on Pi 5
  `:8086`), language inference (Jetson `:8080` or workstation `:8090`), and
  speech synthesis (Phonon `:8185`, sanoTTS `:8186`, or tiny-voca-de `:8085`).
- **Adaptive speech tiers:** switches between economy and quality TTS workers
  according to the energy grant.
- **Managed sessions:** `fluxibri-sessiond` owns the voice session and native
  audio client (`fluxibri voice` / `fluxibri talk`); Powergate issues
  time-bounded voice grants and stops new turns cleanly when solar power drops.
- **Optional speech experiment:** `workers/pokka-tts/` adapts a locally
  provisioned Pokka Q8 bundle to the existing WAV worker contract with only
  the German male `DE-M` preset. It is not registered with Powergate or the
  voice session runtime by default.

See [Household guide — Talk to the house](guide.md#talk-to-the-house) and
[Architecture — The voice path](architecture.md#the-voice-path).

## 4. Solar scheduler and durable tasks (`harness/scheduler.py`)

- **Surplus-driven background queue:** plain JSON task files under `tasks/`
  wait until `/power?class=background` grants the required tier and the
  predicted solar window covers the task's estimated duration.
- **Crash-safe and resumable:** tasks survive restarts and mid-run `503`/`429`
  deferrals without duplicating work; completed outputs are archived with
  timing, tier, model, and surplus metadata.

See [Household guide — Tasks for later](guide.md#tasks-for-later) and
[Operations](operations.md).

## 5. Local media and 3D pipelines (`workers/`, `fluxibri/pipeline.py`)

- **Image generation & editing (MFLUX, `:8094`):** local Apple Silicon
  text-to-image and image-to-image behind Powergate's `/v1/images/*` contract,
  loading weights lazily per request.
- **Photo Booth on Mac (`fluxibri photo`):** local camera capture, foreground
  cutout, gated style rendering, and layered composition.
- **Pixel-art pipeline (`:8096`):** composable `palette_lock -> nearest_upscale
  -> cutout_alpha` pipeline (`fluxibri/pipeline.py`), supporting generations,
  edits, sprite sheets (`/v1/images/sprite-sheet`), 128–2048-pixel high-detail
  grids up to 5120 px targets with source-resolution reporting, foreground-aware
  palette control, binary-alpha
  or soft RGBA cutouts, pluggable foreground segmentation (`--segmenter` or
  explicit mask), structured error codes and machine-readable capability
  discovery on `/v1/models` and `/healthz`.
- **3D design & isolated export (`fluxibri 3d`, `:8097`):** two-stage durable
  pipeline (`source -> render -> validate -> publish`). Powergate gates Sand3D
  source generation (`X-Fluxibri-Task: model3d`), and the Sand3D HTTP render
  worker (`workers/sand3d/server.py`) runs Blender inside a locked-down,
  networkless Docker container to produce verified `model.glb` and
  `preview.png` artifacts (also available via legacy CLI/SSH adapters).
- **Local 3D maps (`fluxibri map`):** local place lookup (`:8789`) and offline
  3D geometry rendering.

See [Media pipelines (images, pixel-art and 3D)](pixelart-pipeline.md) and
[3D worker operations](operations.md#run-the-optional-3d-worker).

## 6. Multi-agent swarm and recursive harnessing (`harness/swarm.py`)

- **Automatic team gating:** requests spanning multiple independent files run
  as a coordinated team; single-file tasks stay with one agent.
- **Isolated execution:** a coordinator plans pieces, worker members implement
  in separate Git worktrees, and a verifier signs off — all routing through
  Powergate aliases (`fleet` / `quiet`) without naming specific models.
- **Recursive harnessing:** after each run, the harness extracts structured
  lessons into household memory, indexes them for future planning prompts,
  supports contrastive probes across prompt variants, and selects relevant
  tools strategically from the existing catalog.

See [Architecture — The multi-agent swarm path](architecture.md#the-multi-agent-swarm-path)
and [Vision](vision.md).

## 7. Heterogeneous fleet, clients, and protocols

| Surface | Path | Role |
|---|---|---|
| **Powergate API** | `powergate/` (`:8091`) | OpenAI-compatible chat/vision/image endpoints plus `/power` and `/channels` |
| **macOS menu-bar app** | `app/`, `clients/control/` | Native Rust/AppKit status bar app sharing the local session socket; Ask streams progress lines, renders Markdown/LaTeX answers and gives each bubble Copy/Share actions |
| **Terminal TUI & CLI** | `bin/fluxibri.py`, `fluxibri/tui.py` | Voice-first terminal menu and direct commands (`ask`, `task`, `3d`, `photo`, `map`, `fleet`, `doctor`) |
| **ACP editor bridge** | `bridges/acp/` | Connects ACP-compatible editors to Powergate (`fluxibri acp`) |
| **Desktop control bridge** | `fluxibri/desktop.py`, `bin/fluxibri.py` | Configures DeskDive with Powergate-routed Brain and serves its desktop tools over MCP (`fluxibri desktop`) |
| **Read-only MCP server** | `clients/control/` | Exposes power status, task queue, desktop-bridge status, and explicitly shared 3D files over MCP stdio (`fluxibri mcp`) |
| **Browser handoff** | `bridges/browser/` | Opens inspected pages cleanly in the local browser (`fluxibri browser`) |
| **Fleet & placement** | `fluxibri/fleet.py`, `fluxibri/placement.py` | Live node health (`fluxibri fleet`) and constraint-based model-to-host planning (`placement_report.py`) |

## 8. Unsloth Core MLX, GGUF training and verified artifact promotion

- **Mac unified worker (`workers/unsloth-text/`):** bare-metal Unsloth Core
  MLX serves unified Gemma 4 12B text+vision (and an optional small text pilot)
  behind the on-demand proxy; a stdlib-only Fluxibri contract is separated from
  the vendor adapter.
- **Central opt-in fine-tuning data:** durable Sessiond conversations and
  explicit feedback labels stay local on the workstation;
  `scripts/unsloth_dataset.py` exports filtered train/eval JSONL outside Git
  with counts/hashes only in its manifest.
- **MLX/GGUF artifacts:** `scripts/unsloth_train.py` trains LoRA/QLoRA on MLX
  and can export GGUF packs for Jetson CUDA and T14s Hexagon/CPU llama.cpp
  nodes, writing an `artifact.json` manifest with hashes and serving metadata.
- **Hash-verified node promotion:** `scripts/promote_unsloth_artifact.py`
  verifies local and remote hashes, backs up the existing model with a sidecar
  hash, atomically replaces it, can run contract qualification and rolls back
  automatically on failure. The pure decisions in
  `fluxibri/artifact_promotion.py` are mirrored and proved in
  `verification/ArtifactPromotion.lean`. See the
  [Unsloth workflow](unsloth-workflow.md).
- **Native specialists stay native:** Pi AX8850 vision, Vosk ASR, TTS,
  MFLUX, XPixel pixel-art and Sand3D keep their hardware engines behind the
  same Powergate and worker contracts.

Supported reference hardware profiles include **Apple Silicon Macs** (Unsloth
Core MLX, MFLUX, GGUF), **NVIDIA Jetson** (CUDA + Unsloth GGUF), **Snapdragon
ThinkPad** (Hexagon NPU + on-demand ARM64 CPU + Unsloth GGUF), and **Raspberry
Pi 5** (AX650 NPU vision + ASR/TTS). See [Install on your
devices](install.md), [Hardware, models and measurements](models.md), and
[the fleet campaign](models.md#fleet-load-and-performance-campaign-2026-12-23).
