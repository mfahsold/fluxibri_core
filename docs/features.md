---
title: Capabilities
description: Current, stable Fluxibri capabilities on main — from everyday home use to Powergate routing, 18 harmonized tools, EdgeEver living notebooks, native silicon workers, Lean 4 proofs, and protocols.
updated: 2026-12-27
---

<div class="fx-page-hero">
  <div class="fx-eyebrow">Capabilities</div>
  <h1>What Fluxibri <span>does today</span>.</h1>
  <p>Production-verified capabilities on <code>main</code> — everyday features first, followed by the underlying control plane, 18 harmonized tools, native workers, and protocols.</p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#everyday-capabilities">Everyday Capabilities</a>
    <a class="fx-btn fx-btn-tech" href="#system-reference">System Reference</a>
    <a class="fx-btn fx-btn-secondary" href="../guide/">Household Guide</a>
  </div>
</div>

## Everyday Capabilities

Fluxibri turns one or more personal computers in your home into a private AI assistant and creative studio that follows your household's live solar power and battery reserve.

<div class="fx-solar-grid">
  <div class="fx-solar-card fx-sunny">
    <div class="fx-solar-title">Private by architecture</div>
    <p>Prompts, photos, documents, household notes, exports, and voice recordings stay on your own machines. There is no silent cloud fallback.</p>
  </div>
  <div class="fx-solar-card fx-clouds">
    <div class="fx-solar-title">Governed by live sunshine</div>
    <p>Everyday questions stay fast on low-watt hardware while heavy research, creative, and batch tasks run when surplus solar power covers them.</p>
  </div>
  <div class="fx-solar-card fx-night">
    <div class="fx-solar-title">Two calm ways to use it</div>
    <p>Use the native macOS menu-bar app (live solar indicator, side-by-side EdgeEver notebooks, Markdown/LaTeX answers, Copy/Share) or the voice-first <code>fluxibri</code> terminal menu.</p>
  </div>
</div>

