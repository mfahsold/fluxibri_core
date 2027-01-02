---
title: "Changelog"
summary: "What changed in the inference layer, newest first"
updated: 2026-12-31
---

# Changelog

All notable changes to this project will be documented in this file.

<!-- markdownlint-disable MD007 MD025 MD030 -->

## Unreleased

- **Codebase modularization and swarm hardening (`rust-gate/`, `fluxibri/`, `harness/`, `app/src/`).**
  Decomposed `rust-gate/src/main.rs` (`7,167` → `175` LOC) into 8 cohesive binary submodules (`cli.rs`, `http_util.rs`, `upstream.rs`, `inventory.rs`, `context_check.rs`, `voice_api.rs`, `forward.rs`, `test_support.rs`) with zero behavior or contract changes. Split `fluxibri/models_ctl.py` (`3,071` → `363` LOC) into 5 acyclic modules (`models_common.py`, `models_inventory.py`, `models_launchd.py`, `models_bench.py`, `models_ctl.py`), replaced hardcoded model/family hints in `harness/burst_swarm.py` with declarative channel metadata, and hardened `harness/swarm.py` and `harness/swarm_budget.py` (adding `harness/test_swarm_budget.py`). Split `app/src/views.rs` (`7,123` LOC) and `app/src/models_settings.rs` (`3,506` LOC) into 17 focused modules (`app/src/views/` 12 modules, `app/src/models_settings/` 5 modules) with shared Studio Glossy theme/paint helpers while preserving single-source `design/tokens.json` discipline.
- **Bilingual `system_status`/`power_status` intent gating, full fleet telemetry, forced-tool residual directive, and 1:1 Python/Rust OpenUI parity (`fluxibri/`, `harness/pi/fluxibri-tools.ts`, `prompts/answer.txt`, `app/src/`).**
  Extended `fluxibri/task_profile.py` to recognize English and German live `system_status`, `power_status`, and structured OpenUI requests (`large` tier floor) while keeping meta questions out of tool calls, and updated the `AskWelcomeView` OpenUI starter prompt in `app/src/main.rs` and `fluxibri/tools.json`. Enriched `fluxibri/system_status.py` (`format_system_status_text`, `fluxibri/ui_strings.py`) with per-device watt draw (`draw_w`), hardware/size/context metadata (`accelerator`, `size_class`, `context_window`), development-mode availability verdicts, and a `3,600`-char ceiling so large fleets are not truncated mid-list. Added an explicit forced-tool residual directive on the trailing user turn in `harness/pi/fluxibri-tools.ts`, tightened OpenUI guidance in `prompts/answer.txt`, and aligned `fluxibri/openui.py` with `app/src/openui.rs` 1:1 (`openui-lang` fences, single-quoted strings, `;` separators, variadic container calls, keyword/tone aliases, and numeric-string bar values; live verified on `mac-text` and `mac-code`).
- **Native `mlx_vlm` APC bounded checkpoint caching and `cached_tokens` usage (`workers/unsloth-text/`, `docs/benchmarks.md`).**
  Added bounded single-slot prefix caching (`ba2fbd075`, `446e8c304`, surfacing `prompt_tokens_details.cached_tokens` on JSON/SSE usage) and native `mlx_vlm` APC checkpoint caching (`checkpoint_entries=2`, `checkpoint_interval_tokens=256`, `memory_max_gb=2.0`, `disk=None`, fail-closed clear-and-fallback on error) for stateful VLMs in `workers/unsloth-text/unsloth_mlx.py` with unit coverage in `workers/unsloth-text/test_prefix_cache.py`. Live measurement on Apple Silicon M2 Pro 16 GiB (`mac-text:mlx-community/gemma-4-12B-it-4bit`, `turns=6`, `thinking=off`, `POWERGATE_MODE=off`) achieved a **`4.07×` warm TTFT p50 speedup** (`7,216.9 ms` → `1,773.0 ms`) and **`556.5 ms` peak cached turn** (`1,203` cached tokens; recorded in `docs/benchmarks.md`, metered solar `Wh/req` remains **OPEN**).
- **Optional loopback Obscura CDP browser backend (`2ebd7c5e4`), duplicate-model `/channels` advertising (`97adfae43`), and untruncated benchmark budgets (`1207dc625`).**
  Added opt-in Tier-3 **Obscura** (`v0.3.0+`) CDP support behind `bridges/browser/` (`FLUXIBRI_BROWSER_BACKEND=chrome|obscura|auto`, `FLUXIBRI_OBSCURA_BIN`, ephemeral `127.0.0.1` loopback spawn, identical all-resource-type SSRF `Fetch.enable` guard, guaranteed child reaping, zero downloads; documented in `docs/operations.md`). Fixed `rust-gate/src/main.rs` (`channel_inventory`) to always include declared `c.models` in `GET /channels` even when a model name is shared across channels (`channel:model` routability preserved). Raised math/reasoning token budgets (`1024`/`768`), recorded `truncated` flags/counts, and added mid-run `503 model_loading` `Retry-After` recovery (`re_wakes`) in `scripts/bench_campaign.py` and `tests/fixtures/bench_campaign_tasks.json`.
- **M3 Persistent User Memory, Shared Context Capsule, 40-case bilingual eval gate, and opt-in KV-invariant LoRA targets (`fluxibri/memory_*.py`, `harness/memory*.py`, `scripts/eval_memory.py`, `tests/fixtures/memory_eval_40.json`, `scripts/unsloth_train.py`, `workers/unsloth-text/unsloth_mlx.py`).**
  Added single-authority SQLite WAL + Hybrid FTS5/RRF memory storage (`fluxibri/memory_store.py`, `~/.fluxibri/state/memory.db`, mode `0600`, lossless idempotent migration from legacy `facts.jsonl` and `journal*.jsonl`), combining word/symbol FTS5 (`._-:/` preserved), trigram FTS5 (German compounds and umlauts), and optional 256-d int8 local embeddings (degrading cleanly to `fts5_only`) with SHA-256 provenance, `source_kind` authority protection, credential rejection, bi-temporal `as_of`, scope isolation (`private`, `household`, `project:<id>`), soft tombstone `forget`, and atomic `undo`. Added deterministic sealed Shared Context Capsules (`fluxibri/memory_capsule.py`) separating turn-invariant `Carrier` prefixes (`capsule_rev`, `carrier_sha256`, `facts_merkle_sha256`, prompt-injection escaped) from query-specific `Residual` hits without duplication, pure 0 W Stage-1 bilingual capture (`fluxibri/memory_capture.py`), and snapshot-backed Stage-2 `memory_dream` consolidation with regression auto-rollback (`harness/memory_dream.py`, `consolidate_store`). Added the 40-case bilingual (20 DE / 20 EN) offline eval gate (`scripts/eval_memory.py --gate`, `0 W`, `<2 s`, 40/40 pass) plus live `--bench-prefix-cache` A/B benchmarking (hardware numbers remain **OPEN** until measured), and added the opt-in Stage-3 `--kv-invariant-targets` flag restricting LoRA targets to `q_proj,o_proj,gate_proj,up_proj,down_proj` (excluding `k_proj`/`v_proj`). Recorded the dated ADR in `docs/decisions.md` and updated `docs/prd.md`, `docs/architecture.md`, `docs/operations.md`, `docs/guide.md`, `docs/benchmarks.md`, and `README.md`.
- **Model-agnostic 28-task Fleet Benchmark Campaign Runner (`scripts/bench_campaign.py`, `tests/fixtures/bench_campaign_tasks.json`, `scripts/test_bench_campaign.py`).**
  Added a stdlib-only fleet benchmark runner that discovers active text routes dynamically from Powergate `GET /channels` (zero hardcoded models or hosts), evaluates 28 mixed EN/DE tasks across `logic`, `math`, `coding` (isolated `python3 -I` 5 s Python/SQLite sandboxes), and `business` (JSON, OpenAI `tool_calls`, OpenUI AST) with zero LLM-as-judge and Wilson `LCB95` bounds, separates cold-start wake times from warm streaming metrics (`TTFT p50`, `Lat p50/p95`, `Decode tok/s`), supports `--unload-local-between` for 16 GiB Mac safety, and generates ready-to-run external community harness commands (`lm_eval`, `evalplus`, `bfcl`) via `--community-cmd` against `:8091/v1` (live multi-node hardware campaign scores remain **OPEN** until measured).
- **Model de-hardcoding & brand hygiene (`rust-gate/`, `app/src/`, `fluxibri/`, `locales/`).**
  Replaced remaining hardcoded vendor and model names in Powergate defaults, UI copy, locales, and native app layout fixtures with generic capability/family placeholders, and refreshed Models screenshots (`docs/assets/screens/`) with generic `family-a`/`family-b` fixtures. Also aligned `harness/ask.py` to treat `fleet` as an auto pool alias and isolated `test_ask` user config.
- **Option-A security and reliability hardening across `rust-gate`, Rust workers, `/energy` exporter, Python runtime/bridges, and Voice/Swift (`rust-gate/`, `workers/on-demand-rust/`, `bridges/energy-exporter-rust/`, `fluxibri/`, `bridges/`, `voice/`, `scripts/`).**
  Hardened telemetry parsing, circuit breakers, routing, sampler/meter bounds, reservation limits, and dead-code cleanup in `rust-gate/`; tightened `fluxibri-on-demand` and `fluxibri-ax-vision` worker bounds, `fluxibri-energy-exporter` cache/URL validation, deploy unit configs, and macOS pasteboard handling; fixed P0/P1 Python voice runtime and Swift audio/connection bugs (`voice/fluxibri_voice.py`, `voice/client/Shared/{Audio,Connection}.swift`, `voice/tests/test_voice_hardening.py`); and tightened input validation, subprocess/file safety, and audit regression coverage across `fluxibri/`, `bridges/acp/`, `bridges/browser/`, `workers/`, and `scripts/`.
