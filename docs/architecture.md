---
title: Architecture and routing
description: Fluxibri's solar-powered inference architecture, process boundaries, fail-closed routing pipeline, single Rust Powergate authority, and port conventions.
updated: 2026-12-30
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Architecture</div>

# Architecture and routing

One fail-closed Rust gateway (`Powergate` on `:8091`), bare-metal local workers behind open contracts, and collapsible wire references.

</div>

Powergate owns admission and routing across Fluxibri's local worker fleet. It picks a worker per model call using live energy signals, capability, and capacity. Voice splits speech recognition, language inference, and speech synthesis into independent stages that can run on different hosts.

**Part I** covers the stable process boundaries and routing pipeline. **Part II** folds the Rust gate modules, session RPCs, fleet roles, and 39-port convention into compact reference blocks.

---

## Part I — Core architecture

<figure class="fx-visual-figure fx-diagram" markdown>
![Fluxibri System Topology](assets/diagrams/architecture-topology.svg){ loading=lazy }

<figcaption>Audio frames travel directly between the audio client and voice runtime over a local socket. Powergate grants, meters, and revokes the voice lease without proxying audio.</figcaption>
</figure>

### Architectural principles

- **Single Rust authority.** `rust-gate/` runs on loopback `:8091` as the sole decision authority. Workers advertise capability and capacity, while clients and schedulers follow the gate verdict.
- **Pure decisions at the center.** Policy, telemetry decoding, routing, context checks, and fleet scoring run as deterministic functions with injected clocks and inputs.
- **Fail closed with explicit refusals.** Missing draw, stale telemetry, malformed JSON, full slots, or open circuits return a machine-readable `error.type`, `error.code`, and `Retry-After`. Fluxibri never falls back to a cloud API or silently downgrades a tier.
- **Contracts before implementations.** OpenAI HTTP (`:8091/v1`), `/energy` v2, worker `/healthz`, the Unix session socket, MCP, and ACP stay stable while host profiles and runtimes change underneath.
- **One state owner per resource.** Powergate owns reservations and voice grants. `fluxibri-sessiond` owns durable conversations, persistent user memory, Shared Context Capsules, checkpoints, and leases. Workers own model memory, and the scheduler owns its queue.
- **Local by construction.** Inference, memory, notes, and audio stay on your devices. There is no cloud fallback, cluster controller, or web UI.

### Process boundaries and single authorities

Five boundaries define the runtime. Host profiles under `deploy/hosts/` supply only OS units and channel wiring.

| Boundary | Owns | Must not | Primary code &amp; seams |
|---|---|---|---|
| **Powergate** | Telemetry checks, policy tiers, capability routing, Lean-verified fleet dispatch, slot/watt reservations, voice grants, circuit breakers | Queue requests, import cloud or model SDKs, or admit uncertain signals | `rust-gate/src/`, `verification/{Powergate,FleetDispatch}.lean` |
| **Session Service** | Durable conversations, persistent user memory (`memory.db`), Shared Context Capsules, work checkpoints, voice lease lifecycle, image/3D/receipt orchestration, Unix control socket | Duplicate energy policy or bypass Powergate | `fluxibri/` (`sessiond`, `api.py`, `memory_store.py`, `memory_capsule.py`, `memory_capture.py`, `gate_config.py`, `network_profile.py`, `task_profile.py`, `placement.py`) |
| **Harness** | Ask loop, tool checks, pure `turn_budget.py` metering and pruning, household memory, solar scheduler, optional swarm loop | Override gate verdicts, compute energy policy, or start workers directly | `harness/` (`ask.py`, `pi_adapter.py`, `turn_budget.py`, `scheduler.py`, `memory.py`) |
| **Workers** | Native model, speech, image, and 3D runtimes plus `fluxibri-on-demand` standby proxies | Expose a public routing door or make energy decisions | `workers/`, `fluxibri-on-demand`, `voice/` |
| **Clients &amp; Bridges** | CLI/TUI, native macOS app, shared Rust socket client, read-only MCP status, ACP editor bridge | Read private session state outside the socket API or hide a second router | `bin/fluxibri.py`, `app/`, `clients/control/`, `bridges/` |

