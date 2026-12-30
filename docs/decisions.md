---
title: "Decisions"
description: "Fluxibri architecture decisions for solar-aware model routing, local voice and tools, and durable work across text and voice."
updated: 2026-12-30
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Decisions</div>

# Decisions

Fluxibri architecture decisions for solar-aware model routing, local voice and tools, and durable work across text and voice.

</div>

## 2026-12-30 — M3 Persistent User Memory, Shared Context Capsule, and 40-case evaluation gate

- **Shape.**
  1. **Single-authority SQLite WAL + Hybrid FTS5/RRF memory store (`fluxibri/memory_store.py`):**
     - `fluxibri-sessiond` owns `~/.fluxibri/state/memory.db` (SQLite WAL, `synchronous = FULL`, mode `0600`) using Python stdlib `sqlite3`, `hashlib`, `json`, and `struct` only (zero external DB daemons).
     - Losslessly auto-imports existing `facts.jsonl`, `journal.jsonl`, and `journal-archive.jsonl` on first open without altering legacy files.
     - Combines three retrieval lanes via Reciprocal Rank Fusion (`k = 60`) with a negative-abstention score floor: `facts_fts_word` (`unicode61 remove_diacritics 2 tokenchars '._-:/'` for exact ports, paths, and IDs), `facts_fts_trigram` (`trigram case_sensitive 0` for German compounds and inflections), and optional 256-d int8 local embeddings (`embeddings` table, degrading cleanly to `fts5_only` when no local embedder is staged).
     - Enforces SHA-256 provenance (`fact_id = "f_" + sha256(canonical(...))[:16]`, `source_sha256`, `evidence_span.quote_sha256`), `source_kind` precedence (`user_correction > user_explicit > observed > inferred` — lower authority can never retire higher authority), fail-closed credential rejection (`credential_rejected`), bi-temporal `as_of=YYYY-MM-DD`, soft tombstone `forget` + atomic `undo` (plus irreversible `hard_delete`), and strict scope isolation (`private`, `household`, `project:<id>`).
  2. **Sealed Shared Context Capsule and Carrier/Residual prompt split (`fluxibri/memory_capsule.py`):**
     - Splits prompts into an invariant `Carrier` (`messages[0]`: static persona, sorted tool schemas, and sealed `[FLUXIBRI_CAPSULE v1 rev=...]` with zero wall-clock timestamps, ages, or scores, prompt-injection escaped, verified by `capsule_rev`, `carrier_sha256`, and `facts_merkle_sha256`) and a per-turn `Residual` (trailing user message carrying turn clock, active skills, and query-specific hits excluding `carrier_fact_ids`).
     - Exposed over `~/.fluxibri/session.sock` (`capsule.get`, `memory.facts.{list,add,search,pin}`, `memory.{forget,undo,inspect}`, `memory.dream.{run,rollback}`, plus `memory.changed` notifications) and consumed uniformly by `Fluxibri.app` (`⌘K` Memory Inspector), CLI/TUI, Voice, and ACP (`project:<sha256[:12]>`).
  3. **Three-stage learning ladder:**
     - **Stage 1 (0 W deterministic capture):** `fluxibri/memory_capture.py` detects explicit bilingual remember, correction, and preference directives (`pinned_carrier = 1`) strictly on `role="user"` turns, rejecting questions, hypotheticals, negations, and credentials fail-closed.
     - **Stage 2 (snapshot-backed `memory_dream`):** `harness/memory_dream.py` (`consolidate_store`) creates an atomic SHA-256 SQLite online backup under `~/.fluxibri/state/memory-snapshots/` (`0600`, bounded 10-snapshot ring) before dedup/archival/FTS optimize and auto-rolls back to exact `pre_capsule_rev` on any eval regression.
     - **Stage 3 (optional post-M3 KV-invariant LoRA):** Opt-in `--kv-invariant-targets` in `scripts/unsloth_train.py` and `workers/unsloth-text/unsloth_mlx.py` restricts LoRA target modules to `q_proj,o_proj,gate_proj,up_proj,down_proj` (excluding `k_proj`/`v_proj`) so static Carrier KV caches remain invariant across adapter swaps.
  4. **40-case bilingual evaluation gate (`tests/fixtures/memory_eval_40.json`, `scripts/eval_memory.py`):**
     - Runs offline in `<2 s` (0 W, deterministic) across 20 DE / 20 EN cases in 5 categories: Cat A (`Recall@3 >= 0.90` on compounds, umlauts, and symbols), Cat B–E (`100%` on bi-temporal supersession/undo, Stage-1 capture guardrails, negative abstention/scopes/injection escaping, and multi-client invariance/dream rollback/migration/OKF 0.3).
     - Provides `--bench-prefix-cache` for live 10-turn Legacy vs Carrier/Residual A/B TTFT and `cached_tokens` benchmarks through Powergate `:8091/v1`.
- **Why.** Whole-word JSONL scans missed German compounds and exact file paths, per-turn timestamps in `messages[0]` churned prefix caches every minute, and direct-disk memory access split state across App, CLI, Voice, and ACP.
- **Boundary.** `fluxibri-sessiond` is the single durable memory owner; `rust-gate/` stays untouched; zero new network ports; zero cloud fallback; Lean 4 validity and budget-packing proofs stay in sync (`verification/Memory.lean`, `verification/check_memory.py`). Live hardware prefix-cache TTFT/hit-ratio deltas remain **OPEN** until measured.
- **Verification.** `python3 scripts/eval_memory.py --gate` (40/40 offline), `python3 -m unittest scripts/test_eval_memory.py scripts/test_unsloth_train.py`, `tests/session/test_memory_engine.py`, `verification/check_memory.py`, and `scripts/check_{strings,links,ports}.py`.

## 2026-12-30 — Single-authority Rust Powergate and bare-metal Rust `/energy` exporter

- **Shape.**
  1. **Retire legacy Python Powergate (`powergate/`, ~10.9k LOC) and duplicate Python grid exporter (`scripts/grid_energy_exporter.py`):**
     - `rust-gate/` (`fluxibri-gate`) is now the single Powergate authority and implementation on loopback `:8091`. Every feature, contract test, and CLI validation runs directly against `fluxibri-gate`.
     - `bridges/energy-exporter-rust/` (`fluxibri-energy-exporter`, `make energy-exporter`) is now the single bare-metal `/energy` v2 renewable-grid exporter (strictly outside `rust-gate/` so Powergate stays loopback-only and free of public-web fetching).
  2. **Clean Separation of Concerns between Rust and Python:**
     - `fluxibri/network_profile.py` owns host URL substitution (`~/.fluxibri/network.json`) cleanly inside `fluxibri/`.
     - Thin `fluxibri/gate_config.py` delegates configuration parsing and validation directly to `fluxibri-gate --check --json --env-only`, eliminating duplicated config/policy schemas in Python.
     - Lean 4 formal verification (`verification/check_powergate.py` and `verification/check_fleet_dispatch.py`) verifies directly against the production Rust binary via `fluxibri-gate --eval-policy` and `fluxibri-gate --eval-fleet`.
     - `tests/gate_fixture.py` starts the real Rust `fluxibri-gate` binary for `make doctor-dev` and session/journey suites instead of an alternate Python gate server.
  3. **Explicit rollback posture:**
     - Roll back a Powergate release by checking out the last known-good Git revision or pinned release binary and running `python3 scripts/setup.py --install-gate --core` (plus `--experimental` on a non-8091 loopback port for pre-cutover drills). Fluxibri no longer maintains a duplicate runtime Python gate.
- **Why.** Keeping two full ~10.9k-LOC Powergate implementations and two `/energy` v2 exporters in lockstep doubled every policy, routing, telemetry, and security change without adding runtime reliability after the 2026-12-24 production cutover proved Rust Powergate in daily operation (6.1 MB RSS, 3,768 rps `/power`). Direct `--check`, `--eval-policy`, `--eval-fleet`, and real-binary fixtures verify the exact binary that ships.
- **Boundary.** `rust-gate/` remains strictly loopback-only, fail-closed, built offline with `cargo --locked`, and free of cloud or model-runtime SDKs. `bridges/energy-exporter-rust/` remains standalone and loopback-only by default (`127.0.0.1:9102`). Zero new network ports.
- **Verification.** `make verify-rust`, `make verify-local`, `make doctor-dev` (against real `fluxibri-gate` via `tests/gate_fixture.py`), Lean 4 direct Rust verification (`--eval-policy` / `--eval-fleet`), and `scripts/check_{strings,links,ports}.py`.

## 2026-12-30 — Session ergonomics RPCs (`session.ask.cancel`, delete, EdgeEver) and Powergate `X-Fluxibri-Trace` / token telemetry

- **Shape.**
  1. **New `fluxibri-sessiond` control-socket RPCs (`fluxibri/api.py`, `fluxibri/service.py`, `fluxibri/text_runtime.py`, `fluxibri/store.py`, `fluxibri/tasks.py`):**
     - `session.ask` accepts an optional validated `request_id` (`[A-Za-z0-9_.-]{1,64}`) alongside `session_id`; `session.ask.cancel` idempotently stops matching in-flight Ask subprocess group(s) via `SIGTERM -> 2 s -> SIGKILL`, records pre-cancellations for racing requests, and returns `{"ok": true, "cancelled": bool}` (a cancelled Ask returns `exit_code: 130`, `cancelled: true`, `receipt.error_type: "cancelled"`).
     - `conversations.delete` (alias `session.delete`) idempotently deletes a saved conversation record and directory (`session_id` or `id`), emitting `session.deleted`, and fails closed with `session_active` when a voice or Ask session is running, attached, non-terminal, or referenced by another active session.
     - `tasks.delete` (alias `task.delete`) idempotently removes queued or finished task files (`pending`, `done`, `results`, `.receipts`) under the directory lock, emitting `task.deleted`; it fails closed with `task_active` when the scheduler is executing that task and rejects malformed IDs, path traversal, symlinks, and `m3-*` 3D task IDs (which use `task.cancel`).
     - `workspace.edgeever.status` and `workspace.edgeever.resolve` move EdgeEver health checks and `@fluxibri` comment resolution onto `fluxibri-sessiond`, replacing hardcoded repository-path subprocess lookups in `Fluxibri.app`. `workspace.edgeever.resolve` serializes notebook-wide vs single-note work with single-flight deduplication (`deduplicated: true`) and bounded timeouts (`90 s` default, `180 s` cap), while redacting tokens from errors and logs.
     - `system.capabilities` advertises `ask_cancel`, `conversations_delete`, `tasks_delete`, and `workspace_edgeever`.
  2. **Powergate `X-Fluxibri-Trace` correlation, prompt-free token telemetry, and MLX SSE `stream_options.include_usage` (`powergate/server.py`, `rust-gate/src/proxy.rs`, `rust-gate/src/main.rs`, `workers/apple-text/server.py`, `workers/unsloth-text/worker_contract.py`, `scripts/stats.py`):**
     - Both Powergate implementations validate optional incoming `X-Fluxibri-Trace` headers strictly (`[A-Za-z0-9._-]`, max 64 chars after HTTP OWS trimming). Valid values are echoed on Powergate responses and forwarded upstream; invalid values and channel/upstream spoofing are stripped without echoing.
     - `gate.forward` logs prompt-free `trace_id` (sanitized caller trace ID, falling back to `X-Fluxibri-Request`) plus optional non-negative integer `prompt_tokens` and `completion_tokens` extracted from non-streaming 2xx JSON bodies or bounded (`<= 64 KiB` per line, zero full-body buffering) SSE inspection (`SseInspector`). `scripts/stats.py` aggregates these token counts additively overall and per channel (`upstream.tokens`).
     - `workers/apple-text/server.py` and `workers/unsloth-text/worker_contract.py` validate OpenAI `stream_options.include_usage` (object with boolean flag) and emit a final `choices: []` usage chunk right before `data: [DONE]` when requested.
- **Why.** Desktop ergonomics (stopping a slow Ask turn, deleting stale conversations or tasks, and resolving EdgeEver comments) belong behind `fluxibri-sessiond`'s single-owner socket contract rather than shelling out to guessed repo paths or touching state files from UI code. Correlating multi-step harness turns with `X-Fluxibri-Trace` and logging upstream token counts without retaining prompts gives operators verifiable token accounting across Python and Rust gates.
- **Boundary.** Loopback-only, fail-closed, stdlib-only Python, `--locked` Rust (`Cargo.lock` unchanged), zero new network ports, zero prompt/secret logging, and 100% Python↔Rust Powergate contract parity.
- **Verification.** `tests/session/test_ergonomics_rpc.py`, `powergate/test_proxy.py`, `rust-gate/tests/proxy_parity.rs`, `scripts/test_stats.py`, `workers/apple-text/test_server.py`, `workers/unsloth-text/test_worker_contract.py`, and `scripts/check_{strings,links,ports}.py`.

## 2026-12-29 — Bare-metal Rust `/energy` v2 renewable-grid exporter (`bridges/energy-exporter-rust/`)

- **Shape.**
  1. **Standalone crate strictly outside `rust-gate/` (`bridges/energy-exporter-rust/`, binary `fluxibri-energy-exporter`):**
     - Keeps `rust-gate/` strictly loopback-only and free of public-web fetching while providing a tiny, bare-metal Rust exporter (~1.2 MiB stripped release binary with built-in `rustls` + `ring` + `webpki-roots` TLS, zero async runtime, zero OpenSSL, 37 locked packages reusing exact versions pinned in `rust-gate/Cargo.lock`, building 100% offline via `cargo --locked --offline`).
     - Wired into `Makefile` as `make energy-exporter` and into `make verify-rust` / `make verify-local`.
  2. **Full contract parity with `scripts/grid_energy_exporter.py`:**
     - Pure, zero-I/O, injected-clock parsers (`now_s`, `max_age_s`) for Fraunhofer Energy-Charts (`/ren_share_forecast` and `/signal`), Bundesnetzagentur SMARD (`--smard-renewable-url`/`--smard-url` + `--smard-total-url` clamping net-export at `100%` and rejecting zero/negative totals, plus `--smard-price-url` EUR/MWh → EUR/kWh preserving negative wholesale prices and skipping trailing `null`/future buckets), aWATTar (`/v1/marketdata` active half-open interval check preserving negative spot prices), and local `evcc` (`/api/state` including negative-charge sign convention and legacy `result` wrapper).
     - Fail-closed hybrid merge and TTL cache (`GridEnergyCache`): every configured source must succeed, keep monotonic `ts` (per-source and cache-wide `_last_emitted_ts`, plus future-skew check), and stay fresh within `--max-age-s` (default `900 s`, `--cache-s 300`); any failing, malformed, non-finite, backwards, or stale source returns HTTP `503 {"error":"stale_upstream"}` so `evcc` CO₂ veto fields (`grid_co2_g_kwh`) are never silently dropped. Grid-only renter mode sets explicit `pv_w: 0.0`, `load_w: 120.0`, `battery_soc: 0.0`, `battery_charge_w: 0.0`.
     - Serves `GET`/`HEAD` `/energy` and passive `/healthz` (`404`/`405` on unknown path/method), loopback-only default bind (`127.0.0.1:9102`, requiring `--allow-non-loopback` for external hosts), bounded upstream reads (`<= 2 MiB`), hard per-request socket deadlines (`<= 10 s`), zero redirects, and URL credential/query redaction in errors/logs.
- **Why.** Edge hosts and always-on gateways benefit from a small, zero-interpreter, memory-lean bare-metal exporter binary alongside the readable stdlib Python reference without widening `rust-gate/`'s loopback boundary or dependency surface.
- **Boundary.** Strictly outside `rust-gate/`; zero new network ports beyond the documented optional `:9102` exporter endpoint; loopback-only by default; fail-closed; `--locked` offline Cargo build; `scripts/grid_energy_exporter.py` remains the stdlib reference kept in parity.
- **Verification.** `cargo test --locked --offline --manifest-path bridges/energy-exporter-rust/Cargo.toml` (unit tests, wire HTTP/CLI binary tests, and cross-language `tests/python_parity.rs` against `scripts/grid_energy_exporter.py`), `cargo build --locked --offline --release --manifest-path bridges/energy-exporter-rust/Cargo.toml`, `scripts/check_{strings,links,ports}.py`, and `git diff --check`.

## 2026-12-29 — Three-layer model-agnostic naming taxonomy, `Channel.default` / `Channel.io_host_group`, logical host grouping, and `FLUXIBRI_ACP_*`

- **Shape.**
  1. **Three-layer model-agnostic naming taxonomy:**
     - **Layer 1 (Physical hosts — `install.json.device`, `hosts.json`, `host_group`):** Stable host keys (`mac` local / `"local"` in Powergate, `fluxibri-server`, `jetson`, `t14s`, `pi`, `pi-worker`) serve as the 1:1 join key between Powergate `/channels` and host deployment profiles.
     - **Layer 2 (Channels & service units — `<host>-<role>`, zero model names):** Channels identify hardware host and role (`mac-text`, `mac-vision`, `mac-code`, `mac-image`, `mac-pixelart`, `gpu-text`, `jetson-text`, `t14s-npu`, `t14s-cpu`, `t14s-3d`, `pi-vision`, `pi-voice`, `pi-worker-cpu`) rather than transient model names or bare accelerator tags.
     - **Layer 3 (Logical pool & capability aliases):** Clients continue addressing Powergate through logical routes (`agent`, `fluxibri-small`, `swarm`, `fleet`, `code`, `fast`, `large`, `small`) without embedding host or channel names.
  2. **Backwards-compatible `Channel.default` and `Channel.io_host_group` (`powergate/config.py`, `powergate/server.py`, `rust-gate/src/config.rs`, `rust-gate/src/main.rs`):**
     - Adds optional `"default": bool` on `Channel`, validated strictly as boolean and allowed only on `capability == "text"`, with at most one text channel setting `"default": true` (failing closed otherwise). When set, that text channel is the default route (`default_channel()`, `route_for()`, `swarm_members()`, `/v1/models`) so the default channel can be named `mac-text` without forcing the literal name `"text"`; when omitted, existing resolution (`"text"` or sole text channel) stays unchanged. `GET /channels` emits `"default": bool` identically in Python and Rust.
     - Adds optional `"io_host_group": str` on `Channel`, validated with the same lowercase host-label rule as `host_group`. Voice channels (`pi-voice`) keep `host_group` unset (`physical_group == "local"`) so workstation image↔voice mutual exclusion in `Reservations` remains intact, while explicit `io_host_group: "pi"` binds voice-yield and host grouping cleanly even when `base` uses raw/Tailscale IPs or a loopback tunnel. Setting `io_host_group: "local"` clears the remote I/O group to `""`.
  3. **Logical host grouping & tunnel classification (`fluxibri/gate_http.py`, `bin/fluxibri.py`, `fluxibri/fleet.py`, `fluxibri/system_status.py`, `fluxibri/models_ctl.py`):**
     - Adds shared pure helpers `channel_display_host(ch)` and `channel_is_tunneled(ch)` in `fluxibri/gate_http.py` (preferring `io_host_group` for `voice`, `host_group` otherwise, formatting `"local"`/loopback as `"mac (local)"`, and detecting loopback tunnels to non-local `host_group`s).
     - Wires both into `fluxibri hosts` and `fluxibri fleet` (grouping by logical host with `mac (local)` first and `(tunnel)` annotations, eliminating the misleading `127.0.0.1` bucket), preserves `host_group` and `io_host_group` in `fluxibri/system_status.py`, and fixes `fluxibri/models_ctl.py` so tunneled loopback channels (`host_group not in ("", "local")`) are classified as remote deploy targets matched via `host_group` rather than local Mac workers, while recognizing `"default": true` alongside legacy `"text"`.
  4. **ACP bridge naming cleanup (`bridges/acp/bridge.py`, `docs/harness-acp-bridge.md`):**
     - Adopts `FLUXIBRI_ACP_*` environment variables (`BASE_URL`, `MODEL`, `MAX_STEPS`, `TIMEOUT`, `MAX_TOKENS`, `CONTEXT_CHARS`, `RESET_ON_NEW_SESSION`, `CONNECT_ATTEMPTS`) with silent fallback to legacy `BONSAI_*` when unset, and renames the stderr tag (`[fluxibri-acp]`), `agentInfo.name` (`"fluxibri-acp"`), and session IDs (`fluxibri-N`).
- **Why.** Baking model names into channels (`t14s-lfm3`, `smolswarm`, `dust`) and grouping strictly by URL hostname dumped tunneled remote workers (`:8188`, `:8097`, `:8198`) under `127.0.0.1`, misclassified them as local workers in `models_ctl.py`, and prevented renaming `"text"` → `"mac-text"` or grouping `pi-voice` with `pi-vision` without risking workstation voice↔image exclusion.
- **Boundary.** 100% backwards-compatible with existing `powergate.env` and `BONSAI_*` configs, loopback-only, fail-closed, stdlib-only Python, `--locked` Rust (`Cargo.lock` unchanged), zero new network ports, and full Python↔Rust contract parity.
- **Verification.** `powergate/test_config.py`, `powergate/test_server.py`, `rust-gate/src/config.rs`, `rust-gate/src/main.rs`, `rust-gate/tests/telemetry_parity.rs`, `tests/session/test_{gate_http,shared_core,models_ctl}.py`, `scripts/test_launcher.py`, `bridges/acp/test_bridge.py`, and `scripts/check_{strings,links,ports}.py`.

## 2026-12-29 — Powergate M2 `/energy` v2 renewable grid signals and pre-proxy unsupported POST rejection

- **Shape.**
  1. **`/energy` v2 optional renewable grid signals (`powergate/telemetry.py`, `rust-gate/src/telemetry.rs`, `powergate/policy.py`, `rust-gate/src/policy.rs`, `scripts/exporter_check.py`):**
     - Adds three strictly validated, optional fields to `Signals` while preserving 100% v1 payload backwards compatibility:
       - `grid_renewable_pct` (aliases: `grid_renewable_pct`, `renewable_share_pct`, `green_grid_pct`): finite float in `[0.0, 100.0]`.
       - `grid_co2_g_kwh` (aliases: `grid_co2_g_kwh`, `co2_g_kwh`, `carbon_intensity_g_kwh`): finite float `>= 0.0`.
       - `surplus_price_eur_kwh` (aliases: `surplus_price_eur_kwh`, `spot_price_eur_kwh`): finite float (negative European renewable surplus prices allowed).
     - Any non-finite value, boolean, wrong type, or out-of-range reading invalidates the snapshot immediately (fail-closed). `GET /power["signals"]` echoes present v2 fields and omits absent ones so existing v1 golden shapes stay unchanged.
  2. **Opt-in green-grid admission with CO₂ veto (`powergate/policy.py`, `rust-gate/src/policy.rs`, `verification/Powergate.lean`):**
     - Adds four validated `POLICY_JSON` fields: `allow_green_grid` (`false` default), `green_grid_min_renewable_pct` (`75.0`, `[0, 100]`), `green_grid_max_co2_g_kwh` (`150.0`, `>= 0`), and `green_grid_max_price_eur_kwh` (`0.05`, finite, negative allowed).
     - Evaluated for fresh `interactive` text only, after PV surplus and battery buffer and before `allow_cheap_grid`: requires at least one positive signal (`grid_renewable_pct >= min` or `surplus_price_eur_kwh <= max`) **and** enforces the CO₂ veto (`grid_co2_g_kwh <= max` whenever present), granting `tier="small"`, `max_tokens=small_max_tokens`, `reason="green_grid"`. Stale signals always fail closed (`stale_signal`); vision, voice, burst, and background keep existing surplus rules unchanged.
     - Extends the Lean 4 formal model (`verification/Powergate.lean` and `verification/check_powergate.py`) with `GreenGridPolicy`, `GreenGridSignal`, CO₂ veto theorems, and stale fail-closed invariance.
  3. **Pre-proxy unsupported `POST` rejection (`powergate/server.py`, `rust-gate/src/proxy.rs`, `rust-gate/src/main.rs`):**
     - Rejects unsupported `POST` paths (such as `/v1/messages`, `/v1/messages/count_tokens`, `/v1/responses`, `/v1/completions`) before signal sampling, admission, leasing, or waking any `on_demand` worker with HTTP `404`, JSON `{"error": {"type": "unsupported_endpoint", "code": "unsupported_endpoint", "message": "Unsupported endpoint; Powergate serves /v1/chat/completions, /v1/models, /v1/images/*, and /v1/session*."}}`, and headers `X-Fluxibri-Error-Type: unsupported_endpoint` / `X-Fluxibri-Error-Code: unsupported_endpoint`.
     - Supported routes (`/v1/chat/completions`, `/v1/models`, `/v1/images/*`, `/v1/session*`) remain untouched.
- **Why.** Renters and grid-tied households need clean renewable grid signals with a hard carbon-intensity veto rather than relying solely on price tariffs, and external coding harnesses probing Anthropic `/v1/messages` or OpenAI `/v1/responses` endpoints must never wake cold standby workers only to fail downstream.
- **Boundary.** Loopback-only, stdlib-only Python, `--locked` Rust (`Cargo.lock` unchanged), zero new ports, zero cloud fallback, 100% Python↔Rust contract parity.
- **Verification.** `powergate/test_policy.py`, `powergate/test_config.py`, `powergate/test_server.py`, `scripts/test_exporter_check.py`, `rust-gate` unit/HTTP tests, `rust-gate/tests/{policy,telemetry,proxy}_parity.rs`, and `make verify-local`.

## 2026-12-29 — Core focus boundary (3-Tier model) and M1-M4 milestone sequencing

- **Shape.**
  1. **Formalize the 3-Tier focus boundary across architecture, product, and front-door docs (`README.md`, `docs/index.md`, `docs/vision.md`, `docs/architecture.md`, `docs/prd.md`):**
     - **Tier 1 — Core Layer (Primary Investment):** Powergate (`rust-gate/` + `powergate/`), `/energy` renewable signals, bare-metal standby proxies (`fluxibri-on-demand`), native heterogeneous worker bindings and per-host deploy profiles, core Lean 4 proofs (`Powergate`, `FleetDispatch`), and fleet placement / `Wh/req` accounting.
     - **Tier 2 — Lean Reference Layer (Keep Minimal & Stable):** Public local contracts (OpenAI `:8091/v1`, `/power`, `/channels`, session socket, MCP, ACP), `fluxibri-sessiond`, minimal CLI / Voice / macOS Desktop clients, bounded household tools, and pure idempotent `harness/turn_budget.py`.
     - **Tier 3 — Frozen Optional Integrations & Bring-Your-Own-Harness:** External agent and coding harnesses connect directly over `http://127.0.0.1:8091/v1` (`model="fleet"`). Optional studio and household vertical extras (Media/PixelArt/PxlTshirt, Sand3D, EdgeEver Workspace, Local 3D Maps/Tachyon, DeskDive, and local `harness/swarm.py` / `burst_swarm.py`) are frozen as optional integrations and candidates for external extraction; Powergate's built-in `swarm`/`fleet` routing alias remains Tier 1.
  2. **Sequence the active roadmap into four milestones (`M1`–`M4`) in `docs/prd.md` §7:**
     - **M1 — Hardened Energy-Aware Core & Project Hygiene (Active / Completing):** Rust↔Python Powergate hardening, P0/P1 security and resource-leak cleanup, drain-safe T14s rollouts, lean `.gitattributes` edge exports, pure `turn_budget` + prompt/schema diet, and refreshed native UI.
     - **M2 — Ubiquitous Renewable Grid Signals (`/energy` v2, Next Primary Milestone):** Prioritizes Slice 1 of the 2026-12-27 roadmap (`grid_renewable_pct`, `grid_co2_g_kwh`, `surplus_price_eur_kwh` via a tiny bare-metal Rust exporter + stdlib Python reference for Fraunhofer Energy-Charts, SMARD, aWATTar, and optional local `evcc`, with fail-closed Python↔Rust Powergate parity and real-inverter `Wh/req` calibration).
     - **M3 — Bare-Metal Hardware Qualification & Fleet Efficiency:** Sustained 5-node `Wh/req`, thermal/cold-start/memory qualification, unified model hot-swap and offline quality gates, and selective bare-metal hardening where ROI is measured.
     - **M4 — Deferred Horizon (Post-M2/M3):** Explicitly defers Slices 2–4 of the 2026-12-27 roadmap (hybrid verifiable + `sqlite-vec` associative memory, calibrated `logprobs` confidence escalation via `routing-calibration.json`, and Surplus-Nap LoRA cartridges via `llama-server /lora-adapters` + atomic epoch snapshots) until M2 and M3 are proven.
- **Why.** Generic agent-harness and swarm frameworks are abundant; Fluxibri's durable differentiator is fail-closed, energy-aware local admission (`Powergate`) paired with bare-metal heterogeneous inference bindings behind open local contracts. Freezing Tier-3 extras and sequencing M2 ahead of M4 keeps engineering focused on measurable energy and hardware value without breaking existing contracts or docs.
- **Boundary.** Non-breaking documentation and prioritization boundary: zero existing contracts, ports, or Tier-2/Tier-3 workflows are removed; Powergate remains loopback-only, fail-closed, and cloud-free.
- **Verification.** `make strings links ports`, chronological ADR order verification across all entries in `docs/decisions.md`, and public-repository hygiene checks.

## 2026-12-28 — Powergate passive `/v1/models`, pre-proxy chat validation, and locked unknown-model routing parity

- **Shape.**
  1. **Passive `GET /v1/models` on cold `on_demand` channels (`powergate/server.py`, `rust-gate/src/main.rs`):**
     - Before forwarding `GET /v1/models` to the default `text` channel, Powergate checks `WarmProbe` (read-only `/healthz`, bounded timeout and cache, never waking the backend) whenever `channel.on_demand` is `true`.
     - When the default `on_demand` channel is cold (standby or unreachable `/healthz`), Powergate skips the upstream `/v1/models` request completely (zero cold wakes) and returns `200 OK` from configured inventory (`fluxibri-pool` aliases, `swarm`, and `fluxibri-channel` entries including tier-routed models and optional `family`, `accelerator`, and `size_class` metadata).
     - When the default channel is warm (`backend_running: true`) or direct (`on_demand: false`), Powergate forwards `GET /v1/models` as before and augments `200 OK` JSON responses with the same pool and channel entries (including optional metadata). `workers/on-demand-rust` and `workers/on_demand.py` remain unchanged so direct worker probes and `tests/session/test_on_demand.py` keep their existing contract.
  2. **Pre-proxy `POST /v1/chat/completions` validation (`powergate/server.py`, `rust-gate/src/proxy.rs`, `rust-gate/src/main.rs`):**
     - Both gates run a shared pure body validator (`validate_chat_completions_body`) on `POST /v1/chat/completions` before signal sampling, route selection, slot leasing, or touching any upstream.
     - Empty bodies, invalid UTF-8/JSON (including `NaN`/`Infinity`), non-object JSON roots, missing/non-array/empty `messages`, and non-object entries in `messages` all return `400` (`error.type="bad_request"`, `X-Fluxibri-Request`) with zero upstream calls and zero cold wakes.
  3. **Locked unknown-model routing and `default_channel` / `route_for` parity (`powergate/config.py`, `rust-gate/src/config.rs`, `docs/harness-contract.md`):**
     - Preserves and explicitly documents the OpenAI-client tier-default rewrite contract: in metered chat routing (`mode=on` and `mode=off` without `X-Power-Bypass`), unconfigured/unknown text model names (e.g. `gpt-4` or arbitrary client strings) resolve to the granted tier's configured default model (`MODEL_SMALL`/`MODEL_LARGE`) identically across `mode=on` (under surplus) and `mode=off` (development supply), while dark/stale `mode=on` still refuses `503`. Only explicit `X-Power-Bypass` passes unconfigured names verbatim to the default `text` channel; specialist `image`, `model3d`, and `voice`-on-chat requests continue failing closed (`400`/`503`).
     - Fixes a subtle multi-channel parity bug where Python `Settings.default_channel()` and Rust `GateConfig::route_for()` picked the alphabetically first `text` channel instead of the `"text"` default channel when another `text` channel sorted earlier (e.g. `"alpha"` or `"rocm"`).
- **Why.** Live Phase 2 testing showed `GET :8091/v1/models` waking a cold Mac MLX `text` worker (timing out after 15 s on cold load) and malformed JSON / empty `messages: []` payloads waking a cold GPU worker only to fail `400`/`500` downstream. Enforcing passive `/v1/models` and pre-proxy body validation inside Powergate (the single authority) eliminates wasted cold wakes across all workers while preserving OpenAI-client compatibility and 100% Python↔Rust contract parity.
- **Boundary.** Powergate stays loopback-only, stdlib-only in Python, `--locked` in Rust, and zero new network ports are added.
- **Tests.** `powergate/test_server.py`, `powergate/test_config.py`, `rust-gate/src/proxy.rs`, `rust-gate/src/config.rs`, `rust-gate/src/main.rs` (including live Rust↔Python HTTP parity), and `rust-gate/tests/proxy_parity.rs`.

## 2026-12-27 — Ubiquitous Renewable Surplus Signals & "Surplus Nap" Living Memory / Adaptation Roadmap (Proposed)

- **Status:** `Proposed (clean-room roadmap; sequenced on 2026-12-29 into M2 and M4)` — architectural target only; **not yet implemented**. Slice 1 (*Ubiquitous Grid Surplus Signal Extension*) is active next as **M2**, while Slices 2–4 (*Hybrid Verifiable + `sqlite-vec` Associative Memory*, *Calibrated `logprobs` Escalation*, and *Surplus-Nap LoRA Cartridges & Atomic Epoch Snapshots*) are **deferred to M4 (Post-M2/M3)** — see the 2026-12-29 focus and milestone alignment record above and `docs/prd.md#milestone-plan-m1-m4`.
- **Implemented today (current baseline).**
  - **Energy & tariff gating:** Powergate (`rust-gate/` and `powergate/`) evaluates live PV, load, battery, `burst_min_surplus_w`, and optional `price_eur_kwh` + `allow_cheap_grid` rules with full Python↔Rust parity and fail-closed freshness checks.
  - **Deterministic household memory:** `memory_facts` and `memory_dream` propose source-backed updates requiring explicit approval, preserve replacement history, and export strict OKF bundles.
  - **Verified artifact promotion:** `fluxibri/artifact_promotion.py` (backed by Lean 4 proofs in `verification/ArtifactPromotion.lean`), `scripts/unsloth_dataset.py`, `scripts/unsloth_train.py`, and `scripts/promote_unsloth_artifact.py` already separate dataset export, offline training, and rollback-safe deployment.
- **Proposed clean-room next slices (MIT clean-room design — zero code derived from unlicensed external repositories).**
  1. **Ubiquitous Grid Surplus Signal Extension:** Add optional `grid_renewable_pct`, `grid_co2_g_kwh`, and `surplus_price_eur_kwh` fields to the `/energy` signal contract and Powergate `Policy` (implemented identically in Python and Rust with fail-closed validation and staleness bounds). Verified negative-price or low-CO₂ renewable grid windows will then unlock `batch` consolidation, benchmarks, and adaptation alongside rooftop or balcony solar — making Fluxibri a flexible renewable compute sink for renters and non-solar households too.
  2. **Hybrid Verifiable + Associative Memory:** Pair immutable, hash-linked verbatim memory spans (exact quotes and provenance) with a compact local CPU/NPU associative index so warm semantic recall retrieves relevant household context while staying grounded in inspectable, uncorrupted primary records.
  3. **Calibrated Confidence Escalation & Online Routing Calibration:** Replace remaining static intent regexes with calibrated uncertainty escalation across the composed hardware fleet (quiet edge silicon first, heavier local tiers only when uncertainty warrants it) paired with feedback-driven `routing-calibration.json`, while keeping `ToolAccess` authorization and Powergate admission strictly deterministic and fail-closed.
  4. **Surplus-Nap Consolidation, Hot-Swappable LoRA Cartridges & Atomic Epoch Snapshots:** Keep a frozen base model spine across workers and run memory consolidation plus small household- or task-scoped adapters (`llama-server --lora`, `mlx-lm --adapter-path`) strictly inside verified renewable surplus ("surplus nap") windows. Adapters promote only after passing offline regression checks (`quality_gate.py`) and Lean-4-verified `artifact_promotion.py`, bound together with base pack digests, memory index versions, and routing calibration in atomic SHA-256 rollback snapshots under `~/.fluxibri/epochs/<id>.json`.
