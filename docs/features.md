---
title: Features and capabilities
description: Current, stable Fluxibri capabilities — non-technical feature overview & key facts first, followed by deep technical specifications across Powergate, native workers, Lean 4 proofs, and protocols.
updated: 2026-12-24
---

# Features and capabilities

This catalog presents **only currently stable, production-verified features** on `main`, divided into an accessible everyday overview (**Part 1**) and a deep technical specification (**Part 2**).

---

## Part 1 — Everyday Capabilities & Key Facts (Non-Technical)

Fluxibri turns one or more personal computers in your home into a private AI assistant that follows your household's live solar power and battery reserve.

### Key Facts

- **Private by architecture:** Prompts, photos, documents, household notes, and voice stay on your machines. There is no silent cloud fallback.
- **Governed by live sunshine:** Immediate everyday questions stay responsive while heavy research, creative, and batch jobs run when solar surplus can pay for them.
- **Two simple ways to use it:** Native **macOS menu-bar app** (streaming progress, Markdown/LaTeX answers, Copy/Share buttons) and the voice-first `fluxibri` terminal menu.
- **Sleeps automatically:** Models wake only when needed and unload after idle periods so your computers stay cool and quiet.

### What You Can Do Today

| Area | Everyday Benefit | Guide |
|---|---|---|
| **Ask, Photos & Documents** | Ask questions, analyze images, inspect local PDFs, Markdown, and Office files, or compare two receipts side by side. | [Household guide](guide.md) |
| **Memory & Research Dossiers** | Keep reviewable household facts/episodes and compile multi-section cited web research dossiers up to book length. | [Everyday examples](user-journey.md) |
| **Fluxibri Voice** | Speak naturally across rooms (`fluxibri voice`); speech recognition, reasoning, and speech synthesis run locally across your devices. | [Talk to the house](guide.md#talk-to-the-house) |
| **Tasks for Sunny Hours** | Queue long reports, receipt comparisons, or 3D jobs to run automatically during solar surplus with crash-safe resume. | [Tasks for later](guide.md#tasks-for-later) |
| **Images, Pixel-Art, 3D & Maps** | Create/edit local images, take stylized Photo Booth shots, render print-ready pixel-art with transparent cutouts, export `.glb` 3D objects, and view offline 3D maps. | [Media pipelines](pixelart-pipeline.md) |

---

## Part 2 — Deep Technical Feature Reference

### 1. Solar-Aware Routing & Rust Powergate (`rust-gate/`, `powergate/`)

- **Production Rust authority on loopback `:8091` (`fluxibri-gate --production`):** Locked crate graph, zero cloud/runtime SDKs, **6.1 MB peak RSS**, **3,768 rps** on `/power`, and **3,047 rps** on `/channels`. Dependency-free Python `powergate/` stays in contract parity (`make verify-rust`) as the auditable reference and instant rollback gate.
- **Fail-closed energy admission:** Missing, stale, or insufficient PV/load/battery telemetry always produces an explicit refusal (`HTTP 503` or `429` with `Retry-After` and structured error codes).
- **Workload classes & Wh ledger:** Separates `interactive` turns (admitted on solar surplus, bounded battery reserve, or cheap tariff) from `background` batch work (solar surplus only, bounded by a daily Wh budget).
- **Dynamic model-pool selection & non-waking `WarmProbe`:** `MODEL_POOLS_JSON` candidates support `quality_rank`, tier `floor` (`X-Required-Tier: large` never downgrades to a `floor: "small"` member), and `role`. Routing scores capability, tool/vision support, exact `chat`/`responses` context token counts (with automatic peer overflow recounting), host contention, EWMA latency, circuit breakers, Voice I/O yield, and a cached read-only `/healthz` `WarmProbe` (**1.4 ms median**, 0 false wakes).
- **Explainable, prompt-free diagnostics:** `GET /power`, `GET /channels`, `GET /network`, `GET /healthz`, and bounded `gate.request` / `gate.forward` / `gate.session` logs (`candidate_count`, `rejected`, `warm`, `score`, zero prompt text).

See [Energy signals and policy](power-signals.md) and [Architecture and routing](architecture.md).

### 2. Rust On-Demand Standby Proxy & Native Silicon Workers (`workers/`)

- **Bare-metal Rust standby proxy (`workers/on-demand-rust/`, `fluxibri-on-demand`):** Executed directly by macOS LaunchAgents and Linux ARM64 systemd units (cross-compiled as zero-dependency static `aarch64-unknown-linux-musl` binaries via `make build-linux-arm64`), holding worker ports at **0.6–1.7 MiB RSS** on macOS arm64 and minimal static-musl RSS on Linux arm64, waking child backends on the first admitted call, streaming HTTP/SSE/chunked responses, and reaping process groups on idle or `POST /_fluxibri/unload` (`workers/on_demand.py` provides instant stdlib rollback).
- **Unified Apple Silicon MLX worker (`workers/unsloth-text/`):** Bare-metal Unsloth Core MLX serving unified Gemma 4 12B text + vision (`:8090`) with streaming, tool calls, `logit_bias`, inline images, and exact context token counting.
- **Bare-metal CUDA, Hexagon NPU & AX8850 NPU workers:** Jetson Orin Nano CUDA `llama.cpp` (`:8080`, Gemma 4 E2B QAT GGUF), Snapdragon ThinkPad T14s Hexagon HTP v73 NPU supervised by `fluxibri-cdsprpcd.service` (`:8087` `lfm3-1.7b` at **45.2 tok/s**, `:8098` `qwen3-8b`) + ARM64 MoE (`:8089` `qwen4-35b-a3b`), and Raspberry Pi 5 native Rust `fluxibri-ax-vision` driving AX8850 PCIe NPU binaries directly (`:8082` `ax-vision` in **0.75 s** at **5 W**, with `workers/pi-vision/npu_server.py` stdlib parity).

See [Hardware, models & measurements](models.md) and [Resource footprint](resource-hotspots.md).

### 3. Text, Vision, Documents, Research Dossiers & Two-Tier Memory (`fluxibri/`, `harness/`)

- **Durable session broker (`fluxibri-sessiond`):** Manages persistent conversations, source receipts, and task state over `~/.fluxibri/session.sock`.
- **Two-tier household memory:** SQLite/JSONL storage separating durable household facts from episodic recall, with explicit review (`fluxibri memory review`), duplicate consolidation, and private `--memory-only` queries.
- **Local document inspection:** Reads local text, Markdown, PDF, and configured Office documents (`documents.roots`) without external uploads.
- **Cited web research & checkpointed dossiers:** Combines local SearXNG (`:8092`) or public web search with parallel Fleet section waves and SQLite checkpoints across solar pauses (configurable up to 200,000 words / 256 sections).
- **Receipt comparison:** Extracts and compares totals, line items, and due dates across two attached receipts (`fluxibri task --receipts`) with durable resume.

### 4. Fluxibri Voice (`voice/`)

- **Split local ASR → LLM → TTS pipeline:** Combines low-watt room audio (e.g. Pi 5 Vosk German ASR `:8086` + sanoTTS `:8186` in **0.524 s** or Phonon `:8185`) with Powergate-routed LLM brains on Jetson or Mac.
- **Time-bounded energy grants (`/v1/session`):** Powergate grants, renews, and cleanly terminates voice leases according to live solar headroom and image-render exclusivity; adaptive speech tiers select economy vs. quality synthesis automatically.

See [Architecture — The voice path](architecture.md#the-voice-path).

### 5. Local Media, Pixel-Art, 3D & Offline Maps (`workers/`, `fluxibri/pipeline.py`)

- **MFLUX image generation & Photo Booth (`:8094`, `fluxibri photo`):** Lazy-loaded Apple Silicon text-to-image, image-to-image, camera capture, foreground cutout, and layered composition behind `/v1/images/*`.
- **Composable PxlTshirt pixel-art worker (`:8096`):** `palette_lock -> nearest_upscale -> cutout_alpha` pipeline supporting 128–2048 px native grids up to 5120 px targets, sprite sheets (`/v1/images/sprite-sheet`), foreground-aware palette locking, binary or soft RGBA cutouts, and machine-readable capability metadata (**0.436 s** for 128 px → 2048² RGB + RGBA cutout).
- **Sand3D isolated 3D pipeline (`:8097`, `fluxibri 3d`):** Two-stage `source -> render -> validate -> publish` workflow executing Blender inside a networkless Docker container to produce verified `model.glb` and `preview.png` artifacts (**3.6 s** isolated render).
- **Offline 3D maps (`fluxibri map`):** Local place lookup (`:8789`) and offline 3D geometry rendering.

See [Media pipelines](pixelart-pipeline.md) and [PxlTshirt print workflow](pxltshirt-integration.md).

### 6. Solar Scheduler, Multi-Agent Swarm & Verified Unsloth Promotion

- **Surplus-driven background scheduler (`harness/scheduler.py`):** Runs queued JSON tasks only when `/power?class=background` and the forecast solar window cover the job, surviving mid-run `503`/`429` deferrals and restarts.
- **Multi-agent Git-worktree swarm (`harness/swarm.py`):** Automatic multi-file team decomposition (`coordinator → isolated worktree members → verifier`) routed strictly through Powergate aliases (`fleet` / `quiet`), with post-run lesson extraction and strategic tool selection.
- **Opt-in fine-tuning & hash-verified promotion (`docs/unsloth-workflow.md`):** Local session/feedback dataset export (`scripts/unsloth_dataset.py`), Unsloth MLX LoRA/QLoRA + GGUF export (`scripts/unsloth_train.py`), and SHA-256 verified node upload with backup sidecars, live qualification, and automatic rollback (`scripts/promote_unsloth_artifact.py`).
- **Seven Lean 4 proof suites (`verification/`):** Formal proofs and Python/Lean parity checks covering admission/context fitting, dynamic multi-node fleet dispatch, memory packing, swarm transitions, receipt checkpoints, tool authorization, and artifact promotion/rollback (`make verify-lean`).

### 7. Client Surfaces & Open Integration Protocols

| Surface | Path | Stable Contract |
|---|---|---|
| **Powergate HTTP API** | `rust-gate/` (`:8091`) | OpenAI-compatible `/v1/chat/completions`, `/v1/images/*`, `/v1/models`, `/v1/session*`, plus `/power`, `/channels`, `/network`, `/healthz` |
| **macOS Menu-Bar App** | `app/`, `clients/control/` | Native Rust + AppKit app over `~/.fluxibri/session.sock` with streaming progress, Markdown/LaTeX answers, and Copy/Share |
| **Terminal TUI & CLI** | `bin/fluxibri.py`, `fluxibri/tui.py` | Voice-first terminal menu and direct subcommands (`ask`, `voice`, `task`, `3d`, `photo`, `map`, `fleet`, `doctor`) |
| **Read-Only MCP Server** | `clients/control/` | Native Rust MCP stdio server (`fluxibri mcp`) exposing `fluxibri_status`, `fluxibri_queue`, `fluxibri_desktop_status`, and `fluxibri_3d_status` |
| **ACP Editor Bridge** | `bridges/acp/` | Connects ACP-compatible code editors directly to Powergate (`fluxibri acp`) |
| **DeskDive Desktop Bridge** | `fluxibri/desktop.py` | Configures DeskDive with a Powergate-routed Brain and exposes desktop tools over MCP (`fluxibri desktop`) |
| **Fleet & Placement Tools** | `fluxibri/fleet.py`, `fluxibri/placement.py` | Live multi-node health (`fluxibri fleet`), release-stamp audit (`make release-audit`), and constraint-based placement (`placement_report.py`) |