- **Desktop GUI click-path & unified chrome elevation (`app/src/`), Terminal TUI/CLI ergonomics & OpenUI completeness (`fluxibri/`, `harness/ask.py`, `bin/fluxibri.py`), and refreshed Light/Dark docs screenshots (`docs/assets/screens/`).**
  Upgraded `Fluxibri.app` with a unified transparent titlebar (`28–32 pt` traffic-light-safe inset across `456–1440 pt`), clickable top Power header pill opening System Overview, 1-click `Models` button in the navigation bar, collapsed idle Voice row with inline `Voice` and conditional `Notes` composer pills (expanding live mic/spectrum controls only while Voice is active), Studio Glossy Ask empty state (`AskWelcomeView`) with four one-click starter cards, searchable `Conversations` list with wide 2-column split and top-bubble clipping fix, `Tasks` `All / Waiting / Done` status filter pills and interactive list, interactive OpenUI `Copy` action (TSV/Markdown) on `Table`, `Card`, `MetricRow`, and `BarChart`, and dynamic ordered `fleet` alias priority (`▲` / `▼`) in `Models & Benchmarks` → `Routing & Fleet`. Completed Terminal TUI/CLI parity: `fluxibri/chat_view.py` and `bin/fluxibri.py` render saved ```` ```openui ```` blocks on interactive TTYs while preserving raw Markdown for clipboard copy, pipes, `--json`, and Pi snapshots; `harness/ask.py` reads `runtime.model` from `~/.fluxibri/config.json` automatically (fail-safe to `"agent"`, `--model`/`FLUXIBRI_ASK_MODEL` overrides preserved); and `fluxibri/tui.py` adds a rounded Unicode Studio header card with solar/surplus bar, direct-question prompt, `[c]` Conversations submenu (search/filter, OpenUI view, resume, confirmed delete), `[4]` Tasks filter/cancel/delete, and `[o]` Models & Routing passive OpenUI summary. Refreshed and added 18 web-optimized Light/Dark screenshots in `docs/assets/screens/` and updated `README.md`, `docs/guide.md`, and `docs/user-journey.md`.
- **Native OpenUI-Lang v1 Generative UI across macOS GUI, Terminal TUI/CLI, and Voice.**
  Added a shared, token-efficient OpenUI-Lang Subset v1 contract (`Stack`,
  `Card`, `MetricRow`/`Metric`, `Table`, `BarChart`/`Bar`, `Callout`,
  `Badge`/`BadgeRow`, `List`) with fail-closed limits (16 KiB, 64 nodes,
  depth 6, cycle-safe) and seamless Markdown fallback: native Rust + AppKit
  Studio Glossy widgets with progressive streaming in `app/src/openui.rs`
  (zero JS/WebView, tabular digits, Light/Dark/Narrow layout checks),
  Unicode box/chart terminal rendering in `fluxibri/openui.py`, `fluxibri/tui.py`,
  `harness/ask.py`, and `bin/fluxibri.py`, and automatic speech stripping in
  `voice/fluxibri_voice.py`.
- **Incremental MLX tool streaming, Gemma 4 thought-tag stripping, compact Voice search budget, and `large` pool ranking.**
  Replaced full-response `_stream_buffered()` on tool-enabled SSE calls in
  `workers/unsloth-text/worker_contract.py` with bounded lookahead live
  streaming (`_IncrementalStreamFilter`), stripped Gemma 4
  `<|channel>thought...<channel|>` markers generically in `worker_contract.py`
  and `fluxibri/presentation.py`, bounded Voice web-search excerpts
  (`excerpt_chars=900, max_sources=2`) in `fluxibri/tools.py` and
  `voice/fluxibri_voice.py`, and added explicit `quality_rank` ordering to
  `deploy/hosts/workstation/powergate.env.example`.
- **Single-authority Rust Powergate (`rust-gate/`) and bare-metal Rust `/energy` v2 exporter (`bridges/energy-exporter-rust/`) consolidation.**
  Retired the legacy Python `powergate/` server (~10.9k LOC) and duplicate
  `scripts/grid_energy_exporter.py` after proving Rust Powergate and
  `fluxibri-energy-exporter` in production. Separated host URL rewriting into
  `fluxibri/network_profile.py`, delegated env validation through thin
  `fluxibri/gate_config.py` (`fluxibri-gate --check --json --env-only`),
  pointed Lean 4 verification directly at `fluxibri-gate --eval-policy` /
  `--eval-fleet`, and moved `make doctor-dev` / session tests onto the real
  Rust gate binary via `tests/gate_fixture.py` (rollback via last known-good
  Git revision / pinned release binary; ADR recorded in `docs/decisions.md`).
- **Generic web source-grounding hardening.**
  Hardened web retrieval and citation grounding so fetched pages validate URLs
  and source passages generically without site-specific hardcoding or phantom
  inline links.
- **Visual README and GitHub Pages overhaul (`README.md`, `docs/`, `docs/assets/stylesheets/fluxibri.css`).**
  Replaced dense text walls with 12 Light/Dark `Fluxibri.app` screenshots
  (`docs/assets/screens/*.png`), 4 Studio Glossy SVG architecture and energy
  diagrams (`docs/assets/diagrams/*.svg`), responsive `.fx-screen-grid` /
  `.fx-diagram` / `details.info` CSS compliant with `DESIGN.md` (zero
  `backdrop-filter`, zero blur, `--fx-*` tokens only), and collapsible reference
  tables (39-port convention with updated `:8088` `qwen4-35b-a3b` entry and
  20-method `sessiond` RPC catalog), cutting `docs/architecture.md` prose bloat
  by ~40–50% while preserving every contract, anchor, and port.
- **Fleet model upgrade: `Qwen4-35B-A3B` Unsloth Dynamic v3.5 (`UD-IQ3_S` + built-in MTP) on `fluxibri-server` and `t14s`.**
  Promoted `unsloth/Qwen4-35B-A3B-GGUF` `UD-IQ3_S` with lazy CPU/NVMe engram
  offload (`--load-mode mmap --lazy-mode on -ot per_layer_token_embd=CPU`) and
  built-in `--spec-type draft-mtp` in
  `deploy/hosts/fluxibri-server/rocm-llama.service` (two 16K slots, `n_max=2`:
  5/5 realistic dev suite at 118–180 tok/s, 2.6 s load, 18.03 GiB VRAM) and
  `deploy/hosts/t14s/workers/cpu.json` (`n_max=1`: 4/5 / 4.60 weighted at up to
  15.8 tok/s, 91.2 % MTP acceptance, valid T4 PM DAG in 817 tokens); updated
  `deploy/hosts/fluxibri-server/install.json`,
  `deploy/hosts/workstation/powergate.env.example`, and `docs/models.md`
  (hardware-rail `Wh/req` remains open).
- **Native macOS Studio Glass UX, `⌘K` Command Palette, Ask stop/cancel, conversation/task deletion, and EdgeEver RPCs (`app/`, `fluxibri/`).**
  Elevated the native macOS workspace (`app/src/views.rs`, `app/src/main.rs`,
  `app/src/markdown.rs`) with Studio Glass card surfaces, fixed Markdown
  message bubbles, a keyboard-navigable `⌘K` Command Palette
  (`app/src/command_palette.rs`), live System/Light/Dark appearance switching
  (propagated live to the EdgeEver panel via `workspace_set_appearance`), and a
  drag-and-drop file dropzone; silenced debug-only `layout_check` dead-code
  warnings in release builds. Added four `fluxibri-sessiond` control-socket
  RPCs (`fluxibri/api.py`, `fluxibri/service.py`, `fluxibri/text_runtime.py`,
  `fluxibri/store.py`, `fluxibri/tasks.py`, `tests/session/test_ergonomics_rpc.py`):
  `session.ask.cancel` (idempotent Ask subprocess-group cancellation via
  `SIGTERM -> 2 s -> SIGKILL` with optional `request_id` pre-cancel),
  `conversations.delete` (`session.delete` alias, fail-closed `session_active`),
  `tasks.delete` (`task.delete` alias, fail-closed `task_active` and path
  traversal/symlink/`m3-*` rejection), and `workspace.edgeever.status` /
  `workspace.edgeever.resolve` (serialized single-flight RPC replacing
  hardcoded repository-path subprocess lookup in `app/src/workspace_panel.rs`).
- **Powergate `X-Fluxibri-Trace` correlation, prompt-free token telemetry parity, `stats.py` aggregation, and MLX SSE `stream_options.include_usage`.**
  Added sanitized `X-Fluxibri-Trace` correlation headers (`[A-Za-z0-9._-]`,
  max 64 chars) echoed on responses and forwarded upstream with prompt-free
  `trace_id`, `prompt_tokens`, and `completion_tokens` logging in `gate.forward`
  (extracting usage from non-streaming 2xx JSON or bounded `<= 64 KiB`
  line-by-line SSE inspection) with full Python↔Rust parity
  (`powergate/server.py`, `rust-gate/src/proxy.rs`, `rust-gate/src/main.rs`,
  `powergate/test_proxy.py`, `rust-gate/tests/proxy_parity.rs`). Extended
  `scripts/stats.py` to aggregate `prompt`, `completion`, and `total` token
  counts overall and per channel (`upstream.tokens`), and added OpenAI
  `stream_options.include_usage` final SSE usage chunks on both
  `workers/apple-text/server.py` and `workers/unsloth-text/worker_contract.py`.
- **Core harness, ACP bridge, memory, and swarm reliability hardening (`fluxibri/tool_access.py`, `harness/`, `bridges/acp/`).**
  Extended `fluxibri/tool_access.py` with strict recursive `boolean` and
  bounded `array` validation (`MAX_ARRAY_ITEMS=64`, `MAX_SCHEMA_DEPTH=2`,
  type-strict `enum` checks) covering `dossier_settings.reset` and
  `workspace_write.tags`. Wired real outbound stale-tool context pruning into
  `harness/pi/fluxibri-tools.ts` (`pi.on("context")`, configured via
  `FLUXIBRI_PI_CONTEXT_WINDOW` from `harness/pi_adapter.py`) matching
  `harness/turn_budget.py` verbatim, protecting durable `repeat_safe_write`
  tool receipts and preserving `status=ok|error` + confinement markers.
  Tightened `harness/memory_facts.py` fact supersession to bounded exact,
  numeric-topic, or ordered >=75%-Jaccard matches (recording `superseded_by`).
  Upgraded `bridges/acp/bridge.py` to true SSE streaming (`stream: true`,
  `256 KiB` line / `4 MiB` response caps) and HTTP `429` + `503` `Retry-After`
  refusal formatting. Fixed stale-run `after=` board cursors and tempdir
  cleanup in `harness/swarm.py` (which remains a Tier-3 optional prototype).
- **Stdlib Office document reading, pure-stdlib PDF 1.4 export fallback, and spreadsheet formula-injection neutralization (`fluxibri/documents.py`, `fluxibri/exports.py`).**
  Added zero-dependency stdlib readers (`zipfile` + `xml.etree.ElementTree`)
  for `.docx`, `.xlsx`, and `.odt` in `fluxibri/documents.py` with zip-bomb and
  XXE limits (max 512 archive members, 8 MiB/member, 24 MiB total uncompressed,
  encrypted-entry refusal, 32 sheets / 5,000 rows / 128 cols, `DOCTYPE`/`ENTITY`
  rejection). Hardened `fluxibri/exports.py` across `.xlsx`, `.ods`, and `.csv`
  to neutralize untrusted formula prefixes (`=`, `+`, `-`, `@`, `\t`, `\r`) and
  restrict explicit opt-in formulas to 20 pure arithmetic/aggregation functions,
  and added a pure-stdlib PDF 1.4 export fallback (`engine: "stdlib-pdf"`) when
  no external PDF converter is available.
- **EdgeEver panel unification, hardened private-IP bind, Keychain reuse, and natural German assistant prompts (`app/EdgeEverPanel.swift`, `scripts/install_edgeever.py`, `prompts/`).**
  Unified `app/EdgeEverPanel.swift` to Minimalist Studio Glossy with English UI
  labels and a live appearance hook; hardened `scripts/install_edgeever.py`
  with `--bind` defaulting remote installs to the literal SSH host IP or
  `127.0.0.1` instead of `0.0.0.0` (avoiding Docker iptables UFW bypass) and
  reusing the stored Keychain password when recreating `.env`. Cleaned up
  German assistant prompts (`prompts/ask.txt`, `prompts/answer.txt`,
  `prompts/turn_context.txt`, `prompts/personas/default.txt`,
  `fluxibri/edgeever_bridge.py`, `fluxibri/tools.json`) so answers read
  naturally without echoing internal system rules or tool names.

- **M2 bare-metal Rust `/energy` v2 renewable-grid exporter (`bridges/energy-exporter-rust/`, binary `fluxibri-energy-exporter`).**
  Added a standalone, bare-metal Rust `/energy` v2 exporter strictly outside
  `rust-gate/` (keeping Powergate loopback-only and free of public-web
  fetching) with full contract and CLI parity to
  `scripts/grid_energy_exporter.py` across Fraunhofer Energy-Charts,
  Bundesnetzagentur SMARD (paired renewable/total share with net-export clamp
  and day-ahead wholesale price preserving negative EUR/kWh values), aWATTar,
  and local `evcc` (negative-charge convention and legacy `result` wrapper).
  Implements fail-closed multi-source caching (`GridEnergyCache` returning HTTP
  `503 {"error":"stale_upstream"}` whenever any configured upstream fails,
  returns non-finite/malformed data, moves `ts` backwards, or exceeds
  `--max-age-s 900`, preventing `evcc` CO₂ veto bypass), loopback-only default
  binding (`127.0.0.1:9102`), bounded upstream reads (`<= 2 MiB`), hard socket
  deadlines (`<= 10 s`), zero redirects, URL credential/query redaction, and
  built-in `rustls` + `ring` + `webpki-roots` TLS (~1.16 MiB stripped release
  binary on Apple Silicon, zero async runtime, zero OpenSSL, 100% offline
  `cargo --locked` build reusing exact versions from `rust-gate/Cargo.lock`).
  Wired `make energy-exporter` and `make verify-rust` (including cross-language
  Python↔Rust parity tests in `bridges/energy-exporter-rust/tests/python_parity.rs`),
  and updated `docs/power-signals.md`, `docs/prd.md`, and `docs/decisions.md`.
- **Model-agnostic naming foundation: `Channel.default`, `Channel.io_host_group`, logical host grouping, and `FLUXIBRI_ACP_*` (Python↔Rust parity).**
  Added backwards-compatible optional `"default": bool` (text channels only,
  at most one, fail-closed) and `"io_host_group": str` (lowercase host label)
  fields to Powergate `Channel` configuration in both `powergate/config.py` and
  `rust-gate/src/config.rs`, exposing `"default": bool` and explicit
  `io_host_group` in `GET /channels` while keeping `physical_group == "local"`
  on voice channels to preserve workstation image↔voice mutual exclusion. Added
  shared `channel_display_host()` and `channel_is_tunneled()` helpers in
  `fluxibri/gate_http.py` and wired them into `fluxibri hosts`
  (`bin/fluxibri.py`), `fluxibri fleet` (`fluxibri/fleet.py`), and
  `fluxibri/system_status.py` so tunneled remote workers group under their
  logical host with `(tunnel)` annotations instead of `127.0.0.1` and
  `pi-voice` groups with its Pi host via `io_host_group`. Fixed
  `fluxibri/models_ctl.py` to require `host_group in ("", "local")` for local
  worker classification, match remote deploy devices by `host_group`, and
  recognize `"default": true` alongside legacy `"text"`. Migrated
  `bridges/acp/bridge.py` and `docs/harness-acp-bridge.md` to `FLUXIBRI_ACP_*`
  environment variables (with silent `BONSAI_*` fallback) and `fluxibri-acp` /
  `fluxibri-N` identifiers.
- **M2 Powergate `/energy` v2 renewable grid signals, green-grid policy with CO₂ veto, and pre-proxy unsupported POST hardening (Python↔Rust parity).**
  Extended the `/energy` snapshot contract (`powergate/telemetry.py`,
  `rust-gate/src/telemetry.rs`, `scripts/exporter_check.py`) with three
  optional, strictly validated, fail-closed grid fields
  (`grid_renewable_pct` / `renewable_share_pct` / `green_grid_pct` in
  `[0, 100]`, `grid_co2_g_kwh` / `co2_g_kwh` / `carbon_intensity_g_kwh`
  `>= 0`, and `surplus_price_eur_kwh` / `spot_price_eur_kwh` finite including
  negative European renewable surplus prices), echoed in `GET /power["signals"]`
  only when present. Added four validated `POLICY_JSON` fields
  (`allow_green_grid=false` default, `green_grid_min_renewable_pct=75.0`,
  `green_grid_max_co2_g_kwh=150.0`, `green_grid_max_price_eur_kwh=0.05`) in
  `powergate/policy.py`, `rust-gate/src/policy.rs`, and
  `verification/Powergate.lean` admitting fresh `interactive` `small` text
  (`reason="green_grid"`) after PV surplus and battery buffer and before
  `allow_cheap_grid` while enforcing the CO₂ veto and stale fail-closed rules
  (leaving vision, voice, burst, and background surplus rules unchanged).
  Hardened `POST` routing (`powergate/server.py`, `rust-gate/src/proxy.rs`,
  `rust-gate/src/main.rs`) to reject unsupported paths (including
  `/v1/messages`, `/v1/messages/count_tokens`, `/v1/responses`, and
  `/v1/completions`) pre-proxy with HTTP `404` `unsupported_endpoint` and
  `X-Fluxibri-Error-Type`/`X-Fluxibri-Error-Code` headers before admission or
  waking any cold `on_demand` worker.
- **Strategic focus, 3-Tier architecture boundary, M1–M4 milestone plan, and documentation hygiene.**
  Refocused `README.md`, `docs/index.md` (GitHub Pages), `docs/vision.md`,
  `docs/architecture.md`, `docs/prd.md`, and `docs/decisions.md` around
  Fluxibri's two core differentiators — fail-closed **Energy-Aware Local AI
  Admission & Routing (`Powergate`)** and **Bare-Metal Heterogeneous Inference
  Bindings up to Open Contracts (`:8091/v1`, `/power`, `/channels`,
  `fluxibri-on-demand`)** — with an explicit **3-Tier Focus Boundary** (Tier 1
  Core Layer, Tier 2 Lean Reference Layer, Tier 3 Frozen Optional Integrations
  & Bring-Your-Own-Harness via `model="fleet"`). Added an actionable
  **Milestone Plan (`M1`–`M4`)** under `docs/prd.md` §7 sequencing **M2
  (Ubiquitous Renewable Grid Signals `/energy` v2)** as the next primary
  milestone and deferring associative memory, `logprobs` escalation, and
  Surplus-Nap LoRA cartridges to **M4 (Post-M2/M3)**. Restored strict
  reverse-chronological ordering across all 190 historical ADRs in
  `docs/decisions.md` without data loss, added the `2026-12-29` focus/milestone
  alignment ADR, updated the `2026-12-27` roadmap status note, and corrected
  `docs/models.md` to reflect `pi-worker` (`:8191`) running `4,096` context
  tokens (`TARKH_CONTEXT=4096` in
  `deploy/hosts/pi5-worker/fluxibri-tarkh-qwen.service`).
- **M1 core security, resource-leak, and lean edge-deploy stabilization.**
  Hardened fail-closed permission handling in `bridges/acp/bridge.py` (`ls --`
  guard and deny on permission RPC failure), bounded HTTP body/response reads
  and timeouts across `workers/on_demand.py`, `workers/apple-text/server.py`,
  `deploy/hosts/pi5/pi-tts.py`, `powergate/server.py`, `rust-gate`, and
  `fluxibri/tools.py`, fail-closed CSPRNG session-grant token generation in
  `rust-gate/src/reservations.rs`, and atomic `0600` creation for local
  credential/session files (`fluxibri/store.py`, `fluxibri/edgeever_bridge.py`,
  `scripts/install_edgeever.py`). Closed daemon lock and subprocess/pipe leaks
  across `fluxibri/service.py`, `fluxibri/voice_runtime.py`,
  `voice/fluxibri_voice.py`, `voice/turn_worker_process.py`, and
  `harness/swarm.py`, and added `.gitattributes` `export-ignore` rules for
  `archive/`, `docs/`, `docs_overrides/`, `media/`, and `app/` so edge deploys
  ship only runtime sources.
- **Native macOS Desktop UI refresh (Minimalist Studio Glossy).**
  Surfaced declarative channel metadata (`family`, `accelerator`, `size_class`,
  `context_window`) in the **Models & Benchmarks…** settings window, wired live
  `kind="budget"` `turn_budget` telemetry (estimated KV tokens, rounds, pruned
  tool outputs) into `ActivityCard`, and refined the top energy/fleet status
  bar for calm, uncluttered energy and cluster legibility across Light and Dark
  appearances.
- **Pure harness turn-budget metering, idempotent stale-tool-output pruning, and prompt/schema token diet.**
  Added stdlib-only, zero-I/O, zero-clock `harness/turn_budget.py` with
  immutable `TurnBudget` / `format_turn_meter()` (observing estimated KV
  tokens, tool-round progress, and Powergate `X-Power-Tier` / `X-Power-Tokens`
  / `X-Power-Surplus-W` verdicts without computing energy policy) and strictly
  idempotent, non-mutating `prune_stale_tool_outputs()` (compacting oldest
  oversized tool outputs above the trigger fraction with deterministic
  SHA-256-prefixed handles while preserving system/user/assistant messages,
  the most recent tool outputs, and `PRIVATE_RESULT` / confinement markers).
  Wired this single source of truth across `harness/ask.py` (multi-round chat
  preparation/loop, `X-Power-Tokens` capture, active channel `context_window`
  propagation via passive `InflightPoller`, live `budget` events, `--progress`
  meter, and prompt-free `ask.done` telemetry), `harness/pi_adapter.py`
  (`PiRpcSession` route/result meters and `prune_pi_messages()`), and
  `harness/swarm.py` (`SwarmMember` / `SwarmRun` meters, `plan_pieces()`
  header observation, and `prepare_swarm_messages()`). Tightened duplicated
  prose in `prompts/ask.txt`, `prompts/answer_from_sources.txt`,
  `.pi/SWARM.md`, and `fluxibri/tools.json` while keeping all deterministic
  guards and household-language rules intact (-7,625 chars / -1,923 estimated
  tokens combined; live fleet `Wh/req` and pass-rate deltas remain open until
  measured on hardware).
- **Powergate edge-case hardening with Python↔Rust parity (passive `/v1/models`, pre-proxy chat validation, and locked unknown-model routing).**
  Made `GET /v1/models` strictly non-waking when the default `text` channel is
  a cold standby `on_demand` worker (checked via passive `WarmProbe` `/healthz`
  in both `powergate/server.py` and `rust-gate/src/main.rs`), returning
  configured `fluxibri-pool` aliases, `swarm`, and `fluxibri-channel` entries
  (including tier-routed models and optional `family`/`accelerator`/`size_class`
  metadata) with zero cold wakes while continuing to prepend live upstream
  models when warm or direct. Added pre-proxy `validate_chat_completions_body`
  checks on `POST /v1/chat/completions` (`powergate/server.py`,
  `rust-gate/src/proxy.rs`, `rust-gate/src/main.rs`) rejecting empty bodies,
  malformed/non-object JSON (including `NaN`/`Infinity`), and missing,
  non-array, empty, or non-object-entry `messages` with `400 bad_request`
  before signal sampling, routing, leasing, or waking any worker. Fixed a
  multi-channel `default_channel` / `route_for` parity mismatch between
  `powergate/config.py` and `rust-gate/src/config.rs`, documented the intended
  OpenAI-client tier-default rewrite vs `X-Power-Bypass` contract in
  `docs/harness-contract.md` and `docs/decisions.md`, and locked all three
  behaviors with unit, HTTP, and live Python↔Rust parity tests.
- **Unified live Voice request-processing & cluster-status visibility.**
  Extracted a shared passive `/channels` `InflightPoller` and
  `summarize_channels_cluster()` helper into `fluxibri/gate_http.py` (used by
  both Ask and Voice only while a turn is active, with zero idle polling) and
  wired complete `ACTIVITY (0x19)` telemetry across `voice/asr_worker_process.py`,
  `voice/fluxibri_voice.py`, `harness/pi_adapter.py`, `harness/pi/fluxibri-tools.ts`,
  `fluxibri/presentation.py`, and `fluxibri/system_status.py` (`cluster["active"]`).
  Unified `Fluxibri.app` to surface live Voice pipeline progress (Ear/ASR →
  Brain/channel/model/warm state → Tool → Mouth/TTS) in `ActivityCard` alongside
  a top-bar fleet badge (`workspace.status` `include_system=true`, reusing the
  existing activity tick with zero extra timers), added a compact live
  route/pipeline line in CLI Voice (`voice/client/CLI/main.swift`), and added
  a live fleet summary to the `TUI` banner (`fluxibri/tui.py`).
- **Opt-in local neural turn detection (`smart_turn_v3` & `atd_nano`), `INTERRUPT (0x05)` barge-in flush, and opt-in Core Audio AEC.**
  Added an isolated workstation CPU turn-detector sidecar
  (`voice/turn_worker_process.py`, `QOS_CLASS_UTILITY`, `HF_HUB_OFFLINE=1`,
  offline SHA-256 weight verification under `~/.fluxibri/models/turn/`,
  `<200 ms` deadline, automatic fail-closed fallback to `"dsp"`) selectable via
  `profile.voice.turn_detector` (`"dsp"` default | `"smart_turn_v3"`
  pause-triggered German EOT | `"atd_nano"` continuous 320 ms barge-in) and
  `profile.voice.turn_model_dir`, with zero new network ports and Powergate /
  Pi 5 audio unchanged. Added bidirectional `INTERRUPT (0x05)` and `STATUS`
  `turn_commit`/`interrupted` framing across `voice/fluxibri_voice.py` and the
  shared native Swift client (`voice/client/Shared/`, `app/VoiceAudio.swift`),
  immediate `Player.clear()` TTS flushing, safe cancellation protecting active
  durable tool writes (`note_write`, `work_checkpoint`), opt-in Core Audio
  `VoiceProcessingIO` AEC (`profile.audio.aec`, default `false` keeping
  `HALOutput`), idempotent `scripts/setup_voice.py --with-turn-detector` /
  `--verify-turn-models`, and the offline German qualification benchmark
  `scripts/bench_turn_detection.py`.
- **Wave 2 KISS/DRY/SoC contracts, single-source worker profiles, and Minimalist Studio Glossy refinement.**
  Added optional declarative channel metadata (`family`, `accelerator`,
  `size_class`) to Powergate `CHANNELS_JSON` / `GET /channels` and moved burst
  surplus admission (`burst_min_surplus_w`, `GET /power["burst"]`) into
  Powergate `Policy` with full Python↔Rust parity, updating
  `harness/burst_swarm.py` to consume `/power["burst"]` (fail-closed) and
  declarative channel tags first instead of guessing from channel names or watt
  draw. Retired duplicate T14s `.service` units and `install.json:npu_env_flags`
  in favour of single-source `deploy/hosts/t14s/workers/*.json` profiles behind
  `fluxibri-worker@.service`; canonicalized runtime IDs to
  `("llama-cpp", "unsloth-mlx", "tarkh")` with legacy alias compatibility;
  moved host roles, EdgeEver priorities, worker channel mappings, and on-demand
  proxy policies into `deploy/hosts/*/install.json`; derived
  `scripts/channel_lease.py` whitelists from worker profiles; and added `:8099`
  to `deploy/hosts/workstation/start-image.sh` unload targets. Broke the
  `fluxibri/task_profile.py` ↔ `fluxibri/tool_intent.py` circular import,
  replaced ad-hoc German venue/outing/typo wordlists with concise structural
  rules, promoted `FLUXIBRI_ASR_*` / `FLUXIBRI_GATE_MODEL` over silent `HARU_*`
  fallbacks, and normalized remaining German CLI copy in
  `scripts/{onboard_node,uninstall_fluxibri,routing_report,stats}.py` to
  English. Refined `design/tokens.json`, `Fluxibri.app`, and GitHub Pages to a
  calmer **Minimalist Studio Glossy** aesthetic (pearl-alabaster Light /
  obsidian-graphite Dark canvases, studio jewel accents, monochrome glass
  resting cards/pills, high-signal glossy CTAs and meters) while retaining 3D
  curved glass domes, crisp specular rims, WCAG AA contrast, and accessibility
  gating.
- **Model Benchmark & Hot-Swap workflow (`fluxibri models`, `models.*` sessiond RPCs, native macOS Settings window), Wave 1 KISS/DRY cleanups, and Powergate parity.**
  Added `fluxibri/models_ctl.py` and the `fluxibri models` CLI (`list`,
  `bench`, `rank`, `route`, `swap`, `unload`, `rollback`) backed by
  `fluxibri-sessiond` Unix socket RPCs (`models.inventory`, streaming
  `models.benchmark` with `benchmark.progress` frames,
  `models.benchmarks.history`, `models.routing.save_apply`,
  `models.local.unload`, `models.local.swap`, `models.rollback`; advertised via
  `system.capabilities["models_settings"]`), paired with the native macOS Neon
  Pop-Melt **Models & Benchmarks…** Settings window under `More ▾ → Settings`.
  Benchmarks run strictly through Powergate, separate cold-start from warm
  metrics, enforce the 16 GB Mac peer-unload rule, and record content-free
  `0600` telemetry to `~/.fluxibri/telemetry/benchmarks.jsonl` directly
  ingested by `fluxibri/model_selector.py` alongside `benchmark_placement.py`
  and `official_ai_eval` reports. Local Mac swaps validate offline weights
  (rejecting metadata-only stubs), require explicit confirmation, back up
  plists and `powergate.env`, and roll back automatically on failed readiness;
  remote Linux nodes remain behind SSH deployment scripts. Consolidated shared
  gate HTTP and thinking-suppression helpers into stdlib-only
  `fluxibri/gate_http.py`, cleaned up residual dead/domain-specific code, and
  closed Python↔Rust Powergate parity on `io_host_group`, `/v1/models`
  augmentation, and `reasoning_budget_tokens` context-budget forwarding.
- **Domain-agnostic Core cleanup, generic search/extraction hardening & optional installation location.**
  Removed experimental hardcoded weather-specific routing and clarification
  logic from `fluxibri/task_profile.py`, `fluxibri/tool_intent.py`,
  `fluxibri/api.py`, `fluxibri/tui.py`, `harness/ask.py`, and
  `voice/fluxibri_voice.py` (making `session.ask` `clarification_reply`
  domain-agnostic and keeping the catalog at 17 harmonized tools). Added an
  optional, generic top-level `location` section (`city`, `lat`, `lon`,
  `timezone`) in `fluxibri/config.py` (`configured_location()`) and updated
  `prompts/turn_context.txt` / `fluxibri/prompts.py` to inject the configured
  location only when explicitly set (dropping misleading
  `"am Standort der Installation"` wording when unset). Hardened generic web
  search, extraction, and synthesis across all domains: Trafilatura regression
  guard + block/table/CMP-aware `_MainTextExtractor`, SearXNG `answers` and
  `infoboxes` harvesting + backup hit fetching (`urls[3:6]`), date/numeric/unit
  BM25 tokens + `select_passages()` short-title expansion, multi-round
  `SourceCollector` (`MAX_CANDIDATES = 6`) + uncited refusal-card suppression,
  consistent non-thinking suppression in `fluxibri-tools.ts`, prompt-free Ask
  tool diagnostics, and `turn_instructions` + date preservation + 8,000-char
  verifier context in `burst_swarm.py`.
- **Desktop app: deep Neon Pop-Melt, seamless 3D lacquer & responsive overhaul.**
  `app/src/views.rs`, `app/src/main.rs`, secondary Rust panels, and
  `app/EdgeEverPanel.swift` now share generated tokens (`app/src/theme.rs` and
  `app/FluxibriTheme.swift`) with zero legacy hex colours or blur/backdrop
  effects. Eliminates grey system titlebars via `style_neon_window`
  (`FullSizeContentView`, transparent titlebars, hidden title with traffic-light
  safe-area inset) across the main workspace, Network, Dossiers, System
  Overview, 3D Map, 3D preview, and `EdgeEverPanel.swift`, paired with the
  multi-radial `NeonCanvas` backdrop and 3 pt top spectrum bar. Replaces stock
  segmented/push slabs with a custom glossy 3D `NeonTabBar` (proportional tab
  widths, smooth active pill glide, keyboard & VoiceOver active state) and
  upgraded `NeonSurface` / `NeonButton` cards featuring curved upper glass
  lacquer domes, beveled rims, state-transition 3D elevation shadows (zero
  shadow allocations in `drawRect:`), even-odd `NSGradient` hairline borders,
  and 3D cylindrical glass spectrum tubes (`draw_3d_spectrum_bar`) in the
  Energy bar and System Overview. Airier responsive layout (`580 pt` default
  width, `820 pt` centered wide column with 72 % / 92 % bubble caps, adaptive
  `16–20 pt` insets and `6–12 pt` vertical rhythm, timeline top/bottom padding,
  and full `456 pt` reflow across notices, sources, map, and Photo Booth) with
  pure-Rust WCAG AA contrast tests, Increase Contrast / Reduce Transparency /
  Reduce Motion gating, backing-scale redraws, and hidden/occluded window timer
  and spinner pause verified across 41 tests and layout checks.
- **Brand, slogan, and model-agnostic landing copy.** Adopted the positive,
  benefit-first tagline *"Local AI at the rhythm of your sun — fast, private,
  and completely yours"* across `README.md`, `docs/index.md`, regenerated
  CoreText vector-outlined `docs/assets/brand/fluxibri-banner.svg` and
  `fluxibri-wordmark-{light,dark}.svg` (`scripts/generate_brand_assets.py`),
  and `docs/assets/social-card.png`. Removed hardcoded model names from
  landing overviews, fleet tables, `social-card.png`, and
  `docs/assets/blog/fluxibri-vision-hero.png` in favour of pluggable native
  runtimes and Powergate routing aliases (keeping specific pack names on
  measured benchmarks). Moved the blog asset generator to
  `scripts/generate_blog_assets.py` with mobile-legible typography across all
  four 1600×900 PNGs.
- **Site: calm glossy 3D Neon Pop-Melt theme & unified page heroes.** Added
  `rainbow`, `rainbow-v`, and `rainbow-soft` tokens to `design/tokens.json`
  (`make theme`), consistent `.fx-page-hero` headers across all docs pages,
  whisper-soft seamless atmospheric rainbow auras (pearl-white Light and deep
  cosmic-ink Dark), quiet glossy 3D lacquer cards with curved upper sheen and
  subtle spectrum accent marks that bloom into sweeping rainbow borders on
  hover/focus, balanced 4-up stat and 3-up solar desktop grids, generous
  editorial vertical rhythm, sleek 2 px rainbow header/code/table hairlines,
  calm glass admonitions, glossy 3D dome buttons, and subtle pointer
  tilt/spotlight/ripple interactions (fine pointers only, guarded under
  `@media (hover: hover)` and off under `prefers-reduced-motion`). AA-verified
  contrast and focus outlines across 320–1920 px; removed the MkDocs edit-page
  action and consolidated the `README.md` header onto the full-width banner
  with 6-hue spectrum badges.
- **Neon Pop-Melt design system.** One token file (`design/tokens.json`)
  now drives the GitHub Pages theme and the native macOS app: `make theme`
  generates `fluxibri-tokens.css`, `app/src/theme.rs`, and
  `app/FluxibriTheme.swift`; `make theme-check` runs in `verify-local`.
  Electric pink/cyan/lime/violet colour fields blend into one another (no
  drips); the site and app dropped all `backdrop-filter`, blur, and endless
  animations.

- **Shared unbacked-work honesty guard.** `fluxibri/answer_sources.py` detects
  claims of completed note, EdgeEver, and document-export writes without a
  successful tool call. Ask appends a visible correction and records
  `claim_without_tool` in its prompt-free event; Voice and the offline skill
  evaluator use the same guard, so "claimed but not saved" answers fail
  consistently.
- **English native labels and i18n parity.** The EdgeEver Workspace
  onboarding, tooltips and CLI login messages now use English display copy;
  `locales/en.json` carries the missing `ask.*` keys; the string guard covers
  the household-language prompt layers (`burst_swarm.py`, `edgeever_bridge.py`)
  and the note-write permission hint moved into the model catalog.
- **Workspace chat focus, refusal guidance, and research follow-ups.**
  The macOS Workspace window now keeps EdgeEver's own AI chat sidebar
  collapsed and hidden (`edgeever.aiSidebar.open=false` plus injected CSS),
  making Fluxibri's Ask/Voice chat the only chat surface in the side-by-side
  layout. Ask now names the next step for busy-slot (429 `capacity`) and
  context-window (413 `context_window`) refusals, including any `Retry-After`
  wait. Voice and Ask treat research follow-ups such as "Such bitte allgemeiner
  zu dem Thema." as a `web_search` request resolved from the conversation
  context instead of falling back to `tool_choice: auto`.
- **Stage-1 mask layers, landscape corner matting, and print lettering guard.**
  `fluxibri/matting.py` adds `corner_flood` (automatic after `border_flood`)
  to remove near-uniform light corner remnants on landscapes whose perimeter
  is not fully uniform, and `key_foreground()` returns the final matte for
  explicit layers. Stage 1 (`workers/apple-image/server.py`) accepts
  `include_soft_matte` and returns additive `layers.cutout` (RGBA) and
  `layers.soft_matte` (L) whenever background keying succeeds or
  `background: "transparent"` is requested, with an explicit
  `background_key_fallback` warning when no subject can be separated. Photo
  Booth prints now design from the cutout reference and avoid lettering
  keywords in the FLUX.2 prompt, and `photo_design` rejects briefs that request
  lettering/logos or repeat the slogan to prevent ghost/doubled captions.
- **Shared PxlTshirt print profile, explicit outline and print quality report.**
  `fluxibri/print_profile.py` now owns the shared `pxltshirt-print` contract
  for both Stage 1 and Stage 2. Stage 1 accepts `preset: "pxltshirt-print"`,
  appends positive-only print art direction once, defaults to
  `background: "#E0B400"` and `dehalo: true`, and warns about prompt lettering,
  frame/outline words and ignored FLUX.2 negative prompts. Stage 2 defaults to
  lineless `outline: 1`, applies a native-pixel silhouette outline only when
  `outline: 2|3` is explicitly requested, performs conservative mask lint/hole
  cleanup (`pixel_cleanup`, `min_island_pixels`, `min_hole_pixels`), and adds
  `render_settings.quality` metrics with `small_dtf_feature` and
  `motif_touches_edge` warnings. Both workers advertise
  `print_profile_defaults` in capabilities.
- **PxlTshirt print pipeline: studio background keying, Apple Vision & border flood-fill matting, decoupled print grids, smooth-gradient dithering, and warm peer retention.**
  Stage 1 (`workers/apple-image/server.py`) now accepts per-request `steps`,
  `guidance`, `negative_prompt`, pre-MFLUX customer-photo isolation
  (`isolate_reference: true`), deterministic post-render `background` keying
  (`"chroma"`, `"transparent"`, `"white"`, `"neutral"`, `"#RRGGBB"`), and
  `dehalo: true`. Stage 2 (`workers/pixelart/server.py`, `fluxibri/matting.py`,
  `workers/vision_matte.swift`, `fluxibri/pixelart.py`) enables built-in
  `--auto-matting` combining a 4-connected uniform-perimeter flood-fill fast
  path (`border_flood`) with native Apple Vision GPU foreground matting
  (`vision`), optional `layers.soft_matte` (`include_soft_matte: true`),
  thin white sticker halo peeling (`dehalo: true`), decoupled
  `target_native_grid` / `max_native_grid` (`128-2048`) under
  `preset: "pxltshirt-print"`, and gradient-scoped ordered dithering
  (`dither: "smooth-gradients"`). Peer worker memory eviction
  (`POST /_fluxibri/unload` on `:8090` and `:8094`) now triggers strictly
  before heavy XPixel or diffusion-renderer subprocesses so pure-Pillow
  `pxltshirt-print` batch snaps keep warm vision and image servers resident.
- **Solar Hummingbird brand system, GitHub Pages editorial refresh, and macOS menu-bar GUI polish.**
  Added reproducible vector and raster brand assets (`docs/assets/logo.svg`,
  `docs/assets/favicon.svg`, `docs/assets/brand/fluxibri-wordmark-{light,dark}.svg`,
  `docs/assets/social-card.png`, `app/Assets/AppIcon.icns`,
  `scripts/generate_brand_assets.py`), upgraded GitHub Pages typography and
  product/vision narrative (`docs/assets/stylesheets/fluxibri.css`,
  `docs/index.md`, `docs/vision.md`, `docs/features.md`, `docs/guide.md`), and
  aligned the native Rust + AppKit macOS desktop app (`app/src/views.rs`,
  `app/src/main.rs`) with a custom vector emblem header and live energy status
  pill.
- **December 2026 fleet model baseline upgrade.** Retired sub-4B text models
  and legacy checkpoints across all nodes in favor of `Qwen 3.5 4B` on Jetson
  `:8080` and T14s 3-HTP NPU `:8087`, `Qwen 3.5 9B` on T14s 4-HTP NPU `:8098`,
  `Qwen4-35B-A3B` (`AD-IQ2-v3`) on T14s CPU `:8089`, `Tarkh v2.4.1 + DFlash2`
  on Pi 5 worker `:8191`, and unified `Gemma 4 12B` Core MLX on workstation
  `:8090`, with systemd `BindsTo`/`PartOf` ordering for clean Qualcomm Hexagon
  `cdsprpcd` teardown.

- **Fleet-wide bare-metal harmonization & static ARM64 delivery.** Added
  `scripts/build_linux_arm64.sh` (`make build-linux-arm64`) to cross-compile
  zero-dependency static `aarch64-unknown-linux-musl` binaries
  (`fluxibri-on-demand`, `fluxibri-ax-vision`, `fluxibri-control`) and stream
  them via `scripts/install_remote.sh` to every Linux ARM64 node (`jetson`,
  `pi`, `pi-worker`, `t14s`) without requiring edge Rust toolchains. All macOS
  LaunchAgents and Linux systemd units now execute `fluxibri-on-demand`
  directly (retiring `systemd-socket-proxyd` on Tarkh `:8191` so `WarmProbe`
  never cold-loads `.tarkh` packs), Pi 5 `:8082` runs the new bare-metal Rust
  Axera NPU worker `fluxibri-ax-vision` (parity-tested with
  `workers/pi-vision/npu_server.py`), and T14s supervises Qualcomm FastRPC
  `cdsprpcd` under `fluxibri-cdsprpcd.service`.
- **Rust on-demand worker proxy (`fluxibri-on-demand`).** Added
  `workers/on-demand-rust`, a minimal-dependency Rust standby proxy with full
  HTTP, SSE/chunked streaming, process-group idle reaping, `POST /_fluxibri/unload`,
  and target-redacted logging parity with `workers/on_demand.py`. When built
  (`make on-demand-rust`, `make up`, `scripts/setup.py --install-gate`, or
  `scripts/install_remote.sh` on Cargo-equipped nodes), `workers/on_demand.py`
  hands off in-place via `os.execv`, cutting idle resident RAM from 19.3 MiB to
  1.7 MiB on Apple Silicon macOS while keeping `FLUXIBRI_ON_DEMAND_PYTHON=1` as
  an instant stdlib Python rollback.
- **Dynamic model-pool candidates and real warm state.**
  `MODEL_POOLS_JSON` members may carry `quality_rank`, `floor` and `role`,
  and a tier peer no longer has to fit inside the primary's `draw_w`;
  power is checked against the live surplus during admission. Pool and
  alias resolution in both Python and Rust gates now uses capability, tools,
  `text_only`, `floor` (`X-Required-Tier: large` never downgrades to a
  `floor: "small"` member), host contention and `quality_rank` / scheduler
  score, and on-demand workers report real `backend_running` state from a
  bounded, cached `/healthz` probe (`WarmProbe`) that never wakes a sleeping
  backend. `/channels` and `gate.request` logs report `candidate_count`,
  `rejected`, `warm` and `score` across both gates.
- **Capability-role evaluation discovery and local benchmark telemetry.**
  `scripts/benchmark_placement.py` can discover text/vision candidates from
  the live `/channels` inventory by capability (no hardcoded host or model
  names) and append content-free JSONL observations to a local operator file
  (mode 0600, prompts/answers excluded). New nodes or candidate models appear
  on the next discovery; promotion remains an explicit threshold/evidence
  decision. Added unit tests and documented the workflow in Operations.
- **Rust Powergate cutover benchmark.** Measured the production Rust gate
  against the stdlib Python reference on the M2 Pro release host with the
  simulated plant: process RSS 6.1 MB vs 26.1 MB, lower sequential `/power`,
  `/channels` and `/network` latency, and higher 50-req/4-concurrent throughput
  (`/power` median 3,768 vs 2,628 rps; `/channels` 3,047 vs 1,715 rps).
  Conditions and limits are recorded in `docs/models.md`.
- **Production Powergate on the Rust path.** The workstation `:8091` gate now
  runs `fluxibri-gate --production` from the verified checkout. The Rust gate
  adds compatible bounded `gate.request`/`gate.forward`/`gate.session` logs
  (hashed grants, no prompts/credentials), configuration backlog, explicit
  production/experimental modes and `production_ready` reporting; the
  installer builds the locked release binary and renders the LaunchAgent, while
  `powergate/` remains the runnable stdlib reference and documented rollback
  gate. `make up`, `make powergate` and `make serve-gate` use the Rust binary.
- **Neutral default voice persona naming.** The default voice prompt is now
  the neutral `default` persona (`prompts/personas/default.txt`), displayed as
  **Fluxibri Voice** with aliases `default`, `assistant`, `fluxibri`,
  `fluxibri-voice` and `voice`. Configuration defaults, CLI reply labels,
  diagnostics, tests, docs and archived references use neutral technical
  names; deprecated personal-name Make targets were removed. Existing
  operator profiles migrate their persona value to `default`.
- **Rust gate context counting, `/network` parity and cutover drill.** The
  experimental Rust gate now ports `count_request`, `reserve_completion` and
  `fit_completion`, checks `chat`/`responses` token counters on reserved
  workers, retries wider/untried peers, fits completions to remaining room,
  exposes `POWERGATE_CONTEXT_COUNT_TIMEOUT_S` (`model_loading` on on-demand
  timeout, `context_unavailable` otherwise), and reports effective
  `X-Power-Tokens`. It now serves `GET /network`, matches Python `/healthz`
  and `/channels` request-id behavior, returns `405` for GET image paths and
  loads an env file's sibling `network.json`. An isolated cutover/rollback
  drill on loopback compared both gates and passed `doctor` without changing
  production traffic.
- **Dependency security refresh.** Update the legacy Bonsai MLX worker
  requirements to `transformers==5.25.0` and `huggingface-hub==2.8.0`
  (fixes CVE-2026-145808 in the transformers serve model-pin handler).
  Build the experimental Rust gate's Actix Web without unused default
  cookie/compression features, removing vulnerable `cookie` 0.16.2 from
  `rust-gate/Cargo.lock` (GHSA-8wcq-xq25-7fhm) and trimming the lockfile.
- **Experimental Rust gate inference proxy and inventory.** The isolated Rust
  gate now proxies gated POST inference (including SSE streaming with
  truncation events), applies channel params/headers and completion caps,
  reserves/releases model slots, and serves the fuller `/channels` inventory
  plus `/v1/models` forwarding with Python parity tests; Python Powergate
  remains the production authority.
- **Grid-aligned pixel-art cutouts and RGBA reference alpha layers.** Masks
  now snap to the same native grid and integer scale/padding as the pixel
  artwork, eliminating edge drift from independently resizing the mask.
  RGBA references can supply their alpha layer directly as the cutout mask
  when no explicit `mask` is given; capabilities advertise `reference_alpha`.
- **Pages quickstart and dedicated Unsloth workflow.** The site home now has
  a compact "Quickstart in 60 seconds" box (solar demo without models), and
  `docs/unsloth-workflow.md` collects the Unsloth Core MLX worker, opt-in
  dataset export, MLX/GGUF training, verified promotion/rollback and Lean
  proof path in one page linked from README, index, features and MkDocs.
- **Bounded local OCR for scanned PDFs and compressed page counts.** The
  local document reader now falls back to `pdftoppm` + `tesseract` when
  `pdftotext` returns no selectable text (or for empty pages in hybrid PDFs),
  capped at 8 pages, 150 dpi, 16 MiB/page and 180 s, and uses `pdfinfo` for
  compressed page trees. Tool timeouts become clean document refusals.
  Add `scripts/benchmark_pdf.py` and M2 Pro measurements for short, long,
  dense, extreme and scanned PDFs in `docs/models.md`.
- **PxlTshirt print preset and explicit print feedback.** Add
  `preset: "pxltshirt-print"` to the pixel-art worker: one call selects the
  largest exact native grid for a `4000x4000` (or custom) target, requires a
  reference and mask/segmenter, defaults to 32 colours, binary alpha, no
  legacy cutout alias and 300-dpi PNG metadata, and rejects padding, aspect
  mismatches and missing cutouts explicitly. Legacy calls gain
  `require_cutout`, validated `dpi` and non-blocking `warnings`;
  capabilities advertise the print profile. Add the researched
  [PxlTshirt integration guide](docs/pxltshirt-integration.md) with the
  recommended client workflow, DTF/upscaling/segmentation notes and sources.
- **Detailed high-resolution pixel-art grids.** Pixel-art `native_size` now
  reaches 12–2048 (presets include 1000, 1024, 1536, 2000 and 2048), so a
  4000×4000 print can use a real 1000×1000 or 2000×2000 base grid instead of
  a 128/512-grid upscale. Responses report `source_grid` and `source_limited`
  so clients can tell real detail from a smaller base; 1536 px base → 1000/4000
  or 1024/4096 and 2048 px base → 2000/4000 or 2048/4096 are the recommended
  pairings. Capability discovery, tests and PxlTshirt guidance are updated;
  post-processing measurements are in `docs/models.md`.
- **Transparent on-demand cold-start loading.** When an `on_demand` worker
  times out during Powergate's context-token check, the gate now returns a
  structured `503 model_loading` (`loading: true`, `Retry-After: 5`,
  `retry_after_s: 5`, `X-Fluxibri-Error-Type`/`X-Fluxibri-Error-Code`) instead
  of `context_unavailable`. The response is neutral for the circuit breaker
  and forwards nothing. Ask, Pi, dossiers, 3D and the voice/photo clients
  share a bounded 90-second loading retry window with a clear "starting on
  demand" message; resident count failures remain explicit
  `context_unavailable`. `POWERGATE_CONTEXT_COUNT_TIMEOUT_S` configures the
  gate timeout (default 5 s).
- **Documentation home refresh.** Rebuilt the root README and GitHub Pages
  home around the current Unsloth Core MLX/GGUF workflow, verified artifact
  promotion, Lean-proved decisions and the 2026-12-23 fleet campaign results.
  Fixed strict MkDocs cross-document links and added tabbed navigation,
  tracking, edit links and a teal/amber theme.
- **Verified Unsloth artifact promotion and Lean-checked decisions.** Add
  `scripts/promote_unsloth_artifact.py` with explicit node `artifact_targets`
  in host profiles, local/remote hash verification, sidecar-backed backup,
  atomic model replacement, optional restart and contract qualification with
  automatic rollback. Pure promotion/rollback policy lives in
  `fluxibri/artifact_promotion.py` and is matched by a Lean proof
  (`verification/ArtifactPromotion.lean`, `make verify-lean`). The worker
  contract probe gains runtime profiles (`llama-cpp` accepts an explicitly
  unadvertised token-count endpoint while MLX stays strict).
- **Unsloth wrapper/vendor separation.** Split the Mac worker into
  `worker_contract.py` (stdlib contract), `unsloth_mlx.py` (Unsloth/MLX/PIL
  adapter and trainer) and a thin `server.py`; `scripts/unsloth_train.py`
  keeps Fluxibri dataset/artifact logic and delegates vendor calls to the
  adapter.
- **Central opt-in fine-tuning data and Unsloth artifact manifests.** Add
  `scripts/unsloth_dataset.py` to export labelled/filtered local Sessiond
  turns into a private local JSONL train/eval dataset outside Git
  (counts/hashes only in its manifest; no new logging or network service).
  Extend `scripts/unsloth_train.py` to consume dataset directories with
  automatic eval splits, force offline `report_to="none"`, accept llama.cpp
  quantization methods (e.g. `q8_0`, `q4_k_m`) and write an `artifact.json`
  manifest with adapter/GGUF hashes and Mac/llama.cpp serving metadata.
  Unsloth remains a training/inference library, not a telemetry backend;
  remote workers stay stateless and centrally stored sessions feed
  fine-tuning regardless of which node served the turn.
- **Unsloth Core now powers the unified Mac Gemma worker.** The production
  `:8090` text+vision backend migrated from `mlx_vlm server` to the
  bare-metal Unsloth Core MLX worker (`workers/unsloth-text/server.py`) with
  the same model id, on-demand proxy, `logit_bias`, Gemma 4 tool parsing,
  streaming, inline data-URL vision input and exact `responses`/`chat` token
  counters. `workers/apple-vision/start.sh` and `scripts/setup.py` use the
  Unsloth environment; the optional 1B pilot remains on `:8099`. Jetson and
  T14s continue on their Unsloth GGUF packs and native CUDA/Hexagon/CPU
  runtimes; Pi and specialist Mac workers keep their hardware engines.
- **Unsloth Core MLX text pilot and training path.** Add an optional
  bare-metal Apple MLX worker (`workers/unsloth-text/`) using only Unsloth
  Core behind the standard OpenAI-compatible worker contract and on-demand
  proxy on loopback `:8099`/`:8299`; it is offline by default, text-only,
  single-threaded for MLX thread affinity and never installs Studio/Desktop.
  Add offline JSONL LoRA/QLoRA training via `scripts/unsloth_train.py` and a
  content-free worker contract probe `scripts/check_worker_contract.py`.
  The default Gemma `:8090`, Jetson `llama.cpp`, T14s Hexagon/CPU and Pi
  workers are unchanged.
- **High-detail pixel art (for PxlTshirt).** Pixel-art `native_size` now
  accepts 12–512 grids: XPixel remains for 12–96, while 128–512 snap a
  high-resolution reference/renderer output to a true grid and report real
  `effective_native_size`, scale factor, padding, crop bbox and canvas size.
  Targets reach 5120 px; prompt/reference/reply limits, configurable
  quantizer/dither/foreground palette, `palette=0`, binary alpha, optional
  legacy cutout alias, structured worker error codes and
  `/_fluxibri/unload` memory release are wired. Apple-image exposes steps,
  guidance, low-RAM/model name/edge controls; Powergate reports 4xx worker
  responses as `client_error`; docs spell out `outline` 1/2/3 semantics.
- **Rust gate migration slice.** `rust-gate` now ports network profiles and
  endpoint rewriting, full pure route/pool/alias selection, model-slot
  reservation acquisition and circuit outcome tracking; Python `powergate/`
  remains the production authority while the HTTP proxy port is still in
  progress.
- **One voice protocol owner.** The terminal voice client and the menu-bar
  app now share `voice/client/Shared/VoiceProtocol.swift` for handshake,
  status, grant and error frames. The dead `bin/fluxibri.py voice()` wrapper,
  `voice/talk.sh` and the old Bonsai `make setup`/`make serve` installation
  path were retired; `fluxibri voice` and the session service are the single
  managed entry, while `workers/apple-text/` stays manual compatibility.
- **One work-status and URL policy.** `session.history` publishes the
  Python-rendered `work_status_text` used by the app instead of duplicating
  formatting in Rust. Python and Rust now check the shared URL safety matrix
  in `tests/parity/source_url_cases.json`, including multicast and
  special-purpose addresses, and the stale Python-only parity test was
  removed in favor of the real Rust parity suites.
- **Pi proxy and inventory hygiene.** Pi vision, Phonon, sanoTTS and
  tiny-voca-de units share the canonical `/opt/npu-vision/on_demand.py`;
  `scripts/check_ports.py` now also validates backend ports, host install
  manifests and Pi proxy paths, while keeping resident Vosk ASR as the checked
  exception. Voice tests no longer globally force `CHAIN_HARNESS=chat`, so the
  default Pi harness is exercised by default and legacy runner tests are
  explicit.
- Add passive fleet snapshots to the session API (`workspace.fleet`) and the
  Rust `fluxibri-control fleet` CLI. The call reports gate inventory without
  probing or waking on-demand workers; readiness stays unknown.
- Stream Ask progress into the menu-bar app's status notice instead of a
  static "Working…", and render assistant Markdown plus common LaTeX math as
  native attributed text (bold, headings, lists, code, links, fractions,
  roots and scripts) while keeping raw Copy text intact.
- Give every speech bubble in the menu-bar app its own Copy and native macOS
  Share actions, with raw Markdown and sanitized source links preserved for
  copying or sharing; the footer Copy shortcut remains for whole results.
- Repair Pi voice fallback: restore the missing `os` import in `pi-asr.py`
  and keep `pi-asr.service` resident (Vosk cold load ~76 s exceeds the voice
  fallback deadline); warm ASR answers in 0.53 s over Tailscale.
- Advance the experimental Rust gate with real exporter telemetry and
  freshness checks, production channel schema and model-pool validation,
  Python policy/config/telemetry/fleet parity tests, and HTTP voice session
  grants. Python Powergate remains the production authority.
- Add the opt-in `FLUXIBRI_WEB_EXTRACTOR=webxtract` article extraction
  experiment with bundled-checkpoint safety, single-page reuse, existing
  fallback behavior and an offline extractor comparison runner. The default
  remains Trafilatura with the stdlib fallback.
- Add the optional isolated Pokka TTS worker experiment (`workers/pokka-tts/`)
  for a provisioned local Q8 bundle with only the German male `DE-M` voice,
  plus supported-voice validation and a voice sentence-pump decimal fix.
- Document and patch the T14s FastRPC fork root causes (Queue Monitor probe,
  optional `.farf` logs, missing default search directories, effective HTP
  domains, listener shutdown), update Mesa/OpenCL to 26.2.4 with a verified
  Adreno Rusticl compute test, and archive the obsolete fusion dossier under
  `archive/working-papers/`.
- Wait for the Mac MLX worker to finish loading before reporting it ready.
- Bound Pi speech uploads and explain rejected or incomplete WAV input.
- Verify remote services before stamping a deployed checkout. Reopen the
  newly installed Mac bundle explicitly after an upgrade.
- Add the T14s on-demand multi-session Hexagon NPU lane for Qwen3-8B
  (`:8098`), sharing one `cdsprpcd` with LFM3; document the `--no-host`
  IOVA requirement and measured 4B/8B limits.

# 0.0.3 - 2026-12-16

- **Compare two receipts across a pause.** Submit through the Mac app,
  terminal menu or CLI. Fluxibri keeps the first checked receipt and resumes
  on the missing one under the same task ID when solar surplus returns. The
  code calculates the total and earliest due date and sends conflicts to review.
- **Open the terminal camera through Fluxibri.** Photo Booth asks for local
  confirmation and macOS permission before sending a live preview back to
  the terminal. The native app, Photo Booth and terminal menu fit more of
  the conversation, sources and task status in smaller windows.
- **Replay power signals or simulate the full energy balance.** Compare
  policy decisions against a trace or include inference draw in the
  battery and grid balance. The swarm panel compares complete requests
  across worker and join strategies. Physical energy measurement and
  routing qualification remain follow-up work.
- **Recall household facts and episodes from shared memory.** Retrieval uses
  fact validity dates and stable source references across Ask, Voice and
  the scheduler.
- **Hear the voice that fits the power budget.** Optional automatic
  speech levels use sanoTTS at lower surplus and Phonon when Powergate
  can reserve the higher tier. The Mac app and terminal show which
  speech worker spoke.
- **Open a local 3D map for a place.** Use cited public addresses or enter
  nearby places with `/map`. Tachyon looks them up locally, and the native
  Mac app can rotate and zoom the installed OpenStreetMap excerpt.
- **Open sources, photos and videos from an answer.** Researched replies
  carry numbered source cards from pages Fluxibri read. The Mac app can
  preview a publisher photo, and the terminal provides the same links.
  Saved conversations retain the references.
- **Use the new native Mac workspace.** The Rust/AppKit app keeps Ask,
  Voice, saved conversations, and background tasks in one menu-bar client.
  Opening the chat or Photo Booth focuses its text field. Development
  builds use a separate bundle identity from the installed app.
- **Take a photo and queue a local render.** Photo Booth previews a camera
  capture or file, isolates a subject, and exports PNG. The optional image
  worker reports why a render is waiting and lets the user cancel before
  dispatch. The queue lives in the session service.
- **Queue and export a 3D design.** The optional Dust worker generates
  Sand3D source from a description and an optional image reference. A
  stable task ID connects the preview, GLB export, retry, and explicit
  sharing. A failed export can reuse the confirmed source.
- **Run independent media jobs on separate hosts.** Powergate uses
  physical host groups to account for local and tunneled workers. Mac
  image generation can overlap with remote Dust inference when their
  respective slots and combined power budget allow it.
- **Serve local German speech with sanoTTS.** The Pi 5 serves `de-nano`
  through the shared Voice endpoint. New sessions in the Mac app and
  terminal use the configured worker. A managed test with injected audio
  verified the whole chain. Phonon and tiny-voca-de serve saved sessions
  and remain available for rollback. The optional German Phonon checkpoint
  carries a noncommercial license. [Speech worker details](docs/models.md#pi-5-shared-voice-cpu-2026-12-10)
- **Read status and explicitly shared 3D files over MCP.** The optional
  standalone Rust client shares the native app's Unix socket transport.
  It exposes compact status and approved artifacts through read-only
  tools.
- **Carry confirmed context across model steps.** The session service
  retains completed conversation turns. The harness selects a bounded
  view as context for the next local worker.
- **Choose the microphone and send a Voice turn by hand.** The Mac app
  offers a session input picker and a manual recording control. The shared
  audio client retains quiet speech across short pauses and raises low
  capture levels before recognition.
- **Hear a microphone on either USB input.** Voice selects an active
  input channel for each turn. The compact Mac panel shows the selected
  device, a meter that remains visible at zero, and missing input status.
- **Describe an attached photo.** Ask sends image descriptions through
  the local vision channel and keeps printed-text requests on OCR. The
  Mac app shares an approved attachment with the session service through
  a private temporary copy.
- **See what Voice is doing.** The native app shows microphone activity
  and processing stages. Ask keeps questions, answers, voice turns and
  image previews together.
- **Ask a follow-up about a document.** The terminal menu and Mac app keep
  the last confirmed document reference in Ask. The harness rereads it
  within the current grant and keeps the follow-up tool-free.
- **Keep household requests local.** A search in the user's memories stays
  on the local memory tool. Routine queue entries use Pi without shell or
  filesystem tools.
- **Recover a malformed dossier draft.** The writer accepts a single
  JSON code block around an outline, gives an invalid draft one fresh
  attempt and keeps confirmed sections.
- **Harden Powergate transport.** The bypass credential stays local to the
  gate. Requests have a bounded body and voice grant logs use a fingerprint.
- **Reuse the power trend calculation.** Each query still projects the
  window for its own time and threshold. Budget admission uses unrounded
  energy accounting.
- **Return HTTP retry guidance during connection bursts.** Powergate gives
  the operating system a configurable listener backlog of 32 by default.
  Worker admission still uses the configured slot and energy budgets.
- **Check what voice and vision return.** The voice probe can check the
  transcript and reply independently. The placement benchmark can grade
  the answer to an image request separately from its HTTP outcome.
- **Find the same household memory from any working directory.** Ask, voice
  and the scheduler use the checkout's shared store by default. The macOS
  agents also share the configured override. For automatic context, prefer
  relevant facts and skip entries that exceed the remaining budget.
- **Use the configured gate in Doctor.** `fluxibri doctor`, `make doctor`
  and the terminal menu share the same endpoint resolution. The CLI accepts
  Doctor's ACP, timeout and memory options.
- **Replay household journeys locally.** Session tests cover a weather
  clarification, a lost voice grant, a queued task after sunrise and an
  exporter outage. Model comparisons use structured Ask receipts.

# 0.0.2 - 2026-12-14

- **Run the solar task queue as a Mac service.** `fluxibri scheduler start`
  enables the existing scheduler. Task lists and diagnostics show its status.
  `fluxibri scheduler stop` pauses background processing while keeping the
  queue.

- **Finish a clarification and open confirmed notes in the app.** Reply to
  the weather location prompt in the same view. A confirmed note is
  available from the Ask result and in its saved conversation.

- **Use Fluxibri from the Mac menu bar or terminal.** Start and stop voice,
  ask questions, reopen saved conversations and notes, or browse background
  tasks. Copy results directly using the native clipboard on the Mac.

- **Resume long dossiers.** Fluxibri keeps the confirmed sources, outline,
  and completed sections. Clients show interrupted voice turns and can pick
  up saved work after a restart.

- **Detect an unavailable worker inventory.** `fluxibri fleet` reports a
  failed or invalid channel lookup and returns a failing status.

- **Try Fluxibri at home.** The README and household guide walk through a
  first conversation, finding a saved note and understanding an energy refusal.
  The documentation site links directly to the demonstration, setup and help.

- **Choose workers using completed tasks.** The placement report can compare
  validated task latency and show why each alternative fits or fails.
  Worker memory budgets can be set per node. The reference manifest uses
  measured status calls and places the search service without a model speed
  score. See [measurements and reproduction commands](docs/models.md).

- **Apply qualified settings to individual tool calls.** The gate accepts
  channel-specific defaults for a named, forced tool. The example T14s
  channels use this for time and power lookups. The shared tool catalog
  supplies tool names and characteristics to text and voice clients.

- **Base web answers on pages Fluxibri read.** Search uses previews to find
  a candidate page. The answer model receives the retrieved page and its
  address. A search that finds only previews reports a source read failure.

- **Retry an empty local speech transcript.** When the local recognizer
  returns no words for submitted audio, Fluxibri Voice can try those same
  frames on the configured Pi recognizer.

- **Review and export memory facts.** Propose fact changes from a saved
  conversation, note, or scheduled reflection. The terminal shows the source
  excerpt and the fact a proposal would replace. Approve each change separately.
  Export active facts as a private OKF 0.3 Markdown bundle.

- **Updated documentation and archived dependencies.** Pages uses updated
  GitHub Actions. The archived Haru web client's Vite and esbuild updates
  resolved its nine tracked Dependabot alerts on December 11, 2026.

- **Automatic native model pools.** Powergate resolves each text step using
  the task's floor, the energy verdict and the free backend slots. Qualified
  forced status tools can overflow from CUDA to Hexagon. Jetson's CUDA
  backend uses two independent 16,384-token slots.

- **Retired the experimental Omarchy VM integration.** The dedicated
  launcher, lease, share helper, and widget have been removed. An
  independently managed OpenAI-compatible server can join as a
  configured Powergate channel.

- **The project license is MIT.** The gate, harness and voice runtime are
  permissively licensed so the household and the community can fork and
  extend them; third-party components (archived Haru code, model packs,
  SearXNG) keep their own licenses.

# 0.0.1 - 2026-12-10

- **First public version.** The household agent, the solar power gate, the
  voice chain, the harness and the documentation site are one tree. Fluxibri
  decides with the sun, not with a cloud: every request is routed or refused
  by Powergate, and a refusal states why and when to look again.

- **Placement is a solved assignment.** `fluxibri/placement.py` and
  `make placement MANIFEST=...` turn a node/function manifest into an exact
  plan: hard RAM, accelerator and storage constraints; measured speed for
  interactive work and tokens per watt for background work; fewer nodes on
  ties. The plan prints its reasons and changes nothing - units and the gate
  table stay a human step.

- **One skill library, two harnesses.** `.agents/skills/` holds
  `household-research`, `dossier-note` and `llm-wiki` in the Agent Skills
  format. OpenCode discovers them directly; the household chain selects at
  most two bodies per turn from the task profile (`fluxibri/skills.py`) and
  keeps Pi's own skill loading off, so a skill can never add a tool or leave
  the sandbox. The LLM Wiki pattern maps onto the existing note tools instead
  of a new subsystem.

- **Ask and voice share the grounding rule.** The ask prompt now names
  `web_search`/`web_fetch` instead of telling the model to rely only on the
  request, and the ask toolbox attaches the same post-search answer rule as
  voice. One grounding function, both front doors; the personas stay
  separate because text and spoken answers are different media.

- **Voice labels itself, once per conversation.** After a voice session the
  menu asks one optional question (`g` = gut, `s` = schlecht, Enter =
  überspringen) and stores the label for the last turn. Nothing is asked per
  answer.

- **`stats` shows the routing evidence.** It joins `task.requirement`,
  `brain.pi_done` (`served_model`, `request_id`) and the feedback labels per
  turn: turns, model switches, limited turns, served models and good/bad per
  feature bucket. The parsing lives once in `fluxibri/routing_evidence.py`
  and feeds both `stats` and the calibration report.

- **Scrollback turns are separated.** A dim `···` marks the boundary between
  committed rounds, so a long session stays readable.

- **The router can learn, but only with evidence.** `make routing-report`
  joins `task.requirement`/`served_model` with the `fluxibri feedback` labels
  and writes a calibration table. A bucket overrides the deterministic prior
  only with at least 20 labelled turns and a Wilson upper bound at or below
  `alpha` (default 0.1); no table, no change. Deleting the table returns to
  the prior.

- **Leaving voice mode is a key, not a guess.** Beside Ctrl+C, the client now
  ends on `q`, a lone `Esc` or Ctrl+D (raw mode keeps ISIG, so Ctrl+C still
  works), and restores the terminal on every exit path. The greeting names
  them.

- **The full turn stays in the scrollback.** The live block was only a
  four-line preview; when the next turn starts or the session ends, the
  complete question and answer are written once into the scrollback and the
  block resets. A long dossier is readable afterwards instead of scrolling
  away.

- **`fluxibri feedback gut|schlecht`.** One explicit label for the last turn,
  keyed by its turn id and appended to `~/.fluxibri/state/feedback.jsonl` -
  no question or answer content is copied. This is the calibration signal the
  model router was missing.

- **Ctrl+C is the way back, not a crash.** The terminal menu treats an
  interrupted voice, text or doctor command as a normal end and returns to the
  menu; the resume picker survives Ctrl+D; `talk.sh` no longer calls status 130
  a client failure. The help and the voice start name the key, so leaving voice
  mode is discoverable instead of guessed.

- **A heavy voice turn gets a second tool round.** The tool budget is now a
  per-turn marker as well as a process setting: a dossier turn may search and
  then write its note, while small talk keeps one round. The turn prompt also
  logs `answer.claim_without_tool` when the model says it wrote a dossier but
  no `note_write` ran - the 2026-12-10 field turn did exactly that.

- **The terminal block can no longer wrap unseen.** Wrapping now reserves the
  longest prefix (first line or continuation), so the redraw's line count is
  the terminal's. The first reply line no longer comes back as a fragment.

- **Ctrl+C exits cleanly.** The managed voice launcher reaps the audio client
  on an interrupt and returns 130 instead of leaking a traceback.

- **The gate's answer comes back with its name.** The Pi extension records
  `X-Power-Model` and `X-Fluxibri-Request` beside status and `Retry-After`;
  the adapter returns `served_model` and `request_id` with the answer, and the
  voice log keeps them in `brain.pi_done`. A turn can now be joined exactly
  with the gate log instead of by timestamp.

- **A task declares its model floor.** `fluxibri/task_profile.py` classifies a
  request deterministically - dossier/analysis work, code, long
  multi-question prompts, a long output wish - into the smallest acceptable
  tier, with named features. Ask and voice use it; an explicit `--model` is an
  operator override.

- **The gate refuses a floor it cannot pay.** `X-Required-Tier: small|large`
  is a requirement, not a reservation: Powergate serves at least that tier or
  answers `503` with the verdict and `Retry-After`. Pi carries the declaration
  as a hidden per-turn marker that its extension turns into the header.

- **Voice switches brains per heavy turn.** When the gate grants the large
  tier, the runtime switches the Pi session to the gate's own model for that
  turn and back in a `finally`; when it does not, the answer stays on the
  small model and says explicitly that it is a short answer.

- **The fresh web hit is read before the encyclopedia.** When the search door
  returns hits that do not fully cover the query, `web_search` keeps them but
  used to put the Wikipedia background first - so `search_with_source` fetched
  Wikipedia while the current articles sat unread below it. The kept web hits
  now come first and the background follows as the labelled floor. Ranking
  adjectives ("wichtigste", "neueste") no longer dilute anchor coverage; on
  the fusion dossier query they flipped one identical result set between 0.40
  and 0.60.

- **One port, one agent.** `make setup` no longer loads the legacy
  `bonsai-serve` LaunchAgent next to the unified MLX server on `:8090`; it
  removes the stale agent instead of waiting for a `/healthz` that the unified
  server does not serve.

- **A note write is atomic.** `note_write` writes a validated temporary file,
  fsyncs it and `os.replace`s it into place: a crash or full disk leaves the
  old note intact instead of truncating it, and an existing note keeps its
  mode. The pattern comes from the hot-reload discipline in `llm.asm`.

- **`stats` estimates energy per channel.** With `--url <gate>` it combines
  the logged serving time with the gate's own `draw_w` table and prints Wh per
  channel (labelled as an estimate). Without a reachable gate nothing is
  invented.

- **A forced tool is released after its first success.** On a forced voice
  turn the tool list now opens for exactly one follow-up round once the
  demanded tool succeeded, so "search, then note" works in one turn instead of
  spending the round on the search alone. A failed forced tool keeps the
  demand; the legacy chat runner does the same and closes the menu after the
  released round.

- **Tool rounds are a budget.** `FLUXIBRI_PI_TOOL_ROUNDS` (default `1`) caps
  the rounds; `harness/ask.py` sets `3` for text work while managed voice
  keeps the single-round latency budget. The Pi extension removes the tool
  list only when the budget is spent, not after the first round.

- **Voice shows its stage.** The voice socket gains `STATUS` (`0x18`): the
  server sends `thinking`, `tool` (with the name), `speaking` and `done`, and
  the Swift client words them in German instead of leaving a microphone meter
  as the only sign of life.

- **Search is a door, not a scrape.** `web_search` asks a self-hosted
  SearXNG when `runtime.searxng_url` (or `FLUXIBRI_SEARXNG_URL`) names one;
  the Bing-RSS path stays as a fallback and Wikipedia as the labelled floor.
  Fetched pages are extracted with Trafilatura (stdlib fallback) and reduced
  to query-relevant passages with BM25. `web_fetch` refuses hosts that
  resolve to non-public addresses and re-checks every redirect.

- **A pure retrieval core.** `fluxibri/search_core.py` holds normalization,
  folding, hit identity and de-duplication, BM25 and passage selection as
  total, deterministic functions; `fluxibri/tools.py` keeps the effects
  (network, config, clock, provider choice).

- **Grounding follows the query, not the small talk.** A year is only added
  or corrected when the query itself is temporal; "aktuell" in the request no
  longer dates "modernstes fusionskraftwerk europa" to 2026.

- **The search door has a deployment.** `deploy/hosts/t14s/searxng/` carries
  the Docker compose file, settings and env example for `:8092`, and the T14s
  README says how to point the household at it.

- **The menu resumes what you pick.** `[r]` now lists the saved conversations
  when there is more than one (Enter takes the newest, `q` cancels), titles
  them with rounds and date, and falls back to the last completed turn when an
  aborted one left the live fields empty. A text question shows the elapsed
  seconds while it runs instead of a static line.

- **Context budget documented.** `docs/models.md` now carries the exact KV
  arithmetic per model (82 KiB/token on Qwen4, 192 KiB on LFM3, 37 KiB bound
  on the Jetson, the Mac's sliding/global split), the current windows and the
  step order for raising them - cheapest headroom and biggest agent value
  first, the Jetson last because RAM is its ceiling.

- **The gate says why.** Every gated request logs one `gate.request` line
  (capability, job class, requested vs served model, channel, tier, verdict,
  reason, surplus, token cap, message/tool/image counts), a `gate.forward`
  line with status and duration, and `gate.session` lines for voice grants.
  Lines share an id that is also returned as `X-Fluxibri-Request`; prompt
  content is never logged. The routing table is printed once at startup.

- **One pure route selector.** `powergate/routing.py` owns the selection
  (capability from content, tier from surplus, named model within the
  granted watts, channel from the table) and `Handler.proxy` applies it. Its
  11 tests run in a millisecond instead of starting a server.

- **Per-channel circuit breaker and energy ledger.** Repeated upstream
  failures open a channel for a cooldown: the request is refused fast with
  503, the channel's name and `Retry-After`, never rerouted. `/channels`
  reports served Wh (P x t) and the `wanted` count;
  `scripts/channel_lease.py` starts a whitelisted on-demand unit only on
  unserved demand and an allowing `/power`, and stops it after idle.

- **Conversations and leases are separate objects.** `Conversation` holds
  id, profile, turns and metadata; `Session` holds the lease. A resume keeps
  the conversation id and issues a new lease id, and at most one lease
  exists per conversation. Records store both halves and still read the old
  flat format; the menu's resume line falls back to the last completed turn
  when an aborted turn left the live fields empty.

- **Statistics without new telemetry.** `make stats` aggregates the gate
  log, the voice JSONL and the session records locally - requests by
  channel/model, refusals, latency percentiles, turns, tools, failures,
  conversations - with a time window and a JSON form. No prompt content
  leaves the machine, because nothing leaves the machine.

- **A bounded load probe.** `scripts/loadtest.py` reports p50/p95/max,
  throughput and status kinds at a fixed concurrency. The fleet pass found
  the session control socket's listen backlog (5 → 64).

- **Search fails closed.** A web result covering less than half the query's
  content words is not fetched; the tool says `keine passenden treffer` and
  the prompts tell the model to say so instead of inventing.

- **Voice turns stay half-duplex.** Weather questions now force the web
  search tool (the model used to promise a search and never call it), and the
  Swift client keeps the model's floor while its audio queue is not empty -
  a pause between TTS sentences no longer reopens the microphone and splits
  the answer. `make voice-client` rebuilds the client.

- **Sessions survive a restart; leases do not.** `fluxibri-sessiond` writes
  session records and completed turns under `~/.fluxibri/state/sessions/`
  (0700/0600) and reloads them at start. An interrupted session returns as
  failed with `session_owner_restarted` and power `unknown`; resuming always
  asks Powergate again. Pi's own session file carries the model-side context,
  so `fluxibri voice --resume [ID]` (or `--list-sessions`) continues a
  conversation instead of losing it. The reasoning is in `docs/decisions.md`.

- **Measurement tools for the next round.** `scripts/memory_report.py`
  (`make memory-report PID=…`) reports available memory, RSS, pinned memory,
  cgroup charge and page cache separately, saying `n/a` where a platform does
  not expose one. `scripts/quality_gate.py` (`make kv-gate …`) records and
  checks exactness hashes over a server-counted ≥2K-token panel, so a KV
  quantization must be output-equivalent, not just faster, before it counts.

- **The vision names the product: a persistent local agent on heterogeneous
  hardware.** The solar gate is unchanged; the document now says what
  persistence means (conversation and context survive, power is always
  re-acquired) and why several machines are a household, not a cluster.

- **Remote installs remember their SSH targets.** `~/.fluxibri/hosts.json`
  (operator data, never committed) maps a device name to `user@host`, so
  `make install-t14s` works without `HOST=`; an explicit `HOST=` still wins.

- **Native model roles per node.** The fleet runs Gemma 4 12B
  unified MLX on the workstation (`:8090`, text + vision), Gemma 4 E2B QAT on
  the Jetson (`:8080`, voice brain and small text), LFM3-1.7B on the T14s
  Hexagon NPU (`:8087`), with Qwen4-35B-A3B on the same host as an on-demand
  CPU lane (`:8089`), and the Pi 5 as a dedicated Sensorik & I/O node. The
  separate Bonsai text server, standalone MLX vision server and Pi CPU text
  slots are retired. Measurements are in `docs/models.md`; the reasoning is
  in `docs/decisions.md`.

- **The Pi's voice moves to tiny-voca-de 0.1.2 with the current 0.1.1 speech
  model.** The existing worker was still on the original v0.1.0 ONNX graph;
  its synthesized audio had no detectable AI-generated mark. The new pinned
  pair uses the v0.1.1 graph, where the mark is part of the model, and the
  v0.1.2 code release. `scripts/install_pi_tts.sh` verifies the published
  SHA-256 digests, installs the ONNX/frontend runtime and post-filter
  artifacts, keeps one rollback model and restarts `pi-tts`; `/health` now
  reports the code and model versions.

- **Vocos big is now the voice's active post-filter.** The release's
  resynthesis stage reduces the metallic 2–5 kHz edge that small speakers
  bring forward. On the Pi 5 its filter stage measures about **24× realtime**
  (small: **96×**, plain ONNX path: **22×** in the earlier test), and both generated
  voices passed an ASR round trip and the upstream watermark check after
  filtering. The worker applies it once to the joined utterance and scales
  rare peaks instead of clipping them. `TINY_VOCA_VOCOS=small` and `off`
  remain explicit service-level alternatives; the active choice is visible
  in `/health`.

- **Conversational web queries are normalized before search.** Query
  extraction removes conversational preambles, empty question syntax and
  duplicated clauses while preserving the subject. The web tool can fetch the
  first result for follow-up details; a bot wall or fetch failure leaves the
  ordinary search results intact. Search, fetch and answer events share a
  turn identifier for diagnosis.

- **Voice failures identify their stage.** Structured events correlate
  sessions and turns; ASR, brain, TTS, power and protocol errors return a
  stable code, a safe German message and a next step. The native client shows
  these errors and `talk.sh` preserves its exit status. The probe follows the
  current ASSETS → START → HELLO handshake and reports structured failures.
  Search-year handling respects an explicit user year and corrects stale model
  years. `make verify` rebuilds the Swift client, and client argument errors
  have stable codes.

- **Voice queries and shutdown are more robust.** Query extraction removes
  greetings and polite wrappers while retaining the topic. Search and answer
  timings are reported separately. `Ctrl+C` exits cleanly, and session cleanup
  runs on every exit path, including disconnects, broken pipes and refused
  starts.

- **Haru leaves the productive voice path; the chain is now `voice/`.** The
  active runtime moved from `haru_mlx.legacy_voice` to `voice.fluxibri_voice`,
  with its ASR worker, gate client and Swift audio client beside it. Haru-4B
  and the upstream PyTorch, MLX and vLLM implementations moved to `archive/`;
  the old `talk.sh --native` fallback, editable Haru install and PyPI release
  workflow are gone. `fluxibri voice` has one mode: ASR → power-gated brain →
  TTS. Historical entries below name the old paths because they describe the
  migration, not the current runtime. The first optimization pass adds a 60 s
  cooldown after local-ASR failure, separate local/Pi ASR timing, and an
  equivalent fast path for 24 kHz → 48 kHz TTS conversion (5 s sample: 134.6 ms
  → 35.1 ms on this Mac, 5-run mean).

- **Development energy is one command, not a hidden production default.**
  `make dev-on` temporarily uses `POWERGATE_MODE=off`, grants 120 minutes per
  voice session and removes the background Wh cap; `make dev-off` restores
  the previous mode and policy from a private marker. Other env edits made
  meanwhile survive. `fluxibri talk` during development no longer stops at
  the night-time 300 W / 10-minute production grant.

- **The demo plant can feed remote gates when configured to do so.** The
  LaunchAgent bind is configurable with `FLUXIBRI_PLANT_BIND`; remote gate
  operators must explicitly configure their own reachable exporter URL.
  Installer restarts unload and re-bootstrap the rendered plist with a retry:
  `kickstart` kept old program arguments, so a changed bind or port could look
  installed but stay stale. Reinstalling twice preserves the household env.

- **Product names follow responsibilities.** The voice capability is now
  **Fluxibri Voice**; **Fluxibri Voice** is its default German persona, and Haru-4B
  remains only the upstream model family. `fluxibri voice` is the direct
  command, while `fluxibri talk` remains a compatibility alias. The target
  target interactive entry point is a voice-first `fluxibri` TUI with mode
  switching (not yet implemented); integration contracts stay independent of
  the TUI, with Omarchy adapted as a host below those contracts. All project documentation is now English and
  the household guide moves from `docs/anleitung.md` to `docs/guide.md`.

- **One checkout for the whole house.** The Haru fork now lives under
  `legacy-voice/` with its complete Git history, so Fluxibri, Fluxibri Voice, the
  native client and the upstream model implementations are cloned, tested and
  installed together. `make setup-voice` creates the voice environment,
  `make verify-voice` checks it, and `fluxibri voice` no longer needs
  `~/Projects/haru-4b`. Package and model names stay upstream; weights,
  recordings and build products stay outside Git.

- **The repository names its parts.** Product and voice were first separated:
  Fluxibri is the system, Fluxibri Voice the German voice assistant, Haru-4B the
  upstream model. The follow-up naming record refines this further: the
  runtime is Fluxibri Voice and Fluxibri Voice is its persona. Core moves active
  code into `harness/`, `workers/` and `bridges/acp/`, host profiles into
  `deploy/hosts/`, Pi harness wiring into `deploy/harness/`, and the pure
  decision half into `powergate/policy.py`.
  The Haru fork's live runtime is `haru_mlx.legacy_voice`; the upstream model
  server and ASR child have explicit names too. A PRD now owns product
  requirements; README and architecture own entry and system shape.

- **Auto tool rounds stay silent.** A model may emit friendly prose beside
  an automatically selected tool call. The voice runtime now holds every
  tool-round text until the round's outcome is known: prose beside a call is
  never spoken, while the fixed network line follows a real web call only.

- **Voice regression fixes.** Tests cover grant cleanup after streamed turns,
  tool-round completion, intent routing, duplicate-transcript suppression and
  release behavior on shutdown. Live observations are recorded separately from
  the public test claims.

- **The gate passes SSE through** (`"stream": true` on chat requests):
  line-wise forwarding of a granted stream, tier headers intact, refusals
  still JSON-503 before any byte, upstream closed when the listener leaves.
  Two timing-bound tests; decision record "Streaming is a pass-through,
  the verdict stays the gate's". The voice chain answers with the first
  audible sentence after **2.0–3.3 s** now — it speaks while thinking.

- **Voice tools are explicit and bounded.** The voice runtime provides
  power status, shared memory, sandboxed notes, web search and page fetch.
  Intent routing selects the appropriate tool; session history is bounded,
  shutdown releases the grant, and grants renew at turn boundaries. The TTS
  worker serializes inference and filters unsupported input characters.

- **Naming follows the machine** (decision record in docs/decisions.md):
  the gate's voice key is `VOICE_ALIAS` (`MODEL_VOICE` keeps working and
  warns — running household files are never broken from underneath);
  the alias is `voice:chain`, the voice channel's base is the chain's
  mouth (`:8085`), and the workstation-side names drop the retired model:
  `voice.sock`, `CHAIN_*` env (legacy `HARU_*` accepted), `talk.sh` runs
  the chain by default, `--native` selects the fallback. docs/models.md
  now lists the three workers with their Pi measurements; haru-4b
  appears there as the retired tier it is.

- **ASR joins the split voice chain.** The Pi worker uses Vosk with a
  standard-library HTTP interface; dated model comparisons and gated-chain
  timings are kept in `docs/models.md` with their test context.

- **Voice is a split worker chain.** Haru-4B end-to-end speech leaves the
  productive path: ASR → brain over Powergate → TTS. The Pi TTS worker uses
  tiny-voca-de; text workers disable reasoning-only output where required so
  short replies remain visible to clients.

- **Model routing and optional batch capacity.** Channel-qualified model
  aliases route to the requested worker, and the optional Pi batch worker can
  be loaded and unloaded explicitly. The workstation demo plant bind is
  configurable for remote-gate development; production Powergate remains
  distinct from the simulator.
- **On-demand Omarchy lease.** The optional lease owns the guest tunnel and
  checks host memory/swap before starting. Model aliases and request timeouts
  are explicit in the ask command. Omarchy sharing and authentication
  depend on the target deployment and current upstream support.
- **Shared harness memory.** `memory.default_dir()` provides a single
  configurable location; ask injects context and appends answered episodes.
  Memory can be disabled per call. Context sizes and benchmark results are
  host-specific and documented separately with their measurement context.
- **Omarchy channel sharing and authentication.** The pairing helper can
  retrieve a channel credential over SSH, and per-channel headers support
  authenticated routes without exposing secrets in channel listings. Sharing
  depends on the operator's current network and upstream service configuration.

- **Voice noise rejection and reproducibility.** The native client applies
  layered adaptive-noise, crest-factor and voice-duration checks before
  committing a turn; tuning values are documented centrally. Plant and vision
  service ports are defined once, and local/rotated logs are ignored.
- **Repository and installer consistency.** README and operational guides
  were aligned with the service layout and documented failure modes. Audits
  fixed dry-run writes, updated the Hugging Face CLI invocation and made a
  missing optional vision environment non-fatal to gate installation.

- **Omarchy occupyable on demand (lease behind the gate).**
  `scripts/omarchy_lease.py` turns the gate's `class=background` decision
  into hardware: surplus ⇒ boot guest (guard: ≥ 3 GiB host headroom),
  `use`/`start` their standard verbs until `status --json` says active;
  refusal (twice), stale data or a dead gate ⇒ `stop --unless-used` +
  `poweroff`. Engine spelling probed (`omarchy models` on 4.6 vs the
  4.5-era checkout), so the 4.6 rename needs no change here. Optional
  service `setup.py --install-omarchy-lease` (never touches
  `powergate.env`), QEMU booter `deploy/omarchy/omarchy-vm.sh`, 22 unit
  tests, decision record (2026-12-01). deploy/omarchy/README rewritten:
  lease section, 4.6-rc2 research (rename, packaged engine, aarch64 +
  Snapdragon ISOs, Apple-Silicon-brutal = omarchy-mac on M1/M2 only) and a
  truthful proof state.
- **Usability without technology language.** The doctor now ends with a
  German verdict (`Befund: alles grün / läuft, aber N Hinweise / nicht
  startklar`) — the guide promised "the doctor says at the end what to do",
  and half its readers only want to know whether it runs. Separately:
  `--force-close` on the lease now releases on the first cycle (it never
  reached its second refusal in a one-shot run), and the gate-unreachable
  case still releases immediately instead of waiting.

- **Structure and installability pass.** `make help` lists every target;
  `make up`/`make down` bring a simulated plant and the workstation gate up
  and down in one command; `scripts/install_remote.sh`
  (`make install-jetson`, `make install-pi`) formalizes the ssh install path
  — committed bundle only, existing env files never overwritten, `--dry-run`
  is honest. New: loopback-only Powergate example configuration, task examples and a
  README, doctor reports harness memory (`--memory-dir`), and contribution
  measurements follow the upstream layout.
- **Fresh-install drift was corrected.** Installer interpreter selection is
  explicit, service requirements match documented model tiers, remote listener
  configuration matches the multi-host channel topology, and vision is
  managed as a service. Model binaries and weights remain external artifacts.
- **Usability pass for non-technical users.** `install.sh`: one German-
  language command that sets up model server, demo plant and gate as
  LaunchAgents (`setup.py --install-gate`, idempotent, household env at
  `~/.fluxibri/powergate.env` is created once and never overwritten).
  `scripts/ask.py` / `make ask Q="..."`: the friendly front door — one
  honest German sentence per refusal. Gate API fix found on the way: a
  plain power refusal was labelled `power_budget`; refusals are now
  `type: "power"` and the ledger keeps its own type, so a dark hour is
  distinguishable from a spent day. `docs/guide.md`: the plain-language
  guide, linked from the README's top.
- **Omarchy compatibility notes.** The deployment guide records tested
  interface details and known upstream caveats. Recheck the current release
  and supported update path before relying on those dated observations.
- **License audit**: `docs/licenses.md` — every component, its license,
  and the reasoning (gate AGPL, models Apache/MIT, open interfaces only).
- **README** restructured from the root: three hosts in the intro,
  voice-session section, Omarchy section, env-file gate start.
- **New: channel `params` — request defaults at the channel, caller wins.**
  A thinking model (qwen3 on the Omarchy channel) burns its token cap on
  reasoning before the answer; the channel entry can now carry per-channel
  request defaults that the gate merges in without overriding a client's
  own fields. Found live: the same request took 42 s through the gate while
  the answer never arrived under the old cap.
- **New: harness memory — the agent's half of persistence.**
  `scripts/memory.py` (journal + bi-temporal facts, TF-IDF recall with
  recency decay, all stdlib), wired into `agent_loop` via `--memory-dir`:
  two-tier context injection above each task, one journal row per finished
  run, and `kind: "reflect"` background tasks that fold episodes into facts
  when the sun pays for it. Decision record: `docs/decisions.md`.
- **Omarchy engine compatibility review.** Historical checks found that
  engine recipes and accelerator support depended on the host and upstream
  release. These observations are not a current compatibility guarantee;
  verify the target installation and current upstream support.
## Feasibility windows: Theil-Sen, window_len_s, fits-before-dispatch (from research)

### Added
- `/power` names the feasibility window: `window_len_s` beside
  `next_window_s` — the interval-shifting result that jobs belong *inside*
  windows (arXiv 2312.16964), applied to the agent loop (arXiv 2610.13047):
  a task declaring `est_s` is dispatched only when both the estimate and
  the window are known and the task fits.
- `agent_loop --once` is now a probe: it reports the owed sleep instead of
  sleeping it; a CLI cycle no longer blocks for the length of a night.

### Changed
- The trend estimator moved from least squares to Theil–Sen (median of
  pairwise slopes, strided to stay O(10^4) pairs): one glitched inverter
  reading moves OLS by its leverage; it cannot move a median.
- Evidence over assumption: 8 synthetic cloudy days and a live plant run
  measured the point-slope promise (67 % break under a cloud regime;
  439 s observed error, 1 opening) and killed the tempting quantile-
  pessimism upgrade before it shipped. harness-contract states what the
  two window fields are and what they are not.
- models.md draw table grew tok/s and tok/J columns: the Orin earns a
  token at 1.13 tok/J, the Mac 27B at 0.22 — the ratio is the design.

### Tests
- 7 window-feasibility sampler tests (Theil–Sen vs a cloud outlier, the
  four window cases, unknown-horizon, too-few-samples) and 2 agent-loop
  tests (fits-before-dispatch, --once-is-a-probe). 110 green total.

## Omarchy joins the table: host, not rival
### Phase 0+1 delivered (prepared, hardware-verified)
- `deploy/omarchy/plugin-fluxibri/`: bar-widget source — manifest passes
  `omarchy plugin validate`, lint clean; the gate's decisions now have a
  home in the Omarchy bar (tier dot, surplus, ledger, window countdown).
- The proposed upstream CPU-runtime contribution was exploratory work;
  its recipes, measurements, and review drafts are not maintained here.


### Added
- `deploy/omarchy/README.md`: headless Omarchy 4.5.0 GA install recipe
  (verified ISO, cidata unattended, the two undocumented gotchas:
  kernel `linux-omarchy`, empty `groups` leaves an unsudoable user) and
  the measured bare-metal status per platform.
- A seventh channel: Ollama inside the Omarchy VM — 25–29 tok/s on
  qwen3:4b through the gate, the fastest text route in the house.

### Found (and wrote down instead of fixing)
- `omarchy-local-ai` serves no CPU-class hardware: 17/17 recipes
  unavailable on a GPU-less aarch64 machine, experimental and retired
  included. The integration goes through their manual's recommended
  route (Ollama), not through their engine.

## Persona round: naming cannot buy watts the verdict did not grant

### Fixed
- `keep_named` let a client bypass the energy tier by spelling the
  expensive name (a 40 W 27B ran on a 15 W battery-buffer verdict — found
  by running five personas through the live gate). Naming is now routing
  *within* the granted watts: cheaper-than-granted is kept, dearer is
  rewritten down, unknown draw does not ride on a measured verdict.

## Stabilisation round: one verdict per question, everywhere

### Changed
- `/power` and the proxy now share the same overlays — stale signal,
  budget ledger, unknown draw — through one `budget_block` and one stale
  rule. Before this, `/power` could say yes while the proxy refused on
  staleness; the fix is one condition, not two (found by walking a full
  simulated day against the live three-host stack).
- The proxy's three payload-rewrite blocks collapsed into one; the
  explicit-naming rule into `keep_named`; the `"X-Power-Tier" in headers`
  flag-as-logic is gone.
- `seconds_to_midnight` uses calendar arithmetic, so a DST day of 23 or
  25 hours gets the `Retry-After` it deserves.
- `EnergyMeter` rounds one way (4 decimals) and refuses to refund
  negative charges; documented boundary: the ledger is process state,
  restart resets it — an alarm clock, not a vault.

### Fixed
- Test file had the `unittest.main()` guard mid-file (would run the suite
  at import) — moved to the end.

## Three hosts, one ledger: channels name hosts, energy counts watts-hours

### Added
- `CHANNELS_JSON` entries accept `models` (extra names routed verbatim to
  that channel) and `draw_w` (measured watts while serving). A model the
  table knows keeps its name through the verdict in text and vision
  alike: naming is routing, the verdict is permission.
- `POLICY_JSON.background_energy_budget_wh`: a daily Wh ledger for the
  background class, charged `draw_w × duration` per completed request,
  reset at midnight, hard stop when spent — the arithmetic of
  codecarbon/GreenMetrics-style accounting, implemented in stdlib.
  `/power` shows the ledger, responses carry `X-Power-Wh-Remaining`, and
  `/power` and the proxy now refuse identically when a background route
  has no measured draw.
- Live channels across three hosts: Mac MLX (27B text, VL vision, Haru
  voice), Jetson `bonsai-9b` (17 tok/s, bound `MODEL_SMALL`), Pi 5
  `bonsai-4b` (4.4 tok/s CPU) and `ax-vision` on the Axera AX650 hat
  (1.0 s round trip, 8 ms of it on silicon).

### Docs
- Decision records for naming-is-routing and the Wh budget; a draw table
  marks measured vs estimated numbers; `deploy/pi5/` (units + README).

## Jetson stabilisation round: measured power modes, quieter host

### Changed
- Power-mode sweep on the Orin Nano Super (INA3221 board rail, fixed
  prompt): MAXN_SUPER is best on tok/J (1.13) as well as tok/s — recorded
  in `docs/models.md` instead of guessed.
- Host trimmed for the lab role: Wi-Fi radio off (Ethernet carries the
  box), `haveged` disabled (kernel 5.15 CRNG), `fwupd` masked, swap moved
  from a foreign project folder to a dedicated 8 GB file in `/etc/fstab`,
  `unattended-upgrades` installed (security pockets only).

## The Jetson comes online: measured, with CUDA enforced

### Added
- `deploy/jetson/llama.service` gained a CUDA preflight (`--list-devices`
  loop, 60 s ceiling): the server now refuses to start when the GPU is
  missing instead of decoding silently on CPU at ~5× the joules per token
  (3.1 vs 16.4 tok/s, measured on an Orin Nano Super 8 GB).

### Changed
- KV budget in the unit matches an 8 GB device: `--ctx-size 4096
  --parallel 2` (the default 8192 × 4 reserved ~4 GB of unified memory).
- `docs/models.md` carries its first Jetson Orin numbers, host and pack
  named, replacing the "treat as unknown" placeholder.

## The channels get real: voice verdict on /power, vision shipped, talk.sh pre-flight

### Added

- `/power` answers a `voice` block (`allowed, reason, seconds, busy`) when
  a voice channel exists — the session verdict without occupying the slot.
  `talk.sh` in the haru-4b harness pre-flights it before loading a model.
- `workers/apple-text/vision/start.sh`: mlx-vlm serving
  Qwen2.5-VL-3B-Instruct-4bit on `:8081`; docs/models.md carries measured
  numbers (15.3 s first turn after start, 0.64–0.69 s warm through the
  gate, M2 Pro) where the row used to say "planned".
- `make serve-gate`: the workstation gate in one command
  (`:8091 -> :8090`, env-overridable).

### Fixed

- `make doctor` no longer TCP-probes voice channels: a quiet house is not
  a broken one, and warnings that lie train operators to ignore warnings.

### Verified end-to-end (simulated plant, real services)

  - text: interactive served (tier from live surplus), night refused 503/120
  - background: deferred at ~400 W (Retry-After 900), ran through Pi at 980 W
  - vision: refused in the dark, answered in the window, model rewritten
  - voice: grant, one slot (429), renew, dark revoke (410), orphan expiry,
    and a German conversation transcribed by Qwen3-ASR (0x17 GRANT in the
    haru protocol; fixed per-conversation ASR executor teardown upstream)

## The seam: job classes, a /power trend, and Pi as the reference harness

### Added

- `X-Job-Class: interactive|background` on chat requests (omitted =
  interactive, unknown = 400) and `?class=` on `/power`. Background work
  is paid for only by `batch_threshold_w`; the battery buffer and cheap
  tariff remain interactive allowances. Background refusals carry
  `background_retry_after_s` (default 900 s, policy-validated).
- `/power` now reports `trend` (least-squares surplus slope over retained
  samples) and `next_window_s` — the earliest nameable moment this class
  gets its yes, `null` whenever the answer would be a guess.
- `deploy/pi/models.json.example`: the gate as a Pi provider through
  Pi's documented OpenAI-compatible `models.json` mechanism.
- `scripts/agent_loop.py --runner pi` (default): queued tasks run as
  one-shot `pi --provider fluxibri --model <gate's model> --print`, the
  harness above the seam; `--runner chat` keeps the single-call path.