- **Why.** Composing everyday affordable hardware with grounded memory, calibrated escalation, and surplus-window adaptation delivers durable personal intelligence without cloud rent or $5,000 monoliths, while ubiquitous green-grid signals extend clean local compute beyond homes with a private roof.
- **Boundary & graduation gate.** Every slice must remain 100% MIT clean-room, preserve Powergate as the sole fail-closed admission authority, add zero cloud fallback or automatic weight downloads, and land only with Python↔Rust parity tests (for gate contract changes), offline regression gates, rollback drills, and host/workload evidence.

## 2026-12-27 — Opt-in local neural turn detection (Smart Turn v3 and ATD-Nano) and INTERRUPT (0x05) barge-in boundary

- **Shape.**
  1. **Local voice socket protocol (`voice/client/Shared/VoiceProtocol.swift`, `Connection.swift`, `voice/fluxibri_voice.py`):**
     - Adds bidirectional opcode `INTERRUPT = 0x05` (UTF-8 JSON or empty
       payload) alongside client opcodes `AUDIO (0x01)`, `START (0x02)`,
       `PREPARE (0x03)`, and `UTTERANCE (0x04)` and server opcodes including
       `HELLO (0x10)`, `FRAME (0x11)`, and `STATUS (0x18)`.
     - Extends `STATUS (0x18)` JSON payloads with
       `{"stage": "turn_commit", "state": "turn_commit"}` (server-side
       end-of-turn commit suppressing duplicate late client `UTTERANCE (0x04)`
       frames) and `{"stage": "done", "state": "done", "interrupted": true}`
       on barge-in cancellation, and exposes the server's effective
       `turn_detector` in `HELLO (0x10)` so clients automatically align on
       `"dsp"` fallback.
     - Splits socket frame reading from turn execution in
       `voice/fluxibri_voice.py` so `AUDIO (0x01)` chunks (exact 5,120-sample /
       10,240-byte 16 kHz mono Int16 LE frames, while `UTTERANCE (0x04)` keeps
       48 kHz float32 LE unchanged) and `INTERRUPT (0x05)` are still received
       during active TTS playback or brain generation. Native Swift
       `voice/client/Shared/Audio.swift` adds thread-safe `Player.clear()` for
       immediate queued-TTS flushing and the `TurnChunker` shared by both the
       CLI client and `Fluxibri.app`.
  2. **Isolated workstation CPU sidecar (`voice/turn_worker_process.py`):**
     - Runs as a separate CPU subprocess (mirroring
       `voice/asr_worker_process.py`) with `QOS_CLASS_UTILITY` on macOS,
       `HF_HUB_OFFLINE=1`, explicit offline SHA-256 weight verification under
       `~/.fluxibri/models/turn/<backend>/` (never auto-downloading weights),
       bounded stdin/stdout IPC (`health`, `reset`, `step`, `check_eot`), a
       strict `<200 ms` per-step deadline, and automatic fail-closed fallback
       to `"dsp"` on missing/corrupt weights, spawn failure, crash, or
       repeated timeouts.
  3. **Two opt-in adapters behind `profile.voice.turn_detector` (`fluxibri/config.py`, `fluxibri/voice_runtime.py`, `fluxibri/voice_client.py`):**
     - `"dsp"` (default): unchanged half-duplex `HALOutput` DSP VAD and 2.0 s
       tail behavior.
     - `"smart_turn_v3"`: pause-triggered multilingual (including German)
       INT8 ONNX end-of-turn check (`pipecat-ai/smart-turn-v3`, BSD-2-Clause,
       ~8–11 MB) over trailing up to 8 s of 16 kHz audio — no continuous
       320 ms inference burn and **no AEC required**; falls back cleanly to the
       client's 2.0 s `UTTERANCE (0x04)` if `turn_commit` does not arrive.
     - `"atd_nano"`: continuous 320 ms (5,120-sample) acoustic turn and
       barge-in classifier (`anandh8x/ATD-Nano`, Apache-2.0, 34.71 MB FP32
       ONNX, 8 classes plus `assistant_playing` state machine with
       `stop_playback` and `commit_turn`). Live playback barge-in is guarded
       behind opt-in `profile.audio.aec: true`, which selects Core Audio
       `kAudioUnitSubType_VoiceProcessingIO` (keeping
       `kAudioUnitSubType_HALOutput` as default for multi-channel USB
       microphones and falling back safely to muted playback / `HALOutput` when
       `aec` is `false` or `VoiceProcessingIO` cannot initialize).
     - Optional `profile.voice.turn_model_dir` overrides the default model
       staging directory; unknown `turn_detector` values are rejected
       fail-closed.
  4. **Safe cancellation boundary (`voice/fluxibri_voice.py`, `harness/pi_adapter.py`):**
     - `INTERRUPT (0x05)` may abort queued/paced TTS playback (`Player.clear()`
       and stopping server frame pacing) or active brain generation
       (`PiRpcSession.abort()`), but **never** aborts mid-write during durable
       tool execution (`note_write`, `work_checkpoint`, or active tool calls).
       An explicit tool-write guard lets the active tool finish and confirm its
       write before honoring cancellation, then emits
       `STATUS {"state": "done", "interrupted": true}` and persists the
       interrupted turn honestly (AGENTS.md Rule 10).
  5. **Idempotent setup and German qualification gate:**
     - `scripts/setup_voice.py --with-turn-detector` idempotently installs
       pinned `onnxruntime` into `voice/.venv` without downloading weights;
       `--verify-turn-models` checks staged local files offline.
     - `scripts/bench_turn_detection.py` establishes the offline German
       qualification gates (`false_stop_side_talk < 10%`,
       `false_stop_backchannel < 15%`, `premature_eot < 5%`, and
       `step_p95_ms < 200 ms`) required before graduating either adapter from
       opt-in experiment to default.
- **Why.** Fixed 2.0 s silence tails add wait after complete German utterances
  and cannot hold the floor across mid-sentence pauses or interrupt long TTS
  replies, yet upstream English *Full-Duplex-Bench v1.5* results for `ATD-Nano`
  show severe household false-stop rates (77% side-talk, 36% background speech,
  32% backchannel), unmeasured `commit_turn`, zero German benchmarks, and a
  hard external AEC requirement. Isolating turn detection in an opt-in
  workstation CPU sidecar with fail-closed `"dsp"` fallback allows evidence-based
  German qualification of `smart_turn_v3` and `atd_nano` without risking
  living-room self-interruption regressions, GPU/MLX contention on 16 GB
  workstations, or Pi 5 CPU starvation.
- **Boundary and explicit non-changes.** Powergate (`rust-gate/` and
  `powergate/` on `:8091`), Pi 5 ASR/TTS (`:8085`, `:8086`, `:8185`, `:8186`),
  and existing `~/.fluxibri/config.json` defaults are **unchanged**; **zero
  new network ports** are added (`scripts/check_ports.py` stays clean). All
  local Apple M2 Pro latency, RSS, CPU %, watt draw, and German household
  accuracy figures remain **OPEN (unmeasured)** until collected with
  `scripts/bench_turn_detection.py`.
- **Tests.** `voice/tests/test_turn_worker.py`, `tests/session/test_config.py`,
  `scripts/test_bench_turn_detection.py`,
  `voice/client/Tests/{protocol,turn_audio,microphone}.swift`, and
  `make verify-voice strings links ports`.

## 2026-12-27 — Wave 2 KISS/DRY/SoC contracts, single-source host profiles, and Minimalist Studio Glossy refinement

- **Shape.**
  1. **Declarative channel metadata & Powergate burst admission (`powergate/`, `rust-gate/`, `harness/burst_swarm.py`):**
     - `Channel` in `CHANNELS_JSON` accepts three optional declarative tags
       validated identically in Python and Rust: `family` (trimmed ASCII
       lowercase `[a-z0-9._-]`), `accelerator` (`gpu|npu|cpu|apple`), and
       `size_class` (`small|medium|large`). Explicit null, empty, untrimmed, or
       unknown values are rejected fail-closed; `GET /channels` emits the keys
       only when configured so unannotated channel contracts stay unchanged.
     - `Policy` (`POLICY_JSON`) adds `burst_min_surplus_w` (default `500.0`,
       finite `>= 0.0`), and `GET /power` emits
       `"burst": {"allowed": bool, "min_surplus_w": float}` identically in both
       gates (`true` when `mode == "off"`, otherwise fail-closed
       `(not stale) and decision.allowed and surplus_w >= burst_min_surplus_w`).
     - `harness/burst_swarm.py` honors `/power["burst"]` as the admission
       authority (falling back to `500.0` only when talking to an older gate
       omitting `"burst"`) and drives draft, cross-family verifier, and
       synthesis candidate selection from declarative `family`, `accelerator`,
       and `size_class` first, keeping only a minimal fallback for unannotated
       legacy channels.
  2. **Single-source T14s worker profiles, canonical runtime IDs & declarative host manifests (`deploy/hosts/`, `scripts/`, `fluxibri/artifact_promotion.py`):**
     - Retires duplicate per-model T14s units
       (`deploy/hosts/t14s/fluxibri-{lfm3,npu-8b,qwen4,dust}.service`) and
       redundant `npu_env_flags` from `deploy/hosts/t14s/install.json`.
       `deploy/hosts/t14s/workers/*.json` executed through
       `deploy/templates/fluxibri-worker@.service` is now the single source of
       truth, audited directly by `scripts/test_release_audit.py` and
       `scripts/check_ports.py`.
     - Standardizes runtime IDs to `("llama-cpp", "unsloth-mlx", "tarkh")` via
       `fluxibri.artifact_promotion.normalize_runtime()`, accepting legacy
       spellings (`llama.cpp`, `unsloth-core-mlx`, `dust`) without breaking
       existing callers across `scripts/worker_profile.py`,
       `scripts/check_worker_contract.py`, `scripts/check_ports.py`, and
       `fluxibri/artifact_promotion.py`.
     - Moves hardcoded host metadata into `deploy/hosts/*/install.json`:
       `role` (replacing `ROLE_HINTS` in `scripts/onboard_node.py`),
       `edgeever_priority` (replacing `PREFERRED_DEVICES` in
       `scripts/install_edgeever.py`), `worker_channels` (driving
       `scripts/channel_lease.py` unit/channel whitelists directly from
       `deploy/hosts/*/workers/*.json` and dropping the stale
       `fluxibri-qwen4.service` default), and `on_demand_policy` (removing
       hardcoded host-name branches in `scripts/check_ports.py`).
     - Adds missing loopback `:8099` unload target to
       `deploy/hosts/workstation/start-image.sh` so image renders evict an
       idle Unsloth pilot alongside `:8090`, `:8095`, and `:8096`.
  3. **One-way intent imports, `HARU_*` env deprecation & English CLI strings (`fluxibri/`, `voice/`, `scripts/`):**
     - Breaks the `fluxibri/task_profile.py` ↔ `fluxibri/tool_intent.py`
       circular import into a strict one-way dependency
       (`tool_intent.py` → `task_profile.py`); `select_tools()` delegates
       purely to `plan_turn()` and accepts an optional `required_tool`.
     - Replaces overly specific German venue, outing, and typo wordlists with
       concise domain-agnostic structural place/location/media rules.
     - Adopts `FLUXIBRI_ASR_*` (`BACKEND`, `REPO`, `LANG`, `CPU`) in
       `voice/asr_worker_process.py` (moving MLX CPU device selection into
       `transcriber()` so module import stays headless-safe) and
       `FLUXIBRI_GATE_MODEL` in `voice/gate.py` as primary environment
       variables with silent fallback to `GATE_MODEL` and legacy `HARU_*`.
     - Normalizes remaining German CLI output in
       `scripts/{onboard_node,uninstall_fluxibri,routing_report,stats}.py` to
       English per `AGENTS.md`.
  4. **Minimalist Studio Glossy visual refinement (`design/tokens.json`, `app/src/`, `docs/assets/`):**
     - Dials back saturated rainbow backgrounds and neon resting card outlines
       in `design/tokens.json` (regenerated via `make theme` with backward-compatible
       Rust/Swift/CSS token names), `Fluxibri.app`, and GitHub Pages into a
       calmer **Minimalist Studio Glossy** palette: pearl-alabaster Light and
       obsidian-graphite Dark canvases, studio jewel accents, monochrome
       porcelain/smoked-glass resting cards and secondary pills, and restrained
       high-signal accent colour reserved for primary CTAs, active tabs,
       semantic energy states, and 3D cylindrical meters. Preserves curved
       glass lacquer domes, 1 px specular rims, layered physical shadows, zero
       `backdrop-filter`/blur, WCAG AA contrast, and full accessibility gating.
- **Why.** Keeping burst admission and channel capability tags inside Powergate
  restores *One Authority* and removes fragile model-name/watt guessing from
  clients. Eliminating duplicate host service units, divergent runtime
  spellings, circular imports, legacy `HARU_*` names, and mixed-language CLI
  prose cuts drift across deployment and verification. Calming the visual
  chrome preserves Fluxibri's signature glossy tactile identity while improving
  long-session readability and hierarchy.
- **Boundary.** Powergate stays loopback-only, fail-closed, stdlib-only in
  Python, and `--locked` in Rust with full parity tests. Legacy runtime
  aliases and `HARU_*` environment variables continue working silently so
  deployed operator hosts do not break on upgrade.
- **Tests.** Python and Rust Powergate parity suites (`powergate/test_*.py`,
  `make verify-rust`), `harness/test_burst_swarm.py`,
  `harness/test_task_profile.py`, `tests/session/test_artifact_promotion.py`,
  `scripts/test_*.py`, `make verify-voice`, `make theme-check strings links ports`,
  AppKit `cargo test` and `--check-layout` Light/Dark snapshots, and headless
  browser Light/Dark GitHub Pages QA.

## 2026-12-27 — Model benchmark & hot-swap control contract, Wave 1 KISS/DRY helpers, and Powergate parity

- **Shape.**
  1. **Model lifecycle control (`fluxibri/models_ctl.py`, `fluxibri/api.py`, `bin/fluxibri.py`, `app/src/models_settings.rs`):**
     Adds `models.*` JSON-lines RPCs on the user-local `fluxibri-sessiond`
     socket (advertised via `system.capabilities["models_settings"] = true`),
     matching `fluxibri models` CLI subcommands (`list`, `bench`, `rank`,
     `route`, `swap`, `unload`, `rollback`), and a native macOS Neon Pop-Melt
     `Models & Benchmarks…` window under `More ▾ → Settings`:
     - `models.inventory`: passive read of `/power`, `/channels`, redacted
       local `powergate.env` routing (`headers` and secrets excluded), local
       macOS LaunchAgent worker states, and offline local weight packs under
       `models/` and the Hugging Face cache (rejecting metadata-only stubs;
       never calling `/v1/models` or waking on-demand workers).
     - `models.benchmark` (streaming `benchmark.progress` frames before final
       reply, supported by `fluxibri/api.py` and `clients/control/src/lib.rs`):
       runs standardized `quick`, `standard`, or `vision` checks strictly
       through Powergate (`POST /v1/chat/completions`), separates
       `cold_start_ms` from warm metrics (`decode_tok_s`, `ttft_ms_p50`,
       `lat_p50_ms`, `lat_p95_ms`, `energy_wh_per_req`), enforces the 16 GB
       workstation memory ceiling by unloading a prior Mac worker before
       waking another, and appends content-free `0600` records to
       `~/.fluxibri/telemetry/benchmarks.jsonl` (zero prompts or answers).
       `fluxibri/model_selector.py` ingests `benchmarks.jsonl` directly
       alongside `official_ai_eval` JSON reports, and
       `scripts/benchmark_placement.py --record` aligns with the same schema.
     - `models.benchmarks.history`: returns recent `benchmarks.jsonl` runs
       with live `model_selector` rankings and `proposed_aliases`.
     - `models.routing.save_apply`: validates candidate `powergate.env`
       updates via `powergate.config.load()` before writing, saves a `0600`
       backup (`powergate.env.bak`), persists optional `client_prefs`
       (`runtime.model`, `dossier.swarm_model`) in `~/.fluxibri/config.json`,
       refuses apply while `voice_busy` or any channel `inflight > 0`,
       restarts `com.fluxibri.powergate`, verifies `/channels`, and rolls back
       automatically if readiness fails.
     - `models.local.unload`, `models.local.swap`, `models.rollback`: strictly
       loopback-only Mac worker lifecycle controls on allowlisted ports
       (`8090`, `8094`, `8095`, `8096`, `8099`). `models.local.swap` requires
       `confirm: true`, verifies offline weights on disk (never downloads),
       drains the target and peer Mac workers via `POST /_fluxibri/unload`
       (aborting on `409 busy`), backs up the plist under
       `~/.fluxibri/backups/`, re-renders from tracked templates with
       `HF_HUB_OFFLINE=1`, reloads via `launchctl`, verifies `/healthz`, and
       auto-rolls back on failure.
  2. **Wave 1 KISS/DRY/SoC cleanups:** Consolidates duplicated local gate HTTP
     openers, URL normalizers, `/channels` fetchers, thinking suppression
     (`reasoning_budget_tokens=0` + `chat_template_kwargs.enable_thinking=false`),
     and `<think>` stripping into stdlib-only `fluxibri/gate_http.py`; extracts
     shared host manifest helpers in `scripts/_hosts.py` and AppKit secondary-window
     helpers in `app/src/views.rs`; deletes orphaned `fluxibri/model3d_runtime.py`
     and legacy Bonsai plist template; finishes domain-agnostic cleanup in
     `fluxibri/task_profile.py` and `harness/burst_swarm.py`.
  3. **Powergate Python↔Rust parity:** Brings `powergate/server.py` into exact
     parity with `rust-gate/src/main.rs` on `io_host_group` in `/channels` and
     `/v1/models` augmentation (`fluxibri-pool` / `fluxibri-channel`), and
     forwards `reasoning_budget_tokens` in both `powergate/context_budget.py`
     and `rust-gate/src/context_budget.rs`.
- **Why.** Operators need one fast, model-agnostic workflow to compare
  candidates, update Powergate tier/pool routing, and swap local Mac packs
  without hand-editing plists/env files or introducing a web UI or second
  routing authority. Unifying gate HTTP, thinking suppression, and benchmark
  telemetry eliminates duplicated code and schema drift across clients.
- **Boundary.** Powergate remains the sole admission and routing authority.
  No web UI, no control plane, and no automatic model downloads are added.
  Remote Linux workers (`fluxibri-server`, `jetson`, `t14s`, `pi`, `pi-worker`)
  remain strictly behind SSH host deployment scripts
  (`scripts/install_remote.sh`, `scripts/promote_unsloth_artifact.py`,
  `fluxibri nodes`); the desktop app and sessiond never run SSH or modify
  remote systemd units.
- **Tests.** `tests/session/test_models_ctl.py`, `tests/session/test_api.py`,
  `tests/session/test_gate_http.py`, `scripts/test_benchmark_placement.py`,
  `scripts/test_model_selector.py`, `powergate/` and `rust-gate/` parity
  suites, `clients/control/` streaming tests, and AppKit `check_layout`
  snapshots.

## 2026-12-27 — Keep Fluxibri Core domain-agnostic (no weather feature); generic search/extraction & optional installation location

- **Shape.** Fluxibri Core removes all hardcoded weather-specific logic
  (previously experimental pre-inference weather location prompts, weather
  intent regexes, and `with_weather_location`) and stays at **17 harmonized
  tools** (`fluxibri/tools.json`). `session.ask` keeps `clarification_reply`
  as a strictly generic, domain-agnostic follow-up mechanism. `fluxibri/config.py`
  adds an optional, domain-agnostic top-level `location` block (`city`, `lat`,
  `lon`, `timezone`, unset by default) exposed via `configured_location()`;
  `prompts/turn_context.txt` omits the misleading `"am Standort der Installation"`
  wording when unset and injects `Konfigurierter Installationsstandort: <city>`
  only when explicitly configured by the operator. Generic web retrieval,
  grounding, and runtime quality improve across all topics: structured
  block/table/CMP-aware HTML extraction with a Trafilatura regression guard,
  SearXNG `answers`/`infoboxes` harvesting and backup candidate fetching
  (`urls[3:6]`), date/numeric/unit-preserving BM25 passage selection without
  short-title truncation, multi-round `SourceCollector` candidate tracking
  (`MAX_CANDIDATES = 6`) with uncited refusal-card suppression, consistent
  thinking suppression (`reasoning_budget_tokens = 0` + `enable_thinking: false`)
  on non-thinking turns, bounded prompt-free Ask tool diagnostics, and
  date/instruction forwarding with an 8,000-character verifier slice in
  `burst_swarm.py`.
- **Why.** Hardcoding domain-specific features (such as a bespoke weather tool
  or weather-only regex gates) violates Fluxibri Core's domain-agnostic
  architecture. Improving the underlying generic search, HTML extraction,
  passage scoring, source-card grounding, optional installation context, and
  thinking-suppression plumbing solves the root failures observed in live logs
  without embedding single-domain logic in core routing.
- **Boundary.** Installation `location` in `~/.fluxibri/config.json` is
  strictly opt-in and never guessed from search results or assistant text;
  private household memory stays isolated from `PUBLIC_TOOLS`; Powergate
  admission, loopback-only boundaries, and the 17-tool catalog remain unchanged.
- **Tests.** `tests/session/test_search_extract.py`,
  `tests/session/test_answer_sources.py`, `tests/session/test_session.py`
  (`ConfigTests` + generic `clarification_reply`),
  `tests/session/test_shared_core.py` (`PromptsTest`),
  `tests/session/test_user_journeys.py`, `harness/test_ask.py`,
  `harness/test_burst_swarm.py`, `harness/test_pi_adapter.py`,
  `harness/test_task_profile.py`, and `voice/tests/test_voice.py`.

## 2026-12-26 — One design-token source for site and native app

- **Shape.** `design/tokens.json` is the only place for the Neon Pop-Melt
  palette, gradients, motion timings and radii. `scripts/gen_theme.py`
  generates `docs/assets/stylesheets/fluxibri-tokens.css` (GitHub Pages) and
  `app/src/theme.rs` (macOS app); `make theme-check` fails on stale output.
- **Why.** The site and the app drifted apart with literal colours in both.
  Generated constants keep them identical without a runtime dependency.
- **Boundary.** Presentation only: no contract, port or authority changes.
  Effects stay cheap (no backdrop blur, no endless animation on the site;
  the app animates only the active card and honours Reduce Motion).

## 2026-12-25 — EdgeEver workspace hides its own chat sidebar

- **Shape.** The macOS Workspace WKWebView sets EdgeEver's
  `edgeever.aiSidebar.open` preference to `false` at document start and hides
  any assistant `aside` via injected CSS. Fluxibri's own Ask and Voice chat is
  the only visible chat surface in the side-by-side Workspace. EdgeEver's
  built-in AI panel remains externally isolated and still requires an explicit
  SSH reverse tunnel to reach loopback-only Powergate.
- **Why.** The empty right-hand chat panel next to the real Fluxibri chat
  confused non-technical users (D1 in the 2026-12-25 product review). Hiding it
  per config keeps the MVP single-purpose without changing EdgeEver's AGPL
  boundary or its optional power-user path.
- **Tests.** `swiftc -typecheck app/EdgeEverPanel.swift`; live workspace scan
  through `python3 -m fluxibri.edgeever_bridge resolve`.

## 2026-12-25 — Shared PxlTshirt print profile, explicit-on-demand outline, and print quality report

- **Shape.** `fluxibri/print_profile.py` is the single pure-data contract for
  the `pxltshirt-print` preset (art direction, Stage-1 background/dehalo
  defaults, Stage-2 palette/target/dpi/outline/cleanup defaults, DTF minimum
  feature area, positive-only prompt composition and prompt-risk inspection).
  Stage 1 (`workers/apple-image/server.py`) and Stage 2
  (`workers/pixelart/server.py`, `fluxibri/pixelart.py`) both consume it and
  advertise `print_profile_defaults`. Stage 1 `preset: "pxltshirt-print"`
  appends the shared positive art direction once, defaults to
  `background: "#E0B400"` and `dehalo: true`, and returns additive
  `print_prompt_lettering`, `print_prompt_frame` and
  `print_negative_prompt_ignored` warnings. Stage 2 defaults to lineless
  `outline: 1`, applies a deterministic 1-native-pixel silhouette outline only
  when the client explicitly passes `outline: 2|3`, and enables conservative
  mask cleanup (`pixel_cleanup`, `min_island_pixels`, `min_hole_pixels`).
  `fluxibri/pixelart_quality.py` adds pure native-grid helpers
  (`clean_binary_mask`, `apply_pixel_outline`, `analyze_pixel_grid`,
  `quality_warnings`) and the print response carries additive
  `render_settings.quality` plus `small_dtf_feature` / `motif_touches_edge`
  warnings.
- **Why.** PxlTshirt needs one stable print contract instead of duplicated
  defaults across stages. Auto-drawing a dark outline over Stage-1 artwork
  caused doubled borders, so lineless is the print default and outline is
  explicit only. Prompt warnings catch lettering/frame words that FLUX.2
  renders as ghost captions or baked rims, and quality metrics make DTF
  feature size, margins and edge clipping observable before upload.
- **Tests.** `tests/session/test_pixelart.py` (profile composition, cleanup,
  outline geometry, quality report/warnings), `tests/session/test_pixelart_worker.py`
  (preset baseline and edge-clipping warning),
  `tests/session/test_pixelart_pxltshirt.py` (cleanup, explicit outline,
  small-feature warning, capabilities), `tests/session/test_apple_image_worker.py`
  (Stage-1 preset prompt/defaults/layers/warnings), and
  `tests/session/test_image_runtime.py` (request validation).
- **Boundary.** FLUX.2 remains positive-only: negative prompts are never sent
  to it and a supplied one produces `print_negative_prompt_ignored`. Outline
  codes stay explicit within `1–3`; soft matte stays opt-in for DTF binary
  alpha.

## 2026-12-25 — Image matte corner fallback, explicit Stage-1 mask layers, and print lettering guard

- **Shape.** `fluxibri/matting.py` adds `corner_flood_mask` and the
  `corner_flood` cutout strategy (tried automatically after strict
  `border_flood`), plus `key_foreground()` returning the final soft matte
  alongside the keyed image while keeping `apply_background_key()`'s two-value
  return compatible. Stage 1 (`workers/apple-image/server.py`) accepts
  `include_soft_matte` and emits additive `data[0].layers.cutout` (RGBA) and
  `layers.soft_matte` (L) when keying succeeds or `background: "transparent"`,
  reports `render_settings.layers`, and adds a `background_key_fallback`
  warning when no separable foreground exists instead of implying a mask. The
  Photo Booth print path (`app/src/photo.rs`) selects/designs from the cutout
  reference rather than the raw capture and avoids lettering keywords in the
  Stage-1 prompt; `fluxibri/photo_design.py` rejects briefs whose
  `artwork_prompt` repeats the slogan or requests lettering/logo/watermark.
- **Why.** PxlTshirt reported light-gray corner remnants on landscapes, no
  Stage-1 mask layers, and doubled/offset caption text. Corner flood recovers
  near-uniform corner backdrops when a horizon touches the perimeter; explicit
  mask layers let clients use the motif-silhouette matte before pixelation;
  and removing text keywords from FLUX.2 prompts plus rejecting lettering in
  the art brief prevents baked ghost lettering under the compositor headline.
- **Tests.** `tests/session/test_pixelart.py` (corner flood and auto strategy),
  `tests/session/test_apple_image_worker.py` (Stage-1 cutout/soft_matte layers
  and transparent output), `tests/session/test_photo_design.py` (lettering
  rejection), `tests/session/test_pixelart_pxltshirt.py`, and
  `tests/session/test_image_runtime.py` all pass.
- **Boundary.** Soft matte remains opt-in for `pxltshirt-print` because DTF
  print cutouts require binary `0/255` alpha; Stage-1 `background_key_fallback`
  stays explicit and never invents a foreground mask.

## 2026-12-24 — Fleet-wide bare-metal component harmonization and static ARM64 delivery

- **Shape.** Every node profile (`workstation`, `jetson`, `pi5`, `pi5-worker`,
  `t14s`) runs the compiled `fluxibri-on-demand` binary directly as its standby
  process without intermediate Python boot wrappers, `/bin/sh -c` shims, or
  `systemd-socket-proxyd` units. `scripts/build_linux_arm64.sh` (`make
  build-linux-arm64`) cross-compiles zero-dependency static
  `aarch64-unknown-linux-musl` binaries (`fluxibri-on-demand`,
  `fluxibri-ax-vision`, `fluxibri-control`) via `rust-lld`, and
  `scripts/install_remote.sh` streams them to every `Linux aarch64` node before
  falling back to native `cargo` or a stdlib Python shim. On the Pi 5,
  `workers/on-demand-rust/src/bin/fluxibri-ax-vision.rs` replaces the Python
  HTTP wrapper around `axcl_sample_yolov5s` and `axcl_sample_classification`
  with a native bare-metal Rust worker (`workers/pi-vision/npu_server.py` keeps
  100% contract parity and `FLUXIBRI_AX_VISION_PYTHON=1` rollback). On the
  second Pi 5 (`pi5-worker`) and primary Pi Tarkh profile, `fluxibri-on-demand`
  replaces `systemd-socket-proxyd` so `/healthz` and Powergate `WarmProbe`
  never cold-boot `quanta_core`. On the T14s, `fluxibri-cdsprpcd.service`
  supervises the shared Qualcomm FastRPC CDSP daemon under systemd instead of
  ad-hoc `setsid` backgrounding, and `fluxibri-qwen4.service` invokes
  `llama-server` directly.
- **Why.** Divergent activation layers (`systemd-socket-proxyd` waking a 14 GB
  Tarkh pack on `/health`, SBCs falling back to 19 MiB Python standby
  interpreters for lack of a local Rust compiler, Python HTTP wrappers over C++
  NPU binaries, and unmanaged `setsid` daemons) wasted edge RAM and broke
  uniform `WarmProbe` semantics. Cross-compiling static musl binaries once on
  the workstation harmonizes every node onto identical bare-metal executables
  regardless of host `glibc` (`2.35`–`2.43`) without installing compilers on
  edge boards.
- **Tests.** `tests/session/test_pi_vision.py` (Python/Rust parity for
  `fluxibri-ax-vision`), `tests/session/test_on_demand.py`,
  `scripts/test_check_ports.py`, `scripts/test_pi_tts.py`,
  `scripts/test_setup_unsloth.py`, `scripts/test_release_audit.py`, and
  `cargo test --locked` all pass.
- **Boundary.** `workers/on_demand.py` and `workers/pi-vision/npu_server.py`
  remain dependency-free stdlib rollback implementations; Powergate remains the
  sole admission authority.

## 2026-12-24 — Rust on-demand worker proxy with transparent Python rollback

- **Shape.** `workers/on-demand-rust` builds a standalone, minimal-dependency
  Rust binary (`build/cargo.noindex/release/fluxibri-on-demand`, `libc` and
  `serde_json` only) implementing the full `workers/on_demand.py` contract:
  read-only `/healthz` and `/health` (`--forward-health`), `POST /_fluxibri/unload`
  (`200` / `405` / `409`), process-group lifecycle (`setsid` / `killpg`) and idle
  reaper, streaming SSE and chunked transfer forwarding, truncated-body
  detection (`backend_response_interrupted error=IncompleteRead`), and
  target-redacted protocol/request logs. `workers/on_demand.py` remains the
  canonical service entrypoint across macOS LaunchAgents and Linux systemd units
  and hands off in-place via `os.execv` when the binary is present; setting
  `FLUXIBRI_ON_DEMAND_PYTHON=1` forces the stdlib Python implementation.
- **Why.** More than a dozen standby `on_demand` channels stay resident across
  the workstation, Jetson, T14s, and Pi 5 and sit directly on the `WarmProbe`
  `/healthz` and token-streaming hot path. Replacing the resident Python
  interpreter per port cuts idle RAM by ~11x without rewriting deployed service
  units or losing zero-dependency Python fallback on hosts without Cargo.
- **Evidence.** Measured on Apple Silicon macOS (`arm64`, Python 3.9.6): idle
  resident RSS dropped from 19,776 KiB (19.3 MiB) to 1,776 KiB (1.7 MiB)
  (2,064 KiB after 200 sequential `/healthz` probes vs 19,856 KiB in Python),
  and 200 fresh-connection `/healthz` probes completed in 40.4 ms (0.20 ms/probe)
  vs 58.2 ms (0.29 ms/probe). All 23 shared Python/Rust contract tests in
  `tests/session/test_on_demand.py` and 3 Rust unit tests pass under
  `cargo test --locked`.
- **Boundary.** Powergate remains the sole admission authority; the proxy only
  starts and streams local backends on already-admitted requests. Hosts without
  a compiled `fluxibri-on-demand` binary or with `FLUXIBRI_ON_DEMAND_PYTHON=1`
  run the stdlib Python implementation unchanged.

## 2026-12-24 — Dynamic model-pool candidates and real warm state

- **Shape.** Pool and alias members may carry `quality_rank`, `floor` and
  `role`; tier peers no longer need a `draw_w` within the primary's draw.
  Alias, swarm and tier-pool candidates are resolved from capability, tools,
  `text_only`, `floor` (so `X-Required-Tier: large` never downgrades to a
  `floor: "small"` member), host contention and `quality_rank` / scheduler
  score, while power is checked against the live surplus during reservation.
  `Worker` gains `backend_running`; on-demand workers are marked warm only
  after a bounded, cached `/healthz` probe (`WarmProbe`) that never starts a
  backend. Both Python and Rust decision logs report `candidate_count`,
  `rejected`, `warm` and `score`.
- **Why.** Model distribution should follow the live plant and the actual
  worker state instead of static watt envelopes and assumed cold starts.
  Fail-closed admission remains the gate's job; the probe is read-only.
- **Tests.** Python config/routing/fleet/reservation/server tests, Rust
  `cargo test --locked --manifest-path rust-gate/Cargo.toml` (including warm
  probe, routing `floor`/`quality_rank`, decision-log parity and `fleet_parity`),
  and Lean 4 fleet-dispatch parity (`verification/check_fleet_dispatch.py`,
  528 cases) all pass.
- **Boundary.** Named-model pinning still obeys the existing granted-watts
  rule; unknown warm state is cold (fail closed), and `/channels` may read
  an on-demand worker's `/healthz` without waking it.

## 2026-12-24 — Capability-role evaluation discovery and local benchmark telemetry

- **Shape.** `scripts/benchmark_placement.py` gains `--capability
  text|vision` and `--discover`: it reads the gate's `/channels` inventory,
  selects configured candidates by capability/role, and invokes the existing
  bounded benchmark cases without hardcoding node, channel or model names.
  `--record PATH` appends content-free JSONL observations locally (role,
  candidate, timestamp, metrics; default recommendation
  `~/.fluxibri/telemetry/benchmarks.jsonl`, mode 0600; prompts/answers are not
  written). Discovery is read-only; promotion remains an explicit operator
  decision after comparing incumbent/candidate and recording host/runtime,
  memory, draw/energy and task evidence.
- **Why.** Hardware and workers are replaceable and new nodes or newer models
  can appear at any time. Evaluation must be keyed by capability/role rather
  than host identity; automated discovery plus local telemetry makes repeated
  measurements practical without leaking operator data into Git or turning a
  benchmark into an authority.
- **Tests.** `scripts/test_benchmark_placement.py` covers capability
  discovery, inventory-only listing without model calls, local JSONL recording
  with role/timestamp/mode 0600 and no prompt content. Existing vision/tool
  panels remain green.
- **Boundary.** The first slice covers the existing text/vision placement
  checks and local recording; broader German reasoning panels stay in
  `verification/task_panel.json`, and model downloads/provisioning remain
  explicit operator actions.

## 2026-12-24 — Production Powergate cutover to the Rust gate

- **Shape.** The workstation LaunchAgent now runs
  `build/cargo.noindex/release/fluxibri-gate --production --env
  ~/.fluxibri/powergate.env` on loopback `:8091`. `--production` allows the
  configured production listener (including `8091`) only on loopback;
  `--experimental` remains restricted to non-8091 loopback ports for parity
  drills. The Rust gate now emits bounded `gate.request`, `gate.forward` and
  `gate.session` records in the `scripts/stats.py` format (prompts,
  credentials and raw grants never logged; grants hashed), honours
  `POWERGATE_LISTEN_BACKLOG`, and reports `production_ready: true` in `/power`.
  `scripts/setup.py --install-gate` builds with
  `cargo build --locked --release` and renders the LaunchAgent with the Rust
  binary; `make up`, `make powergate`, `make serve-gate` and `make release`
  build/use the Rust path. `powergate/` stays the stdlib reference and
  documented rollback gate.