### Three-tier focus boundary

Fluxibri separates its core energy engine from its lean reference clients and frozen optional integrations so external coding harnesses plug in directly via `model="fleet"`.

<figure class="fx-visual-figure fx-diagram" markdown>
![Three-Tier Scope Boundary](assets/diagrams/three-tier-boundary.svg){ loading=lazy }

<figcaption>Tier 1 holds active engineering investment. Tier 2 stays lean and stable. Tier 3 welcomes BYO harnesses while freezing optional vertical extras.</figcaption>
</figure>

??? info "Three-tier code ownership matrix"

    | Tier | Scope | Primary code &amp; contracts | Posture |
    |---|---|---|---|
    | **Tier 1: Core Layer** *(Primary Investment)* | Rust Powergate, `/energy` v2 renewable signals and bare-metal Rust exporter, `fluxibri-on-demand` standby proxies, native worker bindings, host profiles, Lean 4 proofs, placement and `Wh/req` accounting | `rust-gate/`, `bridges/energy-exporter-rust/`, `workers/{on-demand-rust,unsloth-text,apple-text,gguf-text,pi-vision}`, `deploy/hosts/`, `verification/{Powergate,FleetDispatch}.lean`, `fluxibri/{fleet,placement,network_profile,gate_config,gate_http,models_ctl}.py` | Active core investment: fail-closed guarantees, Lean 4 proofs, and measured hardware evidence |
    | **Tier 2: Lean Reference Layer** *(Minimal &amp; Stable)* | OpenAI (`:8091/v1`), `/power`, `/channels`, session socket, MCP, and ACP contracts, `fluxibri-sessiond` (incl. SQLite WAL memory &amp; Context Capsule), CLI/TUI, Voice (default `"dsp"`), macOS app, stdlib doc readers, pure `turn_budget.py` | `fluxibri/{service,api,store,memory_store,memory_capsule,memory_capture,config,tools,tool_access,tui,documents,exports}.py`, `bin/fluxibri.py`, `clients/control/`, `harness/{ask,scheduler,pi_adapter,turn_budget,memory}.py`, `voice/`, `app/`, `bridges/acp/` | Keep minimal, calm, and reliable without growing into a monolithic agent framework |
    | **Tier 3: Frozen Optional Extras &amp; BYO Harness** | External coding harnesses on `http://127.0.0.1:8091/v1` (`model="fleet"`), plus frozen studio/household extras (Photo Booth/PixelArt, Sand3D, EdgeEver, Local 3D Maps, DeskDive, local `harness/swarm.py`) | `workers/{pixelart,sand3d}/`, `fluxibri/edgeever_bridge.py`, `harness/{swarm,burst_swarm}.py`, optional bridges | Frozen optional integrations outside the core mission. Powergate's `swarm`/`fleet` routing alias stays Tier 1 |

Turn-scoped prompts share guidance between Ask and Voice with the local clock and at most two skill files (`.agents/skills/`, overridable via `~/.fluxibri/skills`). Tool permissions and placement always stay in code.

Pure turn hygiene lives in `harness/turn_budget.py` (stdlib-only, zero I/O, zero clocks) and mirrors verbatim into `harness/pi/fluxibri-tools.ts` (`pi.on("context")`). It tracks KV estimates, tool rounds, and Powergate headers (`X-Power-Tier`, `X-Power-Tokens`, `X-Power-Surplus-W`) without duplicating policy. Stale oversized tool outputs prune deterministically while preserving recent results, `status=ok|error`, `PRIVATE_RESULT` markers, and durable write receipts (`memory_save`, `note_write`, `document_export`, `dossier_settings`, `workspace_write`).

### How a request picks a model