- `docs/harness-contract.md`: the seam written down — headers, refuses,
  410s, job classes, the three records at the interface, and what the
  gate will never do.

### Changed

- Architecture and decision records updated; `batch_threshold_w` now has
  the purpose its name always claimed.

### Consolidated

- `agent_loop.py` wakes at `next_window_s` when the trend names an
  earlier window than `Retry-After` (60 s floor): sleeping the default
  would miss windows that opened sooner. `Retry-After` remains the floor
  for model requests; the contract row says so.
- ACP bridge documentation now recommends `BONSAI_BASE_URL=…:8091/v1`
  with a workstation gate — the editor path rides through the decision
  like everything else; "the workstation has no gate" is retired.
- Retired the optional assembly micro-tier route; it was not an installed
  production path and its direct relay bypassed Powergate.
- `make doctor` names the bare-model-server case on `/power` 404 (the
  workstation gate lives on 8091); operations and AGENTS verification
  notes updated.

## One gate, N channels: vision routing, voice session grants, and an ambient agent

### Added

- `CHANNELS_JSON`: a channel table (base, capability, timeout) whose energy
  class follows from the capability — text bursts, vision forward passes,
  voice continuous draw. `MODEL_*` aliases accept a `channel:name` prefix;
  without `CHANNELS_JSON` the single `UPSTREAM_BASE` remains the whole table.