- **Why.** Contract, parity, failure, context, streaming and isolated-cutover
  evidence is in place and the operator chose the direct Rust path. Keeping
  Python as a runnable parity/rollback implementation preserves fail-closed
  recovery without running two authorities at once.
- **Evidence.** Rust unit/HTTP/parity tests (including log-format and
  production-mode checks) pass; a production-mode smoke on an alternate
  loopback port with the installed env returned matching `/healthz`, `/power`,
  `/network` and refusal behavior and emitted a parseable `gate.request` line.
  The isolated parity drill compared both gates. The cutover switched the
  workstation LaunchAgent to `fluxibri-gate --production`; `launchctl print`
  showed the Rust arguments, `make doctor` passed against `:8091`
  (`/power` with `production_ready: true`), `/network`, `/channels` and
  `/healthz` answered with the same contract, and a benign `gate.session`
  refusal was written to `~/Library/Logs/powergate.log` and parsed by
  `scripts/stats.py`. The prior Python LaunchAgent was backed up privately as
  the immediate rollback path.
- **Boundary.** Rollback is an explicit operator action: deploy the previous
  verified revision and re-run `scripts/setup.py --install-gate --core` (or
  restore the recorded Python LaunchAgent) and confirm `make doctor`.
  Production and experimental modes never share a port or env; every future
  gate contract change updates both implementations and parity tests.

## 2026-12-24 — Neutral default voice persona naming

- **Shape.** The default voice persona is now the neutral `default` identity:
  `DEFAULT_PERSONA_ID = "default"`, prompt file
  `prompts/personas/default.txt`, display name **Fluxibri Voice**, and
  aliases `default`, `assistant`, `fluxibri`, `fluxibri-voice` and `voice`.
  Defaults in `fluxibri/config.py`, `fluxibri/voice_runtime.py`, intent and
  recall prefix tokens, Swift CLI reply/diagnostic labels, tests, docs,
  Makefile targets and archived references use neutral technical names.
  Local operator configuration was migrated to `persona: "default"` with a
  private backup outside Git.
- **Why.** The earlier personal assistant name was an informal start name and
  no longer matched the technical product state (Fluxibri Voice) or the
  multi-runtime architecture. Neutral names keep product, persona and runtime
  identities distinct and portable across future clients and hardware.
- **Tests.** Session prompt/config/status tests, voice runtime and persona
  tests, task-profile intent tests, launcher tests, `check_strings`,
  `check_links` and voice pytest suite updated and passing.
- **Boundary.** Custom personas remain supported through
  `prompts/personas/<id>.txt` or an inline prompt string. Historical archive
  references were neutralized to avoid shipping the retired personal name;
  no voice audio, model or hardware behavior changed.

## 2026-12-24 — Rust gate context counting, `/network` parity and isolated cutover drill

- **Shape.** `rust-gate/src/context_budget.rs` ports `count_request`,
  `reserve_completion` and `fit_completion`. The proxy now counts a selected
  worker's `chat`/`responses` counter under the reserved slot, uses
  `POWERGATE_CONTEXT_COUNT_TIMEOUT_S` (default 5 s, minimum 0.1 s), reports
  on-demand count timeouts as `503 model_loading` with `Retry-After: 5` and
  resident failures as `context_unavailable`, retries wider/untried pool
  peers after `context_window` rejections, and fits `max_tokens` to remaining
  room when no peer can hold the full grant. `X-Power-Tokens` reports the
  effective fitted allowance. Added `GET /network`, Python-compatible
  `/healthz` fields, request ids on `/healthz`, `/channels` and `/network`,
  `405` for GET image paths, and loading of the `--env` file's sibling
  `network.json`; the last fixed a drill-found mismatch where Tailscale
  channel rewriting was skipped.
- **Why.** Context-token counting was the last behavioural gap in the Rust
  port; without it any channel with a configured window would have been
  served unverified. The parity drill also caught the missing env sibling
  network profile before it could misroute a deployment.
- **Evidence.** `rust-gate/tests/context_parity.rs` compares translation and
  cap/fitting decisions with `powergate/context_budget.py`; HTTP tests cover
  completion fitting, `413 context_window`, responses→chat peer recount,
  equal-window fitted choice, on-demand timeout recovery, resident
  `context_unavailable`, `/network`, `/healthz` and image GET `405`.
  `cargo test --locked` passes. An isolated loopback release run with a copy
  of the installed environment matched Python `/healthz`, `/network`, power
  refusal body/headers and `/channels` names/keys/models/aliases/swarm shape;
  `doctor --url` against the Rust port passed all checks. Stopping the port
  restored the unchanged Python production gate (`:8091` stayed up, doctor
  passed, development energy off).
- **Boundary.** The drill did not switch production traffic, units or client
  configuration. Python `powergate/` remains the production authority until
  an explicit cutover decision; HTTP header names from the Rust stack are
  lowercase as usual and compared case-insensitively.

## 2026-12-24 — Dependency security refresh: legacy MLX worker and Rust gate

- **Shape.** `workers/apple-text/requirements.txt` now pins
  `transformers==5.25.0` and `huggingface-hub==2.8.0` (resolved together in
  the worker's `uv` environment; `mlx`, `mlx-lm`, `mlx-vlm` and `jinja2`
  stay unchanged). `rust-gate/Cargo.toml` now depends on Actix Web with
  `default-features = false` and only the `macros`, `unicode` and `compat`
  features actually used by the experimental server, so the unused cookie
  stack (including `cookie` 0.16.2) drops out of `Cargo.lock`.
- **Why.** GitHub Dependabot flagged two open alerts: CVE-2026-145808 in
  `transformers` < 5.25.0 (serve model-pin bypass on `/load_model` and
  transcription handlers) and GHSA-8wcq-xq25-7fhm in `cookie` 0.16.2
  (private-cookie nonce reuse after fork). The legacy worker is not the
  production Unsloth path, but its pinned environment should still be safe;
  the Rust gate never uses cookies and no longer links an affected crate.
- **Tests.** Local `workers/apple-text/.venv` import check with
  `transformers 5.25.0`, `huggingface-hub 2.8.0`, `mlx_lm 0.32.2`,
  `mlx_vlm 0.8.1`; `cargo test --locked --manifest-path rust-gate/Cargo.toml`
  (all unit/HTTP/parity tests) after removing the default features.
- **Boundary.** No production worker, deployment profile or runtime default
  changed. GitHub alert closure is checked after pushing to `main`.

## 2026-12-24 — Experimental Rust gate inference proxy, slot reservations and inventory

- **Shape.** `rust-gate/src/main.rs` now proxies gated POST inference and
  ungated GET traffic (including `/v1/models`): it validates `X-Job-Class` and
  `X-Fluxibri-Task`, applies `select_route` plus `pool_routes`, forwards
  `X-Request-ID`/`X-Fluxibri-Request` with the same header filtering and
  channel-header fill rules, merges channel params/tool defaults, applies
  completion caps, reserves and releases model slots via `Reservations`, and
  returns explicit `503 power`/`power_budget`/`upstream` and `429 capacity`
  refusals with `Retry-After` and `X-Fluxibri-Error-*` headers. Buffered
  responses preserve upstream status/headers; SSE responses stream
  chunk-by-chunk, append an explicit error event when a stream ends before
  `data: [DONE]`, and update circuit/latency/ledger state. `/channels` now
  reports advertised/routed models, the Wh ledger, live inflight, dynamic
  `max_inflight`, circuit state, last outcome/status, latency, voice yield,
  aliases and a swarm summary. `rust-gate/src/proxy.rs` holds the pure
  upstream-URL/loading/outcome/SSE helpers.
- **Why.** This is the next parity slice after network profiles, routing and
  slot-reservation logic; it gives the experimental gate a real end-to-end
  inference path while keeping Python Powergate authoritative.
- **Safety boundary.** Context-token counting and peer fitting are not yet
  ported. A selected channel with `context_window > 0` now fails closed with
  `503 context_unavailable` (and headers `Retry-After: 5`,
  `X-Fluxibri-Error-Type`/`X-Fluxibri-Error-Code: context_unavailable`) rather
  than forwarding an unverified prompt. The gate remains behind
  `--experimental`, loopback-only, off `:8091`; context counting, full cutover
  parity/interoperability checks and the rollback drill remain open.
- **Evidence.** `rust-gate/src/proxy.rs` unit tests, `rust-gate/src/main.rs`
  HTTP tests (body/header parity, stale refusal, busy slot `429`, SSE
  completion/truncation, `model_loading` neutrality, `/v1/models` forwarding,
  background energy budget, explicit context refusal), and
  `rust-gate/tests/proxy_parity.rs` against `powergate/server.py`.

## 2026-12-24 — Pixel-art cutout masks follow the native grid; RGBA reference alpha is a mask source

- **Shape.** Pixel-art masks now snap to the same native grid as the
  reference (`snap_to_grid`) before palette locking, and `_step_upscale`
  scales the mask with the exact same integer factor and centred padding as
  the image. `cutout_alpha` therefore applies a grid-aligned alpha channel
  instead of independently stretching a source-resolution mask over the
  final canvas (which could drift or add edge slivers when grid size and
  target were not identical). Loading an RGBA reference keeps its alpha; if
  no explicit `mask` is supplied, that alpha becomes the cutout mask and is
  reported as cutout source `reference_alpha` in capabilities alongside
  `mask`/`segmenter`/`xpixel`.
- **Why.** A cutout mask is a layer of the artwork, not a second independent
  image. Applying it at a different resampling geometry caused visible edge
  artifacts; clients that already have a transparent foreground layer should
  be able to pass it directly instead of re-deriving a border-color mask that
  eats similarly coloured subject areas. This also gives the PxlTshirt
  workflow a clean path to use a real segmented/transparent layer.
- **Tests.** `tests/session/test_pixelart.py` (mask upscaled with pixel grid
  and centred padding), `tests/session/test_pixelart_worker.py` (RGBA
  reference alpha as automatic cutout under the print preset, capability
  discovery); existing cutout/XPixel tests remain green.

## 2026-12-24 — Bounded PDF page OCR and compressed page-count fallback

- **Shape.** `fluxibri/documents.py` now: falls back to `pdfinfo` when the
  plain page-tree regex finds no page count (compressed/object-stream PDFs);
  when `pdftotext` returns no selectable text, renders pages with `pdftoppm`
  at 150 dpi and OCRs them with the existing local `tesseract` path; for
  hybrid PDFs OCRs only empty pages within the requested read window. OCR is
  capped at `PDF_OCR_MAX_PAGES = 8`, `PDF_OCR_MAX_IMAGE_BYTES = 16 MiB` per
  page, `PDF_TIMEOUT_S = 60 s` per command and `OCR_TIMEOUT_S = 180 s` total;
  page images live in a private temporary directory and are removed with it.
  Tool timeouts become clean `DocumentError` refusals (no raw
  `TimeoutExpired`), and `pages_read` reflects the capped OCR work. Missing
  `pdftoppm`/`tesseract` keeps the explicit no-text/Vision-tier refusal.
- **Why.** The earlier reader only handled selectable PDF text; image-only
  tax/invoice PDFs stopped at the vision-tier hint, and compressed PDFs could
  lose their page count. Local page OCR closes the document-reading gap
  while staying bounded for extreme PDFs; vision interpretation remains a
  separate capability with its own Powergate budget.
- **Tests and measurements.** `harness/test_documents.py` covers page-count
  fallback, scanned OCR, page cap/limit, hybrid missing pages, timeout
  refusal and missing-OCR refusal. `scripts/benchmark_pdf.py` and the table in
  `docs/models.md#local-pdf-and-ocr-extraction-benchmark-2026-12-24` record
  short/long/dense/extreme text and scanned PDF timings on the M2 Pro.

## 2026-12-23 — PxlTshirt print preset, explicit cutout failures and print metadata

- **Shape.** Add `preset: "pxltshirt-print"` to the pixel-art worker. It
  accepts only `/v1/images/edits` with a reference and mask/segmenter,
  defaults to `target: "4000x4000"`, `palette: 32`, `dither: "none"`,
  `binary_alpha: true`, `include_legacy_cutout_alias: false`, `dpi: 300`,
  and selects the largest exact native grid from reference and target
  (`auto_native_grid`, minimum 500, maximum 2048, exact integer scale ≥2,
  matching aspect, no padding). It rejects `native_size` overrides, aspect
  mismatches (`print_grid_unavailable`), missing cutout sources
  (`cutout_unavailable`) and non-print endpoints (`invalid_preset`).
  Add `require_cutout` for non-preset callers, `dpi` validation (72–1200),
  PNG dpi metadata on primary/cutout outputs, and response `warnings`
  (`cutout_unavailable`, `source_limited`, `canvas_padding`) so legacy calls
  are explicit without silently changing their old behavior. Capabilities
  advertise `print_profiles: ["pxltshirt-print"]`.
- **Why.** The live pipeline trial showed the worker now produces detailed
  1000-grid 4000 px art, but the client still had many interacting knobs and
  two silent edge cases: `cutout: true` without a mask returned HTTP 200 with
  no cutout layer, and grid/target mismatches could add large borders. The
  preset makes the production recipe one call, enforces the mask and exact
  geometry, adds 300-dpi DTF metadata, and leaves the advanced fields for
  non-print uses.
- **Research basis.** Documentation and client feedback in
  `docs/pxltshirt-integration.md` cite BFL FLUX.2 klein (4B Apache 2.0 vs 9B
  non-commercial), Sunrise Press DTF guidance (300 ppi, transparent PNG, no
  soft edges/glows, line-weight check), TinyPNG upscaling tests (nearest only
  for pixel art at whole-number ratios), BiRefNet MIT/high-resolution models
  and BRIA RMBG-2.0's CC BY-NC self-hosted weights. Recommendations are marked
  as advice, not legal or printer guarantees.
- **Tests.** Extended `tests/session/test_pixelart.py` (`auto_native_grid`) and
  `tests/session/test_pixelart_worker.py` (preset auto-grid, mask requirement,
  DPI, warnings, invalid preset/dpi, cutout strictness); live gate pipeline
  trial on 2026-12-23 included FLUX.2 Klein 1024 px (49.9 s) and pixel-art
  128/512/1000 grids with/without masks before the preset existed.

## 2026-12-23 — Detailed pixel-art base grids up to 2048 and source-honest detail

- **Shape.** Raise the pixel-art `native_size` range from 12–512 to **12–2048**
  in `fluxibri/pixelart.py` (`MAX_NATIVE_SIZE`, `NATIVE_SIZE_PRESETS`),
  `workers/pixelart/server.py`, capabilities and API validation. The
  high-detail `snap_to_grid` path still snaps a high-resolution reference or
  configured renderer output to the requested grid, then palette-locks and
  integer-nearest-upscales to `target` (256–5120). Responses add
  `render_settings.source_grid` (the reference/renderer size before snapping)
  and `source_limited` (true when the source's longest side is smaller than
  the requested grid, where nearest scaling cannot add detail). Presets add
  1000, 1024, 1536, 2000 and 2048 while keeping the existing 128–512 presets.
- **Why.** A 4000 px canvas is not 4000 px of detail: the previous 512-grid
  cap still produced only 512×512 pixel cells (and 128-grid prints only
  128×128), even though the file was 4000–5120 px. The detail must come from
  the base grid and base image. A 1536 px MFLUX composition with
  `native_size: 1000`, `target: "4000x4000"` (exact 4×) or `native_size: 1024`,
  `target: "4096x4096"` gives a genuinely detailed print without a 4000 px
  generative render; a 2048 px base supports `native_size: 2000` with
  `target: "4000x4000"` or `native_size: 2048` with `target: "4096x4096"`
  at exact 2×. Larger grids and the source-honest flags let the
  PxlTshirt client distinguish real detail from padding/upscaling and avoid
  promising 4000 px detail from a 128- or 512-grid source.
- **Limits.** XPixel stays capped at 96 native pixels; high-detail grids use
  the reference/renderer snap path. Native grids remain bounded at 2048 for
  bounded palette-lock/transport memory, and replies still fail explicitly
  over the 64 MiB `MAX_IMAGE_REPLY` limit; large prints should use a bounded
  palette, `include_legacy_cutout_alias: false` and `binary_alpha: true`.
  MFLUX generation remains limited by the 16 GiB workstation memory boundary
  (2048 px was measured with heavy swap), so the recommended generative base
  stays 1536 px unless the operator accepts that cost.
- **Tests and measurements.** Extended `tests/session/test_pixelart.py` and
  `tests/session/test_pixelart_worker.py` (capabilities, large-grid 4000 px
  path, `source_limited`, invalid native size); measured post-processing on
  M2 Pro in `docs/models.md#high-detail-pixel-art-post-processing-2026-12-23`
  (`1000 → 4000` 0.74 s / 2.94 MiB, `2000 → 4000` 1.44 s / 7.75 MiB).

## 2026-12-23 — On-demand cold-start context counting reports loading

- **Shape.** Powergate's context-token check timeout is now configurable via
  `POWERGATE_CONTEXT_COUNT_TIMEOUT_S` (default 5 s). When an `on_demand`
  channel times out during that check, the gate returns HTTP 503 with
  `error.type=model_loading`, `error.code=model_loading`, `loading=true`,
  `retry_after_s=5`, `Retry-After: 5` and both `X-Fluxibri-Error-Type` and
  `X-Fluxibri-Error-Code`. The response is neutral for the circuit breaker
  (`last_outcome=model_loading`, no failure), forwards no chat request and
  does not count as a worker failure. Resident channels and non-timeout
  failures still return `503 context_unavailable` with an explicit code and
  bounded retry. No new service, route or fallback was added.
- **Client policy.** Add `fluxibri/gate_retry.py` as the single client-side
  interpretation of `429`/`503` refusals. `model_loading` gets its own
  bounded 90-second loading window with `Retry-After` pacing; capacity and
  `context_unavailable` keep the three-attempt budget. Ask (direct, Pi and
  vision), dossiers, 3D and Pi/provider plumbing use it. The Pi extension
  surfaces `X-Fluxibri-Error-Code`; `PiError` falls back to that code when
  `X-Fluxibri-Error-Type` is absent. CLI/presentation copy shows that the
  local model is starting on demand rather than an unreachable worker.
- **Why.** On-demand unloading is the intended energy-saving behavior and a
  12–36 s cold start is accepted. A 5-second count timeout previously looked
  like a broken worker (`context_unavailable` and misleading network advice)
  even though the on-demand proxy kept loading and the next request
  succeeded. Reporting loading separately keeps fail-closed semantics while
  making the accepted wait transparent and bounded.
- **Tests.** `powergate/test_config.py` (timeout validation),
  `powergate/test_server.py` (on-demand timeout returns loading metadata and
  recovers; resident timeout stays `context_unavailable`),
  `harness/test_ask.py` (loading presentation, bounded retry policy, direct
  retry progress), `harness/test_pi_adapter.py` (error-code fallback),
  `tests/session/test_model3d.py`, `tests/session/test_photo_design.py`,
  `tests/session/test_image_queue.py`, `voice/tests/test_voice.py`.

## 2026-12-23 — Verified artifact promotion, Lean decisions and vendor boundary

- **Shape.** Add pure policy module `fluxibri/artifact_promotion.py` for
  manifest validation, runtime artifact selection, local hash evidence and
  fail-closed promotion/rollback decisions. Add `scripts/promote_unsloth_artifact.py`
  as the I/O wrapper: resolves `artifact_targets` in the existing host profiles
  (Jetson `gemma4-e2b`, T14s `qwen3-8b`), verifies local and remote hashes,
  backs up the existing model with a hash sidecar, atomically replaces it,
  optionally restarts the managed service and runs the contract probe; a
  failed qualification rolls back automatically. Rollback restores only a
  sidecar-verified backup. Promotion records under
  `~/.fluxibri/training/promotions/` contain hashes and status only. The pure
  decision logic is mirrored by `verification/ArtifactPromotion.lean`,
  proved there (`promotion_requires_all`, `promotion_never_skips_backup`,
  `rollback_requires_all`) and parity-checked over 144 cases by
  `verification/check_artifact_promotion.py` in `make verify-lean`.
- **Worker contract profile.** `scripts/check_worker_contract.py` gains
  `--runtime auto|unsloth-mlx|llama-cpp|generic`. Llama.cpp builds that do not
  advertise Powergate's token-count endpoint return 404/405/501 and are
  recorded as `token_count_supported=false` rather than failing an otherwise
  valid contract; strict Unsloth MLX profiles still require exact token count.
  Host profiles validate optional `artifact_targets` in `scripts/check_ports.py`.
- **Vendor boundary.** Split `workers/unsloth-text/server.py` into a
  stdlib-only Fluxibri contract (`worker_contract.py`), a vendor adapter
  (`unsloth_mlx.py`: Unsloth, MLX, mlx-vlm, PIL, MLX trainer/export) and a
  thin composition entry point (`server.py`). `scripts/unsloth_train.py`
  retains Fluxibri CLI/dataset/manifest logic and delegates vendor calls to
  the adapter; a test pins third-party imports to the adapter module.
- **Why.** Promotion is the missing bridge from trained artifacts to the
  Jetson/T14s llama.cpp nodes; verifying both hashes and backup state before
  replacing a model prevents silent broken weights or unrecoverable updates.
  Separating policy from I/O keeps custom safety logic Lean-checkable and
  testable without the model stack; isolating vendor imports makes Unsloth
  upgrades/replacements and wrapper audits local to one file.
- **Tests.** `tests/session/test_artifact_promotion.py` (validation, selection,
  hash evidence, decisions), `scripts/test_promote_unsloth_artifact.py`
  (verify-only, backup/promote/rollback, refusal without confirm/backup,
  qualification rollback, fake remote filesystem), extended
  `scripts/test_check_worker_contract.py`, `scripts/test_check_ports.py`,
  `tests/session/test_unsloth_worker.py`, `make verify-lean`, and a real
  Unsloth worker/trainer smoke after the split.

## 2026-12-23 — Central opt-in training data and portable Unsloth artifacts

- **Shape.** Add `scripts/unsloth_dataset.py`, a local-only exporter that
  builds SFT JSONL from the workstation's durable Sessiond records
  (`~/.fluxibri/state/sessions`) and explicit `fluxibri feedback` labels.
  Default selection uses only `good`-labelled turns; `--labels all` includes
  clean unlabeled turns while still excluding `bad` labels, failed/empty turns
  and memory-only turns unless requested. It deduplicates, creates a
  deterministic train/eval split by session/turn id, refuses output inside the
  Git repository, writes `0700` directories and `0600` JSONL/manifest files,
  and records counts plus file hashes only. No new service, network listener,
  control plane or prompt/answer logging was added.
- **Artifact path.** `scripts/unsloth_train.py` now accepts a dataset
  directory (auto-loading `eval.jsonl`), passes the eval split to the MLX
  trainer, sets `report_to="none"` for offline privacy, accepts llama.cpp
  quantization method names, and writes `artifact.json` with adapter/GGUF file
  hashes and serving metadata. The manifest links the MLX adapter path for
  `workers/unsloth-text/server.py` and the GGUF files for Jetson/T14s
  `llama.cpp` nodes; Pi/specialist engines stay native because Unsloth has no
  compatible serving runtime for them.
- **Telemetry boundary.** Unsloth is not a central logging or telemetry
  service. Powergate keeps content-free routing/energy logs and
  `scripts/stats.py` summarizes them; prompts and answers remain in Sessiond
  records and never enter gate/worker logs or manifests. Fine-tuning data is
  centralized naturally on the Mac because every node serves requests routed
  by the Mac gate and the Mac Sessiond owns conversations and feedback;
  remote workers do not need to ship their logs back.
- **Why.** This closes the loop from labelled household interactions to
  fine-tuned MLX/GGUF artifacts without turning Unsloth into an authority,
  leaking private text into diagnostics, or introducing a cluster service.
  Operators can explicitly curate labels, train, inspect hashes and promote
  an artifact to a node's existing model path with rollback.
- **Tests.** `scripts/test_unsloth_dataset.py` (selection, bad/failure/
  memory-only filters, deduplication, context turns, deterministic split,
  overwrite/inside-repo guards, manifest privacy), extended
  `scripts/test_unsloth_train.py` (dataset directories, eval input, artifact
  manifest hashes), plus the existing Unsloth worker/contract tests.

## 2026-12-23 — Migrate unified MLX inference to Unsloth Core across the fleet contract

- **Shape.** The workstation `:8090` unified Gemma 4 12B text+vision backend
  now runs `workers/unsloth-text/server.py` on bare-metal Unsloth Core MLX
  instead of `mlx_vlm server`. The LaunchAgent template
  `com.fluxibri.vision.plist.template` and `scripts/setup.py` use
  `workers/unsloth-text/.venv`; `workers/apple-vision/start.sh` remains a
  compatibility wrapper delegating to that environment. The same model id
  (`mlx-community/gemma-4-12B-it-4bit`) and on-demand proxy topology
  (`:8090` → backend `:8290`) stay unchanged. The worker preserves Fluxibri's
  production tricks: `logit_bias` (Gemma 4 audio/image token suppression),
  Gemma 4 tool-call parsing via `mlx_vlm.tools`, SSE streaming, inline
  `data:image/...` vision input (remote URLs refused), `/v1/props`, and
  exact token counters for Powergate's `text` channel at
  `/v1/responses/input_tokens` and `/v1/chat/completions/input_tokens`.
  Text models still work through the same server (the small Llama 1B pilot
  remains on `:8099`/`:8299` behind `com.fluxibri.unsloth`).
- **Fleet boundaries.** Jetson already serves the Unsloth Dynamic QAT GGUF
  (`gemma-4-E2B-it-qat-GGUF:UD-Q4_K_XL`) through CUDA `llama.cpp`; T14s
  `qwen3-8b` (Hexagon NPU) and `qwen4-35b-a3b` (CPU) already use Unsloth
  GGUF packs with llama.cpp. Unsloth Core there remains the offline
  QLoRA → GGUF export/training path, not a replacement for the hardware
  runtime. LFM3/Dust and Pi Vosk/AX8850/TTS, plus Mac MFLUX/Pixel-Art/smoltalk
  specialist workers, keep their native engines because Unsloth has no
  compatible serving runtime for them. `scripts/unsloth_train.py` produces
  MLX adapters or GGUF for those text lanes.
- **Why.** One maintained model-loading, quantization, LoRA/QLoRA and
  training layer on the Mac, with our safety and serving behavior kept above
  it rather than rewritten. Switching the backend without changing Powergate,
  Sessiond, Harness or client contracts makes rollback a plist/runtime switch
  and lets operators fine-tune the same models they serve.
- **Limits.** MLX work remains single-threaded on the loading thread; the
  on-demand proxy owns idle unloading. The production unified model currently
  stays the existing Gemma 4 12B 4-bit pack; switching to Unsloth's Dynamic
  MLX quant is a separate quality measurement. MTP speculative decoding from
  the old `mlx_vlm server` is not part of the Unsloth worker. Only inline
  data-URL images are accepted; remote image fetches and audio are refused.
  `unsloth` is Apache-2.0, `unsloth_zoo` is published as LGPL-3.0-or-later
  (some upstream MLX headers mention AGPL-3.0), and Studio/Desktop are not
  installed. No new energy, latency or quality claim is made from the switch
  alone.
- **Tests.** `tests/session/test_unsloth_worker.py` (vision, tools, logit_bias,
  token counters, streaming, errors), `scripts/test_setup_unsloth.py`
  (production plist + pilot install), existing on-demand/Powergate/harness
  suites, and live contract checks against `:8090`/`:8099`.

## 2026-12-23 — Unsloth Core MLX text pilot and training path

- **Shape.** Add an optional, bare-metal Mac text worker in
  `workers/unsloth-text/` that imports only Unsloth Core (Apache-2.0) on
  Apple MLX, not Studio/Desktop (AGPL-3.0). It binds loopback
  `127.0.0.1:8099` behind the existing `workers/on_demand.py` proxy with
  backend `:8299`, serves `/healthz`, `/v1/models`, `/v1/props` and
  `/v1/chat/completions` (JSON and SSE, OpenAI tool calls, structured errors
  with `X-Fluxibri-Error-Code`) and runs single-threaded because MLX work
  must stay on the thread that loaded the model. Serving is offline by default
  (`HF_HUB_OFFLINE=1`, `TRANSFORMERS_OFFLINE=1`); only `start.sh fetch`
  downloads a model explicitly. Text-only input is enforced with
  `400 unsupported_content`; the existing unified Gemma `:8090` worker remains
  the production text/vision path. `scripts/setup.py --install-gate` installs
  the optional LaunchAgent only when the checkout has the worker `.venv`
  (`FLUXIBRI_INSTALL_UNSLOTH=0` opts out). Add
  `scripts/unsloth_train.py` for offline JSONL LoRA/QLoRA training on the
  same environment, saving MLX adapters outside Git and optionally invoking
  Unsloth's GGUF export path; add `scripts/check_worker_contract.py` for
  content-free contract probes.
- **Why.** Unsloth provides a maintained MLX/GGUF runtime and training path
  without making it a second control plane. Keeping the worker boundary and
  on-demand proxy lets Fluxibri replace or remove the engine without touching
  Powergate, Sessiond, Harness or Swarm logic. Jetson keeps `llama.cpp` CUDA
  for serving (Unsloth there is only an offline QLoRA→GGUF experiment), and
  T14s Hexagon/CPU and Pi NPU/ASR/TTS workers remain untouched.
- **Licenses and limits.** `unsloth` is Apache-2.0 and `unsloth_zoo` is
  published as LGPL-3.0-or-later, though some upstream MLX source headers
  mention AGPL-3.0; verify that discrepancy before redistributing a bundled
  environment. Unsloth Studio/Desktop are AGPL-3.0 and are not installed or
  launched. Model weights remain operator artifacts under their own licenses.
  No production channel was switched: this is the Phase 1/2 pilot from the
  Unsloth migration plan.
- **Evidence.** On the M2 Pro 16 GB, Unsloth 2026.12.14 with
  `mlx-community/Llama-3.2-1B-Instruct-4bit` offline: worker cold process start
  3.9 s, peak RSS about 978 MiB; first non-stream reply 0.31 s, stream 0.12 s,
  tool call 0.18 s; 4-step/8-example LoRA smoke took 10.3 s of training
  (15.8 s total), peak training memory 1.05 GB and saved a 22.5 MB adapter;
  adapter reload and on-demand proxy start/idle-stop were verified. A first
  `fast_quantized` (Q8_0) GGUF export took 52.4 s, used about 1.8 GB peak RSS
  and produced a 1.23 GB file (it builds the pinned llama.cpp helper under
  `~/.unsloth` on first use). These are pipeline smoke numbers, not a
  German-quality or energy benchmark and not a comparison against Gemma 12B.
- **Tests.** `tests/session/test_unsloth_worker.py`,
  `scripts/test_unsloth_train.py`, existing `workers/on_demand.py` tests,
  `scripts/check_worker_contract.py` against the live pilot, and artifact
  checks (`make verify-local`, `make doctor-dev`).

## 2026-12-23 — High-detail pixel-art pipeline, transport limits and structured worker errors

- **Shape.** `workers/pixelart/server.py` accepts `native_size` 12–512. At
  12–96 it keeps the XPixel MLX path (now with configurable
  `--xpixel-bits 4|8`, `--xpixel-lora-scale`, `--xpixel-lora` and
  `--xpixel-local-files-only`). Above 96 it snapshots a high-resolution
  reference/renderer output to the requested grid (`snap_to_grid`), applies
  palette lock/upscale and reports the real `effective_native_size`,
  `native_grid`, `scale_factor`, `scaled_size`, `padding`, `canvas_size` and
  `crop_bbox`. Targets accept multiples of 16 from 256 to 5120; `palette=0`
  disables quantization; palette lock supports foreground-aware sampling,
  `mediancut`/`fastoctree`/`maxcoverage`/`libimagequant`, and ordered or
  Floyd–Steinberg dithering; opaque canvas padding uses the median border
  colour instead of black.
- **Limits and output contract.** `fluxibri/image_runtime.py` defaults to a
  4000-character prompt, 4096-pixel image side, 5120 target edge, 16 MiB
  reference image, 64 MiB reply and env-configurable `IMAGE_TIMEOUT`;
  `workers/apple-image/server.py` exposes `--steps`, `--guidance`,
  `--low-ram/--no-low-ram`, `--model-name`, `--max-edge` (up to 4096) and a
  32 MiB request body. Pixel-art cutouts default to binary 0/255 alpha
  (`binary_alpha` can disable this), report `crop_bbox`/`canvas_size`, and
  accept `include_legacy_cutout_alias: false` to omit the duplicate
  `cutout_b64_json` string. The control socket and Rust control client accept
  image replies up to 96 MiB. `outline` semantics are fixed and documented:
  `1=lineless`, `2=natural thin`, `3=crisp 1px dark`.
- **Memory and observability.** `workers/on_demand.py` adds loopback
  `POST /_fluxibri/unload` (200 idle, 409 active). The pixel-art launcher
  posts to the `:8090` and `:8094` proxies before rendering so idle
  vision/FLUX backends are evicted instead of stacking MLX heaps. Worker
  failures return structured JSON and `X-Fluxibri-Error-Code` (`oom_killed`,
  `timeout`, `segmenter_failed`, `gradient_fallback_ambiguous`,
  `empty_alpha_mask`, `reply_too_large`, `invalid_outline`, `invalid_target`,
  `invalid_reference`, `model_unavailable`, ...) with `stage` and bounded
  `detail`. Powergate records non-2xx 4xx worker replies as `client_error`,
  not `complete`. `pixelart-sdxl` is rejected and `capabilities.sdxl` stays
  `false` until a real SDXL weight/route exists; capabilities advertise the
  new ranges/options.
- **Why.** A PxlTshirt live run hit `outline=0` (a client bug, now documented
  with explicit error wording), but the real blocker was architectural:
  XPixel caps native grids at 96, so a 4096 PNG was a coarse 42× block
  upscale; target/reference/reply limits blocked 4000+ px output; duplicate
  base64 cutouts doubled payloads; and idle Gemma/FLUX heaps could trigger
  SIGKILL during Stage 3. The change makes the high-detail path available
  from existing Stage 2 references without pretending XPixel has a larger
  model, and makes failures and memory pressure observable.
- **Tests.** `tests/session/test_pixelart.py`,
  `tests/session/test_pixelart_worker.py`,
  `tests/session/test_image_runtime.py`,
  `tests/session/test_apple_image_worker.py`,
  `tests/session/test_on_demand.py`, and
  `powergate/test_server.py` (4xx outcome).
- **Limits.** This adds a deterministic grid-snap high-detail path, not a new
  prompt-driven 512-px generative model or bundled BiRefNet/BEN2/RMBG
  weights; a real segmenter is wired through the existing `--segmenter`
  command contract. No throughput or energy claim is made for larger
  renders, and physical output/printer acceptance remains with PxlTshirt.

## 2026-12-23 — Consolidate duplicate entry points, status text and URL policy

- **Shape.** The terminal audio client and the menu-bar app's audio bridge now
  parse the binary voice handshake, status, grant and error frames through one
  shared Swift module, `voice/client/Shared/VoiceProtocol.swift`; only their
  presentation stays local. The retired standalone entry points
  `voice/talk.sh`, the unused `bin/fluxibri.py voice()` wrapper and
  `FLUXIBRI_VOICE_DIR` are gone, so `fluxibri voice` and the session service
  are the single managed entry. The legacy Bonsai `make
  setup/status/start/stop/uninstall/serve` targets and the corresponding
  `scripts/setup.py --install` path are retired too; `workers/apple-text/`
  and its plist template remain as manual compatibility sources only.
- **Single presentation and policy.** `session.history` now includes
  `work_status_text` rendered by Python
  `fluxibri.presentation.format_work_status`; the menu-bar app displays that
  text instead of maintaining a second Rust formatter. Evidence URL safety is
  pinned by `tests/parity/source_url_cases.json`, which both Python
  `source_url` and Rust `browser_url` test; Python explicitly rejects
  multicast and special-purpose ranges that `ipaddress.is_global` alone
  allowed, and both sides accept globally routable IP literals while rejecting
  local/private/mapped-private addresses.