Powergate resolves every request in five fail-closed stages logged in the decision stream ([operations.md](operations.md#reading-a-gate-decision)).

<figure class="fx-visual-figure fx-diagram" markdown>
![Powergate Request Pipeline](assets/diagrams/routing-pipeline.svg){ loading=lazy }

<figcaption>Five-stage fail-closed admission pipeline on 127.0.0.1:8091. Invalid JSON, unsupported paths, stale signals, and full slots refuse cleanly without waking standby workers.</figcaption>
</figure>

1. **Validate pre-proxy.** Reject malformed JSON, empty or non-object `messages`, voice models on chat (`400`), and unsupported `/v1/*` paths (`404 unsupported_endpoint`) before sampling power or waking any worker.
2. **Select capability and tier.** Any `image_url` part selects vision (`decide_vision`). Live surplus maps interactive text to `small`, `large`, or `batch`, and enforces `batch` for background work. Battery buffer, opt-in green grid (with CO₂ veto), and cheap tariff apply only to interactive text.
3. **Honor named models and floors within watts.** Powergate keeps an explicit `channel:model` only when its channel draw fits within the granted tier (logged as `named=`). `X-Required-Tier: small|large` states a minimum floor from `fluxibri/task_profile.py` and returns `503` with `Retry-After` if energy falls short.
4. **Score eligible workers (`rust-gate/src/fleet.rs`).** Automatic routes (`agent`, `fluxibri-small`, `swarm`, and configured aliases like `fleet`) filter by tool specialists, `text_only`, `max_inflight`, and circuit breakers. Scoring also accounts for voice leases, host-group locks, passive warmth (`backend_running`), and EWMA latency, proved in `verification/FleetDispatch.lean`.
5. **Reserve, fit context, and stream.** Powergate holds a slot until the response or SSE stream finishes (returning `429` when slots are full or `503` when overlapping watt draw exceeds surplus). If prompt plus token budget exceed a worker's `context_window`, Powergate tries wider peers first, trims to remaining room (`X-Power-Tokens`), and returns `413` only if no room remains.

Model identifiers live in deployment config (`MODEL_SMALL`, `MODEL_LARGE`, `MODEL_VISION`, `VOICE_ALIAS`, `CHANNELS_JSON`, `MODEL_POOLS_JSON`), never hardcoded in clients.

### Text, vision, and media paths

=== "Text &amp; vision"

    - `POST /v1/chat/completions` separates `interactive` and `background` work via `X-Job-Class`.
    - Fresh telemetry bridges brief exporter outages up to `ENERGY_STALE_MAX`. Invalid or non-finite readings close admission at once.
    - Unconfigured text model names (such as `gpt-4` from generic OpenAI clients) map to the granted tier default in both `mode=on` and `mode=off`. Only `X-Power-Bypass` forwards them verbatim to the default text channel.
    - One multimodal server can back both `text` and `vision` channels on a single base URL while keeping distinct admission policies (`decide` vs `decide_vision`).
    - An SSE stream that closes without `[DONE]` fails the request and updates channel circuit health.

=== "Control snapshots"

    - `GET /power` returns active `decision`, plus `voice`, `vision`, and `burst` verdicts when configured. `burst` enforces `Policy.burst_min_surplus_w` and fails closed on stale or refused readings.
    - `GET /channels` stays passive via `WarmProbe` `/healthz` and reports live inflight slots, circuits, warmth, and declarative `family`, `accelerator` (`gpu|npu|cpu|apple`), and `size_class` (`small|medium|large`) metadata.
    - `GET /v1/models` checks `WarmProbe` first so cold `on_demand` workers never wake during discovery. It serves configured `fluxibri-pool` and `fluxibri-channel` entries when cold and prepends live upstream models when warm or direct.

=== "Images &amp; 3D"

    - Image channels (`/v1/images/generations`, `/v1/images/edits`) reserve their physical `host_group` against concurrent inference and voice leases on the same device.
    - `fluxibri-sessiond` runs a serial image queue (`image.submit`, `image.status`, `image.result`, `image.cancel`) that keeps pre-dispatch refusals retryable.
    - Photo Booth, pixel-art cutouts, and Sand3D renders sit behind the same loopback gate contract. See [Media and 3D contracts](pixelart-pipeline.md) and [optional image worker setup](operations.md#run-the-optional-mac-image-worker).

### Shared Context Capsule and persistent memory

`fluxibri-sessiond` owns durable user memory in `~/.fluxibri/state/memory.db` (SQLite WAL, mode `0600`, stdlib `sqlite3`, zero external DB daemon). On first open it imports legacy `facts.jsonl` and `journal*.jsonl` files without modifying them.

- **Hybrid recall and provenance (`fluxibri/memory_store.py`):** Retrieval fuses FTS5 `word` (keeping `._-:/` for ports, paths, and IDs), FTS5 `trigram` (German compounds and umlauts), and optional 256-d int8 local embeddings via RRF (`k = 60`, falling back to `fts5_only`). Every fact carries `fact_id`, `source_sha256`, `evidence_span.quote_sha256`, authority order (`user_correction > user_explicit > observed > inferred`), credential rejection, bi-temporal `as_of`, scope isolation (`private`, `household`, `project:<id>`), soft tombstone `forget`, and atomic `undo`.
- **Carrier / Residual prompt split (`fluxibri/memory_capsule.py`):** `messages[0]` holds only the slow-changing `Carrier` so model KV prefix caches stay warm across turns. It combines the static persona, sorted tools, and sealed `[FLUXIBRI_CAPSULE v1 rev=...]` (zero timestamps, ages, or scores; prompt-injection escaped; verified by `capsule_rev`, `carrier_sha256`, and `facts_merkle_sha256`). Per-turn clock, active skills, and query hits outside `carrier_fact_ids` travel in the trailing `Residual` user block.
- **One surface across every client:** `Fluxibri.app` (`⌘K` Memory Inspector), CLI/TUI, Voice, and ACP (`project:<sha256[:12]>`) call the same `capsule.get` and `memory.*` RPCs over `~/.fluxibri/session.sock`. Stage-1 capture (`fluxibri/memory_capture.py`) runs only on user turns. Stage-2 `memory_dream` creates SHA-256 SQLite snapshots and rolls back on eval regression. `rust-gate/` stays untouched and zero new ports are added.

## The voice path

Fluxibri Voice decouples capture, speech recognition, language reasoning, and speech synthesis across separate processes and optional hosts:

```text
Microphone -> ASR -> Brain (through Powergate) -> TTS -> Speaker
```

- Lease ownership: `fluxibri-sessiond` acquires, renews at turn boundaries, and releases the voice grant from Powergate. Powergate alone decides eligibility and duration. Expiry stops the runtime immediately, while a renewal refusal allows a brief audible goodbye before cleanup.
- Process and socket separation: Frontends attach over `~/.fluxibri/session.sock`. The native audio client (`voice/client/Shared/`) streams binary frames over the separate voice audio socket.
- Dialogue, recovery, and skills: Completed turns persist alongside harness context so restarted sessions recover history and acquire a fresh grant. Capability questions stay tool-free, tool rounds report explicit stages (`thinking`, `tool`, `speaking`), and at most two skill files attach per turn without adding tools.
- Opt-in local neural turn detection (`voice/turn_worker_process.py`): Default mode is half-duplex `"dsp"` (`UTTERANCE 0x04`). Opting into `"smart_turn_v3"` or `"atd_nano"` (with opt-in AEC) streams 320 ms 16 kHz PCM chunks over the existing voice socket to an isolated CPU sidecar. That sidecar runs with `HF_HUB_OFFLINE=1`, SHA-256 weight checks, a `<200 ms` step cap, fail-closed `"dsp"` fallback, and zero new network ports. Barge-in (`INTERRUPT 0x05`) aborts TTS or brain generation but waits for durable writes (`note_write`, `work_checkpoint`) to finish.

Web lookup sits behind one seam (`runtime.searxng_url` or public RSS fallback) with bounded passage extraction. The default persona lives in `prompts/personas/default.txt`, and retired end-to-end research code stays strictly in `archive/`.

### Multi-agent swarm path (Tier-3 optional)

External coding harnesses connect directly to `http://127.0.0.1:8091/v1` with `model="fleet"`. Powergate's built-in `swarm`/`fleet` routing alias stays Tier 1. The local prototype (`harness/swarm.py`) stays optional for multi-file tasks. It plans `{file, instruction}` slices via Powergate, isolates each member in a git worktree, enforces `.pi/SWARM.md` (`fleet` alias only, `swarm_wait`, verifier `Sign-off`), and records lessons.

### Placement, observability, and limits

- Constraint placement (`fluxibri/placement.py`): `make placement` assigns functions under RAM (`worker_ram_gb`, defaulting to `max(0, 0.85 * ram_gb - 1 GB)`), accelerator, and storage bounds. It scores by `tokens` (unknown draw gets zero background credit), `service`, or verified `task_latency` ([models.md](models.md#bounded-task-latency-and-jetson-energy-2026-12-11)).
- Observability at the gate: Every call carries `X-Fluxibri-Request` and optional sanitized `X-Fluxibri-Trace` (`[A-Za-z0-9._-]`, max 64 chars). Powergate logs bounded, prompt-free `gate.request` and `gate.forward` records including `trace_id`, `prompt_tokens`, and `completion_tokens` (extracted from 2xx JSON or `<= 64 KiB` SSE lines, aggregated by `scripts/stats.py`). MLX workers support `stream_options.include_usage`. Never co-host two large resident models on a 16 GiB Mac.
- Deliberate limits: Loopback or trusted LAN only. No custom auth layer, no hidden gate queue, no weights in Git, no cluster controller, no web UI, and no ungated electrical or home-automation switching.

---

## Part II — Reference contracts and topology

### Single Rust Powergate authority

The workstation runs `fluxibri-gate --production` (`rust-gate/`) on loopback `:8091` as Fluxibri's single Powergate implementation. The legacy Python `powergate/` server (~10.9k LOC) is retired (see the 2026-12-30 ADR in [decisions.md](decisions.md)).

- Single authority and CLI modes: `fluxibri-gate` owns serving (`--production`), isolated drills (`--experimental` on a non-8091 loopback port), config validation (`--check --json --env-only`), and direct Lean 4 checks (`--eval-policy`, `--eval-fleet`).
- Clean Python boundary: `fluxibri/network_profile.py` handles host URL rewriting, thin `fluxibri/gate_config.py` delegates env validation to `fluxibri-gate --check --json --env-only`, and `tests/gate_fixture.py` runs `make doctor-dev` directly against the real Rust binary.
- Rollback posture: Roll back by checking out the last known-good Git revision or pinned release binary and running `python3 scripts/setup.py --install-gate --core` (see [Operations](operations.md#production-rust-powergate-and-rollback) and [PRD](prd.md#engineering-release-gate)).

??? info "Rust Powergate contract modules and verification"

    | Contract area | Rust implementation (`rust-gate/src/`) | Verification boundary |
    |---|---|---|
    | Telemetry, freshness &amp; trend | `telemetry.rs`, `main.rs` (`/power` incl. `burst` and `/energy` v2) | `cargo test --locked --manifest-path rust-gate/Cargo.toml`, live doctor checks |
    | Policy &amp; config schema | `policy.rs`, `config.rs`, `fluxibri-gate --check --json --env-only` | Rust unit/config tests, `verification/Powergate.lean` (`--eval-policy`) |
    | Fleet scheduler | `fleet.rs` (slots, warmth, EWMA latency, voice yield, image locks) | Rust fleet tests, `verification/FleetDispatch.lean` (`--eval-fleet`) |
    | Routing &amp; response proxy | `routing.rs`, `proxy.rs`, `context_budget.rs` (SSE, `413` room fit, `model_loading`, `X-Fluxibri-Trace`, prompt-free token telemetry) | Rust HTTP/proxy/context integration tests |
    | Reservations &amp; voice leases | `reservations.rs` (`/v1/session*`, slots, `429`, circuits, hashed grants) | Rust lifecycle and concurrency tests |
    | Network profiles &amp; inventory | `network.rs`, `main.rs` (`/channels`, `/v1/models`, `/network`), `fluxibri/network_profile.py` | Rust inventory/network tests, `tests/gate_fixture.py` |
    | Artifact promotion policy | `fluxibri/artifact_promotion.py` | `verification/ArtifactPromotion.lean`, `make verify-lean` |

## The session control API

`fluxibri-sessiond` speaks single-line JSON over `~/.fluxibri/session.sock` (mode `0600`). Audio travels over its own binary socket.

Records persist under `~/.fluxibri/state/sessions/` (`0700` dir, `0600` files). A **conversation** holds identity, turns, notes, and work state, while a **lease** tracks only the live voice grant. Disconnecting a text client stops its subprocess while keeping confirmed work, and restarting `fluxibri-sessiond` marks interrupted sessions `failed` (`session_owner_restarted`) without resurrecting leases. The shared Rust client (`clients/control/`) serves AppKit, `fluxibri status --json`, and read-only `fluxibri mcp` ([MCP setup](harness-acp-bridge.md#read-fluxibri-status-from-an-mcp-client)).

??? info "Session service RPC reference (22 method groups)"

    | # | Method group | Purpose |
    |---:|---|---|
    | 1 | `system.hello`, `system.capabilities` | Protocol version, service PID, supported capability flags |
    | 2 | `config.effective`, `config.reload` | Resolved profile snapshot and user config reload |
    | 3 | `status.get` | Full status snapshot including active session list |
    | 4 | `workspace.status`, `workspace.queue` | Compact power fields, persona, recent sessions (`1–50`), and queue retry state |
    | 5 | `workspace.edgeever.status`, `workspace.edgeever.resolve` | Secret-free EdgeEver health probe and single-flight `@fluxibri` comment resolution |
    | 6 | `image.design` | Stateless multimodal slogan, prompt, and layout derivation from a local photo |
    | 7 | `image.submit`, `image.status`, `image.result`, `image.cancel` | Queue `generate`/`edit` renders, inspect position, fetch artifacts, or cancel waiting jobs |
    | 8 | `session.create`, `session.start`, `session.end` | Open a conversation, launch voice runtime, or stop runtime and release lease |
    | 9 | `session.ask`, `session.ask_memory` | Submit text question (up to 4,000 chars, optional `request_id`), resume work, or query memories |
    | 10 | `session.ask.cancel` | Idempotently stop in-flight Ask subprocess group(s) (`SIGTERM -> 2 s -> SIGKILL`) |
    | 11 | `conversations.delete` (`session.delete`) | Delete a saved conversation, failing closed with `session_active` when active |
    | 12 | `session.renew`, `session.activity`, `session.tts_voice` | Turn-boundary lease renewal, live stage updates, and active speech tier reporting |
    | 13 | `session.transcript`, `session.answer`, `session.turn_failed` | Persist turn inputs/outputs or display-safe turn failures |
    | 14 | `session.history`, `session.recent`, `session.note` | Durable turns, confirmed note links, summaries, and bounded note reads |
    | 15 | `session.work_checkpoint`, `session.work_release`, `session.work_recall` | Record confirmed multi-step progress, release active claim, or focus work by topic |
    | 16 | `session.get`, `session.list`, `session.attach`, `session.subscribe` | Inspect sessions, hold frontend attachment, and subscribe to live events |
    | 17 | `diagnostics.run` | Session inventory plus live power summary |
    | 18 | `task.list`, `task.get`, `task.create` | List, inspect, or enqueue background, receipt, and `model3d` tasks |
    | 19 | `task.cancel`, `task.retry`, `tasks.delete` (`task.delete`) | Cancel or retry jobs, or delete queued/finished tasks (failing closed on `task_active` or unsafe paths) |
    | 20 | `task.share`, `task.artifact` | Share 3D tasks with read-only MCP and read bounded artifact chunks (`shared_only: true`) |
    | 21 | `capsule.get`, `memory.facts.{list,add,search,pin}` | Fetch sealed Carrier/Residual Context Capsules and list, add, search, or pin scoped facts |
    | 22 | `memory.{forget,undo,inspect}`, `memory.dream.{run,rollback}` | Tombstone or hard-delete facts, reverse reversible events, inspect SHA-256 lineage, and run or revert dream snapshots |

### Reference node roles

Each host in the reference deployment fills one hardware role. Measured packs, memory ceilings, and throughput live in [models.md](models.md).

??? info "Reference fleet node roles (6 hosts)"

    | Host | Role | Primary channels &amp; ports |
    |---|---|---|
    | **Workstation (Apple Silicon)** | Powergate (`:8091`), session service, macOS app, unified multimodal MLX lane, optional loopback media/code workers | `mac-text`/`mac-vision` (`:8090`), `mac-image` (`:8094`), `mac-code` (`:8095`), `mac-pixelart` (`:8096`), `:8099` |
    | **ROCm GPU server (`fluxibri-server`)** | High-throughput on-demand burst text and multi-slot swarm lane | `gpu-text` (`:8088`, `qwen4-35b-a3b` `UD-IQ3_S` + MTP) |
    | **CUDA edge node (`jetson`)** | Always-ready voice brain and low-watt text/tool lane (legacy `:8090` gate retired) | `jetson-text` (`:8080`) |
    | **Snapdragon laptop (`t14s`)** | Multi-session Hexagon NPU lane, SSD-backed ARM64 CPU lane, on-demand 3D worker, optional SearXNG (retired `:8098` 4-HTP lane) | `t14s-npu` (`:8087`), `t14s-cpu` (`:8089`), `t14s-3d` (`:8096`), SearXNG (`:8092`) |
    | **Vision &amp; audio edge (`pi`)** | AX650 NPU vision, German TTS tiers, resident Vosk ASR (`:8083`/`:8084` CPU text retired) | `pi-vision` (`:8082`), `pi-voice` (`:8186`/`:8185`/`:8085`), ASR (`:8086`) |
    | **ARM64 MoE burst (`pi-worker`)** | Optional on-demand sparse MoE CPU text worker | `pi-worker-cpu` (`:8191`, `fluxibri-cpu.service`) |

### Port convention

Clients connect only through three local entry seams. Worker and loopback backend ports sit behind Powergate and `fluxibri-on-demand`.

| Public entry seam | Endpoint | Role |
|---|---|---|
| **Powergate HTTP** | `http://127.0.0.1:8091/v1` (plus `/power`, `/channels`, `/healthz`) | Sole inference, image, and voice-grant authority (`rust-gate/`) |
| **Rust `/energy` v2 exporter** *(optional)* | `http://127.0.0.1:9102/energy` | Bare-metal renewable grid and hybrid meter exporter (`fluxibri-energy-exporter`) |
| **Session control socket** | `~/.fluxibri/session.sock` (`0600`) | Durable conversations, tasks, voice leases, and native app RPCs (`fluxibri-sessiond`) |

Every tracked unit and worker profile under `deploy/` must match the port table below (`scripts/check_ports.py`, checked in `make verify-local`). On-demand public ports run `fluxibri-on-demand` with passive `/healthz` probes (starting loopback `82xx`/`180xx`/`8192` backends on first admitted call and stopping them after idle). Pi Vosk ASR (`:8086`) stays resident. Run `fluxibri hosts` to inspect live routes from Powergate.

??? info "Complete port convention (39 ports)"

    | Port | Who | What |
    |---|---|---|
    | `8090` | workstation | Unified MLX server (Unsloth Core MLX, Gemma 4 12B — text + vision) |
    | `8091` | workstation | Powergate (the sole gate) |
    | `9123` | workstation | plant-sim (demo PV) |
    | `8080` | Jetson | llama.cpp CUDA (`qwen3.5-2b-unimerge` Q8_0 — voice brain &amp; small text; `qwen3.5-4b` rollback) |
    | `8082` | Pi 5 | AX650 NPU vision (`ax-vision`) |
    | `8083` | Pi 5 | retired `pi-llama` CPU text (disabled) |
    | `8084` | Pi 5 | retired `pi-inkling` (disabled) |
    | `8085` | Pi 5 | tiny-voca-de (TTS for saved sessions and rollback) |
    | `8086` | Pi 5 | vosk ASR |
    | `8087` | T14s (Snapdragon) | on-demand Hexagon NPU 3-HTP (`t14s-npu`, `fluxibri-worker@npu.service`, `qwen3.5-4b`) |
    | `8088` | ROCm server | on-demand RDNA3 ROCm GPU (`gpu-text`, `qwen4-35b-a3b` `UD-IQ3_S` + built-in MTP, 18.03 GiB VRAM, 2 × 16K slots; `qwen3.5-9b-unimerge` / `gemma-4-12b` rollback) |
    | `8089` | T14s (Snapdragon) | on-demand ARM64 CPU + SSD-engram (`t14s-cpu`, `fluxibri-worker@cpu.service`, `qwen4-35b-a3b`) |
    | `8092` | T14s (Snapdragon) | SearXNG metasearch (self-hosted search door, JSON API) |
    | `8098` | T14s (Snapdragon) | retired Hexagon NPU 4-HTP 9B lane (removed; Pareto-dominated by `:8087` + `:8089`) |
    | `8094` | Mac (optional loopback worker) | MFLUX image generation and editing (`mac-image`, `com.fluxibri.image`) |
    | `8095` | Mac (optional loopback worker) | llama.cpp GGUF code/text worker (`mac-code`, `com.fluxibri.code`) |
    | `8096` | Mac / T14s (host-local loopback) | Mac pixel-art worker (`mac-pixelart`, `workers/pixelart/`); T14s 3D worker (`t14s-3d`, `fluxibri-worker@3d.service`) |
    | `8097` | optional render host / tunnel | Sand3D isolated 3D render worker (`workers/sand3d/server.py`) or T14s 3D tunnel (`t14s-3d` -> `:8096`) |
    | `8099` | Mac (optional loopback pilot) | Unsloth Core MLX text worker behind `on_demand` (`workers/unsloth-text/`) |
    | `8185` | Pi 5 | Phonon 40M German (TTS) |
    | `8186` | Pi 5 | sanoTTS `de-nano` (TTS) |
    | `8191` | spare Pi 5 (loopback) | Optional Tarkh CPU text worker (`pi-worker-cpu`, `fluxibri-cpu.service`, `fluxibri-on-demand` standby proxy) |
    | `8192` | spare Pi 5 (loopback) | on-demand Tarkh `quanta_core` engine behind the `:8191` proxy |
    | `8290` | workstation loopback | on-demand Unsloth Core MLX backend behind the `:8090` proxy |
    | `8294` | workstation loopback | on-demand MFLUX backend behind the `:8094` proxy |
    | `8295` | workstation loopback | on-demand GGUF backend behind the `:8095` (`com.fluxibri.code`) proxy |
    | `8296` | workstation loopback | on-demand pixel-art backend behind the `:8096` proxy |
    | `8299` | workstation loopback | on-demand Unsloth Core MLX backend behind the `:8299` pilot proxy |
    | `18080` | Jetson loopback | on-demand llama.cpp backend behind the `:8080` proxy |
    | `18082` | Pi 5 loopback | on-demand native `fluxibri-ax-vision` AX650 backend behind the `:8082` proxy |
    | `18085` | Pi 5 loopback | on-demand tiny-voca-de TTS backend behind the `:8085` proxy |
    | `18087` | T14s loopback | on-demand Hexagon NPU backend behind the `:8087` proxy |
    | `18088` | ROCm server loopback | on-demand llama.cpp ROCm backend behind the `:8088` proxy |
    | `18089` | T14s loopback | on-demand CPU backend behind the `:8089` proxy |
    | `18096` | T14s loopback | on-demand 3D (`llama-cpp`) backend behind the `:8096` proxy |
    | `18098` | T14s loopback | retired 4-HTP NPU backend behind `:8098` (removed) |
    | `18185` | Pi 5 loopback | on-demand Phonon TTS backend behind the `:8185` proxy |
    | `18186` | Pi 5 loopback | on-demand sanoTTS backend behind the `:8186` proxy |
    | `8789` | workstation loopback (optional) | Tachyon place lookup for local 3D maps |