- Vision routing: an image-bearing chat body is metered by
  `decide_vision` and sent to the `MODEL_VISION` channel; without one it
  fails closed instead of detouring through the text model.
- Voice session grants: `POST /v1/session`, `/renew`, `/end` and
  `GET /v1/session/<id>`. One slot, a hard end, revoke on stale or dark,
  and no audio ever proxied — the grant names the voice server directly.
- `scripts/plant_sim.py`: one simulated household-day (clear-sky bell,
  OU clouds, a passing front, kettle and dishwasher, a battery that stops
  at its target so surplus spills) served on the exporter contract.
- `scripts/agent_loop.py`: the ambient agent pattern — act when `/power`
  allows, sleep the `Retry-After` otherwise, pending tasks are plain JSON.
- `GET /channels` on the gate; `make doctor` now TCP-probes every channel.

### Changed

- `docs/vision.md`, README, `docs/architecture.md`: "one gate in front of
  one model" becomes "one gate in front of the household's channels"; the
  decision records are in [docs/decisions.md](docs/decisions.md).

## An installer, a configuration check, and a contract test for the exporter

### Added

- `scripts/setup.py` with `make setup|status|start|stop|uninstall`: creates the
  venv, installs the pinned requirements, renders the LaunchAgent from the
  repository, and waits for `/healthz`. `--dry-run` prints every command.