- **Host inventory.** Every Pi vision, Phonon, sanoTTS and tiny-voca-de unit
  runs the same resident proxy path `/opt/npu-vision/on_demand.py`;
  `install_pi_tts.sh` installs that copy and removes its old private
  `fluxibri-on-demand.py` duplicate. Resident Vosk `pi-asr.service` is checked
  as the documented exception. `scripts/check_ports.py` now validates public
  and backend ports, `deploy/hosts/*/install.json` file/unit references and
  the Pi proxy-path consistency, not only table membership.
- **Parity and test skew.** The stale Python-only `tests/parity/test_parity.py`
  was removed; `tests/parity/README.md` points to the shared policy fixture
  and the real Rust parity suites in `rust-gate/tests/`. Voice tests no
  longer set `CHAIN_HARNESS=chat` globally: the default Pi harness is used
  unless a legacy-runner regression explicitly selects `chat`.
- **Why.** The audit found two drifting wire implementations, dead voice and
  Bonsai entry paths, duplicated status/source formatting with divergent URL
  rules, a misleading parity test that never ran Rust, and voice coverage
  accidentally defaulting to the legacy runner. These changes leave one
  owner per behavior and explicit failure/parity checks for the boundaries.
- **Tests.** `make verify-local` (including `test-session`, scripts and Rust
  gate parity), `make verify-voice` (default and explicit legacy voice paths,
  native CLI build), `cargo test --locked --manifest-path app/Cargo.toml
  answer_sources::tests` and the app `--check-layout` pass; the Pi proxy path
  checker is covered by `scripts/test_check_ports.py`.

## 2026-12-23 — Per-message Copy and Share in the native app

- **Shape.** Every `Timeline` speech bubble owns two native borderless AppKit
  action buttons: Copy (`doc.on.doc`) writes that bubble's text to the
  general pasteboard, and Share (`square.and.arrow.up`) opens the system
  `NSSharingServicePicker` anchored to the button. Assistant bubbles keep
  their raw answer separate from the rendered Markdown/LaTeX and extend
  Copy/Share with the same sanitized source appendix as the existing Copy
  action; streaming voice updates and arriving sources update the action
  text. User, saved, status and error bubbles copy their own text. The
  existing footer Copy and Cmd+Shift+C remain the last-result/whole-
  conversation shortcut.
- **Why.** The footer Copy only held the latest answer or selected
  conversation, so earlier messages could not be copied from the native UI.
  Per-bubble actions also preserve Markdown and LaTeX source text verbatim
  even though the bubble renders formatting. Share uses the standard macOS
  sharing services and never adds a hosted path or stores shared content.
- **Tests.** `--check-layout` verifies each bubble's actions sit below the
  body and above sources, are active native buttons with icon and tooltip,
  and copy the bubble's own text for assistant answers with safe sources,
  consecutive user bubbles, saved conversations and streamed updates;
  snapshots include the action icons.

## 2026-12-23 — Resident Pi ASR fallback and repair of the voice path

- **Shape.** `deploy/hosts/pi5/pi-asr.service` runs `pi-asr.py` directly again
  instead of behind `workers/on_demand.py`; `pi-asr.py` now imports `os` for
  its `ASR_PORT`/`ASR_BIND` startup settings. `tests/session/test_pi_asr.py`
  exercises the script's `__main__` startup with a stub Vosk module and a
  configured loopback port. Other model and speech workers keep their
  on-demand lifecycle.
- **Why.** Measured 2026-12-23 on the Pi 5: Vosk `de-0.21` takes ~76 s to
  load from SD and bind its port, longer than the voice server's 20 s Pi ASR
  fallback deadline. The missing `os` import also made every fallback crash
  with `NameError` after loading the model. A user's second spoken turn hit
  local Parakeet returning empty, then fell into that broken Pi fallback and
  looked unresponsive; the resident service now answers a warm German WAV in
  0.53 s over Tailscale and 1.05 s over LAN with the expected transcript.
  Resident Vosk measured ~2.3 GiB RSS on the 15 GiB Pi.
- **Limits.** The first load after a Pi boot still takes ~76 s before
  `/health` binds, so the enabled service must start with the host. First
  voice turns can still pay on-demand brain cold start (the recorded turn
  waited 37.5 s on the Jetson route); the Pi fallback now fails or recovers
  explicitly instead of hanging after a crash.

## 2026-12-23 — Native Ask progress and Markdown/LaTeX answers

- **Shape.** `clients/control` adds `connect_with_progress` and
  `call_with_progress`; `call` still waits for the final receipt, while the
  menu-bar app now consumes `ask.output` events for `session.ask` and
  `session.ask_memory`, keeps complete lines and shows the latest three in
  the native status notice instead of a static "Working…". Assistant bubbles
  render Markdown through `app/src/markdown.rs` (headings, bold/italic,
  inline and fenced code, lists, quotes, rules, tables, links) and convert
  common LaTeX math through `app/src/latex.rs` (symbols, fractions, roots,
  scripts, accents) into AppKit attributed strings in `app/src/views.rs`.
  User bubbles stay plain and Copy still copies the raw answer plus sources.
- **Why.** The session API already streamed harness stderr progress, and
  Pi-side tool/dossier status lines existed, but the native client discarded
  every `ask.output` frame and showed only the opening label. Raw model
  output also left `**…**`, headings and `$E = mc^2$` visible as markup in
  the bubble.
- **Tests.** `clients/control` tests progress delivery before the final
  receipt and rejection of malformed frames; `app` unit tests cover Markdown
  blocks, inline styles, currency versus math, LaTeX conversion and progress
  line buffering; `--check-layout` verifies the notice replaces "Working…"
  and asserts rendered answers contain Unicode/rich forms without raw
  Markdown syntax, with snapshots including `rich-answer.png`.

## 2026-12-23 — Central operating, architecture and PRD guidance

- **Shape.** `AGENTS.md` now records the operating model, vertical-slice
  development strategy, parity/failure evidence rules, temporary-mode
  restoration, operator-artifact hygiene and a definition of done.
  `docs/operations.md` adds the change/rollback flow, benchmark protocol,
  model-directory/cache hygiene and credential incident handling;
  `docs/architecture.md` adds principles, the Python-to-Rust migration matrix
  and observability boundaries; `docs/prd.md` and `docs/vision.md` state the
  product thesis, quality attributes, release gates and prioritization.
- **Evidence.** Guidance reflects the 2026-12-23 fleet checks: temporary
  `dev-on` runs must end with `dev-off`; a 16 GiB Mac cannot fairly benchmark
  Gemma 12B MLX and SmolSwarm 9B together; cold-start on-demand requests can
  miss the 5-second context-count check; simulated power is not a real-plant
  acceptance. These are explicit open findings, not hidden assumptions.
- **Boundary.** These documents define process and product intent; concrete
  ports, schemas and runtime contracts still change only through dated
  decision records and tests.

## 2026-12-23 — Documentation archive and repository hygiene

- **Shape.** The stale fusion dossier moved to
  `archive/working-papers/fusion-dossier-2026-12-23.md` and was removed from
  the MkDocs navigation; `archive/working-papers/` marks historical papers as
  non-authoritative. Current status stays in `docs/architecture.md`,
  `docs/models.md`, `docs/operations.md`, `docs/decisions.md` and the
  changelog. `Makefile` gained `verify-rust` and includes it in
  `verify-local`; `.gitignore`, `.gitattributes` and `.editorconfig` cover
  Rust/Python build outputs, coverage/profiling data, local agent state and
  line-ending/binary handling. The T14s FastRPC patches live under
  `deploy/hosts/t14s/patches/`.
- **Boundary.** Archived papers are retained for history, not cited as
  current contracts or measured claims. The Rust gate remains experimental
  and Python Powergate stays the production authority.

## 2026-12-23 — Rust Powergate modules complete + model-agnostic design

**Decision.** The Rust scaffold includes preliminary config, fleet,
routing, policy, circuit-breaker and inflight modules. Their presence does
not establish feature or behavioral parity with Python Powergate.

**Boundary.** Python remains the reference and production authority. Parity
and performance must be measured for each implemented contract before a
cutover; no memory or latency reduction is claimed here.

## 2026-12-23 — Dynamic max_inflight wired into the Python gate + Rust env config

**Decision.** `powergate/dynamic_inflight.py` mirrors
`rust-gate/src/dynamic_inflight.rs` and is now used by the `/channels`
output (`max_inflight`) and by the swarm worker construction, so the
effective inflight limit follows measured latency. The Rust gate also
loads `powergate.env` (KEY=VALUE) for `POWERGATE_BIND`, `POWERGATE_PORT`,
`POWERGATE_MODE`, `CHANNELS_JSON`, `POLICY_JSON`, and `ENERGY_ENDPOINT`;
real environment variables win. A fused dossier
`archive/working-papers/fusion-dossier-2026-12-23.md` records earlier
migration notes and is archived.

**Why.** Dynamic limits can use observed latency. Configuration and output
parity between the two gates require independent verification.

**Boundary.** The Python gate remains the reference; the experimental Rust
scaffold does not yet expose the production HTTP contract.

## 2026-12-22 — Rust fleet parity and voice session grants

- **Shape.** `rust-gate/src/fleet.rs` now matches the Python/Lean fleet
  scheduler contract: exact eligibility (including image exclusivity and
  voice I/O yield), rejection reasons, total-order scoring, slot counts,
  bounded auto-concurrency, quarter-watts rounding, and the EWMA latency
  tracker with decay. The gate also holds the continuous voice lease and
  exposes `POST /v1/session`, `POST /v1/session/renew`,
  `POST /v1/session/end` and `GET /v1/session/{grant}` with the same
  bypass, freshness, adaptive-tier, single-session, expiry and revocation
  behavior as Python. `/power` reports live voice busy/image/fit state, and
  `/channels` reports the live voice busy flag.
- **Evidence.** `rust-gate/tests/fleet_parity.rs` compares scheduler output
  and latency tracking against `powergate/fleet_scheduler.py` over a
  generated grid and fixed-clock samples. Rust tests cover the voice lease,
  HTTP lifecycle, bad requests, single-session refusal, adaptive tiers and
  stale-signal refusal with headers; a local end-to-end run matched the
  Python gate's session lifecycle.
- **Boundary.** Inference proxying, model-slot acquisition, context counting,
  network profile substitution, full `/channels` inventory shape and
  `/v1/models` routing remain unimplemented. Python Powergate stays the sole
  production authority; the isolated experimental guard (`--experimental`,
  loopback only, refusing port `8091`) remains in force.

## 2026-12-22 — Optional Pokka speech experiment

- **Shape.** `workers/pokka-tts/server.py` adapts a locally provisioned,
  explicitly selected Pokka Q8 bundle to the existing WAV speech-worker
  contract. It serves only the German male preset `DE-M`, refuses incomplete
  synthesis, and cannot download a missing model during operation. Other
  speech workers retain their existing voice choices. No model or runtime
  package is stored in Git.
- **Evidence.** An isolated Apple M2 Pro test used `pokka-tts` 1.0.4,
  the Mini Q8 bundle at `b446ce463298e0b45565b8885c6ab5d74b5e141e`, and
  Metal. The model loaded in 0.77 s; a warm local HTTP request returned a
  3.43-second German WAV in 0.11 s. A separate three-run warm synthesis
  median was 0.14 s for 8.79 seconds of audio. These are small local
  measurements, not a listening study, streaming benchmark or energy test.
- **Boundary.** This is an isolated experiment, not a new default or a
  provisioned voice service. Powergate remains responsible for voice grants;
  target-hardware readiness, power draw, quality and on-demand lifecycle must
  be qualified before connecting it to a managed voice session. Pokka and its
  bundled voices have separate attribution requirements, documented with the
  worker.

## 2026-12-22 — Rust gate real telemetry and production config schema

- **Shape.** The experimental Rust gate now reads the configured plant
  exporter with JSON/epoch/ISO timestamp decoding, `ENERGY_TTL` caching,
  `ENERGY_STALE_MAX` freshness, monotonic source checks and a bounded sampled
  trend. Invalid, old, future, backwards or unreachable signals are marked
  stale and fail closed. Its config loader accepts the production channel
  schema (params, headers, forced tool params, context window/counter/margin,
  session base, host group, on-demand, text-only), model aliases, model pools
  and `POLICY_JSON` validation, and resolves routes in the same order as
  Python. `/power` now reports the real signal, policy decision, freshness,
  energy meter snapshot, trend, and baseline voice/vision verdicts.
- **Evidence.** `rust-gate/tests/telemetry_parity.rs` compares telemetry,
  timestamps, forecast, voice/vision/freshness policy, and the example
  workstation env configuration against the Python modules. A local
  end-to-end run against a fixture exporter matched Python `/power` in both
  `off` and `on` modes; when the exporter stopped, both gates failed closed
  with `stale power signal`.
- **Boundary.** Python Powergate remains the sole production authority. The
  Rust gate still lacks inference proxying, reservations and voice grants,
  session endpoints, context counting, network profile substitution and the
  full `/channels` inventory shape. It refuses port `8091` and non-loopback
  binds and requires `--experimental`.

## 2026-12-22 — Rust fleet status migration

- **Shape.** `fluxibri-control fleet SOCKET` calls the local session service's
  read-only `workspace.fleet` method and returns its JSON snapshot. The
  session service consults the configured Powergate only; it does not contact
  workers or wake models for this call. Worker and session readiness remain
  unknown unless independently verified. Gate-reported inflight and last
  outcome fields are observations, not proof of present worker health.
- **Boundary.** This is an incremental client migration, not a Rust gate
  cutover or a remote administration service. Release stamps, OS updates,
  firmware, and inferred host/channel membership are outside this snapshot.
  A restart or deployment needs an atomic maintenance/drain contract before
  it can safely be automated; a momentary zero-inflight value is not a lock.

## 2026-12-22 — Opt-in Webxtract article experiment

- **Shape.** `FLUXIBRI_WEB_EXTRACTOR=webxtract` enables an optional local
  Webxtract 0.0.2 article candidate in the shared web-tool path, including
  rich-source article reads. The existing public-URL, redirect, input-size,
  citation and untrusted-source boundaries remain. The adapter uses only the
  installed package's checkpoint and falls back on missing or incompatible
  dependencies, non-articles, short results or errors. No weights or new
  packages are placed in Git and Powergate does not load the extractor.
  `scripts/compare_web_extractors.py` compares operator-provided snapshots
  offline against both existing extractors. pi-swarm members do not currently
  inherit the shared `web_fetch` bridge. A fetched page retains its accepted
  or declined candidate locally so a later rich-source read does not run
  Webxtract again; different requests do not share a page cache.
- **Evidence.** A small exploratory Mac ARM64 run with Python 3.12.16,
  Webxtract 0.0.2 from upstream commit `6946305` and Trafilatura 2.4.0 used
  six public-page snapshots; five had ten manually selected content and ten
  noise markers. Webxtract returned 7/10 content markers and 3/10 noise
  markers; Trafilatura returned 8/10 and 0/10, while the stdlib fallback
  returned 10/10 and 5/10. Two index pages gave Webxtract only 7–9 characters
  and are redirected to fallback by the prototype. Warm per-page Webxtract
  timings were slower on five of six snapshots; these checks are not a
  statistically representative or independently held-out quality benchmark.
  The same snapshots on a Pi 5 (aarch64, Python 3.13.5, one BLAS/OMP thread)
  produced identical marker outcomes; warm medians for Webxtract versus
  Trafilatura ranged from 16.5/7.3 ms on IANA to 413.4/147.6 ms on the
  Wikipedia snapshot. The sixth, index-page result was faster but nearly
  empty. Imports, network access and Trafilatura's separate metadata pass are
  outside these timings. No electricity or model-token measurements were
  made. The measurements compare raw outputs, not the bridge's non-article and
  short-result fallback or the end-to-end search path. The runner bounded
  inputs at 400,000 bytes without recording truncation; the original snapshot
  sizes were not retained, so its findings cannot establish performance on
  complete pages. Index pages are outside the extractor's article-focused
  scope. Upstream's reported JavaScript benchmark and these Python timings
  are not directly comparable. Default routing and the existing extractors
  therefore remain unchanged.
- **Request reuse.** An isolated Mac ARM64 test with Python 3.12.16 and the
  pinned extractor compared the previous repeated-extraction path with the
  request-local reuse on identical saved pages. Seven warm runs without
  network or DNS gave a median of 60.08 to 30.59 ms on an article and 43.05
  to 27.69 ms on an index using fallback; excerpt and rich-source outputs
  matched. Two pages do not establish general speed or extraction quality.
- **Tests.** `harness/test_tools.py`, `tests/session/test_webxtract_bridge.py`,
  `scripts/test_compare_web_extractors.py`.

## 2026-12-22 — Swarm recommendations require review

- **Shape.** `swarm adjust` reports heuristic lessons for review; `--apply`
  returns a nonzero status when recommendations exist because no application
  path has been implemented. Missing tool names in lessons do not imply that
  those tools are unused. The swarm-specific `select_tools` helper remains
  unwired; no automatic removal or policy change follows from it.
- **Why.** An unapplied suggestion must not be reported as an applied change,
  and a count of lessons is not independent evidence that a budget, team size
  or tool catalog should change. Adjustment-analysis failures are logged by
  type without logging private lessons.
- **Tests.** `harness/test_swarm.py`.

## 2026-12-22 — Independent power verdicts and local diagnostics

- **Shape.** The solar-status job and `power_status` tool share strict
  per-capability verdict extraction; an invalid source, age, status or verdict
  stays unknown. The tool reports text, vision and voice separately and labels
  simulation and development mode. Its two-fixture comparison now checks the
  updated tool as well as the standalone job. The on-demand proxy requires a
  successful health response before forwarding, sends no body for HEAD and
  closes a truncated response instead of sending a second HTTP response.
  Gate and proxy logs exclude query strings; gate text fields escape control
  characters and session identifiers are masked. The validated gate request
  ID is forwarded to the worker in `X-Request-ID` and `X-Fluxibri-Request`;
  the on-demand proxy logs this ID without logging the target. Statistics treat an unknown
  energy source as unknown, reject an invalid time window and skip malformed
  measurements instead of counting them as exporter samples. Missing request
  verdicts and unconfirmed voice releases are counted separately from refusals
  and confirmed releases.
- **Why.** A text grant is not a vision grant, and neither an HTTP error page
  nor an unidentified source proves a worker or plant is ready. Diagnostics
  must not introduce false availability measurements or leak query values.
  Existing historical samples without recorded provenance cannot be corrected
  retrospectively. These checks do not prove physical energy use.
- **Tests.** `harness/test_solar_status.py`, `harness/test_tools.py`,
  `tests/session/test_on_demand.py`, `powergate/test_server.py`,
  `scripts/test_stats.py`.

## 2026-12-22 — Pixel-art cutout refinement and loading responses

- **Shape.** Configured segmentation or a supplied mask refines XPixel alpha
  on the native sprite before enlargement. The workstation launcher enables a
  bounded light-gradient fallback only for entirely empty or opaque XPixel alpha;
  unsuitable backgrounds fail instead of producing an opaque cutout. The
  heuristic is not semantic segmentation and may remove similarly coloured
  edge-connected subject pixels. XPixel retains its 12–96 requested-size cap
  and its own area limit. A worker HTTP 503 with JSON `detail.code` equal to
  `model_loading` is surfaced in `X-Fluxibri-Error-Code` and recorded as a
  neutral circuit outcome; unrelated 503 responses remain failures.
- **Why.** XPixel's alpha and a configured segmenter need to compose; an opaque
  alpha alone is not evidence that a background was removed. Its installed
  lattice and precomputed prompt cache do not support claiming a larger native
  grid. A loading worker is not necessarily a failed worker. The current
  on-demand proxy waits synchronously and does not itself emit this state.
- **Tests.** `tests/session/test_pixelart_worker.py`,
  `tests/session/test_pixelart_gradient.py`, `powergate/test_server.py`.

## 2026-12-22 — Offline skill contracts and gated comparison

- **Shape.** Seven curated tasks across the three household skills live next to
  their instructions. `harness/skill_eval.py` runs their reference actions
  against synthetic sources and a temporary notebook, rejecting a task unless
  its reference passes and a no-op fails. Optional paired Pi trials route
  through local Powergate with a restricted fixture tool bridge and no shell.
  The verifier checks observable fixture outcomes; it does not execute
  generated programs or change production routing.
- **Why.** A loadable Markdown instruction alone does not demonstrate that a
  workflow was completed. These tasks exercise specific source, note and wiki
  contracts without accounts, network access or model weights. A small
  fixture suite is not a general evaluation of prose quality or model safety.
- **Tests.** `harness/test_skills.py`, `python3 -m harness.skill_eval`.

## 2026-12-22 — Provenance and bounded recall for working context

- **Shape.** New facts record their trust and source. Verbatim user-directed
  writes and reviewed changes are distinct from unverified model or swarm
  observations; unknown older records stay `legacy`. Unverified writes cannot
  retire other facts. Review remains the explicit path for promoting a
  proposal. Recall labels evidence, prioritizes trusted matching entries and
  packs complete records into a UTF-8 byte budget shared with Ask conversation
  context. The journal and all historical versions stay durable; OKF fact
  exports omit unverified observations. Ask, Voice, the scheduler and swarm
  receive instructions to treat recalled observations as data.
- **Why.** A model-generated memory or tool result must not silently revise a
  user statement, and a long or multibyte recall must not exceed the configured
  working-memory byte allocation. The byte estimate is not an exact model
  tokenizer and does not limit the whole prompt. Model obedience to labels is
  not guaranteed by the storage boundary.
- **Tests.** `harness/test_memory.py`, `harness/test_memory_compiler.py`,
  `harness/test_tools.py`, `harness/test_scheduler.py`, and
  `scripts/memory_panel.py`.

## 2026-12-22 — A bounded job model for solar status

- **Shape.** `.agents/skills/solar-status/` holds a versioned map, knowledge
  and a skill description. `python3 -m harness.solar_status` uses the existing
  Powergate client to report independent capability verdicts without a model.
  Unknown or malformed responses fail closed. An explicitly requested review
  records a dated simulation or development-mode observation in the
  existing journal, then uses the existing individual memory approval path.
  Observations never change the map, policy, or executable code automatically.
  The command is explicit; it does not yet replace normal conversational
  routing or automatically fall back to a model for unknown states.
- **Why.** This is one inspectable job and a test of evidence and review, not a
  general self-modifying agent. The map contains no household telemetry. A
  two-fixture comparison checks vision-verdict reporting against the
  existing tool text; it does not measure learned skill quality or energy.
- **Tests.** `harness/test_solar_status.py` covers independent verdicts,
  unavailable and invalid inputs, journal failure and retry, and review.

## 2026-12-22 — T14s adds an on-demand multi-session NPU lane for Qwen3-8B

- **Shape.** `fluxibri-npu-8b.service` adds a second Hexagon NPU lane on the
  T14s: public `:8098` proxy (backend `:18098`), `on_demand: true`, 900 s idle,
  operator-provisioned `Qwen3-8B-Q4_K_M` at
  `~/models/qwen3-8b-q4_k_m/Qwen3-8B-Q4_K_M.gguf` and launcher
  `~/llama.cpp/abmod/qwen3-8b-npu-server.sh`. The launcher runs three virtual
  HTP sessions with layer split (`GGML_HEXAGON_DEVICES=3`,
  `--device HTP0,HTP1,HTP2 -ts 3,3,2 -sm layer`), `GGML_HEXAGON_MBUF=",256M"`,
  `GGML_HEXAGON_HOSTBUF=0`, `--no-host`, q8_0 KV, `-ub 128`, `-t 2`, `-c 16384`.
  Powergate channel `t14s-npu` (`qwen3-8b`) uses `draw_w: 20.0` as a
  conservative uncalibrated estimate, `max_inflight: 1`, `context_window:
  16384`, and `enable_thinking: false` defaults. Both NPU launchers start one
  shared `cdsprpcd` with `setsid` only when it is absent, so an on-demand stop
  of one backend does not kill the daemon for the other lane. LFM3 stays the
  fast small lane (`:8087`); Qwen4-35B-A3B stays the on-demand CPU lane
  (`:8089`). The new channel is explicit (`qwen3-8b` or
  `t14s-npu:qwen3-8b`) and is not added to the default `fleet` or `quiet`
  alias.
- **Why.** The HTP v73 can execute more than LFM3-1.7B, but each FastRPC
  session has a 32-bit IOVA window of about 3.5 GiB usable. On the existing
  `llama.cpp` ARM64 build, Qwen3-8B Q4_K_M measured 7.79 tok/s decode and
  352 tok/s `pp128` with 16k context across three sessions (cold start
  7.1 s); Q3_K_M measured 8.80 tok/s and 390 tok/s with 32k context. The
  larger 8B lane gives the T14s a stronger NPU model on demand without
  replacing LFM3 or pushing 27B+ models onto the NPU. Qwen3-4B Q4_K_M also
  worked in one session at 18.31 tok/s decode and 601 tok/s `pp128` with 8k
  context, but 16k failed mapping and 8B was the more useful quality step.
  Using `GGML_HEXAGON_HOSTBUF=0` and `--no-host` was necessary: CPU-assigned
  tensors otherwise filled the session IOVA and caused `fastrpc_mmap failed`.
- **Limits.** Model weights and launchers stay operator artifacts outside
  Git; the installer only installs the unit, and the first request fails
  until the pack exists. Qwen3-8B Q4_K_M at 32k context still fails mapping
  (use Q3_K_M if 32k is required). LFM3 and the 8B lane can coexist and were
  verified together, but share the same physical NPU and contention under
  simultaneous load is not qualified. Qwen4 CPU and the 8B lane loaded
  together on the 30 GiB host with about 11 GiB available; that is not a
  guarantee for concurrent long contexts. Failed mappings can wedge the DSP
  and leave memory held until remoteproc reset or reboot.
- **Tests.** `scripts/test_release_audit.py` (unit contract and install
  profile), `tests/session/test_on_demand.py`, live T14s checks for
  `/healthz`, wake/stop, German answer, tool call, LFM3 coexistence and
  Powergate routing (`t14s-npu`, HTTP 200).

## 2026-12-22 — Gate explains per-capability verdicts and observed channel health

- **Shape.** `/power` now carries a `vision` block (`allowed`, `reason`,
  `code`, `model`, `surplus_w`, `min_surplus_w`, `retry_after_s`) whenever a
  vision channel is configured, matching the existing `voice` block. The
  top-level `decision` stays the text verdict for the requested class. Power
  refusals keep `error.type=power` and add the machine-readable `error.code`
  (`insufficient_surplus`, `background_wait`, `stale_signal`,
  `power_deferred`), `error.retry_after_s`, and the response headers
  `X-Fluxibri-Error-Type: power` and `X-Fluxibri-Error-Code`. `/channels`
  keeps `circuit_open` as breaker state and adds `circuit_failures`,
  `last_outcome` and `last_status` from the last observed upstream answer;
  fleet `online` checks treat an observed upstream error as offline even
  before the breaker opens. `/channels` still never contacts a worker.
- **Why.** Simulated or battery-buffered text can be allowed while vision is
  refused by its own forward-pass threshold, which looked like a
  contradiction when `/power` only showed the text decision. Clients also
  need a stable code and `Retry-After` without matching prose, and operators
  need to distinguish "breaker has not tripped yet" from "worker answered".
  The energy policy, including the independent vision threshold, is
  unchanged; development mode without admission limits remains
  `POWERGATE_MODE=off`.
- **Tests.** `powergate/test_policy.py`, `powergate/test_server.py`.

## 2026-12-22 — Model workers sleep and wake on demand

- **Shape.** `workers/on_demand.py` is a stdlib-only HTTP proxy that stays on
  the channel's public port, answers `/health`/`/healthz` without loading a
  model, starts the configured backend command on the first request, waits for
  readiness, forwards requests and streaming responses, and stops the backend
  process group after an idle window (default 900 s; audio workers 1800 s).
  On the workstation it wraps the MLX text/vision backend (`:8090` → `:8290`),
  MFLUX image (`:8094` → `:8294`), GGUF swarm (`:8095` → `:8295`) and pixel-art
  (`:8096` → `:8296`); `scripts/setup.py` installs the relevant LaunchAgents
  when the worker/model is present. On remote nodes it wraps Jetson llama
  (`:8080` → `:18080`), Pi AX650 vision (`:8082` → `:18082`), Pi ASR/TTS
  (`:8086`/`:8185`/`:8186` → `:18086`/`:18185`/`:18186`), and T14s Hexagon
  (`:8087` → `:18087`) and Qwen4 (`:8089` → `:18089`) units. Backend ports are
  loopback-only and documented in the architecture port table.
- **Why.** Every model becomes reachable on request without keeping multi-GB
  weights and accelerators resident between uses; the first request pays the
  cold-start latency, later requests reuse the warm backend, and an idle
  worker returns RAM/GPU/NPU capacity to the laptop. Powergate still decides
  whether a request is admitted; the proxy never overrides a verdict and the
  `/health`/`/healthz` probe does not wake a sleeping model.
- **Tests.** `tests/session/test_on_demand.py`, `scripts/test_launcher.py`,
  `make verify-local`.

**tiny-voca compatibility.** The Pi installer also wraps tiny-voca on its
existing public port. `/healthz` reports proxy state without waking it;
`/health` wakes and forwards to the worker so existing release checks retain
their version information. The installer places the proxy alongside the
worker and uses a loopback backend port 10000 above the public port.

## 2026-12-22 — DeskDive desktop bridge routed through Powergate

- **Shape.** `fluxibri/desktop.py` integrates DeskDive (`v0.4.2`, separate
  MIT/Apache-2.0 binary) as an optional bridge instead of vendoring it or
  adding a cluster controller. `fluxibri desktop setup|status|doctor|config|
  run|ui|daemon|session|mcp` owns a private `~/.fluxibri/deskdive.toml` whose
  Brain role calls Powergate's OpenAI-compatible endpoint with `fleet` and
  `X-Job-Class: interactive`; speech stays disabled and decide/motor/verify
  stay local, preserving no hosted fallback and DeskDive's local Confirm gate.
  `fluxibri desktop mcp` serves DeskDive's six active desktop tools over stdio
  separately from the read-only `fluxibri mcp` server; the latter gains
  read-only `fluxibri_desktop_status` through `desktop.status`, also included
  in session diagnostics and the Mac app Diagnostics panel. The binary is
  installed by the operator from the pinned release with checksum
  verification, never downloaded or patched by Fluxibri. Small VMs remain an
  optional operator-managed Linux X11 host, not a Fluxibri control plane.
- **Why.** DeskDive adds local screen observation and pointer/keyboard control
  with a local safety gate. Routing its model roles through Powergate keeps
  energy admission and local-only inference central, while keeping the
  read-only status MCP contract intact.
- **Tests.** `tests/session/test_desktop.py`, `scripts/test_launcher.py`,
  Rust `clients/control` MCP tests, and `cargo check` for `app/`.

## 2026-12-22 — Central implementation guide and shared client surfaces

- **Shape.** `docs/integration-guide.md` is the single entry point for
  integrators: guide map, layer boundaries, Powergate refusal codes, on-demand
  cold starts, `/channels` semantics, client state machine, the PxlTshirt image
  client checklist, where-to-change map, CLI/MCP/app surface map, and
  verification/rollout steps. `fluxibri --help` is rendered from one grouped
  command catalogue instead of a flat docstring. The shared
  `fluxibri.power.workspace_power()` projection now keeps the `vision` block
  and refusal `code` fields, so `fluxibri status`, TUI, the Mac app diagnostics
  and MCP `fluxibri_status` report the same vision verdict; the Mac app
  Diagnostics panel and TUI status view show vision readiness explicitly.
- **Why.** Clients, operators and coding agents had to stitch the same
  contract together from several pages, CLI help, MCP descriptions and UI
  labels. One central guide plus one shared status projection keeps refusal
  handling (`insufficient_surplus` as a queue state, not `upstream_error`) and
  on-demand worker expectations consistent across surfaces. No energy or
  admission policy changed.
- **Tests.** `scripts/test_launcher.py`, `tests/session/test_shared_core.py`,
  `scripts/test_check_links.py` via `make verify-local`.

## 2026-12-22 — Rust Powergate scaffold

**Decision.** `rust-gate/` is an experimental Rust scaffold, not a
drop-in replacement for the production Python Powergate. It does not yet
read real energy signals, implement the production channel schema, proxy
inference, or manage grants. It may run only as an explicitly requested,
isolated experiment and must not serve household traffic.

**Why.** The port is intended to explore Rust for this role. Earlier claims
of equivalent HTTP behavior and specific memory or latency improvements were
not supported by the implementation or reproducible measurements.

**Boundary.** Python Powergate remains the sole production authority until
the Rust implementation passes contract, safety, failure and interoperability
tests against it. An experimental health response does not imply readiness.

## 2026-12-19 — Unified media worker contracts, Sand3D HTTP renderer, and cutout layers

- **Shape.** Media workers now share one inspectable contract (`/healthz`,
  `/v1/models` with `capability`, `operations`, `pipeline`, and `capabilities`),
  and named pipelines (`fluxibri/pipeline.py`) model both pixel-art
  (`palette_lock -> nearest_upscale -> cutout_alpha`) and 3D tasks
  (`source -> render -> validate -> publish`).
  - `workers/sand3d/server.py` (`:8097`) wraps the existing locked-down Docker
    renderer (`render_local.py` + `protocol.py`) behind `POST /v1/renders`
    with bounded concurrency (`429` + `Retry-After`) and without relaxing any
    sandbox or GLB/PNG validation limit. `model3d.renderer_url` configures the
    HTTP worker alongside the legacy `model3d.renderer` CLI/SSH adapter (mutually
    exclusive).
  - `workers/pixelart/server.py` (`:8096`) supports `/v1/images/generations`,
    `/v1/images/edits`, and `/v1/images/sprite-sheet`, accepts a pluggable
    `--segmenter` or caller-supplied `mask`, and emits separate 4-channel RGBA
    cutouts in `data[0].cutout_b64_json` and `data[0].layers.cutout` while
    preserving the primary `data[0].b64_json`. When no mask or segmenter is
    configured, no cutout layer is fabricated and `capabilities.cutout` stays
    `false`.
  - Powergate routes any `/v1/images/*` path as the `image` capability, lists
    configured `image` channel models on `GET /channels`, and keeps admission
    and energy accounting exclusively in the stdlib gate.
- **Why.** Replaces ad-hoc SSH/CLI orchestration for 3D rendering with a
  single-purpose, inspectable worker service and aligns image/cutout responses
  with downstream image consumers without hardcoding product
  logic in Powergate or Fluxibri.
- **Tests.** `tests/session/test_sand3d_worker.py`,
  `tests/session/test_model3d.py`, `tests/session/test_pixelart_worker.py`,
  `tests/session/test_pipeline.py`, `tests/session/test_image_runtime.py`,
  `powergate/test_routing.py`, and `powergate/test_server.py`.

## 2026-12-18 — Documentation and vision updated for multi-agent swarm experience

- **Shape.** Vision and architecture documentation updated to include
  multi-agent swarm work, experience extraction (P0), harness library (P1),
  and contrastive probe (P2). The `.gitignore` now covers swarm run
  artifacts (`.pi/swarms/`, `swarm/`). A comprehensive dossier
  (`dossier-swarm-node-behavior.md`) documents real swarm behavior across
  heterogeneous nodes, routing decisions, and observed failure modes.
- **Why.** The swarm has run multiple real coding tasks with verified
  coordinator/worker/verifier handoffs. The experience extraction and
  harness library are shipped and tested. Documentation must reflect the
  current state, not the pre-swarm architecture.
- **Tests.** `make verify-local` green (428 harness, 230 scripts, 172 session,
  10 ACP, 5 swarm).

## 2026-12-18 — P4: strategic tool selection from the existing catalog

- **Shape.** `fluxibri.task_profile.select_tools()` (aliases `strategic_tools`,
  `strategic_tool_selection`) and `harness.swarm.select_tools()` provide
  selection helpers over the existing catalog. The latter is not connected to
  swarm execution; see the 2026-12-22 review decision above. No new tool is
  created by either helper.
- **Why.** Offering the full catalog to every turn invites unused tool calls
  and tool errors. Selecting from tools that already exist keeps the gate
  and catalog as the single source of truth.
- **Tests.** `harness/test_task_profile.py`, `harness/test_swarm.py`.