| Capability Area | What It Does | Where to Go |
|---|---|---|
| **Ask, Photos &amp; Documents** | Ask everyday questions, describe or OCR photos, inspect local PDFs, Markdown, and Office files, or compare two receipts side by side. | [Household guide](guide.md) |
| **Memory, Dossiers &amp; Exports** | Keep reviewable household facts and past episodes, compile multi-section cited web research dossiers (up to 200,000 words / 256 sections), and export locally to **9 formats** (`docx`, `odt`, `rtf`, `html`, `pdf`, `xlsx`, `csv`, `svg`, `drawio`). | [Everyday examples](user-journey.md) |
| **Living EdgeEver Notebooks** | Optional external `AGPL-3.0` Docker workspace docked side by side (`⇄ Fluxibri`) with Light/Dark theme sync, Keychain login copy, SPA-safe `@fluxibri:` comment resolution, and dossier/image/3D mirroring. | [EdgeEver setup](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/optional/edgeever/README.md) |
| **Fluxibri Voice** | Converse naturally across rooms (`fluxibri voice`); speech recognition, language reasoning, and German speech synthesis run locally across your devices with shared workspace awareness. | [Talk to the house](guide.md#talk-to-the-house) |
| **Tasks for Sunny Hours** | Queue long reports, receipt comparisons, memory reviews, or 3D builds to run automatically during solar surplus with crash-safe resume. | [Tasks for later](guide.md#tasks-for-later) |
| **Images, Pixel-Art, 3D &amp; Maps** | Create and edit local images, snap stylized Photo Booth portraits (`/cheese`), render print-ready 2048 px pixel-art with transparent cutouts, export `.glb` 3D objects, and explore offline 3D maps. | [Media pipelines](pixelart-pipeline.md) |

<div class="fx-section-break"></div>

## System Reference

### 1. Solar-Aware Routing &amp; Rust Powergate (`rust-gate/`, `powergate/`)

- **Production Rust authority on loopback `:8091` (`fluxibri-gate --production`):** Locked crate graph, zero cloud/runtime SDKs, **6.1 MB peak RSS**, **3,768 rps** on `/power`, and **3,047 rps** on `/channels`. Dependency-free Python `powergate/` stays in contract parity (`make verify-rust`) as the auditable reference and instant rollback gate.
- **Fail-closed energy admission:** Missing, stale, or insufficient PV/load/battery telemetry always produces an explicit refusal (`HTTP 503` or `429` with `Retry-After` and structured error codes).
- **Workload classes &amp; Wh ledger:** Separates `interactive` turns (admitted on solar surplus, bounded battery reserve, or cheap tariff) from `background` batch work (solar surplus only, bounded by a daily Wh budget).
- **Dynamic model-pool selection &amp; non-waking `WarmProbe`:** `MODEL_POOLS_JSON` candidates support `quality_rank`, tier `floor` (`X-Required-Tier: large` never downgrades to a `floor: "small"` member), and `role`. Routing enforces immediate failover on `HTTP 503 model_loading`, sibling-host contention avoidance (`host_rank = sibling_busy + cold_flag`), exact `chat`/`responses` context token counts (with automatic peer overflow recounting), EWMA latency, circuit breakers, Voice I/O yield, and a cached read-only `/healthz` `WarmProbe` (**1.4 ms median**, 0 false wakes).
- **Explainable, prompt-free diagnostics:** `GET /power`, `GET /channels`, `GET /network`, `GET /healthz`, and bounded `gate.request` / `gate.forward` / `gate.session` logs (`candidate_count`, `rejected`, `warm`, `score`, zero prompt text).

See [Energy signals and policy](power-signals.md), [Architecture and routing](architecture.md), and [Benchmarks &amp; model selection](benchmarks.md).

### 2. Rust On-Demand Standby Proxy &amp; Native Silicon Workers (`workers/`)

- **Bare-metal Rust standby proxy (`workers/on-demand-rust/`, `fluxibri-on-demand`):** Executed directly by macOS LaunchAgents and Linux ARM64 systemd units (cross-compiled as zero-dependency static `aarch64-unknown-linux-musl` binaries via `make build-linux-arm64`), holding worker ports at **0.6–1.7 MiB RSS** on macOS arm64 and **0.44–0.55 MiB RSS** on Linux arm64, waking child backends on the first admitted call, streaming HTTP/SSE/chunked responses, and reaping process groups on idle or `POST /_fluxibri/unload` (`workers/on_demand.py` provides instant stdlib rollback).
- **ROCm GPU Server (`fluxibri-server`, `:8088`):** `Uni-Merge-Qwen3.5-9B-DomainMix-16in1-Q8_0` (`qwen3.5-9b-unimerge`, two 16K `q8_0` KV slots, **73.5 tok/s** decode / **3,038 tok/s** 3K prefill, **18/24** eval, **0.0359 Wh/req**; `gemma-4-12B-it-Q8_0` retained on disk for rollback).
- **Unified Apple Silicon MLX &amp; Metal workers:** Unsloth Core MLX serving unified `Gemma 4 12B` text + vision (`:8090`) plus Metal `SmolSwarm-9B` (`:8095`) with streaming, tool calls, `logit_bias`, inline images, and exact context token counting.
- **Bare-metal CUDA, Hexagon NPU, AX8850 NPU &amp; Tarkh ARM64 workers:**
  - **Jetson Orin Nano CUDA `llama.cpp` (`:8080`):** `Uni-Merge-Qwen3.5-2B-DomainMix-16in1-Q8_0` (`qwen3.5-2b-unimerge`, two 8K `q8_0` KV slots, **36.1 tok/s** decode / **1,479 tok/s** 3K prefill, **0.0081 Wh/req**, `3.1 GiB` RAM; `qwen3.5-4b` retained for rollback).
  - **Snapdragon ThinkPad T14s Hexagon HTP v73 NPU &amp; Oryon CPU:** Supervised by `fluxibri-cdsprpcd.service` with patched `fastrpc3.ko`, serving `qwen3.5-4b` across 3 HTP sessions (`:8087`, **148.5 tok/s** prefill / **11.0 tok/s** decode at ~15 W), on-demand `qwen3.5-9b` across 4 HTP sessions (`:8098`, **93.1 / 6.8 tok/s**, 4-cycle zero-leak verified), and on-demand `Qwen4-35B-A3B` (`AD-IQ2-Quality-v3`) CPU MoE (`:8089`, **12.9 tok/s** warm baseline).
  - **Raspberry Pi 5 AX8850 Vision &amp; Tarkh v2.4.1 DFlash2 MoE:** Native Rust `fluxibri-ax-vision` (`528 KiB` RSS) driving AX8850 PCIe NPU binaries directly (`:8082` `ax-vision` in **0.75 s** at **5 W**, with `workers/pi-vision/npu_server.py` stdlib parity), plus dedicated 16 GB Pi 5 `Qwen4-35B-A3B` on Tarkh v2.4.1 with DFlash2 adaptive speculative decoding (`:8191`, **9.7 tok/s** warm / **19.2 tok/s** burst).

See [Models &amp; hardware](models.md), [Benchmarks &amp; model selection](benchmarks.md), and [Resource footprint](resource-hotspots.md).

### 3. Text, Vision, Documents, Research Dossiers and Two-Tier Memory

- **Durable session broker (`fluxibri-sessiond`):** Manages persistent conversations, source receipts, and task state over `~/.fluxibri/session.sock`.
- **Two-tier household memory:** SQLite/JSONL storage separating durable household facts from episodic recall, with explicit review (`fluxibri memory review`), duplicate consolidation, OKF 0.3 Markdown vault export, and private `--memory-only` queries.
- **Local document inspection &amp; 9-format export (`document_export`):** Reads local text, Markdown, PDF (`pdftotext` + bounded Tesseract OCR fallback), and configured Office documents (`documents.roots`). Exports household notes or structured JSON specs straight into `~/.fluxibri/exports/` as **`docx`, `odt`, `rtf`, `html`, `pdf`, `xlsx`, `csv`, `svg`, or `drawio`** — zero cloud upload and zero model call.
- **Cited web research, `smart_digest` &amp; checkpointed dossiers (`dossier_settings`):** `web_fetch` attaches a compact `smart_digest` outline for long pages so follow-up calls read targeted `section` slices (`s2` or heading) without refetching. Multi-section dossiers combine SearXNG (`:8092`) or public web search with parallel Fleet waves and SQLite checkpoints across solar pauses (configurable up to 200,000 words / 256 sections, `auto` / `swarm` / `sequential`).
- **Receipt comparison:** Extracts and compares totals, line items, and due dates across two attached receipts (`fluxibri task --receipts`) with durable resume.

### 4. Fluxibri Voice (`voice/`)

- **Split local ASR → LLM → TTS pipeline:** Combines low-watt room audio (Pi 5 Vosk German ASR `:8086` + `sanoTTS` `:8186` in **0.524 s** or Phonon `:8185` / `tiny-voca-de` `:8085`) with Powergate-routed LLM brains (`qwen3.5-2b-unimerge` on Jetson, `qwen3.5-9b-unimerge` on ROCm, or `Gemma 4 12B` on Mac).
- **Time-bounded energy grants (`/v1/session`) &amp; workspace awareness:** Powergate grants, renews, and cleanly terminates voice leases according to live solar headroom and image-render exclusivity; adaptive speech tiers select economy vs. quality synthesis automatically. Voice shares live EdgeEver workspace status (`workspace_system_note()`) without leaking secrets.

See [Architecture — The voice path](architecture.md#the-voice-path).

### 5. Local Media, Pixel-Art, 3D &amp; Offline Maps (`workers/`, `fluxibri/pipeline.py`)

- **MFLUX image generation &amp; Photo Booth (`:8094`, `fluxibri photo`):** Lazy-loaded Apple Silicon text-to-image, image-to-image, camera capture, foreground cutout, and layered composition behind `/v1/images/*`, with optional EdgeEver export (`export_image_to_edgeever()`).
- **Composable PxlTshirt pixel-art worker (`:8096`):** `palette_lock -> nearest_upscale -> cutout_alpha` pipeline supporting 128–2048 px native grids up to 5120 px targets, sprite sheets (`/v1/images/sprite-sheet`), foreground-aware palette locking, binary or soft RGBA cutouts, and machine-readable capability metadata (**0.436 s** for 128 px → 2048² RGB + RGBA cutout).
- **Sand3D isolated 3D pipeline (`:8097`, `fluxibri 3d`):** Two-stage `source -> render -> validate -> publish` workflow executing Blender inside a networkless Docker container to produce verified `model.glb` and `preview.png` artifacts (**3.6 s** isolated render), with automatic EdgeEver mirroring (preview + `.glb` + `source.py`) when configured.
- **Offline 3D maps (`fluxibri map`):** Local place lookup (`:8789`) and offline 3D geometry rendering.

See [Media pipelines](pixelart-pipeline.md) and [PxlTshirt print workflow](pxltshirt-integration.md).

### 6. Solar Scheduler, Multi-Agent Swarm &amp; Verified Unsloth Promotion

- **Surplus-driven background scheduler (`harness/scheduler.py`):** Runs queued JSON tasks only when `/power?class=background` and the forecast solar window cover the job, surviving mid-run `503`/`429` deferrals and restarts.
- **Multi-agent Git-worktree swarm (`harness/swarm.py`):** Automatic multi-file team decomposition (`coordinator → isolated worktree members → verifier`) routed strictly through Powergate aliases (`fleet` / `quiet`), with post-run lesson extraction and strategic tool selection.
- **Opt-in fine-tuning &amp; hash-verified promotion (`docs/unsloth-workflow.md`):** Local session/feedback dataset export (`scripts/unsloth_dataset.py`), Unsloth MLX LoRA/QLoRA + GGUF export (`scripts/unsloth_train.py`), and SHA-256 verified node upload with backup sidecars, live qualification, and automatic rollback (`scripts/promote_unsloth_artifact.py`).
- **Seven Lean 4 proof suites (`verification/`):** Formal proofs and Python/Lean parity checks covering admission/context fitting, dynamic multi-node fleet dispatch, memory packing, swarm transitions, receipt checkpoints, tool authorization, and artifact promotion/rollback (`make verify-lean`).

### 7. Client Surfaces &amp; Open Integration Protocols

| Surface | Path | Stable Contract |
|---|---|---|
| **Powergate HTTP API** | `rust-gate/` (`:8091`) | OpenAI-compatible `/v1/chat/completions`, `/v1/images/*`, `/v1/models`, `/v1/session*`, plus `/power`, `/channels`, `/network`, `/healthz` |
| **macOS Menu-Bar App** | `app/`, `clients/control/` | Native Rust + AppKit workspace over `~/.fluxibri/session.sock` with live solar indicator, streaming progress, Markdown/LaTeX answers, Copy/Share, and side-by-side **EdgeEver Workspace** (`app/EdgeEverPanel.swift`) |
| **Terminal TUI &amp; CLI** | `bin/fluxibri.py`, `fluxibri/tui.py` | Voice-first terminal menu and direct subcommands (`ask`, `voice`, `task`, `3d`, `photo`, `map`, `workspace`, `nodes`, `fleet`, `doctor`) |
| **Read-Only MCP Server** | `clients/control/` | Native Rust MCP stdio server (`fluxibri mcp`) exposing `fluxibri_status`, `fluxibri_queue`, `fluxibri_desktop_status`, and `fluxibri_3d_status` |
| **ACP Editor Bridge** | `bridges/acp/` | Connects ACP-compatible code editors directly to Powergate (`fluxibri acp`) |
| **DeskDive Desktop Bridge** | `fluxibri/desktop.py` | Configures DeskDive with a Powergate-routed Brain and exposes desktop tools over MCP (`fluxibri desktop`) |
| **Fleet &amp; Placement Tools** | `fluxibri/fleet.py`, `fluxibri/placement.py`, `fluxibri/model_selector.py` | Live multi-node health (`fluxibri fleet`), release-stamp audit (`make release-audit`), placement (`placement_report.py`), and Empirical Bayes / Pareto model selection (`scripts/select_models.py`) |

### 8. Harmonized 18-Tool Catalog, Solar-Burst Swarm, EdgeEver Bridge &amp; Telemetry

- **18 harmonized tools &amp; 4 skills (`fluxibri/tools.json`, `.agents/skills/`):**
  - *Web &amp; weather:* `web_search`, `web_fetch` (`smart_digest` + `section`), `weather_forecast` (BrightSky/DWD for DE/DACH + Open-Meteo fallback, optional `location` config), `browser_open`
  - *System:* `current_time`, `power_status`, `system_status`
  - *Memory &amp; local notes:* `memory_save`, `memory_search`, `note_list`, `note_read`, `note_write`, `document_read`
  - *Exports &amp; dossiers:* `document_export` (9 formats), `dossier_settings`
  - *EdgeEver MCP:* `workspace_list`, `workspace_read`, `workspace_write`
  - Aligned timeouts (`60 s` Python bridge `DEFAULT_TOOL_TIMEOUT_S`, `62 s` TS socket `TOOL_TIMEOUT_MS`), receipt parity (`id` + `memo_id`), explicit disambiguation between local `~/.fluxibri/notes/` and external EdgeEver memos, `tool_budget = 4` for `list -> read -> write` chains, and `large`-tier routing for web/workspace writes.
  - Built-in `.agents/skills/`: `dossier-note`, `household-research`, `llm-wiki`, `solar-status`.
- **Live cold-start tracking &amp; chat controls:** `GET /channels` exposes active in-flight requests (`active`), rendered honestly in `Fluxibri.app` and the CLI alongside `/clear`, `/new`, and `/reset`.
- **Typo-tolerant intent, confirmation flow &amp; honesty guards (`fluxibri/task_profile.py`, `fluxibri/answer_sources.py`):** Distinguishes public research phrases from private gallery access, preserves `floor="large"` across continuations, matches modal EdgeEver note requests (*"kannst du … eine Notiz anlegen?"*), resolves short follow-up confirmations (`"ja gerne"`) when the assistant offered a note tool (`is_short_confirmation()` + `assistant_offered_note_tool()`), flags unverified links with `find_unverified_urls()`, and uses a shared `find_unbacked_work_claims()` guard in Ask, Voice and `skill_eval` to reject claimed note, EdgeEver, or export actions that never ran successfully.
- **3-stage solar-burst swarm (`harness/burst_swarm.py`):** Activates when `surplus_w >= 500 W`, `>= 2` healthy text workers `> 4B` are available, `floor="large"`, and public `web_search` is allowed (never on private contexts, writes, or local documents; opt-out `FLUXIBRI_BURST_SWARM=0`). Uses thread-safe parallel `SourceCollector` searches and `host_group`-aware ordering (`rocm` draft → cross-family `text:gemma-4-12B` verifier → `rocm` synth, avoiding Mac Metal sibling eviction).
- **Optional external EdgeEver MCP workspace (`deploy/optional/edgeever/`, `fluxibri/edgeever_bridge.py`):** Stdlib Streamable-HTTP MCP client (`Mcp-Session-Id`, `expectedRevision`, v2.43+ `contentMarkdown`, notebook ID cache, whitelist, tolerant `@fluxibri` comment parser/resolver, self-loop stripping, `upload_image()` / `upload_attachment()`) keeping the `AGPL-3.0` Docker stack strictly outside MIT-licensed `fluxibri_core` (`EDGE_EVER_LOCAL_DEMO_SEED=false` by default). In `Fluxibri.app`, **More → Workspace (EdgeEver)…** opens a native `WKWebView` window (`app/EdgeEverPanel.swift` + `app/src/workspace_panel.rs`) that **docks side by side** beside `Fluxibri`, follows macOS **Light/Dark** contrast, offers **`⇄ Fluxibri`**, **`↻`**, **`Login`** (Keychain one-click copy), **`URL`**, **`↗`**, and **`Kommentare`** (`⌘⇧R`), scanning the full notebook (`process_notebook_comments()`) whenever EdgeEver's SPA URL stays at `/`.
- **Prompt-free 4-log telemetry &amp; upgraded skill eval (`fluxibri/routing_evidence.py`, `harness/skill_eval.py`, `scripts/stats.py`):** `scripts/stats.py` merges Gate logs, Voice logs, Ask `ask.done` events (`~/.fluxibri/state/ask-events.jsonl`, opt-out `FLUXIBRI_ASK_LOG=0`), and redacted EdgeEver events (`~/.fluxibri/state/edgeever-events.jsonl`, mode `0600`, zero secrets or note content: `export`, `resolve`, `search`, `read`, `health`, `login_copy`). `skill_eval.py` rejects hallucinated URLs via `find_unverified_urls()`, adds best-effort `estimated_energy_wh` (separate from metered `energy_wh: null`), summarizes `with_skill` vs. `without_skill` pass-rate deltas, and exports via `--out` / `--pretty`.