- `deploy/workstation/com.fluxibri.bonsai-serve.plist.template`: the agent was
  previously written by hand into `~/Library/LaunchAgents`.
- `powergate/config.py` and `server.py --check [--env-file PATH]`: every
  configuration problem is reported at once, before a port is bound. The gate
  now refuses to start with gating on and no `ENERGY_ENDPOINT`.
- `scripts/exporter_check.py` and `make check-exporter URL=...`: applies the
  signal contract to a real endpoint, prints the gate's decision, and exits 1
  on a field the gate would skip.
- `docs/install.md`: both hosts, the three third-party integration points, and
  what an install deliberately does not do.
- Both systemd units check their input first: `powergate` runs
  `server.py --check` as `ExecStartPre`, `llama` requires the weight file.
  Both now have a start-limit, and `powergate` stops on SIGTERM with a log line.

### Changed

- `POLICY_JSON` is validated: unknown keys, non-ascending thresholds, token
  caps outside 1–4096 and a `battery_floor` above `battery_buffer` are errors.
- `--check` never prints `BYPASS_TOKEN`, only its length.
- The gate's environment is read once into a `Settings` object, so tests and
  `--check` exercise the same code path as the running server.
- `make test` now includes the configuration tests; `make test-tools` runs the
  exporter contract tests; `make verify-local` runs both.