These records explain the choices behind the inference layer and its
reference deployment. The [architecture](architecture.md) describes the
current shape; individual records keep the context in which a decision was
made.

## 2026-12-18 — The harness decides whether a task is a team; the model does not

**Decision.** A request that names two or more files is a team request, and
the harness starts the team itself:

```bash
python3 -m harness.swarm run --goal "<task>" --folder . --budget 1800
```

A request that names one file is one agent's job and the harness refuses
the team with that reason. The threshold lives in the harness
(`harness/swarm.py`, `is_team_task`), not in a prompt.

- **The measurement that decided it.** A rule in `AGENTS.md` telling the
  agent to start a team for several independent files did not make the
  local model start one: given a task with two files and their two tests,
  the agent changed `alpha.py`, `beta.py`, `test_alpha.py` and
  `test_beta.py` on its own and never opened a board. A model that reads
  the task weighs doing it alone and usually wins, because doing it alone
  is one agent, one context and no merge.
- **Why the harness.** Forming a team is a cost decision: parallel members,
  separate worktrees, a merge, a verification. The agent that would form
  it is also the agent that would profit from not forming it, and a
  request in a prompt is a request, not a rule. The threshold is two
  named files: enough to be two pieces, few enough to stay honest.
- **The strong nodes first for a team.** `fleet` is ordered by strength for
  everyday answers and keeps the local 9B first; a team needs a worker that
  holds a plan, so the `quiet` alias puts the T14s 35B first, the Jetson
  second, and the local 9B last. A team run uses `--model quiet`. The
  routing stays with the gate: the alias is a name in `MODEL_POOLS_JSON`,
  not a second door.
  A worker's context is the real limit: `t14s-cpu` declares 8192 tokens
  and silently truncated a 20k prompt to 4031 (measured), while a team
  member carries 100+ messages. The T14s must serve a larger window before
  it can host a team member for long.