## A documentation pass that found two defects

### Fixed

- `deploy/jetson/README.md` cloned the repository to `/opt/fluxibri/powergate`
  while `powergate.service` ran `server.py` from that directory — the unit
  would have answered `can't open file 'server.py'`. The checkout is now
  `/opt/fluxibri/src` and `WorkingDirectory` matches it.
- `docs/operations.md` still promised "one optional Compose file for a UI"
  weeks after the UI was removed.
- `docs/power-signals.md` labelled the 900 W tier "batch"; the gate names it
  `large` with the batch token budget.

### Changed

- `scripts/check_links.py` now validates heading anchors, not only files. A
  link to a section that no longer exists fails `make verify-local` instead of
  silently landing at the top of the page.
- `README.md` quickstart: `make plant` blocks, so the old three-command block
  could not be followed. It is now two terminals, and the chat example puts the
  gate in front of the MLX server on a second port.
- `docs/architecture.md` said "two processes" for a chain of three, and named
  only llama.cpp as the model server.

## Direction, checks, and a proxy fix

### Added

- `docs/vision.md` states what the layer is for, what "works" means, the
  stages (gate, workstation, Jetson, exporter, calibration) and the things it
  will never be. `docs/decisions.md` records eight shape decisions with the
  cost of each, so the same debates do not return.