- **The harness plans the pieces, the coordinator runs the team.** One
  turn at the gate splits the task into one piece per file; the harness
  writes the plan and starts the run. Asking the coordinator to plan
  instead cost fifteen minutes and seven model calls before the board even
  existed, while the planning turn took 9.4 seconds and returned exactly
  one instruction per file. The harness never writes the briefs itself: a
  brief written from the goal alone ("do the work the goal asks for this
  file") made a member write the whole goal into the first file it owned.
  The same reason makes the brief name its member: a member wakes up only
  when a post names it.
- **The limit of the signal.** The threshold counts named files. A task
  that needs a team without naming a file ("split the gateway") is not
  recognised, and the developer stays in charge there. The count is a
  lower bound for the automatic case, not a proof of independence.
- **What stays with the gate.** The team sends the `fleet` alias; the gate
  picks the worker. The load test showed the alias fallback working: 41
  requests on the local worker, 7 on the T14s while the local slots were
  busy, all with status 200.

**Tests.** `harness/test_swarm.py` covers the file count, the refusal for
one file, the plan the harness builds and the board it reads back;
`harness/test_swarm_prompt.py` covers the rules the members rely on.

**Recursive harnessing from execution (2026-12-18).** Fluxibri's swarm
now reflects on each finished run and writes the lessons into the household
facts, keyed to the run. This experience extraction is a simplified
observation mechanism, not Harness2's Propose-Probe-Compose loop: the board
is the execution record and the sign-off and silent/noisy members are the
supported observations. `harness/swarm.py` gained `reflect`,
`record_reflection`, and a `reflect` subcommand; `run_swarm` calls
`record_reflection` on every finished run. The harnessing-level half
(updating the improvement mechanism itself) stays manual until the
experience library has enough entries to learn from.

**Dossier quality and code consolidation (2026-12-21).** Dossier generation
now requires source URLs (`[Quelle: URL]`) in every factual claim, adds a
Sources section to the final markdown, and warns when sections lack URLs.
The system prompt emphasises citation, tables and Mermaid diagrams. Hardcoded
gate URLs in `harness/swarm.py` were replaced with `DEFAULT_GATE_URL` from
`fluxibri.config`. Custom Mermaid and source-verification helpers were removed
in favour of community-standard tools (Mermaid CLI, Pandoc, urllib). The
`ImageQueueError` exception gained a `.message` attribute for API-handler
compatibility. The sessiond now runs the latest code after merge to main.

## 2026-12-17 — One gate, one place for routing: the alias replaces the second door

- **Shape.** `MODEL_POOLS_JSON` gains an `aliases` object: a client asks
  for one name (`fleet`) and the gate answers with the strongest worker of
  that group that the granted watts pay for; the remaining members are the
  fallback in the order they are listed. A tier pool shares the load
  between workers of the same kind, an alias keeps its order. The
  allowance follows the same rule: the policy budget is a ceiling, so a
  worker whose window is smaller than the grant gets the room that is left
  (`X-Power-Tokens` says how much) instead of a refusal it could have
  served. The gate refuses only when the prompt alone leaves no room.
  `harness/compare.py` asks the gate's channel table for its candidates
  instead of keeping a second list of models.
- **Why.** A team should not have to know which machine is up, and the
  routing decision belongs to the gate. A separate router in front of the
  gate would be a second door: it would decide without an energy verdict,
  it would repeat the pool logic the gate already has, and it would hand a
  team to a small model because it was next in a rotation. The alias keeps
  one door and one place where a worker is chosen.
- **Rejected.** A swarm router as its own service on `:8093`: same
  function as the gate's pool, weaker rules, one more level. Rotation by
  order instead of by strength: a team stalled on a 2B model because the
  round-robin handed it one.
- **Tests.** `powergate/test_config.py` (alias validation), 
  `powergate/test_server.py` (the alias answers with its first free
  worker, falls back when the first is busy, and the window fix serves the
  room that is left), `harness/test_compare.py` (candidates come from the
  gate). `make verify-local` green.

## 2026-12-17 — Multi-agent work rides the same gate; the budgets grow with it

- **Shape.** New `workers/gguf-text/` (llama.cpp GGUF worker on `:8095`):
  gentle default of 2 slots × 32,768, batch profile 4 × 65,536 opt-in via
  `GGUF_SLOTS`/`GGUF_CTX`. New `smolswarm/text` channel advertising
  `smolswarm-9b`, `draw_w: 35` (same host and decode class as the MLX worker
  on `:8090`), whose `params` set `enable_thinking=False` — the model's own
  contract; caller fields win. Completion budgets grow with the work: small
  256→512, large 512→2048, batch 1024→8192, validation ceiling 4096→32768.
  `pi-swarm` (Pi extension) coordinates the local team; the Pi model tables
  gain the alias, both providers still point at the gate.
- **Why.** The swarm pilot (SmolSwarm-9B) and any dossier work make
  multi-thousand-token turns; the old caps cut every answer to a paragraph.
  Behind the gate, each member call keeps the energy verdict and the ledger,
  and a waiting member makes no model call at all — the swarm is bursty
  batch work, not permanent load.
- **Watt envelope is routing, the verdict is permission.** The integration
  tripped `keep_named` twice: a named channel above the granted watts
  (60 W nominal against 35 W granted) is refused, and the fall-through to an
  unreachable worker surfaced as `context_unavailable`. Both times the gate
  was right; the channel now declares a measured envelope instead of the
  rule being weakened.
- **Measured (M2 Pro, 16 GB, `SmolSwarm-9B-Mixed-Q4_K_XL`, llama.cpp).**
  Serial decode 16.1 tok/s median; two parallel members reach only 16.5 tok/s
  aggregate — slots buy no throughput on this host, so the batch profile is
  opt-in and the workstation default stays gentle. `enable_thinking=False` is
  mandatory (otherwise the cap is burned silently and `content` is empty).
  `/v1/chat/completions/input_tokens` verified for the gate's context check.
- **Tests.** Token-cap sanity check raised to the new ceiling, route test
  reads the policy instead of a literal. End-to-end smoke
  `make ask MOD=smolswarm-9b` answers through gate + Pi.

## 2026-12-17 — Shared context: topic index and one-hop recall; swarm team prompt

- **Shape.** `harness/memory.py` gains a `_topic_index` (term → neighbor
  terms) built from exactly the evidence a query would already see (live
  facts, applicable episodes; retired/future-dated evidence stays out —
  fail-closed by construction). `harness/memory_recall.py` exports
  `expand_query` and the now-public `reference`; `search_evidence` widens
  the query by one hop of topic neighbors when the direct facts do not fill
  the request, appending only unseen items within the same budget.
  `harness/search_recall.py` holds the shared evidence-term extraction
  (folds German, drops request/task noise words). New tests:
  `harness/test_topic_index.py` (8 tests).
- **Swarm.** `.pi/SWARM.md` overrides the bundled pi-swarm prompt layer for
  this repository: Fluxibri roles (coordinator/worker/verifier), the gate
  as decision authority, no hosted fallback, repo-root checks and
  decisions/models documentation duties. The base extension is unchanged;
  the project file rides on top.
- **Why.** Shared knowledge across workers must not mean copying whole
  context blocks between models. One hop of co-recorded topics lets a
  short query reach the facts recorded alongside its terms, and the swarm
  prompt keeps every member inside the same contracts (gate, ledger,
  docs) instead of the generic coding default.
- **Tests.** `harness` suite green (354 tests); `make verify-local` green.

## 2026-12-17 — Verify source with an isolated development chain

Source verification uses `make verify` and `make doctor-dev`. The development
check runs the real Doctor against the existing household test fixture.
Temporary state, simulated plant readings and a loopback worker give each
run the same starting conditions. Installation acceptance uses live Doctor,
target readiness and the deployed revision. These checks report availability
on the actual fleet. [Operations](operations.md#isolated-session-checks)

## 2026-12-17 — Validate receipts and frames at client boundaries

Rust and Python session clients wait for a final control reply after progress
events from either Ask method. A success reply carries a result field. The
Mac app and terminal audio client use the same Swift decoder for readiness,
JSON status and PCM frames. The Voice server validates start preferences
before it asks for a grant. Pi accepts a complete UTF-8 tool reply with an
explicit error flag. The standalone Voice launcher starts and stops its own
process using a private socket by default. [Architecture](architecture.md)

## 2026-12-17 — Use standard Mac windows for the workspace and settings

The menu-bar button opens the Rust/AppKit workspace as a standard window
with the system title bar and window controls. Network Settings opens in
its own window so people can consult it while using Ask. macOS owns window
ordering, movement and minimization. Closing and reopening within the same
app process retains the workspace and its draft. Network actions report
progress and errors in the settings window. File pickers and save dialogs
attach as sheets to the workspace that initiated them.
[Apple's macOS design guidance](https://developer.apple.com/design/human-interface-guidelines/designing-for-macos/)

## 2026-12-17 — Keep the coordinator local when using Tailscale

The workstation still owns the Unix session socket and the loopback
Powergate API. A user-owned network profile substitutes configured LAN
hosts with explicit Tailscale addresses while preserving protocol, ports,
path, capabilities and power policy. Powergate applies a profile at startup
and exposes its active revision. Speech and private search use the same
applied profile, so a saved but unapplied switch cannot silently send their
requests to a different address than the active profile prescribes.
Loopback tunnels and unmapped endpoints keep their configured addresses.
The Tailscale client and tailnet access rules remain operator-managed.
[Network setup](install.md#connect-over-tailscale)

## 2026-12-17 — A project SWARM.md is a contract: a replaced section keeps its rules

**Decision.** The Fluxibri team prompt layer (`.pi/SWARM.md`) is written as
a whole, not as a short overlay. pi-swarm lays a project file over the
bundled one *section by section*: a section the project defines replaces the
bundled one entirely, a section it leaves out keeps the default. Our layer
therefore has to carry the operational rules itself, and the rules that keep
a run alive are now named in a test (`harness/test_swarm_prompt.py`, 8
tests) so a later edit cannot drop them silently.

- **What the layer had lost.** The first headless team run stalled for
  seven minutes. The cause was in the prompt, not in the code: the section
  that describes landing a commit had been replaced by a shorter Fluxibri
  variant, and with it went the landing procedure. A member pushed onto the
  team branch, was refused because a teammate landed first, and then tried
  `git checkout main`, a `git pull` from a remote that does not exist, and
  the same refused push again — without a word on the board. Silence is what
  killed the run: nobody could help a member that never spoke.
- **What the board protocol needs.** A sign-off is recognised by an exact
  token, not by meaning. The verifier writes `Sign-off:` and names the HEAD
  of the team branch; the coordinator looks for a post of kind result that
  starts with that prefix. Before, the verifier wrote "Verified:" and the
  coordinator did not recognise it, asked again, and the run paid for a
  second sign-off.
- **Tools are named as tools.** A member ran `swarm_wait` in a shell and
  got `command not found`. Every section that parks a member now says
  `swarm_wait` tool, call the tool, never run it as a shell command.
- **The coordinator does not end the run.** A load test with three workers
  showed the coordinator finishing while two of them still worked, because
  it posted a result of its own. The rule is now explicit: the run ends
  when the verifier signs off; until then the coordinator answers in a
  normal message and parks again.
- **A brief must name its member.** The board wakes a member only when a
  post mentions it by name. In the same load test one member never woke
  up: its brief was addressed to the team and to the verifier, never to
  itself, so it sat through the whole run with zero turns and no session.
  Every brief now starts with the member's own name, and the coordinator
  is told to write briefs that way.
- **A sign-off is a prefix, not a kind.** The verifier posted its sign-off
  as a message instead of a result, and the coordinator waited for a kind
  that never came. Both sides now read the words `Sign-off:` and nothing
  else; the post kind is not part of the agreement.
- **The tools are named.** A member that had just written "now let me
  create the file" called `swarm_wait` instead of `write`: it had read the
  parking tool as a tool for work. The member sections now say what each
  tool is for, and that parking never does the work.
- **A claim is not a pause.** A worker that posted its claim and then
  parked — `swarm_wait` instead of an editor — left its file untouched
  and the run empty: every member parked, nothing left to read, no
  completion. The member sections now say that the claim and the work
  belong to the same turn and that parking comes after the work is
  landed.
- **A blocker is a dead end, not a colleague at work.** The coordinator
  ended the run early with a blocker while three members were still
  working. A blocker now means a real dead end; members at work mean
  waiting.
- **The verifier waits for the whole work.** A verifier woke up after the
  first commit, checked that state and found two pieces missing. It now
  names the missing piece and waits instead of signing off half the work.

- **Where the routing stays.** The team does not choose models. All members
  send the `fleet` alias to the gate, and the gate picks the strongest
  worker the granted watts pay for, with the remaining alias entries as the
  ordered fallback. The prompt layer states the house rules (the gate is the
  decision authority, no hosted fallback) and nothing about routing. The
  load test shows the fallback working: 41 requests on the local worker
  and 7 on the T14s while the local slots were busy, all with status 200.

- **A model that repeats itself is the other half of the problem.** With
  the prompt layer repaired and the 35B worker on the T14s, one member
  posted the same claim eight times in a row. The levers are the batch
  profile on the workstation and a stronger worker on a faster host — not
  a longer prompt.
- **The prompt layer is half of it; the model is the other half.** With
  the rules in place the local 9B member still parked instead of writing,
  and the 35B member on the T14s posted the same claim eight times in a
  row. The failures stopped being protocol failures: what is left needs a
  model that can hold a plan over several turns on a local host. The
  levers are the batch profile (four slots) on the workstation and a
  stronger worker on a faster host — not a longer prompt.

**Why.** A prompt that drops a rule looks like a style change and behaves
like a protocol change. The team is the one place where a missing sentence
costs a whole run: the members are small local models with no way to guess
an unstated procedure. Measuring the runs made the failures legible — five
of the six came from the text, one from the model being too small, and the
alias fix (a 9B instead of a 2B worker) changed the outcome more than any
prompt change.

**Tests.** `harness/test_swarm_prompt.py` names the rules a replaced section
must keep: the landing procedure, the refusal path, the stub rule, the
sign-off prefix on both sides, `swarm_wait` as a tool, the brief that
names its member, the verifier that waits, and the coordinator's refusal
to end the run. `harness/test_swarm.py` covers the plan check, the board
reading and the plan the harness builds from the pieces of a task. Two
verified runs: three members, 344 s, one sign-off, no failed tool call;
four members, three commits on one branch.

## 2026-12-16 — Confirm answers and evidence at their owning boundaries

The session service commits the completed conversation turn before it adopts
that turn in memory or publishes a saved answer. If the commit fails, Ask can
display the generated text with an explicit unsaved-history result. The
pending question and any previously confirmed documents or work steps are
available for recovery. Ask publishes one final result receipt for its
clients. Pi reports each Powergate response on its existing RPC stream with
the current prompt ID. The adapter consumes the receipt without adding it
to the conversation. Web extraction can use a complete independent fallback.
Text from an interrupted parser is discarded.
[Harness contract](harness-contract.md)

## 2026-12-16 — Check context on the reserved text worker

The harness owns the source material and its access rules. Document reads
and follow-ups rank the available text for the current question. Reusing
a document checks the stored content digest, and its passage identifiers stay
tied to the source order. The selected text works with any eligible model.

A text channel can declare the context window of one slot and its native
token-counting API. Powergate checks supported, tool-free chat prompts after
choosing and reserving the worker and applying the completion grant. The
reserved answer and any measured counter margin must fit with the counted
input. A rejected prompt leaves work at its last confirmed checkpoint.
Counting stays within the worker reservation. If a prompt exceeds a worker's
window, the gate can release that reservation and try one qualified peer
under a new energy verdict. The peer performs its own count before any
generation. [Qualification](models.md#long-context-qualification-2026-12-16)

The reference Mac keeps its 8,192-token slot with MLX-VLM 0.8.5 and a
512-token prefill step. The installer lets launchd finish unloading the
previous worker before starting a replacement. The named T14s CPU and NPU
channels use a concise template default for bounded responses. The qualified
slots are 8,192 and 24,576 tokens respectively. Callers can opt in to
thinking on either channel.

## 2026-12-16 — Give each session store one process owner

Session recovery can update interrupted conversation records. A second
session service must acquire the same state's lock before recovery, even
when it uses a different socket. The operating system releases the lock
when the daemon exits. Foreground services can select an independent store
and voice runtime with `FLUXIBRI_STATE_DIR`. The installed default still
uses the household state and runtime paths. [Operations](operations.md#isolated-session-checks)

## 2026-12-16 — Authorize interactive tools at execution

Ask and both Voice adapters use one turn authority to intersect registered
tools, local grants, the current evidence scope and the next work step.
It binds parameters controlled by the user or work owner and then checks
the arguments against the tool catalog. A saved step advances only on a
confirmed result. Offered schemas and Pi declarations project the same
permissions. Python checks the proposed call again inside the turn lock.

The catalog marks local reads that can carry private results. Dispatching
one of those reads closes the web and browser handoff for that context.
Pi also recovers the restriction from private tool results and explicitly
marked private inputs in its session branch. Fresh conversations have their
own scope. Powergate evaluates inference separately. `make verify-lean` compares the authorization
predicate with the Python executor. [Tool contract](harness-contract.md#interactive-tool-authorization)

## 2026-12-16 — Give private recall its own Ask entry point

`session.ask_memory` and `fluxibri ask --memory-only` use the household
memory store as the evidence source for one question. The loader applies
the same date and validity rules as `memory_search`. If it finds no matching
evidence, the client can show that result immediately. A model receives the
bounded evidence without tools. Managed conversations keep the answer in
their own history and leave the recall journal unchanged. A distinct
method name lets older daemons reject this request explicitly.

The search executor binds dates explicitly supplied by the user. Models
receive the current local date and resolve relative time in the query.
Fallback searches keep absolute dates and years in the query. Reading and
verifying a source remains a separate step.

## 2026-12-16 — Render the optional Pi speech service from its installation settings

The tiny-voca installer uses the same home, account, port and voice
settings for the generated systemd unit and its health check. Repeat
installs read the installed settings. The Pi vision profile probes its
own worker. The separate speech installers check their own services.

## 2026-12-16 — Bind document citations to a file version

The document reader labels passages at extraction time and reads a single
byte snapshot. Ask and Voice can cite the numbered passages. The session
records the path and the content digest on a completed turn. On follow-up
the harness verifies that digest before sending any text to a model. A user
can authorize a new version by opening the file again. The operator can add
the offline Rust converter behind the document reader without adding a
service or changing Powergate's admission contract. [Document contract](harness-contract.md#local-documents)

## 2026-12-16 — Identify the power source in the shared status

**Context.** The installed demo meter supplies live simulated readings to the
regular power rules. Development mode bypasses those rules. The clients need
to explain which state they are showing.

**Decision.** `/power` adds a `source` field for the accepted reading or the
development bypass. The demo exporter declares itself explicitly. The gate
recognizes the clock field from older demo versions during upgrades. The
same status feeds the terminal, menu bar and tool answers.

**Consequences.** A demo reading can produce an ordinary refusal. Consumers
still use the decision and apply the normal retry rules. Feed labels provide
display context and leave admission unchanged.

## 2026-12-16 — Start the terminal camera under Fluxibri's app identity

Photo Booth's terminal camera runs as a one-shot launch of the existing
macOS app through Launch Services. A native confirmation identifies the
requesting terminal before Fluxibri asks macOS for camera permission.
The terminal still owns its preview and shutter action. A bounded stream
on a private Unix socket carries the preview, shutter command and photo.
Closing the terminal connection ends the camera helper. File preview and
local image processing use the existing terminal path.
[Photo Booth controls](guide.md#photo-booth-on-the-mac)

## 2026-12-16 — Checkpoint two receipts in the household queue

The existing scheduler owns a two-input receipt comparison. Submitting the
job takes a bounded snapshot of each selected file. The queue retains their
ordered version and a separate attempt checkpoint. Each extraction makes
one background request through Powergate. The source and response stay
tool-free. The harness verifies each typed field against quoted evidence,
then checks for duplicate receipt identity, conflicting values and mixed
currencies. The code calculates the total and earliest due date.

The queue persists an attempt generation before dispatch, and a checked
receipt before continuing. Restarting supersedes an interrupted generation.
The scheduler publishes to the same result path it uses for text jobs.
Reading that path recovers an interrupted archive move. Two accepted
receipts can also recover a missing result without a power request. GUI, TUI and CLI
read the same projection. An optional parallel comparison lives in the
benchmark panel. The deployment uses separate requests with fresh grants.
The Lean model covers version, attempt, immutable acceptance and join
invariants. Filesystem interruption and evidence checks use runtime tests.
[Receipt use](guide.md#compare-two-receipts) ·
[Qualification](operations.md#compare-split-and-single-model-work)

## 2026-12-16 — Apply worker capabilities before dispatch and test task splitting in the harness

Powergate applies a channel's `text_only` capability to both automatic
placement and explicit model choices. It also honors existing model pool
restrictions for the same model when selected by name. Development bypass
changes energy admission. It still checks worker capabilities. The channel
inventory reports channel-wide restrictions for local clients.

The opt-in swarm panel runs a known workload as one request and as separate,
verifiable branches followed by a join. It compares serial and parallel
execution with the same branch assignment. The harness owns the dependency
order. Powergate evaluates each live request. An isolated accounting model
uses integer estimates to check planned costs and slots. Supply measurements
will determine the budgets and worker profiles for an installed system.
[Swarm comparison](operations.md#compare-split-and-single-model-work)

## 2026-12-15 — Recall local evidence with explicit fact validity

Fluxibri adopts Agent Zero's distinction between recorded episodes and
curated facts. The existing JSONL files remain the sources of evidence.
Ask, Voice and the scheduler use one retrieval path. Each returned record
has a stable local reference. Confirmed facts use their recorded validity
intervals. Episodes keep the date and the separate wording of the request
and answer when available. Moving an episode to the archive retains its
reference and its place in search. A daily digest can stand in for a day
whose archived records are unavailable. Answers derived from recall stay
in the conversation so earlier facts cannot enter evidence under a new date.

A local keyword ranking and whole-record packing fit the reference
hardware and preserve the grant-selected context budget. Explicit memory
queries close the web tools for the turn. Scheduled reflections continue to
produce reviewable proposals for durable factual changes.

Use the paired memory panel for behavior changes and `make verify-lean`
for selection and validity invariants. [Agent Zero architecture](https://arxiv.org/html/2608.29606v1#S3.SS2) ·
[Memory contract](harness-contract.md#memory-and-context-harness-side) ·
[Verification](operations.md#qualifying-memory-retrieval)

## 2026-12-15 — Qualify Pi text workers independently of voice

Tarkh's native ARM64 engine can be provisioned as an optional loopback
text worker on a Raspberry Pi. Pin and build the engine on the target.
Keep the model files outside the checkout. The Pi installation also
supports a small pack alongside the audio stack and a larger pack for a
dedicated board. The test checks each board's RAM and swap headroom.

An eligible text worker takes a separate request through the existing
Powergate model pools. Requests with tool declarations or tool history do
not use peers marked `text_only`. An explicit forced-tool request needs a
worker that honors the force instruction. The measured placement report
helps pick peers before deployment. Session clients continue to ask for
capabilities and model tiers. Powergate uses available slots, active draw
and fresh plant signals at dispatch.

An optional worker can start on socket activation behind the gate and
leave memory after its connections are idle. Its ready-time, warm
throughput, resident memory and active watts belong in its qualification.
Health probes to the activation port also start the worker. Measure
overnight idle use with those probes disabled. Model-parallel inference
requires an independently qualified worker runtime that owns the whole
distributed request and exposes the aggregate power cost.

Voice's language stage already uses the text request contract. Its ASR and
synthesis endpoints are configured separately. Routing either stage to
another board requires an eligible endpoint and reservation for that
board within the Voice lease. Keep the existing endpoints during
qualification of another voice placement.
[Pi deployment](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/hosts/pi5/README.md) ·
[Tarkh release](https://github.com/RubenTorney/tarkh/releases/tag/v2.1.4)

## 2026-12-15 — Select the speech tier within the voice lease

The managed voice service can opt in to two configured synthesis workers.
Powergate selects and reserves a tier on acquire and at each turn boundary,
after accounting for active inference. The existing voice admission floor
still applies. A smaller surplus can lower the speech tier within the same
lease. A stale signal or a shortfall for the lower tier ends the lease.
The development bypass selects the highest configured tier.

The audio runtime keeps one voice per turn. If the quality worker fails
before returning audio, the lower worker can speak within the same reserved
budget. The app and terminal show the worker that returned playable audio.
The status comes from the audio protocol and the session service exposes it
to other local clients. A single-worker configuration keeps its existing
behavior.
[Configure two speech tiers](operations.md#configure-two-speech-tiers)

## 2026-12-15 — Build local map excerpts from geocoding and open geometry

An optional loopback Tachyon process geocodes selected place names. An
operator-provisioned GeoJSON pack supplies building footprints, roads,
water and parks. The session service clips and projects a bounded scene
with `map.scene`. AppKit draws the scene and the terminal can read the same
coordinates. The map uses no inference call. Heights absent from the source
data are estimated and marked in the scene.

Research cards can offer a map from a public postal location or a place
that a read article and its answer both name. The Mac app requests one
bounded local excerpt for the current answer. Opening the detail view
shows the interactive scene. An out-of-area automatic excerpt is omitted.
An explicit map request can explain an unavailable place.
[Tachyon](https://github.com/marselnenaj/tachyon) ·
[Map setup](operations.md#run-local-3d-maps)

## 2026-12-15 — Carry read sources and publisher media with a reply

When a web tool reads a page, the harness can attach its address, title
and a short excerpt to the turn. The tool assigns the source number, and
the answer can cite it near a claim. Public visit recommendations can read
more than one page within the existing search limit. Publisher photos and
video links are optional details of those sources. The Mac app groups them
with the answer, and terminal clients display the corresponding links.
Images may come from the publisher's page host or its own HTTPS image
subdomains. The preview fetch checks DNS, pins the selected public IP, and
rejects redirects. It downloads at most two bounded raster images after
the answer identifies their sources.

The contract separates reply text from evidence. `session.ask` can return
`receipt.sources`, and `session.history` retains the links and excerpts
with the answer. Transient photo bytes stay out of conversation storage.
Voice clients request source details in `START` and receive them with the
terminal `done` status. The spoken reply omits numeric source markers.

In a 394-person CHIIR study, visible sources attracted more attention,
while source clicks remained uncommon. A separate 23-participant
eye-tracking study found that compact references next to text reduced the
effort of mapping a citation to a claim. These findings inform the compact
cards. Usability in Fluxibri still needs its own observation.
[CHIIR 2026 study](https://arxiv.org/abs/2512.12207) ·
[2026 eye-tracking study](https://pmc.ncbi.nlm.nih.gov/articles/PMC13513764/)

## 2026-12-15 — Run sanoTTS through the shared speech endpoint

The Pi 5 serves sanoTTS `de-nano` on `:8186`. The worker loads a local
voice package and serves 24 kHz mono PCM WAV over the existing `/tts`
endpoint. Both existing German voice names resolve to Thorsten for this
checkpoint. The worker reports this mapping in `/health`.

The original single-worker setup selects the worker for new Voice sessions,
including the menu-bar app, CLI, terminal menu and `make voice`. Saved
single-worker sessions retain their endpoint. Keep Phonon and tiny-voca-de
available for those sessions and for rollback. The audio
client receives the existing 48 kHz stream. Powergate owns Voice admission.
[Ops and rollback](operations.md#run-the-sanotts-speech-worker)

## 2026-12-15 — Build Photo Booth shirts from separate artwork and type

`/cheese` defaults to a print and keeps the existing portrait workflow as
an option. A stateless, gated vision call reads the photo and proposes a
bounded slogan, illustration prompt, headline position and ink choice.
The image queue edits the selected subject into an isolated illustration.
Native composition adds the exact type and Lixity mark. The bundled
monochrome mark is a raster of Lixity's `docs/assets/brand/mark-mono.svg`.

The proof uses a garment colour. The print export is transparent sRGB at
3600 × 4800 pixels with 300 dpi metadata. Rendered artwork has the
image worker's source resolution, while the compositor draws type at
the export resolution. Photo references and intermediate layers live in
the booth's private temporary workspace.
[Use Photo Booth](guide.md#photo-booth-on-the-mac)

## 2026-12-15 — Preserve buffered voice audio at its original duration

The voice server sends synthesized sentences in chunks faster than the
speaker plays them. The native player uses the buffer for continuous
playback and preserves every received sample. The server converts 24 kHz
PCM16 with low-pass interpolation and converts native 48 kHz PCM16 to the
same float32 socket format. The wire rate stays at 48 kHz. Core Audio
handles the rate of the selected output device.

An in-process test of the former player shortened a 3.2-second reply to
2.66 seconds during normal delivery. The native regression checks the
entire sample sequence, including the final short chunk and the start
of the next reply.
[Voice verification](operations.md#check-a-voice-transcript-against-the-spoken-reply)

## 2026-12-15 — Qualify Phonon behind the existing speech endpoint

The optional Phonon worker keeps the existing Voice speech synthesis
contract. It loads a local checkpoint into the Rust-backed `ptts` runtime
and returns mono PCM WAV from `POST /tts`. The Pi runs Phonon on `:8185`
alongside tiny-voca-de on `:8085`. The top-level `runtime.tts_url` selects
the worker for new sessions. Saved sessions retain their endpoint, so the
previous service stays available for resume and rollback. Speech
recognition, dialogue and Voice admission keep their existing owners.

The December 15 models speak English. The candidate for the German
household is Phonon 40M German, whose weights require account approval
and permit noncommercial use under CC BY-NC 4.0. Use the public English
Phonon 31M only to qualify the adapter in isolation. Keep tiny-voca-de
selected until the German checkpoint passes the managed Voice test on
the target host.
[Worker setup and cutover](operations.md#run-the-optional-phonon-speech-worker)

## 2026-12-15 — Queue images separately and reserve physical hosts

The Mac app and terminal Photo Booth submit to one image queue in the session
service. That queue matches the deployment's single image worker. It keeps
waiting requests in submission order and records the worker or power refusal and
next check. The queue retries only an explicit refusal before the gate forwards
the request. A client can cancel a waiting request. An active render holds its
reservation until the gate completes it.

The 3D scheduler keeps its durable queue and independent inference stage. A
remote worker behind a loopback tunnel can declare its physical `host_group`
so Powergate can admit it alongside a Mac render. Local image rendering still
reserves its host exclusively, and Powergate counts all worker draws against
the same solar budget. Dust has a separate completion budget so a 3D program
can finish within the worker and stage deadlines.

Image job inputs and recent results live in memory in the session service.
Clients save the image composition explicitly. This keeps temporary booth
images out of project files and conversation history.
[Image worker operations](operations.md#run-the-optional-mac-image-worker)

## 2026-12-15 — Keep one 3D task from input through export

The optional 3D workflow uses a typed task in the existing local scheduler queue.
The session service stages an explicitly selected reference before acknowledging
it. AppKit, CLI and the terminal menu refer to it by the same ID. MCP reads
status and artifacts of individually shared tasks. Revoking a share removes
future MCP access.

The local caller invokes the exact `model3d` channel through chat completions
with `X-Fluxibri-Task: model3d` and the background job class. The gate checks
the same surplus, capacity and completion budget for text and image input.
The worker uses an opt-in channel with a loopback connection. A remote operator
can forward that connection through SSH.

The first durable result is Sand3D source. Export has a separate checkpoint
and publishes the GLB and PNG preview together. The scheduler checks a background
grant for export. The configured renderer treats model output as untrusted code
and runs it in a bounded offline sandbox. The session service handles records
and verified file bytes. A failed export can be retried from its saved source.
[3D task operation](operations.md#run-the-optional-3d-worker)

## 2026-12-14 — Serve compact workspace status through one session service

The session service projects operational power fields and queue counts. The
menu bar requests power and persona only. The terminal dashboard adds active
sessions, up to ten recent conversation summaries, and queue state. Opening
a conversation fetches its contents separately. The existing `status.get`
method keeps its original response for existing integrations.

The AppKit client and an optional macOS/Linux control executable share the
bounded Rust transport. The executable serves the read-only MCP tools over
stdio. Powergate remains responsible for model admission. ACP retains its
direct gated route and keeps a separate, cancellable turn for each session.
[Session control API](architecture.md#the-session-control-api)

## 2026-12-14 — Keep Photo Booth cutouts local and gate rendering separately

An Option-click on the Mac menu-bar icon or `/cheese` in Ask opens an
independent Rust/AppKit popover. The terminal menu and `fluxibri photo`
invoke a terminal mode in the same signed native binary. Both clients
use the macOS media bridge for camera capture, preview and Vision foreground
selection. The terminal receives a small pixel buffer for its preview.
The captured source, cutout and local PNG export stay outside conversation
history. The effect can style the cutout in a separate pass. The final
composition uses a 4096-pixel long edge.

The session socket submits image requests to a loopback Powergate.
Powergate matches the image operation by endpoint, reserves an exclusive
local render slot and charges its configured draw. The Mac profile keeps
Voice and local inference out of that slot while a render is active. The
optional MFLUX worker runs a pinned model offline and releases its model
process at the end of each request. [Image worker operations](operations.md#run-the-optional-mac-image-worker)

## 2026-12-14 — Keep dialogue portable and calibrate above the task minimum

The session owner keeps explicit parent links for completed dialogue. The
harness renders a bounded view as quoted text for the next local worker.
Current intent, tool permissions, work checkpoints and household facts keep
their existing owners. Document references survive session service recovery.
[Context contract](harness-contract.md#shared-conversation-context)

The task plan owns the minimum eligible tier. Calibration may propose a
promotion for automatic dialogue when validated outcome counts support it.
Unattributed feedback remains visible as feedback. Paired replay evaluates
model and configuration changes before any future decision model enters the
request path. Powergate owns admission and worker eligibility. The Lean
model verifies that a routing recommendation preserves the minimum and
that context packing stays within its byte budget.
[Model qualification](operations.md#qualifying-models-and-routing-changes)

## 2026-12-14 — Scope Ask document continuation to a confirmed turn

The session owner records a successfully read path on that text turn.
Ask clients pass the previous conversation ID, and the harness rereads
the referenced file under the current extraction budget. An unrelated
question starts without document data. A follow-up runs without tools and
uses the same path validation as a first read. The excerpt remains turn
context. [Local document contract](harness-contract.md#local-documents)

## 2026-12-14 — Keep household queue jobs within model inference

The queue created by the CLI and session API uses tool-free Pi prompts.
The optional coding tools belong to an operator-authored task with an
explicit working directory. This keeps recalled text and ordinary household
requests away from shell and filesystem effects. [Queue contract](harness-contract.md)

## 2026-12-14 — Give simultaneous connections room to reach admission

Powergate sets a TCP listener backlog of 32 before opening its socket.
`POWERGATE_LISTEN_BACKLOG` lets operators override the value. Worker slot
limits and energy reservations still govern admission. Pending connections
are managed by the operating system.

On macOS with Python 3.9, an isolated gate received 24 bursts of eight
simultaneous clients per setting. With a backlog of 5, 35 of 192 connections
ended before receiving HTTP. With 32, all 192 received HTTP. Both runs
admitted 48 requests through two worker slots. Another 96 requests under
simulated night conditions all received HTTP 503 with no upstream calls.
[Operations](operations.md#reading-a-gate-decision)

## 2026-12-14 — Resolve shared memory from the checkout

Ask, voice tools and the scheduler use one memory path. The default is
`tasks/memory` in the checkout, including for commands started from another
directory. Both macOS agents receive the same explicit memory path when
rendered. An operator can select an existing store with `FLUXIBRI_MEMORY`.
[Memory contract](harness-contract.md#memory-and-context-harness-side)

## 2026-12-14 — Report the served model in Ask receipts

When Ask receives a model identifier from its runtime, its structured
receipt carries `served_model`. The model comparison panel uses the receipt
for the model, answer and clarification. The terminal message can change
independently. [Control API](architecture.md#the-session-control-api)

## 2026-12-14 — One local scheduler publishes its queue status

The existing harness scheduler owns the file queue. One scheduler holds
the queue's lifetime lock, and the per-cycle lock still serializes queue
changes and execution. A status file exposes the last decision and any
running task. Readers trust it only while the matching scheduler holds the
lock. Existing result receipts still settle publication after a restart.

On macOS, `launchd` manages the same process after the operator starts it.
Task creation is available even when the scheduler is stopped. The session
API and terminal commands report queue state without starting the scheduler.
Powergate is consulted before dispatch and still authorizes each model call.

Pi's prompt RPC acknowledges submission separately from settlement. The
existing adapter waits for `agent_settled` and uses an isolated one-shot
session for each background job. Pi's session log stays a conversation
record. OpenClaw shows the value of making skipped runs and their reasons
visible to the operator. Fluxibri's file queue already provides its own
job lifecycle. [Pi RPC](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/rpc.md)
· [OpenClaw automations](https://docs.openclaw.ai/automation/cron-jobs)
· [Apple launch agents](https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/CreatingLaunchdJobs.html)

The release version is defined in the Python package and used by the CLI,
session handshake and generated Mac bundle. Worker deployment stamps
continue to identify the exact Git commit.

## 2026-12-14 — Keep failed voice turns in conversation history

The voice runtime reports a failed transcribed turn to the session owner
with its stable failure code and user-facing message. The owner accepts
only the matching pending turn. It keeps any associated work ID with the
failure so clients can resume confirmed progress. The failed turn stays in
the durable conversation and stays out of the model's replayed dialogue.
Technical details stay in the voice logs. A turn failure can leave the
voice session active for the next utterance.
[Session control API](architecture.md#the-session-control-api)

## 2026-12-14 — Conversations, notes and tasks across local clients

The menu-bar app uses the session API to reopen saved conversations,
display notes confirmed by those conversations and resume unfinished work
by its exact ID. The CLI exposes the same records with `fluxibri chats`.
Note previews accept a conversation ID and confirmed filename and stay
within the configured notes directory.

The API and CLI share the scheduler's queue files and task IDs. A queue
submission publishes an entire JSON file atomically and waits for the
existing scheduler and a Powergate grant. The API reports a finished result
as soon as the scheduler has published it, including during the move of the
task file to the completed directory.
[Control API](architecture.md#the-session-control-api)

## 2026-12-14 — Voice in the Mac menu bar uses the managed session

The menu-bar app requests microphone permission when the user starts voice.
It uses the same Core Audio engine and binary audio protocol as the terminal
client. The app creates and attaches to a voice session through the local
control socket. Powergate evaluates the session grant. The session service
owns the voice process and releases the grant when the app ends the session
or disconnects. The app shows the persona display name from `status.get`,
transcribed speech, streamed reply text and the current voice state.
[Mac installation and controls](install.md#workstation-macos-apple-silicon)

## 2026-12-14 — Dossier sections survive a model or session restart

Pi handles inference, turn settlement and gate refusals. The session owner
stores the accepted outline and sections alongside the request and its
confirmed evidence. Using Pi's transcript or a generated summary as the
work record would tie recovery to that session and risk losing the receipt
for an accepted section. The writer resets Pi's scratch conversation for
each step and supplies the source material and bounded outline explicitly.
[Pi RPC](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/rpc.md)
· [Pi session format](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/session-format.md)

Each outline or section call uses the interactive large-model floor and
goes through Powergate. The session owner accepts one confirmed advance at
a time. The writer checks section length and repeated paragraphs before
saving progress, then assembles one deterministic Markdown note from the
confirmed sections. Retrying publication acknowledges an identical existing
file. Dossier work can resume in the same profile when the gate permits it.
[Resume a dossier](operations.md#resume-research-and-writing-in-text-or-voice)

## 2026-12-14 — English controls and household-language replies

The terminal UI, Ask's fixed messages and native controls use English.
Python display strings use the product table. The same module contains
German spoken messages in a separate table for the default persona. The
native clients and the Pi chat view keep their labels with their views.
`make strings` checks display prose. Model messages, tool results and
sample user requests can use the household language. Voice errors can
include a separate `spoken_message` for the persona to say aloud.
This supersedes the December 11 product language choice below.

## 2026-12-14 — Ask sends image descriptions through Powergate

The shared Ask harness uses the existing multimodal completion for
description requests about a selected local image. Reading printed words
continues through `document_read`. Powergate selects the vision channel from
the image part in both metered and development modes. The Ask receipt can
return a displayable error separately from its progress output. The session
API and its file boundary stay the same.

## 2026-12-14 — The menu-bar interface uses Rust and AppKit

The menu-bar interface, its state, and its session client are Rust. The
AppKit bindings call the system controls and draw on the popover's native
material. The voice card uses Liquid Glass on systems that provide it and
the AppKit header material otherwise. System motion and transparency
preferences apply. The existing Swift Core Audio engine builds as a
separate audio library. It passes capture state and server events to the
Rust frontend. The frontend owns the session lease and renders those
events in the conversation.

The optional app build requires Cargo alongside the macOS command-line
tools. The installed bundle uses system libraries and its bundled audio
library. Terminal and worker installations can run without Cargo.
[Session control API](architecture.md#the-session-control-api)

## 2026-12-14 — The native menu bar uses the session API

The menu-bar app uses the user-local control socket for diagnostics and
`session.ask`. The session owner starts the same Ask harness as the
terminal command, with the configured gate and session paths. The endpoint
can send progress events and returns the exit code, output and receipt. It
ends the subprocess on client disconnect. Powergate evaluates inference
requests as before. [Session control API](architecture.md#the-session-control-api)

## 2026-12-11 — A model may span workers; the gate still decides

**Decision.** A channel may be served by more than one machine. A
distributed MoE worker - experts split across nodes, peers over the LAN,
one entry point - is a valid worker like any other: it must speak the same
channel contract (OpenAI chat completions, `X-Power-*` headers), start from
`deploy/`, and it is documented with its own measured tok/s **and draw in
watts per node**. Nothing about the decision path changes: Powergate still
issues one request, and the fleet plan (`fluxibri/placement.py`) still
assigns a function to one node.

**Why.** Rule 1 exempts `powergate/` from dependencies, not the fleet. The
external evidence for the need is `mfranzon/pi-infer` (MIT, C++20, no
dependencies): Qwen4-35B-A3B, 3B active per token, experts split across
four Raspberry Pi 5 (4 GB each) over gigabit Ethernet, 9.7 tok/s decode - a 35B-class model on hardware none of which the
afternoon sun can run on its own. That is a real product shape for a
household, and our contracts already carried it: the split voice chain
already crosses Pi -> Jetson -> Mac.

**Boundary.** A distributed worker must account for power across participating
nodes and the interconnect. A worker that streams experts from flash must
include storage in its system measurement. The energy ranking of these
approaches at equal throughput is unknown on our hardware.

**Owed.** Watt per node for the four-Pi arrangement. Until it is measured,
the row in [models.md](models.md) carries the external numbers and says so;
no household budget is calibrated from it.

## 2026-12-11 — One table for the words a person reads

**Decision.** Public documentation, code identifiers and protocol keys use
English. The household clients get their German display text from one table,
`fluxibri/ui_strings.py`. For example, `t("tui.help.note")` and
friends return the finished sentence, `refusal(code, "tip")` and
`fail("voice", code)` return the headline or the tip for a machine code. No
`.po`/`gettext`, no language switch, no second catalogue. `scripts/check_strings.py`
(target `make strings`, part of `make verify-local`) fails the build when a
German sentence appears outside that table.

**Why.** The same sentence had grown in four places - the TUI, the CLI, the
session owner and the voice runner - and each copy could drift. One key per
message intent also keeps the screens honest: the same words on two surfaces
stay two keys, because a menu line and a spoken hint will not diverge
together. A catalogue replaces a table when a second product language is real,
not before; that would be its own record.

**Boundary.** What the model reads is data, not copy: the tool protocol
answers in `fluxibri/tools.py`, `prompts.py`, `tool_intent.py`, `ask.py`,
`search_core.py`, `memory_compiler.py`, `work_checkpoint.py` and the
`werkzeug-fehler:` lines a tool hands back to the model stay where they are,
in German, because a German household speaks German to the model and the
model answers in German. The guard skips those modules and test fixtures,
and only flags a sentence that names a German article or carries an umlaut,
so `die`, `hat` or `ist` inside English prose never trigger it.

**Cost.** Each new message needs a key and a table entry. The Fluxibri Voice
persona continues to provide the model's spoken voice.

## 2026-12-11 — Keep resource limits with the component that owns them

Powergate's policy supplies the first solar threshold for each text job class
to both admission and forecasting. It also owns the low-production threshold,
refusal timing and the effect of stale readings on a decision. A stale
reading clears the grant before routing, logging or rendering the HTTP
response. The gate and exporter checker use the same telemetry decoder.

The placement manifest can specify `worker_ram_gb` per node. This is the
total RAM available for its functions after other workloads and the OS.
When omitted, the node computes the existing estimate from installed RAM.
The solver and its explanations use that same budget.

The household tool catalog declares effects and opt-in eligibility for a
preparation step. The task planner, tool bridge and Pi extension consume
these declarations. Provider-facing schemas expose the function name,
description and parameters. [Harness contract](harness-contract.md)

## 2026-12-11 — Score placement by the task and scope worker defaults to the call

Measured completion time can now qualify a node for a specific function.
The optional `task_latency` metric ranks qualified nodes by reciprocal
latency. The `service` metric lets a non-inference role consume resources
without inheriting decode speed. Existing manifests default to token scoring.
An unknown serving draw earns zero background efficiency credit.

A channel may set `forced_tool_params` to a mapping from tool names to
OpenAI request field defaults. These defaults apply only after admission to
the selected worker, when the request offers and forces a single matching
function. Explicit client fields win, then the tool defaults, then the
general channel defaults. The existing grant still bounds the token cap.

The [bounded task panel](models.md#bounded-task-latency-and-jetson-energy-2026-12-11)
found that allocating the whole answer budget to two forced status calls
improved completion on Hexagon and reduced CPU latency on Qwen. Keeping the
setting on the worker channel lets other packs retain their own behavior.

## 2026-12-11 — Expose placement alternatives in the plan

Each function in a solved plan carries a verdict. For each node the verdict
records the first failed constraint or the fit score, its basis and the
resulting count of active nodes. The comparison holds the other assignments
fixed. This makes contention and equal-score placements inspectable without
running a separate optimization for every hypothetical move.

The placement report adds `verdicts` to its JSON output and renders the
same comparisons with `--explain`. Manifest inputs and Powergate's
admission contract are unchanged. Manifest speed and draw can be estimates.

## 2026-12-11 — A named file is a tool, not an upload

**Decision.** One new catalog entry, `document_read`, reads a local file the
user named: plain text, CSV/TSV, JSON and logs directly, PDFs through
`pdftotext`, pictures through `tesseract` (`deu` when installed). It is
declared read-only and repeat-safe in `README`-visible rule terms
(`READ_ONLY_TOOLS`), it accepts an absolute path or `~`, and it resolves
symlinks before checking that the target lies under the house roots (home,
platform temp, `/Volumes`, plus `FLUXIBRI_DOCUMENT_ROOTS`). The extraction
gets its size from the same mapping as memory recall: `harness/memory_depth.py`
now also carries `document_pages` and `document_chars` per depth (lean 2/4000,
normal 8/8000, deep every page/16000), and the harness passes the turn's
depth into the toolbox. `fluxibri/tool_intent.py` routes a request that
contains a path with a document suffix to `document_read` before any search
rule looks at it.

**Why.** Household documents arrive as files (a PDF from the tax office, a
CSV statement, a photo of an invoice) and the harness had no honest way to
take one: web tools skip binary content by design and the model cannot see
the disk. The dev.to trend behind the request ("zero-upload browser tools")
argues from confidentiality; this house does not need that argument, because
there is no endpoint that could accept an upload - the browser is also the
wrong place: the TUI is already a local app and `pdftotext`/`tesseract`
already sit on the machine. What was worth taking from the trend is the
posture: local, checkable work, nothing hidden, no cost without a meter.

**Cost.** Extraction is mechanical and does not consume a grant beyond the
reading budget, but a big document still lands in the prompt: 16000
characters are roughly 4000 tokens of prefill. That is why the depth bounds
it instead of a constant. The executor opens only the document path named
in the original request. The receipt identifies the local extraction method.
The host uses CPU and storage for extraction and OCR. Their power draw is
unmeasured. The tool returns text, not
interpretation: a picture that must be understood is still a vision-tier
request. No blob store, no attachments in the session API, no base64 copy
of a picture in the transcript.

## 2026-12-11 — The grant sizes the context, the night keeps the learning

**Decision.** One new mapping, `harness/memory_depth.py`, turns the grant the
gate already gave (`decision.max_tokens`) into the shape of a turn: a memory
block budget, its fact share, and how many episodes recall may return (360/3,
900/6 and 1200/10 tokens/episodes for the reference grants 256, 512 and
1024). Ask reads the verdict once per turn before it builds its prompt; the
scheduler sizes every task in a cycle by the same decision. The gate now
returns its grant as `X-Power-Tokens`, and the Pi extension may raise a
multi-round turn from its own round budget to four rounds while that grant is
deep (1024 tokens and more). Learn-while-idle stays what it already was: a
`kind: "reflect"` task proposes facts on surplus, `Memory.consolidate()`
maintains them without a model, and nothing edits model weights.

**Why.** Two turn shapes existed side by side: the gate scaled completion by
available energy, memory injected a fixed block (600 tokens in Ask, 900 in the
scheduler) and tools ran a fixed number of rounds regardless of the sun. The
policies that work now (daytime inference, nighttime learning on the same
hardware, e.g. SmallTide/Tsuki) describe exactly this proportionality, and the
harness already had the pieces on both sides of the clock: reflection and
consolidation are the night, answers are the day. What was missing was the
link between the energy the gate measured and the shape of the turn.

**Cost.** Depth is chosen from the completion grant, not from watts: raising
`small_max_tokens` or `large_max_tokens` moves the depths with it, so the
policy stays the only place plant thresholds live. Ask now spends one cheap
`GET /power` per turn whose verdict the answer path would fetch anyway (the
sampler caches the sample). A deeper grant also buys more tool rounds, so a
sunny afternoon can answer from more sources than a dim one; that is a
latency cost the caller already accepted by receiving a larger grant.

Learning still does not touch weights. A trainer that edits weights from the
proposal stream would be a new runtime with its own energy class and its own
decision record; until then model weights stay artifacts outside Git and the
house learns in facts and episodes.

## 2026-12-11 — Reserve model and voice power together

**Decision.** Powergate checks worker slots and the continuous voice grant
against the same reservation state. The check and the reservation run under
one lock. Each active backend contributes its highest request draw, and the
live voice lease adds the configured continuous draw. The same check applies
when voice renews. A battery or tariff exception buys one small request with
no other reservation present.

**Why.** Separate reservations admitted a 300 W model request and a 150 W
voice grant on a simulated 400 W surplus. At that input the request arriving
second now retries. `/power` reports the same voice power check without
claiming a slot.

**Cost.** Channel draw remains an estimate. Plant load can already include
active compute, so reserving estimated draw against measured surplus can
leave some headroom unused. Already forwarded model requests run to
completion, and voice is rechecked on renewal.

## 2026-12-11 — Keep admission proofs and forecast calculations independent

**Decision.** An optional Lean specification models fresh metered admission
using integer units and compares the four admission paths against Python
on the same boundary cases. The running gate still uses `powergate/policy.py`.
`powergate/forecast.py` accepts ordered observations, a threshold, and an
explicit time. The sampler copies observations once and uses one bounded
slope calculation for the trend and projected window returned by `/power`.

**Why.** The policy's threshold comparisons can be proved independently of
network and device behavior. A comparison with the implementation checks
for drift on specific inputs. The previous window and trend calculations
could use different histories, and the sampling stride could admit more than
128 points.

**Cost.** The proof model needs an intentional update when the admission
contract changes. At more than 128 observations the downsampling may change
the estimated trend. The forecast remains advisory, and the gate makes its
live admission decision from the measured snapshot.

## 2026-12-11 — Retry a wordless voice turn on the Pi

**Decision.** When the local recognizer returns no words for submitted
audio, the voice runtime sends those same frames through its existing Pi
Vosk fallback. A local transcript with words still goes directly to the
brain. The session profile continues to select the primary recognizer.

**Why.** Parakeet returned an empty transcript on one synthetic German
utterance that Vosk partly recovered. Both recognizers also substituted
words. The [paired measurements](models.md#synthetic-german-asr-2026-12-11)
support retrying the empty result and keeping operator control over
recognizer selection.

**Cost.** A wordless turn can now pay for one additional ASR request. The
Pi request uses the existing deadline and error handling.

## 2026-12-11 — Review compiled memories against their evidence

**Decision.** A local Powergate request produces memory suggestions from
selected conversation turns, household notes, or the recorded prompts of
a scheduled reflection. Each suggestion carries an exact source excerpt
and optionally identifies the specific live fact it would replace. The
terminal displays both versions and accepts each change separately. The
fact store applies replacements under its existing lock and preserves the
previous row and the approved source reference. The terminal and scheduler
share the compiler. Reflection results wait for approval and stay out of
ordinary recall.

**Why.** A model summary can contain an incorrect transcription, an
unconfirmed assertion, or a stale value. Keeping the evidence separate
from the proposed fact makes the change inspectable. The
[Knowledge Compiler](https://github.com/GoogleCloudPlatform/knowledge-compiler/tree/v1.4.2)
uses the same separation in its Markdown vault. Fluxibri can export its
active facts as an OKF 0.3 bundle for the upstream linter and query tool.

**Cost.** Compilation needs a background grant and review needs a person.
The host can approve completed reviews and export facts without a model
call. Export creates a private directory and includes local reference
labels for reviewed facts. Journal entries and source excerpts remain in
Fluxibri. Existing activity logs and facts remain readable.

## 2026-12-11 — Keep tool execution separate from assistant replies

**Decision.** Research instructions follow the selected web step and apply
only to the current request. A planned read-only lookup requests one tool
call with no reasoning budget from the local provider. Once the tool
budget closes, Pi supplies the collected results as data to the answer
model and keeps native tool messages in the session record.
The adapter rejects leaked tool markup in assistant text and Pi excludes
that text from subsequent model context. Voice sends only validated
answers to synthesis. Tool progress and confirmed write receipts can be
spoken as soon as the corresponding events arrive.

**Why.** A compact tool request can spend its token budget on reasoning
before emitting a call. A model can also return raw tool syntax as
assistant text after its tool budget closes. Treating that text as an
answer can expose it in speech, scrollback and restored conversation.

**Cost.** Voice validates the complete model reply before starting answer
audio. The provider reasoning budget applies to planned reads. Synthesis
keeps its model configuration and Powergate caps. The final planned note
call also disables reasoning so its completion budget can carry the note.

## 2026-12-11 — Speak the confirmed state of a dossier

**Decision.** A user's description of a deliverable followed by an explicit
request to write it can create the same work item as a direct instruction.
Voice replies to a standalone progress question from the focused checkpoint.
A request to finish the artifact resolves the existing work item against
the same profile. A bounded write for an explicitly long deliverable
produces a labelled short draft and a receipt that names the length gap.

**Why.** The model's conversation history is insufficient to confirm a
fetched source or a saved note. One write call has one completion budget.
The source survives an interrupted write and the saved draft remains
available in the originating conversation.

**Cost.** The tracked workflow publishes one note from one write call.
Writing a document across multiple model calls is a separate workflow.

## 2026-12-11 — Offer the action for the saved outcome

**Decision.** The terminal keeps a location clarification with its weather
question. Ask can send the terminal a private receipt with the exact
session and the names of successfully written notes. Voice hands the
terminal its session ID. The menu uses those references to offer reading,
opening, retrying an unanswered request, or continuing the exact saved work.
Both frontends can end the model run when the final planned note has been
written and show the write receipt directly.

**Why.** The terminal can offer the next action without matching filenames
in rendered text, guessing which session ran, or turning a retry suggestion
into a new voice session.

**Cost.** The immediate menu actions reflect confirmed note writes and
the saved work exposed by the session owner. Detailed power information
and diagnostics live under Energy and System Check.

## 2026-12-11 — Review saved conversations in Pi

**Decision.** `session.history` returns confirmed note references in the
conversation that requested the work and, if work resumed elsewhere, also
in the conversation that wrote the note. The terminal menu opens a private,
temporary snapshot of the conversation in Pi. Pi renders the note below
its turn and offers reading or opening from `/ergebnisse`.

**Why.** The session owner already records the note receipt. The existing
Pi terminal UI can render the conversation and offer keyboard selection
without an inference request or a voice lease.

**Cost.** Review is a snapshot of the saved conversation. Users resume
managed voice separately. The first viewer lists confirmed checkpoint
notes and uses the configured local notes directory to resolve them.

## 2026-12-11 — Keep the half-duplex floor until the turn ends

**Decision.** The voice server emits `STATUS(done)` for every submitted
utterance after which the session will accept another. The macOS client
pauses microphone capture from submission through that event, then lets
queued audio and its tail drain. Brief progress speech uses the same floor.
After the final planned note has been saved, the voice runtime replies from
the write receipt and Pi skips a further generation round.
The client logs why it stopped and tracks received and played audio frames
independently of latency samples.

**Why.** Research can stay silent between a progress announcement and the
final reply. Reopening capture during that gap can block a second audio
upload behind the still-running turn. Closing the local socket wakes that
writer without reporting a connection error for an intentional exit.

**Cost.** Half-duplex input waits through tool calls. Full-duplex audio
retains its existing behavior. An unexpected connection loss ends the live
conversation, and the session owner retains completed work steps.

## 2026-12-11 — Keep fetched evidence separate from search previews

**Decision.** A research-and-write checkpoint moves from search to writing
only after the tool returns a source URL and text read from that page.
Search previews help select a page for retrieval. The toolbox sends only
read text and its address to the model. Pi applies the same boundary to
older web tool results when it resumes a saved conversation, preserving
the original transcript. A prepared web lookup exposes only web reads
during its optional follow-up round. An explicit read-and-save request
can pin one supplied URL and fetch it before writing. Dated opening-hour
checks select passages where the date and opening or closure information
occur together. Ask and voice share the source evidence and dated-note
instructions. A durable note
attempt publishes one stable task file. If the file already exists after
a failed acknowledgement, the retry confirms the same file and preserves
its content. Web reads skip PDF and other binary responses so search can
continue with a readable source.

**Why.** A URL in the search index does not prove that the linked page
loaded or that it supports the requested date. A retry after a failed
checkpoint acknowledgement should use one predictable artifact.

**Cost.** Older unfinished tasks without a verifiable fetched block
return to search on restore. Completed legacy notes remain readable.
Opening-hour applicability and the wording of a note still require an
interpretation of the fetched evidence.

## 2026-12-11 — Hand off a visible browser tab from Ask

**Decision.** Ask can open one explicitly supplied public HTTP(S) page in
a visible Chromium window with a dedicated local profile. The browser
bridge reads the rendered page of that new tab and hands it off open.
Ask reports the observed title and address. The model receives page text
as evidence through the tool contract. Browser startup and rendering are
client operations. Model inference still goes through Powergate.

**Why.** A user can inspect the same rendered evidence and take over the
same tab from the model's answer. The first pilot establishes a baseline
for comparing a visual action worker such as Dexter.

**Cost.** The pilot requires a compatible local Chromium browser and Node
runtime. It opens explicit links one at a time and uses a separate browser
profile. The browser's page rendering runs real site code. Model access
is limited to the bounded rendered text from the requested tab.

## 2026-12-11 — Preserve household note entries and surface incomplete answers

**Decision.** `note_write` accepts an optional `operation` of `replace` or
`append`. Existing callers default to replacement. Ask and voice send
explicit addition requests as appends, supplying the new lines only. The
writer locks the note directory across the read and atomic replacement
and treats an identical whole-line block as a replay. Explicit local
archive lookups use local tools. Ask leaves explicitly nonpersistent
requests out of the recall journal. Bare local forecasts require a place
or an explicit recent place in managed voice. The scheduler leaves a job
pending if the model reaches its output limit.

**Why.** Rewriting an entire shopping list from a model response can lose
earlier entries. An answer must be complete before an unattended job
publishes it. A search result alone cannot choose the household's location.

**Cost.** Appending the same block twice has no extra effect. Reading a
forecast through Ask takes a new question containing the place. A failed
background attempt can have performed a tool action before its final
response, so retries still need repeatable operations.

## 2026-12-11 — Use Pi's terminal editor and clipboard

**Decision.** The terminal menu delegates free-form text entry to Pi's
main-screen editor when Pi and Node are available. The editor keeps a
bracketed paste together. The terminal and saved chat use Pi's clipboard
handling and copy the underlying message or note. Ask returns completed
answers through its private receipt for the active menu.

**Why.** Line input splits a paste at its first newline. Terminal cells
wrap messages and can insert display whitespace when copied.

**Cost.** Without Pi the menu uses line input. Clipboard availability also
depends on the platform and terminal.

## 2026-12-11 — Remove retired files during a deployment

**Decision.** The remote installer locks the target, stages one Git commit
in a private temporary file, and checks paths retired since the target's
deployment stamp. It removes a retired path only when its content matches
the preceding commit. The installer writes the new stamp after the unit
commands succeed.

**Why.** Archive extraction alone leaves removed modules and tests on the
target. The previous deployed tree provides provenance for safe removal.

**Cost.** Reconciliation requires the previous commit to be available in
the local checkout. Local changes to retired paths survive the deployment.

## 2026-12-11 — Use tool evidence for model answers

**Decision.** Ask uses the normal model and tool path for memory and energy
questions. Pi, Voice, and capability answers use the shared tool catalog.
A note lookup can report absence as its result. Simulated energy figures
stay out of tool results used for model reasoning. A small read-only Ask
turn that reaches its output limit before executing a tool can try a large
local model once within the same deadline and through Powergate.

**Why.** Special response paths depended on specific phrasings. A
truncated result gives the caller a reason to consider a larger model
without adding topic rules or repeating an action.

**Cost.** Memory requests now need admitted inference. If the larger
attempt fails and the first model returned partial text, Ask keeps that
text and marks the result incomplete. Operator energy views still show
simulation data.

## 2026-12-10 — Confirm measurements, tool authority and completion at their boundaries

**Decision.** Powergate checks the exporter's measurements and acquisition
timestamp when present. Invalid data closes admission immediately. During
a transport outage, the last valid measurement expires at the configured
age limit. Preview, voice grants and dispatch share this rule. The gate
uses the exporter timeout independently of the workers' response timeouts
and reuses transport failures for the cache interval. It reports an SSE
interruption as a worker failure and accepts completion at
the terminal event. Background attempts that reach a worker count towards
estimated watt-hours even when the response fails.

The shared turn plan narrows the available tool set and the executor checks
the same exclusions. Mutation tools require an affirmative instruction or
confirmed resumable work. An explicit ban on saving or browsing applies to
that action alone. The Pi adapter invalidates a broken RPC session before
the next turn. The solar scheduler durably writes the result before moving
the input to its archive. A later cycle can finish archiving the same result.

**Why.** Successful HTTP transport, a model's acknowledgement and a durable
task result are different events. Each boundary validates the evidence
available to it. Testing real changes in tool availability and user wording
also covers failures that aggregate tool-use scores hide.
[On the Robustness of Agentic Function Calling](https://aclanthology.org/2025.trustnlp-main.20/)
· [CCTU](https://aclanthology.org/2026.findings-aacl.85/)

**Cost.** The default freshness limit is 30 seconds. Exporters that send a
timestamp need synchronized clocks. Stream backends need a complete
OpenAI-compatible SSE response. An arbitrary shell or file action can take
effect before an interrupted scheduler commits its result. The queue
guarantees recovery of the saved result and single active execution per
queue. Model behavior still requires empirical evaluation by task class.

## 2026-12-10 — Publish background results before archiving their inputs

**Decision.** The scheduler locks each local queue directory from result
reconciliation to task completion and releases it before waiting to retry.
It publishes a private result with the input digest before moving that
input to `done/`. The Pi adapter applies its deadline to command writes
and responses. Timeout and protocol failures close the old session.

**Why.** Competing schedulers could start the same work. A failure during
result storage could leave an archived task with no answer. With a matching
result in place, the next cycle can archive the input without calling a
model again. Closing an unsettled RPC session keeps its late events out of
the next prompt.

**Cost.** The lock serializes background jobs in one local queue. A shell
or file tool can produce an effect before the final answer is saved, so
repeatable tasks remain important. Recognized current-source household
dossiers stay queued when the standalone runner lacks the household tools.

## 2026-12-10 — Run Pi detection and classification within one reservation

**Decision.** The Pi profile installs the repository's stdlib AXCL HTTP
wrapper alongside the original host wrapper. The managed service uses the
new file. Detection and classification start together for each image, using
the same vendor programs, weights, response order, and one admitted request.
A failed vendor process returns an HTTP error after both processes exit.

**Why.** Process and model setup dominate the image round trip. Overlapping
the calls reduced the measured median while preserving JSON responses on five
fixtures. A resident PyAXEngine experiment was faster and needs matching
preprocessing and thread-bound session cleanup before it can serve the same
contract. See the [Pi measurements](models.md#pi-5-ax8850-vision-2026-12-10).

**Cost.** Two vendor processes share the NPU during one image, which raised
peak aggregate RSS by about 17 MiB on the test Pi. Changes to the AXCL model
pack warrant another exact-output panel before using this overlap in service.
The previous wrapper and unit provide the rollback path.

## 2026-12-10 — Route each work step to an admitted native worker

**Decision.** Ask, managed voice and the solar scheduler use Powergate's
logical text routes by default. The harness chooses the quality floor for
each step. Powergate checks the energy verdict first and selects among
eligible configured peers using current occupied slots and channel health.
Automatic tool specialists require a matching single-tool schema and forced
tool choice. One decision sends one backend call. Text and vision aliases
for one URL share their slot count. Separate requests can share a board
reservation within that worker's measured capacity.

The native CUDA service uses two independent 16,384-token slots on the
Jetson. Hexagon LFM3 retains one slot and can take overflow for forced
clock and power-status calls. MLX remains the large text route and shares
one admission limit across its text and vision aliases. The Pi keeps its
accelerated vision and speech roles. The T14s CPU model remains available
when started and selected explicitly.

**Why.** Queue pressure matters for interactive latency. Conditional
escalation can spend compute only when a later stage needs it. A learned energy
router needs paired evidence on task correctness, latency and joules.
Fluxibri starts from explicit qualifications and the measured capacity of
each native worker. [Llumnix](https://www.usenix.org/conference/osdi24/presentation/sun-biao)
· [Cascade Routing](https://proceedings.mlr.press/v267/dekoninck25a.html)
· [Measured Joules, Learned Routes](https://arxiv.org/abs/2609.23085)
· [Jetson benchmark](models.md#jetson-native-concurrency-2026-12-10)

**Cost.** Static slot limits model hardware capacity for the deployed model
pack. Requalify them when weights, context or runtime change. Pending
requests stay with callers and the solar scheduler. Occupancy counts only
requests through this Powergate instance. The active board reservation is
conservative if the plant's load measurement already includes running
workers. The separate background Wh tally charges by declared draw and
duration. Fluxibri hands off tool results and conversation context across
CUDA, MLX and Hexagon runtimes. Separate prefill and decode depend on
placement and bandwidth. Cross-accelerator overlap on one SoC depends on
shared-memory and runtime characteristics. Apple's distributed MLX result
uses Thunderbolt 5 RDMA between Mac Studios.
[DistServe](https://www.usenix.org/conference/osdi24/presentation/zhong-yinmin)
· [HeteroMosaic](https://arxiv.org/abs/2607.12839)
· [Apple MLX and RDMA](https://machinelearning.apple.com/research/mlx-distributed-inference)

NVIDIA currently qualifies TensorRT Edge-LLM on Orin with JetPack 7.2
and CUDA 13.2. The tested two-slot llama.cpp configuration uses JetPack 6
and CUDA 12.6. An Edge-LLM trial needs a separate platform and model
qualification. [NVIDIA support matrix](https://github.com/NVIDIA/TensorRT-Edge-LLM/blob/main/docs/source/user_guide/getting_started/support-matrix.md)

## 2026-12-10 — Retire the dedicated Omarchy integration

**Decision.** Remove the Omarchy QEMU launcher, launchd lease, sharing helper,
and desktop widget from supported deployments. Independently managed
OpenAI-compatible model servers can still join Powergate via the channel
table. Channel authentication and request defaults apply to any such worker.

**Why.** The guest shares the workstation's RAM and CPU with serving and
session workloads. The reference guest requested 13 GiB on a 16 GiB Mac;
the last fleet check found insufficient headroom to start it safely. The
native Jetson, ThinkPad, and Pi workers bring separate hardware capacity.

**Cost.** Operators who installed the experimental lease need to remove
its LaunchAgent and review any configured channel on upgrade. The
[migration instructions](operations.md#upgrade-from-the-retired-omarchy-vm-integration)
cover existing installations. The earlier Omarchy records describe the
experiment and its rationale.

## 2026-12-10 — Resume ordered work across text and voice

**Decision.** A resumable `TurnPlan` records its required tool sequence
before it runs. The shared checkpoint contract validates a tool result,
keeps its provenance, and supplies the unfinished suffix on continuation.
Managed Pi voice and Ask both use it. A named deliverable such as a report,
dossier, comparison or guide can be a write-only task. When the request
calls for current research, confirmed sources precede the write. A completed
outcome is available to either client.

**Why.** The medium and model can change while the work remains the same.
One rule determines what a completed step means, which context can be carried
forward, and whether a further side effect is due. A resumed model call
declares the same floor to Powergate, also when the operator pins a model.
The saved filename comes from the write receipt. A retry of that operation
targets the same filename.

**Cost.** Text work attaches to the session owner for the duration of a
turn. Text model requests still go through Powergate and acquire no voice
lease. Standalone Ask can execute the same plan in memory. Persisted recall
requires the session service and is scoped to the same profile. Ordinary
tool use, edits to existing notes, and unrelated chat stay on their own
paths. A hard exit after an artifact write can leave the receipt unsaved.
The stable filename keeps a retry on the existing artifact.

## 2026-12-10 — Resume dossier work across voice conversations

**Decision.** The session owner retains a bounded set of dossiers with their
original request and originating turn. A dossier advances from `requested`
through `researched` to `saved`. The latter two stages come from a confirmed
source result and a successful note write. The session that started the work
owns the record. Another conversation of the same profile can focus that
record and confirm its next step. A live turn claims unfinished work while
editing it. The claim is never restored after a restart.

**Why.** Each model can continue with the same evidence even when its
predecessor ran on another host. A conversational detour no longer erases
progress. Voice resolves a named topic against the original requests and asks
for clarification when several fit. A bare continuation uses the focused
dossier or the sole unfinished candidate. Powergate evaluates all remaining
model calls with the appropriate floor.

**Cost.** The catalog follows session retention and keeps up to eight items
per originating conversation. Lookup uses local request text with German
inflection and compound matching. It can miss a paraphrase with no shared
terms. Only the selected record supplies model context. Existing one-dossier
records migrate on read. The tracked flow starts when the shared turn plan
requires both web search and a saved dossier. Model-based retrieval remains
an offline experiment.

The [offline recall panel](https://github.com/mfahsold/fluxibri_core/blob/main/scripts/eval_work_recall.swift) contains 16
synthetic dossier requests and 33 German queries, including 16 paraphrases,
five ambiguous queries and four topics outside the catalog. On a Mac14,10
with macOS 27.2.1, the native German sentence embedding ranked 2 of 16
paraphrases first and mean-pooled contextual embeddings ranked 5 first.
Median warm lookup took 3.3 ms and 10.5 ms respectively, including query
embedding and an exact scan. At a cosine cutoff of 0.50 and a runner-up
margin of 0.07, the sentence route accepted six incorrect selections.
The contextual route accepted one correct selection and no incorrect ones.
The production lexical lookup accepted seven correct selections and no
incorrect ones on the same panel. These synthetic cases do not establish
quality on live speech. They give no reason to enable an embedding fallback
or add a reranker to the voice path yet.

## 2026-12-10 — Resume a voice dossier from confirmed work

**Decision.** A managed Pi voice conversation can keep one local dossier
checkpoint. It stores the original request and turn ID, a bounded excerpt
from a successful source retrieval, and the filename returned by a
successful note write. The session owner accepts an update only for the
active turn. The checkpoint travels with the conversation record across a
restart and has the same retention and file permissions.

**Why.** A short continuation request can outlive a timed-out model call
even when that call never wrote a completed conversation turn. Reusing the
confirmed search results takes the next turn straight to the writing step.
If the note was already saved, the voice runtime reports the file instead
of executing the write again. A new substantive request clears the old
checkpoint.

**Cost.** This is scoped to the current dossier in a managed conversation.
The retained evidence is capped at 5,500 characters. A resumed write
still needs a fresh grant from Powergate at the large floor. Historical
conversations without a checkpoint still use their local turn history.

## 2026-12-10 — One turn plan across entry points

**Decision.** The harness translates intent into a `TurnPlan`: the
requested floor, optional small-model preference, and required tools in
order. A read-only first step may receive a small floor before a later step
needs the large floor. A planned write runs under the turn's own floor.
Search followed by a saved dossier is the first two-tool plan. The
executor verifies each tool outcome before advancing. No plan grants power
or gives a frontend tools that it did not already expose.

**Why.** Text and voice previously decided placement differently, and
voice used a power preflight to change Pi's selected model. The same plan
now travels in the request, so every actual call sees the fresh gate
verdict. Menu-bar questions use Ask directly. The scheduler declares its
stored minimum again at execution, and automatic ACP requests use the same
classifier.

**Cost.** Clients with different tool catalogs can execute different stages.
Queued coding tasks keep their coding tools. Direct OpenAI callers declare
their own intent. Local tools and artifact writes remain with their owners,
and the final answer is still subject to the selected model's quality and
latency.

## 2026-12-10 — Research and synthesis may use different local models

**Decision.** Ask prefers the gate's configured small model for a small turn
via the logical `fluxibri-small` request name. A Pi turn declaring a large
floor and a required web search uses the small preference for the
search-call phase, then requests the large floor for synthesis and any
subsequent tool work. The research tool passes the source material back in
the same Pi turn. Every provider request is admitted independently by
Powergate. A large floor selects the configured large route even when the
client also names a smaller model. An explicit `--model` in Ask leaves the
model choice to the operator within the gate's energy verdict.

**Why.** [RouteLLM](https://arxiv.org/abs/2406.18665) evaluates model
selection learned from paired preferences. [FrugalGPT](https://arxiv.org/abs/2305.05176)
and [Cascade Routing](https://proceedings.mlr.press/v267/dekoninck25a.html)
show how a later model can be conditional on work already done.
[Mixture of Agents](https://arxiv.org/abs/2406.04692) combines independent
proposals, which adds parallel generation and a further aggregation call.
Fluxibri already has a natural boundary between choosing a search query and
writing from its results. It can exercise model specialization at that
boundary with one designated writer and the existing tool budget. API cost
or benchmark accuracy in those papers does not establish a local gain.
[Adaptive-RAG](https://aclanthology.org/2024.naacl-long.389/) likewise varies
retrieval work with the question. [ServerlessLLM](https://www.usenix.org/conference/osdi24/presentation/fu)
accounts for checkpoint locality and startup time when scheduling.
[DistServe](https://www.usenix.org/conference/osdi24/presentation/zhong-yinmin)
optimizes separate serving phases under bandwidth constraints. For this
fleet, measure cold starts and the cost of transferring context before
moving weights, caches or model stages between machines.

**Cost.** The search phase can complete while the large tier subsequently
becomes unavailable. The turn then reports the refusal or missing note.
Changing models may lose a prefix cache and add time. Compare paired runs
on the same fixtures, recording served route, total elapsed time, verified
search coverage, actual artifact and word count, and measured energy where
available. Use explicit household feedback before changing the calibrated
prior. General parallel proposals and a model that judges every response
remain experiments until they improve those outcomes at a matched budget.

## 2026-12-10 — The project license is MIT

**Decision.** Fluxibri's own code is MIT (`LICENSE`). Third-party components
keep their own licenses (`docs/licenses.md`): the archived Haru
implementations stay Apache-2.0, the model packs stay Apache-2.0/MIT, and
SearXNG stays AGPL-3.0 inside its container.

**Why.** The project is meant to be used, forked and extended - by the
household and by the community. AGPL's network copyleft assumed the gate
would be operated as a service by someone else; in practice it runs on the
household's own hardware, and the code is what we want to spread. MIT keeps
the source open by choice instead of legal obligation, and removes a
licensing question from every downstream integration (the ACP bridge, editor
clients, other harnesses).

**Cost.** Anyone may close a fork; there is no legal lever against that. The
interfaces stay open and the household deployment stays the reference. It
does not relicense what was not ours: archived upstream code, model weights
and SearXNG keep their terms.

## 2026-12-10 — Placement is an exact assignment, applied by a human

**Decision.** `fluxibri/placement.py` states where a function should run as a
small exact assignment problem. A node carries RAM, accelerator tags, storage
class and measured speed/draw; a function carries its RAM, needs, storage
floor, latency class and weight. The solver maximizes placed weight, then
utility (speed for interactive work, tokens per watt for background), then
prefers fewer nodes. `make placement MANIFEST=...` prints the plan and the
reason for every line; applying it - systemd units, the gate channel table -
stays an explicit operator step.

**Why.** The household's nodes are heterogeneous, and role decisions were made
by intuition and revised whenever a workload moved. A greedy pick is not
neutral: it can spend a node's RAM on a low-weight function and block a better
set (`test_exact_beats_greedy` is that counterexample). The problem is tiny, so
an exact search is both cheaper to trust and easier to explain than a
heuristic. Keeping the application manual preserves the rule that no model and
no daemon silently moves services between machines.

**Cost.** The plan is only as good as the manifest: RAM is exact, draw and
tok/s are estimates until measured, and an unknown speed is scored
conservatively rather than invented. It assumes additive RAM and at most one
exclusive worker per node - true for today's workers, not a general
scheduler. A stale manifest yields a stale plan, and nothing applies it for
you.

## 2026-12-10 — One skill format, two loaders

**Decision.** The repository ships Agent Skills in `.agents/skills/`
(`household-research`, `dossier-note`, `llm-wiki`), following the open Agent
Skills specification both harnesses already read. OpenCode - the developer
harness - advertises them and the model invokes one. The household chain has
no file reader for the model, so `fluxibri/skills.py` selects the skill body
per turn from the same task profile that routes tools, and Pi keeps
`--no-skills`. The directory is the shared contract; the loading policy is
not.

**Why.** gstack, pstack and mstack are not libraries to vendor: they are one
person's workflow written as skills, and the useful common denominator is the
format plus a few principles - small on-demand instructions, a check at the
end, a persistent knowledge base. The LLM Wiki pattern is the same idea for
knowledge: ingest, query and lint a durable markdown base. Fluxibri already
has the tools for that (notes, memory, web search), so the skills are text
over existing tools, not new authority. Letting the model choose its own
skill in the voice chain would bypass the tool routing and load context
nobody verified; the chain decides, as it does for tools.

**Cost.** Three skills are a start, not a library: the selection rules are as
heuristic as the task prior, and every loaded skill spends context on a small
model. The upstream packs stay installable for the developer's own harness;
the repository does not track them, so their updates remain the user's
choice.

## 2026-12-10 — The router may overrule its prior only with measured evidence

**Decision.** `fluxibri/calibration.py` applies an optional table from
`~/.fluxibri/state/routing-calibration.json`. `make routing-report` joins the
voice log (`task.requirement`, `brain.pi_done`) with explicit
`fluxibri feedback` labels, groups by feature bucket, and stores a tier per
bucket only when the Wilson upper bound of the bad-answer rate is at or below
`alpha` (default 0.1) and at least 20 labelled turns exist. Without a table,
or below those numbers, `task_profile`'s prior decides. The table is data,
not code: deleting the file returns the system to the prior.

**Why.** The prior is a guess; a router that never learns is a hardcoded
consideration with better marketing. But a learned router without labels is
also a guess. The explicit label plus the gate's served model is the smallest
honest dataset, and a risk bound is the smallest honest decision rule: it
states the failure rate it is willing to accept instead of maximizing an
unvalidated score. A bucket can move in either direction - a cheap bucket
that measures badly goes back to large.

**Cost.** The bound is only as good as the labels: `fluxibri feedback` is
voluntary and sparse, so most buckets will stay on the prior for a long time,
and a biased label distribution biases the table. The report reads local logs
only; nothing is trained or uploaded. `alpha` and `min_samples` are policy
knobs, not measurements, and changing them changes the decision.

## 2026-12-10 — The gate owns feasibility, the harness owns the task's floor

**Decision.** A request may declare a minimum text tier with
`X-Required-Tier: small|large`. Powergate still decides from the plant; if the
verdict cannot pay the declared tier, it answers 503 with the tier, the
verdict and `Retry-After` instead of quietly serving a weaker model. The
harness decides the floor from the task's shape (`fluxibri/task_profile.py`, a
deterministic prior with named features), or takes an explicit operator
override. Pi carries the declaration as a hidden prompt marker that its
extension turns into the header for each call. The later shared turn plan
supersedes the original managed-voice preflight and model switch.

**Why.** Selecting a model is an optimization under a hard constraint:

```text
serve(t) = argmax over m in M with P(m) <= B of Q(m, t)
```

`B` is the surplus the gate measures; `Q` is unknown. A router that pretends
to know `Q` would be a guess. What is knowable is a floor: a dossier is not
answered by the smallest model. Declaring that floor makes the failure
visible - refused with a retry time, or explicitly shortened - instead of a
confident but banal answer. The energy constraint stays where it was: no
model choice can spend watts the verdict did not grant.

**Cost.** The prior is a heuristic, not a calibrated router: it can over- or
under-shoot, which is why every decision is logged with its features
(`task.requirement`, gate `required=`) and why a learned router can replace it
without touching the call sites. An explicit `--model` is an operator
override and carries no declared floor.

## 2026-12-10 — A forced tool is released after its first success

**Decision.** A forced tool stays a hard demand only until it has run
successfully. The Pi extension then removes the narrowing, leaves
`tool_choice` free, and grants exactly one follow-up tool round; the Python
executor (`_pi_tool_call`) accepts the other tools from the same moment. A
failed forced tool keeps the demand. The legacy chat runner behaves the same
after a successful forced call and closes the tool menu after the released
round, as before.

**Why.** The 2026-12-09 fusion turn shows the dead end: the forced search
spent the only tool round, so the answer could describe a dossier but never
write the note it was asked for. "Search, then note" is the smallest real
dossier, and it needs two executions in one turn. Releasing only after a
success keeps the original protection - the model cannot ignore the demanded
tool - and removes the part that turned the demand into a trap.

**Cost.** A forced turn can now make one more model call, so its latency
budget grows by a round; that is the price of a dossier, and it applies only
after the demanded tool actually succeeded. The released round runs in
"auto", where a weak model can shop for tools again - bounded by exactly one
round and the existing round cap. The success signal is the tool result's
error prefix on both sides of the bridge, so a future tool that reports
failure differently must be taught there too.

## 2026-12-10 — One tool round is a voice budget, not a harness law

**Decision.** The Pi extension reads `FLUXIBRI_PI_TOOL_ROUNDS` (default `1`)
and removes the tool list only after that many tool rounds. `harness/ask.py`
sets the budget to `3`; managed voice keeps the default single round, plus the
one released follow-up after a successful forced tool (the record above). A
per-turn marker may raise the budget for one prompt: a heavy voice turn gets
two rounds, enough to search and then write the note.

**Why.** The one-round rule was learned on the voice channel - a 9b left in
"auto" went note_list → note_write through an internet question - but the
extension is shared by `ask`, where a dossier needs search, read and
`note_write` in the same turn. In the 2026-12-09 fusion turn the forced search
spent the only round, so the requested dossier could never be written. The
budget is now a front-door parameter: voice stays short, text work gets depth.

**Cost.** More rounds mean more model calls and more chances to shop for
tools; the cap is the only guard. A forced tool still narrows the list to
itself until it succeeds; the release then grants exactly one follow-up round
(the record above).

## 2026-12-10 — The retrieval core is pure; effects stay at the edge

**Decision.** `fluxibri/search_core.py` holds the total, deterministic
functions: query normalization, text folding, paragraph splitting, BM25,
passage selection, hit identity and de-duplication. `fluxibri/tools.py` keeps
the effects - network, configuration, clock, provider choice - and consumes the
core. A search result is a provider-neutral `SearchHit`, not a preformatted
German string.

**Why.** A LEAN proof over the whole system (sockets, models, audio, wall
clock) would prove the wrong thing. It is meaningful over a pure core: total
functions from finite strings to finite values, with invariants we can state
and test - output never exceeds its budget, every returned piece is a
substring of the input, BM25 is permutation-equivariant, normalization is
idempotent. Keeping effects outside that boundary is what makes the claim
honest instead of decorative. Performance measured before optimizing:
passage selection over 20,000 characters takes 0.9 ms and BM25 over 300
documents 0.8 ms; the 11-34 s voice latency is the model and the network, not
this core.

**Cost.** Two modules to navigate, and the pure core can drift from the
effectful adapter if a change lands only on one side. The German noise list
stays inside the core as policy data, so "pure" does not mean
"language-neutral".

## 2026-12-10 — Web search is a self-hosted door, not a Bing RSS scrape

**Decision.** `web_search` asks a self-hosted SearXNG (`:8092` on the T14s,
Docker, JSON API) when one is configured. `runtime.searxng_url` in
`~/.fluxibri/config.json` names it; `FLUXIBRI_SEARXNG_URL` overrides it for
one-off runs and tests. Without a URL the old Bing-RSS path stays as a
fallback, and Wikipedia remains the labelled encyclopedic floor. Fetched pages
are extracted with Trafilatura (optional dependency; the stdlib extractor is
the fallback) and reduced to the most query-relevant passages with BM25 before
they enter the prompt. `web_fetch` refuses hosts that resolve to a non-public
address and re-checks every redirect, so a model-chosen URL cannot reach
Powergate, a model server or the metadata address.

**Why.** Microsoft retired the Bing Search APIs on 2025-08-11, so the RSS
endpoint we read was an unsupported leftover. The 2026-12-09 voice log shows
what that means: "modernstes fusionskraftwerk europa" came back with IKEA and
Zhihu entries. The same query against SearXNG returned 20 results naming
Proxima Fusion, Wendelstein 7-X, Tagesschau and the Garching fusion site -
before any reranker. Self-hosting fits the house: no key, no per-query bill,
JSON output, and the provider is a URL instead of code.

**Cost.** SearXNG is a metasearch front end, not an index: queries still leave
the house to the upstream engines, and each engine can rate-limit or captcha
independently (in the first measurement Google CSE answered; Brave,
DuckDuckGo and Startpage were unresponsive). It is an AGPL service in a
Docker container on the T14s, so it adds a power-gate draw and one more
runtime to keep alive. Trafilatura brings lxml and urllib3 into the voice
virtualenv; installs without it keep the weaker stdlib extractor. The Bing
fallback and the German anchor heuristics still exist; replacing them with
reranking is the next step, not this one.

## 2026-12-09 — Voice progress is a stage code, not a spoken guess

**Decision.** The voice socket gains `STATUS` (`0x18`). The server sends JSON
stage codes - `thinking`, `tool` with the tool name, `speaking`, `done` - and
the Swift client localises them into the existing status line. A status write
is best-effort: a broken socket never turns a working answer into a failed
turn. The client clears the stage on a new turn and on an error frame.

**Why.** The terminal client redrew the microphone meter seven times a second,
but during the long brain phase it had nothing to say beyond "Fluxibri Voice
antwortet". In the 2026-12-09 log, "Ähm, Fluxibri Voice, suchst du immer noch?" was
routed into a new web search and spent 22.6 s before answering: the person
could not tell waiting from working. A stage code is language-neutral - the
protocol carries no German, the client owns the wording - and it is the first
piece of the turn state that routing and UI both need.

**Cost.** One more message kind on both ends; older clients ignore it. The
stage is advisory, not yet a state machine: a dropped `done` leaves the last
label until the next turn, and the code cannot say *which* query is running.
That belongs to the next step, together with removing language-specific
routing.

## 2026-12-09 — Memory consolidates without a model, and the archive is the proof

**Decision.** `harness/memory.py` gains `consolidate()`: exact-duplicate live
facts are retired (`valid_to` set, `superseded_by` pointing at the survivor's
`valid_from`) and journal episodes older than 30 days are replaced by one
daily digest, with the original lines appended to `journal-archive.jsonl`
first. The scheduler runs it after each reflect task; `make
memory-consolidate` runs it by hand. Every journal write, including a plain
append, takes the same directory lock, so an append cannot land inside a
compaction.

**Why.** Reflect proposes facts, but nothing merged duplicates or compacted
the journal, so the injected context would slowly fill with repetitions.
Doing it without a model keeps it outside the power budget: no grant, no
watts. The invariants are the design, each with a test: no fact text or
journal line is lost (archive + journal still contains every original line),
retired facts keep their row, and a second run with the same clock writes
nothing. The archive makes the compression a projection, not a deletion.

**Cost.** Recall sees only the first 600 characters of a compacted day; the
rest is reachable only in the archive. The digest is mechanical concatenation,
not a summary the model wrote - dense but dumb. Pruning the archive stays an
operator decision.

## 2026-12-08 — A restarted session service recovers conversations, never leases

**Decision.** Session records and completed turns are written atomically under
`~/.fluxibri/state/sessions/` (directory `0700`, files `0600`) on every state
change and reloaded when `fluxibri-sessiond` starts. A record that was not
terminal comes back as `failed` with `session_owner_restarted` and power
`unknown`; its transcript and turns stay. Starting such a session again (or a
closed one) always asks Powergate for a fresh grant. Pi's own session file -
stable per-session working directory plus `--session-dir` - carries the
model-side context for the same session id. At most 100 records are kept.

**Why.** The prompt-cache measurements (1,661-token prefix: 33.75 s cold →
0.18 s repeated) make a stable conversation prefix the biggest lever in agent
work. Losing the conversation on a restart throws that away. But a lease is a
live grant from Powergate; restoring one from disk would be exactly the silent
allow the gate forbids. So the split is: words are durable, watts are not.

**Cost.** Transcripts and Pi tool output now live on disk, private per user;
retention is a count, not a policy; Pi's context still grows until the model
window ends because compaction stays disabled by design; and a crashed daemon
can leave a voice grant in Powergate that a resume cannot use until it expires.

## 2026-12-08 — Consolidate fleet to one role per node with Gemma 4 on Mac MLX and Jetson CUDA

**Decision.** Consolidate the household fleet to one native model role per
node: (1) On the Mac workstation, replace the separate MLX text (`bonsai-27b`
on `:8090`) and MLX vision (`Qwen2.5-VL-3B` on `:8081`) servers with one
unified multimodal MLX server (`workers/apple-vision/start.sh`, LaunchAgent
`com.fluxibri.vision` on `:8090`) serving `mlx-community/gemma-4-12B-it-4bit`
for both `text` (`MODEL_LARGE`) and `vision` (`MODEL_VISION`), allowing
`powergate/config.py` to bind two distinct capabilities to one shared base
URL. (2) On the Jetson Orin Nano Super (`:8080`), promote
`unsloth/gemma-4-E2B-it-qat-GGUF:UD-Q4_K_XL` (`gemma4-e2b`, `--ctx-size 16384
-ctk q8_0 -ctv q8_0`) as the voice brain and `MODEL_SMALL` channel, retiring
`bonsai-9b` to a local rollback file. (3) On the Pi 5, disable `pi-llama.service`
(`:8083`) and keep the Pi strictly as a dedicated Sensorik & I/O node
(`npu-vision` `:8082`, `pi-tts` `:8085`, `pi-asr` `:8086`).

**Why.** Running overlapping small/medium models across four hosts wasted RAM
and complicated routing without improving answer quality. On the Mac, one
6.77 GB `gemma-4-12B-it-4bit` process replaces two separate servers while
providing modern German reasoning, native `gemma4` tool calling, and vision on
16 GB unified memory (`--max-num-seqs 1 --max-kv-size 8192`). On the Jetson
(7.4 GiB usable RAM), a 4-way A/B on identical German voice, arithmetic, and
tool-calling prompts showed `gemma-4-E2B-it-qat-UD-Q4_K_XL` beats `bonsai-9b`
on every axis: 33.6–37.1 tok/s vs 17.2 tok/s, 0.39 s vs 4.06 s tool calls
(10× faster), 2.23–2.72 tok/J vs 1.13 tok/J on INA3221 `VDD_IN`, and 1.7 GiB
free RAM (`E4B Q4` left only 97 MiB avail and risked OOM; `E4B Q2` dropped to
11.6 tok/s and failed math). Retiring Pi 5 CPU text (`4.4 tok/s`, `0.44 tok/J`)
frees CPU and memory headroom for ASR, TTS, and AX650 NPU vision while the
T14s Hexagon NPU (`lfm3-1.7b`, 45.2 tok/s) handles fast compact text.

**Cost.** `mlx-vlm 0.8.1` does not automatically enforce `suppress_tokens`
(`[258882, 258883]` for `<image|>` / `<audio|>`) from `gemma4_unified`'s
`generation_config.json`, causing occasional inline `<audio|>` leaks unless
Powergate injects `"params": {"logit_bias": {"258882": -100, "258883": -100}}`
on the workstation `text` and `vision` channels (verified 0 leaks, 10.7 tok/s
warm). Enabling the MTP assistant draft model (`gemma-4-12B-it-qat-assistant-4bit`)
reaches 15.3–23.9 tok/s, but `mlx_vlm/speculative/` currently bypasses
`logits_processors`/`logit_bias` during verification; MTP therefore stays
opt-in (`MLX_DRAFT_MODEL`) until upstream fixes that path. On the Jetson,
JetPack hosts whose `/usr/local/cuda-12.6` lacks `libcublas.so.12` need
`/usr/local/lib/ollama/cuda_jetpack6` registered via `ldconfig`.

## 2026-12-08 — T14s Hexagon NPU joins the channel table (`lfm3-1.7b`); `Qwen4-35B-A3B` stays on-demand

**Decision.** Add the ThinkPad T14s Snapdragon X Elite as an active text
channel (`t14s-lfm3` on `:8087`, serving `LiquidAI/LFM3-1.7B-QAD-Q4_0` on
Hexagon HTP v73 via the patched `libcdsprpc` Queue Monitor stack and a
lingering user systemd service). Keep `Qwen4-35B-A3B UD-IQ2_XS` on the same
host as a verified **on-demand** user systemd unit (`:8089`, native ARM64 CPU
with `OPENMP=OFF` and SSD-backed lazy-engram mmap) rather than enabling it at
boot or replacing the Bonsai production aliases.

**Why.** Vision, ASR, and TTS already have dedicated lanes; the missing
compact capability was a fast, current tool-calling and reasoning model. On
Hexagon HTP v73 with `OPPOLL=1`, `OPBATCH=512`, `FA_SELECT=3`, and `-fa on`,
`lfm3-1.7b` delivers 45.2 tok/s decode and ~3700 tok/s prefill at ~1.0 GiB
footprint with native OpenAI tool calling and fail-closed Powergate gating.
Meanwhile `Qwen4-35B-A3B` proved feasible on 30 GiB RAM via `--load-mode mmap
--lazy-mode on -ot per_layer_token_embd=CPU` (11.8 tok/s decode, 15.0 tok/s
on tool calls with `--spec-type draft-mtp`, concurrent with active `lfm3-1.7b`
on NPU), but holding 14 GiB of page cache permanently on a multi-use laptop
without calibrated rail power measurements is premature.

**Cost.** The T14s `draw_w` (`15.0 W`) is a conservative estimate until
hardware power telemetry is wired and calibrated, and the Hexagon runtime
depends on the patched `libcdsprpc` (Queue Monitor) and `-ub 512` /
`GGML_HEXAGON_MBUF="256M,256M"` IOVA envelope documented in
[operations.md](operations.md).

The systemd user unit reads the optional shell launcher path from the
operator's `~/.fluxibri/t14s.env`. A missing launcher is a configuration
error and is surfaced in the journal. Both deployment and build-only mode
select the Linux target explicitly. [T14s host profile](https://github.com/mfahsold/fluxibri_core/tree/main/deploy/hosts/t14s)

## 2026-12-08 — Active-only topology: retire legacy Jetson `:8090` gate, Pi `ollama`, and parked `pi-inkling`

**Decision.** Standardize on the workstation Powergate (`:8091`) as the sole
decision authority across live hosts, scripts, and documentation. Disable the
retired Jetson `powergate.service` (`:8090`), stop the failing Pi 5
`ollama.service`, remove the parked `pi-inkling` (`:8084`) entry from the
active channel table, and update `scripts/install_remote.sh` so the Jetson
profile installs and probes only `llama.service` (`:8080`).

**Why.** Keeping disabled or crashing legacy units alongside active services
contradicted the "one gate, N workers" architecture, created confusing dual
meanings for `:8090` across hosts, and caused false alarms during diagnostics.
Retiring unused paths leaves every running process and documented port mapped
to one active role.

**Cost.** Standalone Jetson-only deployments without a workstation gate are no
longer installed by `install_remote.sh`; the historical Jetson Powergate unit
and env example remain under `deploy/hosts/jetson/` only as reference
artifacts.

## 2026-12-07 — Publish-ready pass: operator data and dated observations are not Git content

**Decision.** A coordinated pass prepares the repository for public release
without changing the productive surface. `.gitignore` is expanded for operator
data, credentials, recordings, build outputs, and per-language caches; the
example Powergate channel table replaces operator-specific hostnames with
generic `.local` mDNS names; the Makefile `install-jetson` / `install-pi`
targets no longer hardcode operator hosts and require `HOST=user@host`;
`deploy/hosts/workstation/powergate.env.local` (operator data, tracked by
accident) is removed from tracking; the new `powergate.local.env.example` is
the loopback-only template. Older decision entries are rewritten to remove
dated operator observations and concrete host measurements; the architectural
narrative and the alternatives-and-costs structure are preserved.

**Why.** This is a public repository. Generic examples and reproducible
measurements only; operator hosts, user paths, household telemetry, and
local `.env` files belong outside Git even when they contain no secret.
The change is hygiene, not a feature: the productive gate, channels, models,
and services are untouched, and rule 9 (shape changes need a `decisions.md`
record) is followed.

**Cost.** Historical commits still contain the removed `powergate.env.local`
file (its content is generic, no secrets) and the dated observations that
the rewritten entries generalize. Those commits are not rewritten; the Git
history is not a sanitized mirror of the current rules. Future contributors
see the rule-5 lineage by reading the current rules and the rewritten
entries, not by reading the original wording of older records.

## 2026-12-07 — The optional assembly micro-tier experiment is retired

**Decision.** Remove the direct `asm-llm` relay and its CLI path rather than
maintain a second model route outside Powergate. The micro-tier relay, client,
Lima VM instructions, and its undocumented build/model artifacts are no
longer part of the productive repository. This does not remove the archived
Haru research tree or affect the active Powergate channels.

**Why.** The optional path was not part of the installer or maintained test
surface, and its direct worker endpoint bypassed the sole energy authority.
Keeping stale model instructions after deleting the implementation implied a
supported route that no longer existed.

**Cost.** The experimental low-latency option and its historical setup path
are gone. The dated implementation decisions below are retained as history;
they are not operational instructions or supported configuration.

## 2026-12-05 — Memory lives in the harness, context has two tiers

The agent's memory does not belong behind the gate. It is a harness module
(`harness/memory.py`): journal and facts are files, and the gate never stores
words, only watts. The design follows what current agent-memory work settled
on, reduced to what a stdlib-only house can hold:

- **Two tiers** (MemGPT/Letta): a *global* context of durable facts plus
  *recalled* episodes is injected above every task within a token budget; the
  task's own words (local context) always survive the budget. What a model can
  hold shrinks per channel (Pi 2048 and Orin 4096 at the time of writing;
both windows were raised to 32768/8192 on 2026-12-01, KV cost measured
first at 34.3 KB per context token); what the agent can know should
  not. That is the whole argument for the split.
- **Bi-temporal facts** (Zep's core idea without the graph): a new fact
  supersedes a live fact of the same topic — the retired one keeps
  `valid_from`/`valid_to`. Nothing is overwritten; the past stays auditable.
- **Episodic journal**: every finished run appends one row (task, kind,
  summary, model, tier, seconds). Recall is TF-IDF with recency decay (two-week
  half-life), length-normalized, and refuses to truncate an entry to fit a
  budget — half a summary is a lie.
- **Reflection is a background task**: a `kind: "reflect"` job digests today's
  episodes into proposed facts and runs *through the gate* in the background
  class. Remembering is scheduled like everything else; when the sun is gone,
  the house remembers less that day.

Consequences: a channel swap never loses memory, because memory was never in
the context window — the window is only ever the working set — and the eternal
part is exactly as durable as the files we back up. Retrieval is honestly
crude next to embedding stores; that is the price of stdlib-only, and the
interface keeps it swappable.

## 2026-12-04 — Pi is the preferred shared interactive harness, behind adapters

**Decision.** Use Pi as the preferred reusable agent loop for interactive
text and voice, extending the existing Pi task runner rather than building a
second shared agent framework. Keep modality adapters at the edge: text enters
as a prompt; voice keeps ASR, the native audio protocol, and TTS, and hands
transcribed turns to the harness. Powergate remains the model endpoint and
energy authority, and its `X-Job-Class` must be explicit on every Pi provider
profile. Pi remains optional: the OpenAI-compatible, ACP, and standalone
voice paths must not require importing or installing Pi in Powergate or other
core contracts.

**Status (2026-12-04, uncommitted work).** `harness/pi_adapter.py` provides
isolated Pi RPC profiles with retries disabled and `agent_settled` completion.
`harness/ask.py` defaults to `--runner pi` with the interactive provider;
`--runner chat` keeps the direct path. Managed voice defaults to
`CHAIN_HARNESS=pi`, uses a session-scoped Pi process and private Fluxibri tool
bridge, streams safe text deltas to sentence-level TTS, and maps Powergate
refusals to structured voice failures. `harness/scheduler.py` uses the same
RPC adapter for background tasks. Mocked-gate and unit/integration tests cover
the adapter, scheduler refusal handling, ask mapping, and Pi voice routing;
live model inference, real Powergate refusal/`Retry-After`, and fresh
microphone/audio acceptance remain open.

**Why.** `harness/scheduler.py` already gave Pi the background agent loop,
while text and voice separately implemented prompts, context, tool selection,
and turn handling. Pi already has the reusable agent loop and streaming
session API; reusing that is smaller than growing a bespoke general harness.
A common runtime should let each front door differ in modality and approved
tools, not in how dialogue, tool results, and follow-ups are interpreted.

**Cost.** Pi introduces a Node runtime and its own RPC/session boundary into
interactive paths. Household tools need a narrow adapter, voice must map text
deltas to sentence-level TTS, and tool permissions and session persistence
must be explicitly constrained. Interactive and background providers need
distinct job-class headers. The legacy direct-chat paths remain as fallback
until live refusal handling, latency, tool policy, privacy behavior, and live
speech are verified end-to-end. This is implemented adapter infrastructure, not
a claim of complete production acceptance.

## 2026-12-03 — One local session service owns application voice sessions

The scope below describes the initial voice-only service. See the December
14 records above for the menu-bar migration and the current conversation and
task APIs.

**Decision.** A per-user `fluxibri-sessiond` is the single lifecycle owner for
managed voice sessions. It snapshots application profile settings, owns the
Powergate grant handle, starts and monitors the voice server, renews only at
turn boundaries, and cleans up the runtime and grant on disconnect, expiry,
refusal, or shutdown. Powergate remains the only energy decision authority;
the session daemon does not reproduce policy. Control uses version-1
JSON-lines over a private Unix socket; binary audio stays on the existing
native voice protocol. The terminal client attaches to the session and runs
the Swift/Core Audio client in the foreground. The menu-bar app migration is
not part of this implementation yet.

**Why.** A frontend must not independently acquire grants, start competing
voice servers, or implement cleanup. One local modular service provides a
stable shared session contract without adding a broker, database, event store,
web UI, or another network-facing control plane. Keeping the audio client in
the foreground preserves macOS microphone and speaker behavior while the
service owns the long-lived server and lease.

**Cost.** This adds one per-user service, a small session API, and a session
profile file under `~/.fluxibri/`. Only voice sessions are implemented; text,
tasks, and the menu-bar app have not migrated to this API. A live Powergate,
worker chain, foreground audio session, revocation/failure matrix, fresh-Mac
installation, and hardware listening acceptance still need end-to-end
verification. The standalone `voice/talk.sh` path remains for development and
compatibility, not as the managed production ownership model.

## 2026-12-02 — The Pi voice uses Vocos big by default

**Decision.** `pi-tts` now runs the tiny-voca-de **v0.1.2 Vocos big**
post-filter after the v0.1.1 ONNX speech model. The filter and both size
variants are release artifacts outside Git, pinned by SHA-256 in
`scripts/install_pi_tts.sh`. `/health` reports the active choice.
`TINY_VOCA_VOCOS=small` is the lower-latency alternative and
`TINY_VOCA_VOCOS=off` restores the plain ONNX path.

**Why.** The filter targets a concrete audible defect in the source-filter
vocoder: regular overtones between 2 and 5 kHz become metallic on small
speakers. On the Pi 5, measured over three German utterances in both voices,
Vocos big's filter stage ran about 24× realtime (small: 96×); a complete
two-sentence LAN request took 0.55 s for 7.36 s of audio. Its release measurements also
show lower word error than small. ASR round trips were exact on our test
utterances, and the upstream watermark detector found the mark in every
filtered clip. The big filter's roughly 0.2–0.45 s per reply is acceptable
for a voice chain that already spends 1.6–2.8 s in the brain; the small
filter's small extra word-error rate is the wrong trade for the house voice.

**Cost.** The Pi worker now imports PyTorch and holds roughly 0.4 GB RSS
instead of 0.1 GB. This reverses the previous "no torch on the serving path"
decision for this specific, optional post-filter; the plain ONNX path still
avoids the import. Vocos is upstream-experimental and has no ONNX export.
The worker applies it once per joined utterance and uses peak scaling rather
than clipping; the service environment is the one switch to go back.

## 2026-12-02 — The Pi voice is pinned to tiny-voca-de 0.1.2 + model 0.1.1

**Decision.** The productive TTS worker runs upstream code tag **v0.1.2**
with the **v0.1.1 ONNX speech model**. The v0.1.2 release adds optional
Vocos post-filters but no new base model, so "latest" is a pair, not one
version string. `scripts/install_pi_tts.sh` pins both and verifies the
published SHA-256 digests before replacing anything. `/health` reports the
pair. The old v0.1.0 model remains only as one local rollback artifact.

**Why.** The Pi was still serving the v0.1.0 graph. Its output was audibly
useful, but a local check found no AI-generated mark; the v0.1.1 graph adds
it inside the model, and v0.1.2's optional post-filter preserves it. A
released model should not be replaced by a mutable `main`: pinning makes the
running voice reproducible and lets an upgrade be measured. The worker also
loads `tiny_voca.text` without executing the package initializer, avoiding an
accidental PyTorch import in a process that only runs ONNX.

**Cost.** The experimental Vocos post-filter stays out of the productive
path: it needs PyTorch, has no ONNX export, and is slower. On the Pi its
quality/latency trade-off is unmeasured, so it is not enabled by default.
The installer needs root on the Pi because it replaces `/opt/voice` artifacts
and restarts the system service; the workstation cannot do that without the
Pi's SSH authorization.

## 2026-12-02 — Haru is archived; the productive voice runtime is `voice/`

**Decision.** The active speech runtime moves from `haru_mlx.legacy_voice` to
`voice.fluxibri_voice`, with `voice/asr_worker_process.py`, `voice/gate.py`
and the native Swift client under `voice/client/`. Haru-4B and the upstream
`haru`, `haru_mlx` and `haru_vllm` implementations move to `archive/` and
become research material. `talk.sh` no longer has a `--native` mode, the
installer no longer installs an end-to-end model package, and the active
package has no Haru import. The only productive speech path is ASR → brain →
TTS. `fluxibri voice` remains the command; `fluxibri talk` remains an alias.

**Why.** The split had already won on measurements: Haru's fused model cost
7.75 GB resident plus swap, starved ASR, and produced frame times far above
the 75 ms target, while the split chain answered in about 2.5 s with no model
bytes on the workstation. Keeping the old runtime importable and launchable
as "fallback" preserved the failure mode that the split was built to remove,
and made every voice change ambiguous. Haru remains valuable as an upstream
model implementation, but not as a second production mode.

**Cost.** Historical decision records below retain their old paths as
history; this record supersedes their fallback language. The archive remains
large and is not tested by the productive suite. The voice CLI is now named
`fluxibri-voice-client`; the old `haru-client` path and any old `haru_mlx.*`
launch commands must be refreshed after install. The archive is for upstream
comparison, not deployment; the Haru PyPI release workflow is archived too
(`archive/release-haru-pypi.yml`).

**Optimization direction.** The remaining chain is where latency and quality
work belongs: bounded ASR work and honest deadlines, a silent tool-decision
round, direct execution of explicit searches, streaming brain output and
sentence-by-sentence TTS. The first optimization pass after the archive
makes local-ASR failures back off for 60 s instead of taxing every turn,
logs local/Pi ASR time separately, and fast-paths the common 24 kHz → 48 kHz
TTS conversion. On this Mac, five seconds of 24 kHz audio took 134.6 ms with
the generic interpolator and 35.1 ms through the verified equivalent fast
path (5-run mean). No small benchmark gain is a claim of general intelligence.

## 2026-12-02 — Fluxibri Voice is a capability, not a persona or model name

**Decision.** The voice runtime and product function are named **Fluxibri
Voice**. **Fluxibri Voice** is the default German-speaking persona, **Haru-4B** is
only the original end-to-end model and its upstream implementation family,
and `haru`, `haru_mlx` and `haru_vllm` remain technical package names. The
direct command is `fluxibri voice`; `fluxibri talk` remains a compatibility
alias. `fluxibri` is the target TUI entry point with voice selected by
default and switching between voice, text, status and tasks.

**Why.** Naming the runtime after a persona hides which layer can be
configured; naming it after Haru falsely implies that the split ASR → brain →
TTS chain is the retired end-to-end model. The product boundary must match
the already split implementation. TUI-first operation must not make other
systems launch or embed a terminal UI: OpenAI HTTP, energy, workers, harness
and ACP contracts stay independent, and Omarchy integration stays below
those contracts as a host adapter.

**Cost.** The runtime move is recorded separately in "Haru is archived; the
productive voice runtime is `voice/`". The unified default-voice TUI is a
declared target, not something the CLI provides today. Documentation must not
claim otherwise.

## 2026-12-02 — Project documentation is English only

**Decision.** README, AGENTS, PRD, architecture, operations, install guides,
changelogs, host documentation and new decision records are written in
English. German remains valid for user-facing product strings, the Fluxibri Voice
persona, voice transcripts and test fixtures. The plain-language guide moves
from `docs/anleitung.md` to `docs/guide.md`.

**Why.** The repository now serves as the contract surface for people and
tools beyond the household. Mixed-language documents made architecture and
operating instructions harder to search, review and integrate. Keeping
product localization is different from keeping the project documentation
bilingual.

**Cost.** Existing German documentation is translated in one broad pass.
Historical record text can be normalized where it is documentation rather
than a literal measurement or user-facing quotation; protocol names, code,
and runtime strings do not change because of a documentation rule.

## 2026-12-02 — One checkout for Fluxibri and Fluxibri Voice

**Decision.** The Haru fork is imported into this repository under
`legacy-voice/`, preserving its complete Git history. The whole household system
now clones, tests and installs from one checkout. `legacy-voice/` contains the
productive MLX voice chain, the native client and the upstream PyTorch/vLLM
implementations; package names and the model identity remain `haru`,
`haru_mlx`, `haru_vllm` and Haru-4B. At that time
`scripts/setup_voice.py` created `legacy-voice/.venv`, `make verify-voice`
ran the Haru-tree tests, and `fluxibri voice` started `legacy-voice/talk.sh`.
The later archive record moves the live runtime to `voice/` and removes the
productive Haru fallback. The
TUI target is voice-first; it is a client of the open contracts, not a new
integration dependency.

**Why.** Two working copies and an absolute `~/Projects/haru-4b` fallback
made the product look complete while leaving a fresh clone unable to speak.
The earlier separation was useful while the voice chain was changing daily;
after the naming and installer work, keeping the repositories apart would
only preserve a historical accident. A subtree import keeps the upstream
history reviewable instead of copying a flat snapshot.

**Naming correction.** The checkout was unified before the product boundary
was fully corrected. The later record "Fluxibri Voice is a capability, not a
persona or model name" makes Fluxibri Voice the runtime name and Fluxibri Voice the
persona; the historical references to the old product naming are retained
only where they explain the migration.

**Cost.** The checkout is larger and carries the upstream PyTorch, vLLM and
web-client code even though the household runs the MLX chain. Model weights,
voice recordings, virtualenvs and Swift build products remain outside Git.
The old standalone fork is no longer the place to edit; its remote is kept as
an upstream source, not as a second deployment truth.

## 2026-12-02 — Fluxibri is the system, Fluxibri Voice the persona, Haru-4B a model

**Superseded in part.** The later record "Fluxibri Voice is a capability, not a
persona or model name" replaces the product-level voice naming below.

**Decision.** Names follow responsibility, and directory layout follows the
same names. Fluxibri is the product; the Powergate decides; Fluxibri Voice is
the voice interface; Fluxibri Voice is its default German persona; a worker serves
one model; Haru-4B remains the upstream end-to-end model and fallback.
Project documentation is English-only. German remains valid for product
strings, persona content and test fixtures. Core code therefore lives in
`powergate/`, `harness/`, `workers/` and `bridges/`; host profiles live in
`deploy/hosts/`, harness wiring in `deploy/harness/`; the pure decision half
is `powergate/policy.py`. In the Haru fork the live runtime is
`haru_mlx.legacy_voice`, the fallback server is `haru_mlx.haru_server`, and the
ASR child is `haru_mlx.asr_worker_process`.

**Why.** The repository had outgrown names from its first experiment. A
root README that called everything Haru, an agent loop named after a generic
framework, and a voice chain named after a retired fused model each taught
the next reader the wrong ownership. Renames are useful only when imports,
service templates, tests and links move together; that is part of the same
change, not follow-up work.

**Cost.** Out-of-tree scripts and existing launchd/systemd units with old
paths need one refreshed install. The upstream package name `haru_mlx` and
the fork repository stay unchanged to keep upstream diffs cheap; the
household env file is not migrated automatically. This is a real cost, and
the doctor plus idempotent installers are the mechanism that pays it down.

## 2026-12-01 — Omarchy distributes its own models: share over the tailnet, one keyed channel

*Historical. The Omarchy-specific sharing helper was retired on 2026-12-10.*

**Decision.** The omarchy channel speaks omarchy's distribution protocol,
not plumbing of ours. The guest runs `omarchy models share <recipe>` (the
lease's `--share`, on in the LaunchAgent), which publishes the running
engine model behind `tailscale serve`; the recipe key leaves that machine
on exactly one path, `share --export` over ssh. We fetch it once with
`scripts/omarchy_pair.py` and paste the resulting channel — key in a
channel `headers`, like `params` in the body: what a caller sends
themselves wins, what they do not send gets filled in, and `/channels`
never echoes a header. The manual `ssh -L` tunnel for the standing Ollama
entry is kept only as a fallback and is no longer the documented path.

**Why.** The tunnel is host plumbing the operator must maintain. Omarchy
provides listing, serve routes, active-client accounting (the same lock
`stop --unless-used` honours), and peer discovery. The channel depends on a
signed-in tailnet and the engine's own authentication behavior; document
those as deployment requirements rather than assuming a private network is
a security boundary.

**Cost.** This adds a dependency on Tailscale coordination; without a signed-in
guest, no share exists and the channel is unavailable. The durable guest disk,
firmware variables, serial logs and SSH key live under the operator's Fluxibri
data directory, and pairing must complete for each workstation/guest pair.

## 2026-12-01 — Omarchy is occupyable on demand: a lease behind the gate, not a standing VM

*Historical. The dedicated VM lease was retired on 2026-12-10.*

**Decision.** The Omarchy machine is not a permanently installed channel;
it is a resource the gate's `class=background` decision *leases*: when the
sun pays (surplus + the 40 Wh ledger), `scripts/omarchy_lease.py` boots the
guest and drives their own standard verbs (`use`/`start`/
`stop --unless-used`/`status --json` — `omarchy models …` on 4.6) until
the unit is active; on
refusal, stale energy data, or an unreachable gate it stops the model and
powers the guest off. Nothing but the gate decides, the lease holds no
config of its own, and start time is irrelevant (first use downloads
inside the guest and the lease just polls).

**Why.** The alternative — a guest holding substantial RAM and power because it
*might* be asked — conflicts with the gate's resource accounting. A lease keeps
occupation tied to the background surplus, probes supported engine verbs, and
can target either a VM or another SSH-reachable Omarchy host.

**Cost.** The upstream engine may enforce a guest-memory floor; deployments
must size the host and guest accordingly. The lease fails closed when host
headroom or free-swap guards are not met. A two-refusal grace period avoids
restarting the guest on a transient signal dip; that behavior is policy, not
physics.

## 2026-12-01 — Cross-host channels are LAN-open, one listener per port

**Decision.** Model servers on remote hosts (Jetson llama.cpp, Pi llama.cpp,
Pi NPU) bind `0.0.0.0` and are reached by the workstation's gate over the
household LAN; the gate is the client that decides, the server is the
listener. Loopback-only bindings on those hosts are wrong for a multi-host
channel table — a fresh install exposed the drift: the repo's Jetson unit
said `127.0.0.1` while the running house had been hand-edited to `0.0.0.0`.

**Security boundary and limitation.** This routing shape assumes a trusted,
firewalled private network. The worker listeners do not enforce the
workstation's Powergate decision: a peer that can reach an unauthenticated
worker can submit a request directly and bypass energy policy. Powergate is the
authority for supported Fluxibri client flows, but it is not a network security
boundary for those workers. Do not expose worker ports to untrusted networks;
remote or multi-user deployments need an independently enforced firewall or
worker-side authentication before they can claim that the gate cannot be
bypassed. This is an explicit deployment limitation, not a property supplied
by the channel table.

## 2026-12-01 — `channel:model` is routing, not decoration; the neighbours take the overflow

**Decision.** Three shapes settle in one pass, all measured before claimed:

- **The gate honours the spelled form.** A body `"model": "worker:big-pack"`
  (any channel name, any model name, listed or not) routes to that channel
  and the upstream receives the bare name; unknown channels still ride the
  default. Found the hard way: `make ask MOD="omarchy:qwen3-4b-llamacpp"`
  had *silently* run the workstation 27b — the answer's `model` field said
  so. Docs had promised the spelled form since the pairing round; the
  contract now matches the docs, with gate tests both ways (90 tests).
- **Port 8084 joins the fleet**: `pi-inkling.service` on the Pi 5 parks
  Inkling-2-Mini UD-IQ2 (8.49 GB, the Mac cannot hold it resident),
  installed but *not* enabled — `systemctl start|stop` is the free
  load/unlock switch the household wanted; measured 1.4 tok/s, batch class.
- **The demo plant answers on the LAN.** `make demo-hold BIND=0.0.0.0`
  exposes `:9123` (loopback stays the default); the Jetson's local gate,
  wired to a dead `:9100` for weeks, now reads the plant and refuses or
  allows on its own verdict. Energy data is not a secret on this LAN —
  same ruling as the cross-host channels it feeds.

**Why.** Fail-closed means the *documented* path is the *executed* path —
a promise in a README that a stub answers with a silent fallback teaches
the human to distrust the gate. And the 16 GB Mac was the last bottleneck
of the fleet; yesterday's pilot weights now do work on the box that has
room, where `draw_w` (8 W, estimate) makes their cost visible.

## 2026-12-01 — The voice chain splits

- **Decision.** The end-to-end speech model (Haru-4B, full-duplex MLX) leaves
  the voice path. A spoken turn is now three decoupled workers:
  ASR (`vosk-model-de-0.21` on the Pi 5, :8086) → brain over the gate
  (`jetson:bonsai-9b` today, Caveling-2-Mini when a small quant lands) →
  TTS (`tiny-voca-de` on the Pi 5, :8085). `haru_mlx.legacy_voice` orchestrates
  behind the unchanged Swift-client socket protocol.
- **Why.** The measured case, not taste: on the 16 GB workstation the model
  was 7.75 GB resident plus swap, frame p95 was 327 ms against a 75 ms
  target, ASR starved, and every restart of the conversation cost seconds of
  model load. The split chain: ear 0.5–0.78 s, brain 1.6–2.8 s, mouth
  0.11–0.20 s — a 2.5 s spoken round trip, **zero model bytes on the
  workstation**, and each hop fails alone (a refused brain leaves the ear
  and mouth working; that was never true of one fused model).
- **Worker placement** follows the omarchy recipe logic — the machine where
  a worker measurably belongs: TTS ran 22× realtime on the Pi (270× on the
  vendor's machine, ours is ours), Vosk 1.4 s/6 s speech with 0 % word
  difference where whisper-base needs 4.5 s; the Jetson's GPU is the only
  place the brain decodes >15 tok/s. The workstation orchestrates only.
- **What is kept.** The fork and its model stay reachable:
  `python -m haru_mlx.haru_server` remains the end-to-end fallback on the
  workstation (same client, same socket), parked not deleted. The client's
  turn machine, noise floors and word gate are load-bearing and untouched.

## 2026-12-01 — Naming follows the machine, not the marketing

- **Wording audit.** With the split, several names became lies: the gate
  variable `MODEL_VOICE` bound a *session* (no model), its alias was
  `voice:haru`, `talk.sh` announced "One Haru conversation" while running
  the chain, and `docs/models.md` still presented Haru-4B as the active
  voice model. Rule 8 applies to words as much as ports: a contract that
  describes a retired machine trains the next reader wrong.
- **Renamed, with a door left open for old files.**
  - Gate: `VOICE_ALIAS` is the new key for the voice-session alias;
    `MODEL_VOICE` still works and warns — household env files are sacred,
    we never break a running gate by renaming underneath it. The alias
    value moves to `voice:chain` (the metered thing is the session; the
    channel url for `voice` stays nominal because doctor treats voice as
    grant-controlled, not probed).
  - Harness: `legacy_voice.py` reads `CHAIN_SOCKET`/`CHAIN_MODEL`/`GATE_MODEL`
    with `HARU_*` accepted as legacy; the default socket becomes
    `voice.sock` in `$TMPDIR`. `talk.sh` runs the chain by default and
    `--native` selects the retired end-to-end server.
  - Docs: Haru-4B appears as *retired fallback* with numbers; models.md
    lists the three chain workers instead; licenses.md gains vosk,
    tiny-voca-de and espeak-ng (GPL — it runs only inside the Pi worker,
    never linked into the gate).
- **Not renamed.** The fork's repo/package names (`haru-4b`,
  `haru_mlx`): upstream identity, changing it would cost every future
  diff for zero household truth.

## 2026-12-01 — Streaming is a pass-through, the verdict stays the gate's

- **Shape.** `/v1/chat/completions` with `"stream": true` is answered as
  `text/event-stream` and forwarded line by line (`readline`, not a block
  read — buffered reading would deliver the hurry of a voice at EOF). The
  `X-Power-*` headers and background Wh-accounting behave exactly as in the
  buffered path; refusals never become streams — 503 JSON before the first
  byte. A vanished listener closes the upstream: the house does not keep
  generating for an empty room.
- **Why.** The voice chain speaks sentence by sentence while the engine is
  still emitting tokens: measured first audible audio 2.0–3.3 s into a
  normal turn. Without pass-through the gate would buffer and the mouth
  would still wait for the whole answer. Clients that stream must not gain
  a cheaper trip through the gate: the decision sits in front of the
  transport, so streaming is latency, not authority.
- **Tests.** `test_stream_is_forwarded_event_by_event` asserts the timing
  (first event arrives while the upstream still owes the second; a
  buffering gate would fail both bounds) and
  `test_refusal_stays_json_even_when_streaming` pins the dark-hour case.

## 2026-11-30 — Omarchy as a host: enter through Ollama, not through their engine

*Historical. The dedicated host profile was retired on 2026-12-10.*

**Decision.** The gate consumes Omarchy machines via their manual's
recommended local-model route (Ollama, loopback OpenAI endpoint, channel
entry with estimated `draw_w`), documented in `deploy/hosts/omarchy/`.
`omarchy-local-ai` — their measured, digest-pinned engine — is the
preferred seam *where its hardware exists*, but was not forked, patched
or waited on for ours.

**Why.** A dated review of the upstream catalog found no CPU recipe for the
tested ARM64 guest and the supported GPU classes did not include that host.
Maintaining a CPU fork would expand this project's scope; the documented
OpenAI-compatible local server was the narrower integration seam. Recheck the
upstream compatibility matrix before applying this decision to another host.

**Cost.** The tunnel is host plumbing we own (an `ssh -L` line, a
`draw_w` estimate); the moment their engine supports CPU-class hardware
or the Snapdragon laptop arrives, the channel base changes and nothing
else does.

## 2026-11-30 — Feasibility windows: shift what can finish, not just what can start

**Decision.** `/power` gains `window_len_s`: under the retained trend, the
seconds an affordable bar is expected to hold once open. `next_window_s`
becomes its companion (when it opens), and the estimator switched from
least squares to Theil–Sen — median of pairwise slopes. `agent_loop`
dispatches a task only when its declared `est_s` fits the named window,
and `--once` reports the owed sleep instead of taking it.
Literature: interval-shifting schedules prove jobs belong *inside* windows
(arXiv 2312.16964); renewable-dispatch work calls the same check
execution feasibility (arXiv 2610.13047); quantile forecasting is the
carbon-scheduling state of the art (arXiv 2602.05660).

**Why.** "Can it start" was a half-question: a 900-second digest that
loses its sun at second 300 either burns grid through a restart or gets
killed mid-write. Measured: 8 synthetic cloudy days, point-slope horizon
promises break 67 % of the time — a cloud is a regime change, not an
outlier, so no slope estimator fixes that, and the *honest* response is
naming the window plus re-checking on wake, not pretending precision.
Median-of-slopes was kept because the one glitched inverter reading it
absorbs for free is real (unit test: a 900 W spike off-centre moves OLS
61 %, Theil–Sen not at all; its breakdown point is 29 %). A
quantile-pessimistic variant was measured and rejected: it did not repair
the day (see harness-contract).

**Cost.** `est_s` is only as honest as its typist — a task without one
gets no feasibility check, which is the same half-question as before.
Two more `/power` fields a harness may ignore and one more rule the
harness may not: `window_len_s` is an estimate, never a reservation.

## 2026-11-30 — Energy, not just power: the Wh budget (codecarbon's math, stdlib)

**Decision.** `POLICY_JSON.background_energy_budget_wh` puts a hard stop
on background traffic's accumulated energy: every completed background
request charges `channel.draw_w × duration` (Wh), the counter resets at
midnight, and an empty budget refuses with `Retry-After` until the next
midnight. Channels carry a measured `draw_w` for this; with a budget set,
a background request aimed at a channel without one is refused rather
than guessed. `/power?class=background` reports the ledger, proxied
responses carry `X-Power-Wh-Remaining`.

**Why.** The thresholds answer "can it start?" — watts, instantaneous.
The sun pays in watt-hours. OSS prior art made the gap visible and solved
it arithmetically: codecarbon (mlco2/codecarbon, ★2k) budgets cumulative
energy with warn/stop semantics, the GreenMetrics line of work
(LM-SYS) decomposes serving power per component and multiplies by time,
and the GSF SCI spec makes E the base term of every honest carbon
number. Those are Python packages with dependencies; the gate's rule 1
forbids them — so this integrates the *math* (E = Σ P·t, day ledger, hard
stop), not the code.

**Cost.** `draw_w` is a third measured number per channel that can drift
(thermal, batch size); a stale value miscounts quietly in one direction or
the other. The budget only gates `background` — interactive stays purely
power-gated, or the ledger would evict a human mid-thought. And midnight
is local wall-clock: across DST boundaries one day is 23 or 25 hours long;
for a household that is noise, stated rather than smoothed.

## 2026-11-30 — Three hosts, one table: naming is routing

**Decision.** A channel entry may carry `"models": ["name", …]`: extra
model names that route to that channel verbatim. And when a client names a
model the table knows, the gate keeps that name — text and vision alike —
after the verdict. Tier selection (`MODEL_SMALL`/`MODEL_LARGE`) applies
only to requests that leave the model to the gate. Live: the workstation
serves `bonsai-27b` (MLX), the Jetson `bonsai-9b` (llama.cpp, the bound
`MODEL_SMALL`), the Pi 5 `bonsai-4b` (llama.cpp, CPU) and `ax-vision`
(AX650 hat, detection), plus MLX vision and Haru voice — six channels,
one gate on `:8091`.

**Why.** The small packs measured 17 tok/s on the Orin and 4.4 tok/s on
the Pi's CPU: cheap enough that leaving those boxes idle while the 27 B
earns every watt is waste. And a harness that explicitly asks for the
costliest-cheap model wants it *there*: without name retention the verdict
would rewrite the request to a tier alias and send it back to the same
machine it came from.

**Cost.** Routing now has two sources (alias bindings and channel model
lists) — the config collision check keeps them honest. An explicit name
bypasses the tier's quality choice but never the power verdict or the
token cap. And model traffic crossed the LAN: `llama-server` binds
`0.0.0.0` without an API key, so the trust boundary of this deployment is
the home network, stated here rather than implied.

## 2026-11-30 — Consolidation at the seam: gated editors, window sleeps, micro channels

**Decision.** Three follow-throughs on the job-class change. (1) The ACP
bridge on the workstation should point at the gate (`BONSAI_BASE_URL=
http://127.0.0.1:8091/v1`) when one runs; "the workstation has no gate"
is retired — the gate is a first-class workstation process now, and the
editor path was the last door bypassing it. (2) `Retry-After` times model
requests; polling `/power` may wake sooner when `next_window_s` names an
earlier window (floored at 60 s) — the sampler dedupes plant fetches by
`ENERGY_TTL`, so the control channel cannot hammer the inverter, while a
blind 900-second sleep would miss a window that opened at 300. (3) The
asm micro tier becomes a documented small tier behind the gate
(`MODEL_SMALL=micro:asm-qwen3-0.6b` on a text-capability channel). The
doctor names the bare-model-server case instead of silently failing
`/power`, and lists the workstation gate under port conventions.

**Why.** Each gap was an inconsistency the contract document made
visible: a harness contract that says "the queue is the harness's" while
the harness slept past the window it was told about; an architecture that
says "one gate in front of N channels" with one channel (the editor)
standing outside; a tier table with a measured 0.6 B model not reachable
from the budget.

**Cost.** One more port convention to keep straight (`:8090` means the
model server on the workstation, the gate on the Jetson), a second
meaning attached to `Retry-After` (floor for model requests, advisory for
polls) that the contract now states in one row, and asm deployments where
the relay's 2000-character budget makes the small tier feel smaller than
`bonsai-9b` — documented in models.md, not fixed here.

## 2026-11-30 — Job classes, `/power` as control channel, Pi as the harness

**Decision.** Three things at the seam, one record because they are one
shape: (1) `X-Job-Class: interactive|background` on proxied requests and
`?class=` on `/power`. Background is paid for only by the batch threshold
— the battery buffer and cheap tariff are allowances for work someone is
waiting on. `background_retry_after_s` (default 900) replaces the 120 s
interactive wait on background refusals. (2) `/power` grows a trend:
least-squares `w_per_min` over retained surplus samples and
`next_window_s`, the earliest moment the class's bar looks reachable —
`null` whenever the gate does not genuinely know. (3) The reference
harness is Pi, connected through its documented `models.json`
OpenAI-compatible provider (`deploy/harness/pi/models.json.example`);
`harness/scheduler.py` originally scheduled one-shot `pi --print` runs in
solar windows; it now uses the Pi RPC adapter (`harness/pi_adapter.py`) while
keeping the same gate contract (`--runner pi`, default; `--runner chat` stays
for machines without Pi). The contract itself is written down in
[harness-contract.md](harness-contract.md).

**Why.** `batch_threshold_w` existed but nothing used it — the gate could
not tell a nightly digest from a question with a human behind it, so one
household number had to serve both. Job classes make the surplus
thresholds honest. The old ambient agent made one chat call per task;
real agentic work needs tools, retries, sessions — and the repository
already refused to be an agent framework ("reduce the repository to a
power-aware inference layer", ac13340). Building it again in-repo would
reverse that; adopting Pi reverses nothing: the in-house Pi-agent
incarnation stays gone, Pi sits above the seam as an external process,
and Fluxibri remains "bring your own agent, we make the watts out of it".

**Cost.** One header to validate (400 on unknown classes, never a silent
default), the sampler now retains surplus history in memory (512 samples,
900 s), `next_window_s` can be wrong in fast weather and is documented as
poetry rather than a reservation, and a second runtime (Pi) in the loop
means a second failure mode: a mid-run refusal loses what the harness had
in memory — which is why background tasks are written as one-shots. The
gate still keeps no queue; the retry math moved to the harness.

## 2026-11-30 — One gate, N channels

**Decision.** `UPSTREAM_BASE` becomes a channel table: `CHANNELS_JSON` maps
a name to `{base, capability, timeout_s?, session_base?}` with capability in
{text, vision, voice}. The energy class is derived from the capability
(burst / forward / continuous), never configured, because a channel that
could claim to be text while drawing frame-loop watts would break the
policy. `MODEL_SMALL`/`MODEL_LARGE` accept a `channel:name` prefix; a bare
name rides the default text channel. A vision-capable channel requires
`MODEL_VISION`, a voice one `MODEL_VOICE` — a door with no room behind it
is a config error, not a runtime surprise. Without `CHANNELS_JSON` the
single `UPSTREAM_BASE` is the whole table, so every existing deployment
reads and runs unchanged. Rule 7 stands: channels are local processes.
There is no cloud channel and no way to declare one.

**Why.** The modalities already run as separate local processes: Haru-4B
on the workstation MLX path (133 ms frame loop, 52–57 ms steps, measured
2026-11-30), a text server, and vision as a forward pass rather than a
token stream. The old gate could proxy exactly one upstream, so the two
model aliases pointed at one server and a second modality needed a second
gate — two doors in front of one plant reading, each with its own stale
window. That is the control plane this repository refuses to build.

**Cost.** One config surface more to validate (`CHANNELS_JSON` reuses the
reject-unknown-keys discipline of `POLICY_JSON`), a routing axis in the
decision (`decide_vision`, `route_for`), and the failure mode "channel
configured but nothing listens" — which `make doctor` now probes per
channel. The docs that said "one gate in front of one model"
([vision.md](vision.md)) are amended with this change, not after it.

## 2026-11-30 — Voice is a session, not a request

**Decision.** The voice channel is never proxied frame-by-frame. A client
asks for a session grant (`POST /v1/session`, capability=voice); the gate
answers with a grant (id, model, voice-server URL, seconds) or a 503 with
`Retry-After`. While the grant lives, audio flows directly between client
and voice server; the client renews at turn boundaries or on expiry, and
the extension is capped at the grant's hard end. A stale signal, a dark
plant, or a gate restart revokes: the voice server ends the conversation
at the next turn boundary with a spoken goodbye — never a dead microphone.
One concurrent voice session. Battery buffer and cheap grid do not fund
sessions; minutes of continuous watts come only from live surplus
(`voice_min_surplus_w`, `voice_draw_w`, `voice_max_minutes` in the policy).

**Why.** `decide()` is a pure function per request, but a full-duplex
voice model runs on a 133 ms frame cadence — about 7.5 decision points per
second, each behind an HTTP round trip the audio path would wait for.
Measured on this host, the model leaves no slack to give away: steps run
52–57 ms inside a 133 ms budget. The plant does not change within one
frame; the honest unit of decision is the conversation, which matches the
product sentence "now there is surplus, here is a budget".

**Cost.** The gate holds state for the first time (active grants, lives
in memory, gone on restart — by design, and clients must tolerate a 410).
The voice server gains an obligation it can fail: it must check the grant
and speak the teardown. A grant reserves watts for minutes, a sunnier
number than one completion, so the caps belong in `policy` and the
revocation path needs its own tests. `GET /v1/session/<id>` and
`POST /v1/session/end` exist only to make the state inspectable.

## 2026-11-29 — The micro tier gets one conversation and the newest turn

**Decision.** The relay forwards only the newest user message to
`asm-llm --chat`; history stays in the engine's KV cache. The ACP provider
registers with `--max-steps 1 --max-tokens 256 --reset-on-new-session`, so a
new editor session starts from an empty engine and a turn cannot spiral
through a tool loop.

**Why.** The first version joined every system and user message into one
prompt. The chat REPL reads one line per turn, so a multi-line prompt became
several turns, and re-sending the system prompt plus history grew the context
on every request. In the editor that showed up as a turn that never returned
(the bridge waited its full 900 s) and as one-token answers once the engine
state had degraded. Flattening to the newest turn fixed both: 0.7–1.1 s per
short turn through the ACP bridge on this host.

**Cost.** The bridge's own message history no longer reaches the model, so a
tool result is invisible to the engine; a 0.6B model is not trusted with the
tool loop anyway. A new session costs ~2 s of model load. Two editor windows
still share one conversation, because there is one engine and one KV cache.

## 2026-11-29 — The assembly micro tier lives behind a relay, not in the gate

**Decision.** `--model asm` in the workstation CLI talks to an optional
OpenAI-compatible relay (`workers/asm-relay/relay.py`, standard library
only) that wraps `asm-llm --chat` (Qwen3-0.6B, pure x86-64 assembly) inside a
dedicated Lima VM. The gate, the bridge and the MLX server are untouched; the
tier has no alias in `MODEL_SMALL`/`MODEL_LARGE` and is not part of the gate's
policy surface.

**Why.** Measured, the tier decodes at 34 tok/s on this host (3–4× the 27B MLX
pack) at 647 MB RSS — a cheap slot for short, deterministic answers. But its
prefill is token-by-token (~44 tok/s), so it cannot carry the gate's request
profile (long prompts), and its 0.6B quality does not replace either pack.
Putting it behind a relay keeps the experiment reversible and the gate small;
the CLI, not the gate, decides when this tier is the right tool.

**Cost.** One VM to keep (Lima + Rosetta share on macOS 27, binary and
`.asmbin` as out-of-Git artifacts in the guest), one more surface in
[models.md](models.md), and a hard usability ceiling at ~1k prompt tokens that
the docs state up front. If the tier ever needs gate treatment, that is a new
decision, not this one.

## 2026-11-25 — Installation is a command, configuration is checked first

**Decision.** The workstation is installed by `scripts/setup.py` (`make setup`)
from a plist template in this repository, not by a hand-written file in a home
directory. The gate validates its environment in `powergate/config.py` and
exposes that as `server.py --check`; systemd runs the same check as
`ExecStartPre`. Third-party exporters get `scripts/exporter_check.py`.

**Why.** The manual path drifted: the plist contained absolute paths nobody
reviewed, a typo in the env file surfaced as a restart loop with a stack trace,
and the gate's tolerance for exporter variations made a broken field look like
a quiet night. Each failure now happens once, at install time, with the field
named.

**Cost.** Two more scripts and one more module to keep in step with the docs.
The Jetson still has a second, systemd-shaped path; a single installer for both
hosts would have to know about CUDA builds and would hide the unit files that
operators need to read.

## 2026-11-25 — A changelog describes this product only

**Decision.** `CHANGELOG.md` starts at the reduction commit. Earlier
incarnations live in git, not in the file.

**Why.** 3 500 lines about a K3s fleet and a Cognee pipeline describe software
that does not exist here. A reader cannot tell which entries still apply.

**Cost.** Someone browsing the file no longer sees the full lineage. `git log
--before=2026-11-25` answers that better anyway.

## 2026-11-25 — No cloud fallback, no web UI

**Decision.** Removed `workers/inkling/` (Colab, GCP L4, IAP tunnel)
and the optional Open WebUI Compose file.

**Why.** Both were exceptions to rules this repository already had: run on the
plant's own power, and keep no UI here. An exception that is never exercised
rots — the L4 path needed a billing account and a tunnel nobody maintains.

**Cost.** No "try it on a free T4" path any more. If the local host is busy,
there is no second place to run.

## 2026-11-25 — The editor integration is an ACP bridge

**Decision.** `bridges/acp/bridge.py` speaks Agent Client
Protocol over stdio so DeepAI Code can list the gate as a provider.

**Why.** The editor has no generic OpenAI-compatible driver, but it does spawn
ACP agents. A bridge is a file in this repository; a plugin would be a fork of
someone else's app.

**Cost.** ACP does not advertise models, so the provider needs `customModels`
in its instance config — a hidden field, and an empty picker when it is
missing. The bridge must also stay silent on stdout apart from JSON-RPC.

## 2026-11-25 — One model server surface, two runtimes

**Decision.** MLX (`mlx_server.py`) on the workstation, llama.cpp on the
Jetson, both speaking OpenAI on port 8090. The ACP bridge does not care which.

**Why.** The 27B pack cannot be served by Ollama (silent corruption) and the
Jetson needs its own aarch64 build. Keeping the *interface* identical means
the gate, the bridge and the docs do not fork per host.

**Cost.** Two runtimes to keep working, and port 8090 means different things
on the two hosts — documented, but a predictable source of confusion.

## 2026-11-25 — The gate fails closed

**Decision.** A missing, stale or unparsable signal refuses the request.

**Why.** The only failure mode that costs money is a silent "yes". A refusal
is visible, recoverable, and cheap.

**Cost.** A broken exporter takes the whole layer down, including the case
where the sun is obviously shining. `X-Power-Bypass` exists for the operator
and is deliberately awkward to use.

## 2026-11-25 — Standard library only in `powergate/`

**Decision.** No dependency in the gate, not even a small one.

**Why.** It runs on a Jetson that may be offline for months; `python3
server.py` must work on a fresh install. Every dependency is a thing to
upgrade on a host nobody logs into.

**Cost.** No framework niceties: the proxy, the cache and the JSON plumbing
are hand-written (about 250 lines) and tested here rather than upstream.

## 2026-11-25 — One gate, not a scheduler

**Decision.** The gate answers one question per request: may this run now, and
with how many tokens.

**Why.** There is nothing to schedule: one GPU, one model, one household. A
queue would add latency and hide the refusal.

**Cost.** No fairness between clients, no batching, no priority. Two parallel
chat windows fight over one generation lock.

## 2026-11-25 — Weights stay outside Git

**Decision.** `models/` is ignored; `models/README.md` describes the layout.

**Why.** 7–11 GB of binary artifacts do not belong in a repository that is
mostly text, and licenses differ per pack.

**Cost.** Every clone needs a download step, documented in [models.md](models.md).