- `scripts/doctor.py` and `make doctor`: probe the running chain from the
  outside — which service answers, the live decision, signal age, model list —
  and with `--acp` a real prompt through the bridge. One line per check, plus
  the command that fixes it.
- `powergate/test_server.py`: seven HTTP tests that start the real gate
  against a stub plant and a stub model — allow, token caps, refusal with
  `Retry-After`, stale signal, bypass token, `/power`, and the upstream path.
  The doubled `/v1` was found by writing them.

### Changed

- `docs/models.md` is the only model page: catalog, measured numbers, install,
  text-pack derivation and serving in one place. `docs/workstation-mlx.md` is
  gone, its content merged instead of copied.
- `README.md` and `AGENTS.md` start from the direction, not the inventory: what
  the thing is for, then the map, then how to check it.

### Removed

- `workers/apple-text/inkling/` (Colab T4, GCP L4, IAP tunnel) and
  `deploy/jetson/docker-compose.yml` (Open WebUI). Both contradicted rules this
  repository already had; details in `docs/decisions.md`.
- The Kubernetes-era history in this file (169 KB, ~3 500 lines). It is one
  paragraph and a pointer to git now.

### Fixed

- `powergate/server.py` runs from the repository root; it relied on being
  started from `powergate/` to import its own sibling.
- `powergate/server.py` joined `UPSTREAM_BASE` and the client path by plain
  concatenation. With the documented base `http://127.0.0.1:8080/v1` and an
  OpenAI client path `/v1/chat/completions` the upstream saw
  `/v1/v1/chat/completions` and answered 404 — a failure that looks like the
  model is missing. The join now drops the duplicate prefix.

## ACP provider end to end

### Added

- `workers/apple-text/bonsai/mlx_server.py`: a stdlib OpenAI-compatible server
  around the MLX packs (`/v1/models`, `/v1/chat/completions`, `/healthz`,
  JSON and SSE streaming, one generation at a time). This is the endpoint the
  ACP bridge points at on the workstation; the power gate keeps port 8090 on
  the Jetson.
- `make serve` runs the server in the foreground; a LaunchAgent
  (`com.fluxibri.bonsai-serve`) keeps it up across reboots and crashes.

### Changed

- The ACP bridge caps each model reply at 512 tokens (`BONSAI_MAX_TOKENS`),
  retries a refused connection three times, and names the command that starts
  the local server when it stays down. A doc page cannot open a socket; the
  message can.
- `docs/harness-acp-bridge.md` and `docs/models.md` document the
  server, the LaunchAgent and the shared-port split between workstation and
  Jetson. Verified end to end: bridge self-test against the real 27B pack
  returns "ok"; 7 × 8 = 56 through the same endpoint.

## Third-party refresh

### Changed

- `mlx-lm` 0.31.3 → 0.32.2 in the MLX environment, reinstalled with `uv` and re-verified against both packs (9B: 1.5 tok/s on a 2-token reply, 27B text pack: 0.6 tok/s incl. 6.4 s load). `mlx`, `mlx-vlm`, `transformers`, `huggingface-hub` and `jinja2` were already current; `huggingface-hub` stays at 1.33.0 because 2.4.0 is a major bump nothing here requires.

### Added

- `workers/apple-text/bonsai/acp_bridge.py`: an Agent Client Protocol agent that exposes the gate as a provider in DeepAI Code, with a four-tool loop (read, write, list, run), permission requests, cancellation, a bounded context, and a readable answer when the gate refuses for lack of surplus. Five protocol tests run against a stub model and a stub client; `make test-acp` covers them. See `docs/harness-acp-bridge.md`.
- `scripts/fake_plant.py` plus `make plant`: serves a synthetic PV/battery snapshot (steady or half-day curve) so the gate can be exercised without hardware.
- `models/README.md` documents the expected pack directories and sizes without tracking weights.
- `.editorconfig` for consistent whitespace across Markdown, YAML and the Makefile.

## Reduction to the inference layer

The repository now contains one service and the documents around it. Everything
that served the fleet, the platform, or the business is in the git history only.

### Removed

- Deleted the cluster surface: `deploy/k3s/` (396 files), `infra/`, the registry and Tekton pipelines, the Grafana/alerting stack, and `docs/` as a published MkDocs site.
- Deleted the platform surface: `services/`, `images/`, `config/`, `examples/`, `integrations/` (MCP servers, Claude plugin, hardware adapters, application packages), `products/`, `customer-projects/`, and the CI/check harness under `scripts/`.
- Deleted the native Pi agent harness (operator script, fixture tests, static contract checks, Gondolin profile) including `integrations/pi/runtime.lock.json`. It was maintained for a T14s that is no longer part of the plan.
- Deleted `_archive/go-control-plane/`; commit `88002f59c` holds the sources and the "what replaced what" table.

### Added

- `powergate/`: a standard-library HTTP gate that turns a balcony-plant snapshot (PV watts, house load, battery) into an allow/deny decision for OpenAI-compatible requests, with a table-tested policy module and a documented JSON contract.
- `deploy/jetson/`: systemd units and an environment template.
- `docs/`: architecture, power signals, models, operations, and the Apple Silicon MLX page moved from the old how-to tree.
- `make verify-local` runs the policy tests, the ACP bridge tests, and the link check.

## Control-plane retirement

### Removed

- Archived the Go control plane (`cmd/`, `pkg/`, `internal/`, `proto/`, `hack/`, `testhelpers/`, `products/energy-scheduler/`, `go.mod`, `go.sum`) into an archive directory (since deleted; commit `88002f59c` holds it). It had not been built since March 2026 and duplicated LiteLLM, K3s, and Open WebUI.
- Removed the Go, TUI, and native Pi build lanes from the `Makefile`, together with the T14s-specific throttling and contract targets. `make verify-local` now renders Compose, runs hygiene, and runs the docs and K8s checks when `mkdocs` and `kustomize` are installed.
- Deleted root session artifacts with no inbound references: `implementation_plan.md`, `SUSTAINABLE_ARCHITECTURE_SUMMARY.md`, `HARDCODED_VALUES_AUDIT_REPORT.json`, `exclude-esprimo.yaml`, `open-webui-config-backup.yaml`, `open-webui-deploy.yaml`, `setup_webui.py`, and the unreferenced `frames/` stills.

## Local LLM on Apple Silicon

### Added

- Added the canonical how-to for running Ternary Bonsai 2.5 27B and Bonsai 2 9B on Apple Silicon via MLX, covering the text-pack derivation and the measured throughput.

## Earlier history

Before the reduction this repository was something else: a K3s fleet, a Go
control plane, an Open WebUI/Cognee ingestion stack, and a Pi agent harness.
All of it is gone from disk on purpose — commit `ac13340ca` is the cut, and
`git log --before=2026-11-25` still holds every entry. Keeping those records
here as well would describe a product this repository no longer is.
