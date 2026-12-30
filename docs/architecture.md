---
title: Architecture and routing
description: Fluxibri's solar-powered inference architecture — timeless process boundaries and routing rules, followed by reference contracts, node roles, and port conventions.
updated: 2026-12-30
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Architecture</div>

# Architecture and routing

Fluxibri's solar-powered inference architecture: timeless process boundaries and routing rules, followed by reference contracts, node roles, and port conventions.

</div>

Powergate is the admission and routing authority for Fluxibri's local worker
fleet. It selects a configured worker per model call using live energy policy,
capability, and capacity, allowing concurrent work across devices within those
limits. Voice composes speech recognition, language inference, and speech
synthesis as independent stages that can run on different hosts.

This page has two parts. **Part I** defines the stable conceptual architecture
and routing model, independent of specific model packs. **Part II** documents
the reference contracts, Rust/Python gate parity, node roles, and port
conventions.

---

## Part I — Core architecture

```mermaid
flowchart LR
    Plant["Energy Exporter (PV, load, battery, tariff)"] -->|HTTP JSON, cached| Gate["Powergate (:8091) check -> decide -> route"]
    Clients["Clients (CLI, TUI, Native App, Editors, Scheduler)"] -->|Unix socket JSON-lines| Session["Session Service (conversations, work, leases)"]
    Clients -->|OpenAI HTTP + /power| Gate
    Session -->|Voice grants & Ask harness| Gate
    Gate -->|Text & Vision HTTP| TextW["Local Text / Vision Workers"]
    Gate -->|Images & 3D HTTP| MediaW["Local Media & 3D Workers"]
    Gate -->|Voice lease grant| Voice["Split Voice Runtime (ASR -> Brain via Gate -> TTS)"]
    Clients -.->|Binary local audio socket| Voice
```

*Audio frames travel directly between the audio client and voice runtime over a
local socket. Powergate grants, meters, and revokes the voice session without
proxying audio.*

### Architectural principles

- **Single decision authority.** Powergate alone decides whether and where a
  model call runs. Workers advertise capability and capacity, while clients,
  harnesses, and schedulers submit requests and honor the verdict.
- **Pure decisions at the center.** Policy, telemetry decoding, routing,
  context accounting, and fleet scheduling are deterministic pure functions
  with injected inputs and clocks. Thin I/O adapters keep parity and failure
  tests fast and reproducible.
- **Fail closed with explicit refusals.** Missing draw, stale telemetry,
  invalid payloads, full capacity, and open circuits produce a machine-readable
  `error.type`, `error.code`, and `Retry-After`, never a cloud fallback or
  silent downgrade.
- **Contracts before implementations.** OpenAI-compatible HTTP, the JSON energy
  snapshot, worker `/healthz` and `/v1/models`, the session socket API, and ACP
  are the durable seams. Service managers, model paths, device runtimes, and
  optional experiments stay behind them.
- **One state owner per resource.** Powergate owns in-memory reservations and
  voice grants, and the session service owns durable conversations, work
  records, and leases. Workers own local runtimes and model memory, and the
  scheduler owns its task queue. Callers confirm side effects with the owner
  before reporting success.
- **Local by construction.** Inference, household memory, and audio stay on the
  installation. There is no cloud fallback, cluster control plane, or web UI.
  Optional web, speech, or workspace extensions stay opt-in and fail safe.
- **Rust authority with Python reference and rollback.** The Rust gate is the
  production authority on loopback `:8091`. The dependency-free stdlib Python
  gate remains runnable and parity-tested as the immediate rollback gate.

### Process boundaries and single authorities

Five cooperating boundaries define the runtime. Host profiles under
`deploy/hosts/` supply only OS supervision and channel configuration below
them.

| Boundary | Owns | Must not | Primary code & seams |
|---|---|---|---|
| **Powergate** | Signal validation, policy evaluation, capability routing, Lean-verified fleet arbitration, slot/watt reservations, voice grants, circuit breakers | Queue requests, import cloud/model SDKs, or silently allow uncertain signals | `rust-gate/src/` (production), `powergate/` (reference/rollback), `verification/FleetDispatch.lean` |
| **Session Service** | Durable conversations, confirmed work checkpoints, voice lease lifecycle, image/3D/receipt task orchestration, local Unix control socket | Duplicate energy policy or bypass Powergate | `fluxibri/` (`sessiond`, `api.py`, `prompts.py`, `search_core.py`, `skills.py`, `task_profile.py`, `placement.py`, `artifact_promotion.py`) |
| **Harness** | Ask loop, tool authorization and execution, pure observational turn-budget metering and idempotent stale-tool-output pruning, household memory & recall, solar task scheduler, multi-agent swarm orchestration | Override gate verdicts, compute energy policy, name concrete models in swarm runs, or launch workers directly | `harness/` (`ask.py`, `pi_adapter.py`, `turn_budget.py`, `scheduler.py`, `swarm.py`, `memory.py`), `.agents/skills/` |
| **Workers** | Native model, speech, image, and 3D runtimes; on-demand start/idle-stop proxies; local hardware/memory lifecycle | Expose a public routing door or make energy decisions | `workers/`, `fluxibri-on-demand` / `workers/on_demand.py`, `voice/` |
| **Native Clients & Bridges** | Terminal CLI/TUI, macOS menu-bar app, shared Rust socket client, read-only MCP status server, ACP editor bridge, optional browser/desktop bridges | Read private session state outside the socket API or hide a second router | `bin/fluxibri.py`, `fluxibri/tui.py`, `app/`, `clients/control/`, `bridges/` |

### Three-tier focus boundary

Fluxibri separates its core energy-and-hardware infrastructure from its minimal
reference clients and frozen optional integrations so external harnesses can
plug in without expanding the core runtime:

| Tier | Scope | Code & contracts | Posture |
|---|---|---|---|
| **Tier 1: Core Layer** *(Primary Investment)* | Energy-aware admission & routing, `/energy` renewable signals, bare-metal standby proxies, native heterogeneous worker bindings & host deploy profiles, core Lean 4 proofs, fleet placement & `Wh/req` accounting | `rust-gate/`, `powergate/`, `workers/{on-demand-rust,on_demand.py,unsloth-text,apple-text,gguf-text,pi-vision}`, `deploy/hosts/`, `verification/{Powergate,FleetDispatch}.lean`, `fluxibri/{fleet,placement,network,gate_http,models_ctl}.py` | Primary investment: strict Python↔Rust parity, fail-closed guarantees, and measured hardware evidence |
| **Tier 2: Lean Reference Layer** *(Minimal & Stable)* | Public local contracts (OpenAI `:8091/v1`, `/power`, `/channels`, session socket, MCP, ACP), `fluxibri-sessiond`, minimal CLI/Voice/macOS Desktop clients, bounded household tools, and pure idempotent turn hygiene | `fluxibri/{service,api,store,config,tools,tool_access,tui}.py`, `bin/fluxibri.py`, `clients/control/`, `harness/{ask,scheduler,pi_adapter,turn_budget,memory}.py`, `voice/` (default `"dsp"`), `app/`, `bridges/acp/` | Keep minimal, calm, and bug-fixed. Do not expand into a general-purpose agent framework |
| **Tier 3: Frozen Optional Integrations & BYO Harness** | Bring-your-own external agent or coding harness over `http://127.0.0.1:8091/v1` (`model="fleet"`), plus optional studio/household extras (Media/PixelArt, Sand3D, EdgeEver, Local 3D Maps, DeskDive, local `harness/swarm.py` / `burst_swarm.py`) | `workers/{pixelart,sand3d}/`, `fluxibri/edgeever_bridge.py`, `harness/{swarm,burst_swarm}.py`, optional bridges | Frozen optional integrations outside the core mission (candidates for external extraction). Powergate's `swarm`/`fleet` routing alias stays Tier 1 |

Turn-scoped instructions share response guidance between Ask and Voice and pass
the local clock plus selected skills (`.agents/skills/`, overridable via
`~/.fluxibri/skills` or `FLUXIBRI_SKILLS_DIR`). Tool permissions, work
confirmation, and placement stay outside the model.

Pure turn hygiene lives in `harness/turn_budget.py` (zero I/O, zero clocks,
stdlib-only) and runs across `harness/ask.py`, `harness/pi_adapter.py`, and
`harness/swarm.py`. `TurnBudget` and `format_turn_meter()` surface KV usage,
tool-round progress, and Powergate's response headers (`X-Power-Tier`,
`X-Power-Tokens`, `X-Power-Surplus-W`) without duplicating energy policy.
`prune_stale_tool_outputs()` compacts the oldest oversized tool results above
the active channel's trigger fraction deterministically and idempotently. It
preserves recent tool results, durable `repeat_safe_write` receipts
(`memory_save`, `note_write`, `document_export`, `dossier_settings`,
`workspace_write`), `status=ok|error` tags, and confinement markers such as
`PRIVATE_RESULT`. The Pi extension `harness/pi/fluxibri-tools.ts` mirrors this
logic verbatim in `pi.on("context")` for live outbound context pruning.

### How a request picks a model

A client submits a capability request and logical model alias; Powergate
resolves the route in a fixed order recorded in the decision log
([operations.md](operations.md#reading-a-gate-decision)):

1. **Content picks the capability.** Any `image_url` part selects vision
   (`decide_vision`). A voice model name on `/v1/chat/completions` returns
   `400` pointing to `POST /v1/session`.
2. **Surplus picks the tier.** `policy.decide()` maps live surplus to small,
   large, or batch for interactive work, and enforces the batch bar for
   background work. Battery buffer and cheap tariffs are interactive concessions
   only; voice uses its own continuous-watt threshold.
3. **A named model stays only within the granted watts.** `channel:model` (or
   an advertised channel name) is honored only when its channel costs no more
   than the granted tier. A dearer or unmeasured channel is refused; the log's
   `named=` field records the outcome.
4. **A declared floor is a requirement, not a reservation.**
   `X-Required-Tier: small|large` states the weakest tier the caller accepts.
   If the energy verdict covers it, the call proceeds; otherwise Powergate
   returns `503` naming the tier, verdict, and `Retry-After`. The task floor
   comes from the deterministic prior in `fluxibri/task_profile.py` (optionally
   calibrated per bucket via `make routing-report`, never overriding energy).
   `fluxibri-small` prefers the small pool and cap when permitted; background
   calls still must clear the batch threshold.
5. **Automatic text picks an eligible worker before dispatch.** The `agent`
   alias follows the granted tier, with optional peers in `MODEL_POOLS_JSON`.
   Tool specialists participate only when that single tool is forced;
   `text_only` peers participate only in plain text turns. Powergate respects
   `max_inflight`, skips cooling circuits, and accounts for occupied boards and
   active voice leases against live surplus. Marking socket-activated workers
   `on_demand: true` keeps diagnostic probes passive.
6. **Dynamic `swarm` route and named aliases (`powergate/fleet_scheduler.py`).**
   Except for hardware-unique capabilities, no node is statically reserved. The
   built-in `swarm` route spans all configured `text` channels and adapts as
   nodes join or drop out; named aliases (such as `fleet`) provide ordered
   fallback groups. Admission and scoring (slot occupancy, cold-start
   `on_demand` spillover using real `backend_running` state, EWMA latency,
   exclusive image renders, solar watt budgets, and dynamic voice I/O yield via
   `io_host_group`) are formally verified in `verification/FleetDispatch.lean`
   (`make verify-lean`).
7. **Dispatch occupies a slot until the request or stream ends.** Aliases
   sharing a backend URL share capacity. Exhausted slots return `429` with
   `Retry-After`; insufficient power for overlapping requests returns `503`.
   A request goes to one worker, and `X-Power-Model` plus `X-Fluxibri-Channel`
   report the route.
8. **The answer allowance fits the worker's context window.** The policy token
   budget is a ceiling. When prompt plus budget exceed a worker's window,
   Powergate tries wider peers first, trims to remaining room (`X-Power-Tokens`),
   and refuses with `413` only when the prompt leaves no room.

Model identifiers are deployment data (`MODEL_SMALL`, `MODEL_LARGE`,
`MODEL_VISION`, `VOICE_ALIAS`, `CHANNELS_JSON`, and `MODEL_POOLS_JSON`). Code
defaults exist only so a bare checkout boots, and Powergate warns on startup if
tier models are unset.

### Text, vision, and media paths

- **Text and vision (`/v1/chat/completions`):** Pre-proxy validation rejects
  malformed JSON, non-object bodies, and missing, non-array, empty, or
  non-object-entry `messages` with `400 bad_request` before sampling power,
  routing, leasing, or waking an `on_demand` worker. `X-Job-Class` separates
  `interactive` from `background`. Telemetry freshness bridges brief transport
  outages up to `ENERGY_STALE_MAX`; invalid readings close admission
  immediately. Unconfigured text model names (such as `gpt-4` from generic
  OpenAI clients) resolve to the granted tier default identically in `mode=on`
  and `mode=off` (only `X-Power-Bypass` forwards them verbatim to the default
  `text` channel). A unified multimodal server can back both `text` and `vision`
  channels on one base URL while retaining distinct policies (`decide` vs
  `decide_vision`). A stream that drops without `[DONE]` fails the request and
  updates channel health.
- **Control snapshots (`/power`, `/channels`, `/v1/models`):** `/power` exposes
  the active verdicts (`decision`, plus `voice`, `vision`, and `burst` when
  configured). `burst` derives from `Policy.burst_min_surplus_w` and fails
  closed on stale or refused signals. `/channels` echoes optional declarative
  `family`, `accelerator` (`gpu|npu|cpu|apple`), and `size_class`
  (`small|medium|large`) metadata so callers never guess hardware or model
  classes from names or watts. `GET /v1/models` uses the same passive
  `WarmProbe` so cold `on_demand` workers never wake during model discovery. It
  returns configured `fluxibri-pool` and `fluxibri-channel` entries (with
  optional metadata) when cold, and prepends live upstream models when warm or
  direct.
- **Images and 3D (`/v1/images/generations`, `/v1/images/edits`, 3D render):**
  Image channels reserve their physical `host_group` against concurrent
  inference and voice leases on the same machine. The session service runs an
  independent serial image queue (`image.submit`, `image.status`,
  `image.result`, `image.cancel`) that keeps pre-dispatch refusals eligible for
  retry. Photo-booth and print pipelines compose stateless vision design, image
  editing, and native foreground masking behind the same gate contract.
  See [Media and 3D contracts](pixelart-pipeline.md) and
  [optional image worker setup](operations.md#run-the-optional-mac-image-worker).

## The voice path

Fluxibri Voice decouples audio capture, speech recognition, language inference,
and speech synthesis across independent processes and optional hosts:

```text
Microphone -> ASR -> Brain (through Powergate) -> TTS -> Speaker
```

1. **Lease ownership:** Per-user `fluxibri-sessiond` owns every session and
   acquires, renews, and releases the voice grant from Powergate. Powergate
   alone decides eligibility and duration; the session service stores no energy
   policy.
2. **Process & socket separation:** `fluxibri-sessiond` starts and monitors the
   voice runtime (`voice.fluxibri_voice`). Frontends attach over the private
   Unix control socket while the native audio client streams binary frames over
   the separate voice audio socket (`voice/client/Shared/`).
3. **Turn-boundary renewals:** Lease renewals occur at turn boundaries while
   activity updates travel separately. Expiry stops the runtime immediately; a
   renewal refusal grants a bounded grace window so the client delivers an
   audible notice before reaping and releasing the grant.
4. **Dialogue, tools, and recovery:** The voice harness carries recent dialogue
   into each turn and lets the model pick tools within the active turn plan.
   A planned tool advances only after confirmation; completed turns persist in
   the session record alongside harness-side context so restarted sessions
   recover history and acquire a fresh lease before resuming. Planned work can
   be recalled by topic and continued across voice or Ask.
5. **Stage reporting and turn plans:** Capability questions stay tool-free;
   tool rounds run silently with spoken web-call announcements kept out of
   history; the client displays explicit server stage codes (`thinking`,
   `tool`, `speaking`). A read-only preparation step may use the small route
   while synthesis and writes retain the declared floor, with Powergate
   evaluating every call live.
6. **Skills as instruction, not authority:** At most two skill bodies from
   `.agents/skills/` are appended per turn; skills cannot add tools or leave
   the sandbox.
7. **Opt-in local neural turn detection and barge-in (`voice/turn_worker_process.py`):**
   By default (`profile.voice.turn_detector: "dsp"`), the native client uses
   half-duplex DSP VAD and commits turns via `UTTERANCE (0x04)`. Opting into
   local CPU neural end-of-turn or continuous barge-in (with opt-in AEC)
   streams fixed 320 ms 16 kHz mono PCM `AUDIO (0x01)` chunks over the existing
   local voice socket to an isolated CPU subprocess. That sidecar runs with
   `HF_HUB_OFFLINE=1`, SHA-256 weight checks, a `<200 ms` step deadline, and
   fail-closed fallback to `"dsp"`. Barge-in uses bidirectional
   `INTERRUPT (0x05)` to flush TTS playback or abort brain generation while
   honoring durable tool boundaries (`note_write` and `work_checkpoint` finish
   before cancellation). This sidecar uses stdin/stdout IPC behind the local
   voice socket and opens **zero new network ports**.

Web search sits behind one seam (a self-hosted metasearch door when
`runtime.searxng_url` is set, otherwise a public RSS fallback), with bounded
passage extraction before entering the prompt. The default persona lives in
`prompts/personas/default.txt`, separate from the `voice` runtime package.
Retired end-to-end research runtimes remain strictly in `archive/` and are
never imported or started by the active chain.

### Multi-agent swarm path

*Tier-3 frozen optional prototype:* external agent and coding harnesses connect
directly through Powergate (`http://127.0.0.1:8091/v1`, `model="fleet"`), while
Powergate's built-in `swarm`/`fleet` routing alias remains a Tier-1 core
capability. The headless local team loop (`harness/swarm.py` + `pi-swarm`)
remains an optional prototype for two-or-more-file tasks (not a `claude-flow`
replacement), with stale-run `after=` board cursors and temporary plan-dir
cleanup fixed; single-file tasks stay with one agent:

1. **Plan with memory:** The harness calls Powergate once to split the goal
   into `{file, instruction}` pairs, injecting relevant past lessons from
   household memory.
2. **Isolated worktrees:** Each member gets its own git worktree
   (`swarm/<run-id>/<member>`) and a brief addressed by `@member` forbidding
   edits outside its file. All members send the `fleet` alias, so Powergate
   remains the sole router and members never name a worker.
3. **Prompt contract & verification:** `.pi/SWARM.md` defines the operational
   rules (landing commits, handling push rejections, parking via the
   `swarm_wait` tool rather than shell commands, and signing off);
   `harness/test_swarm_prompt.py` guards required clauses. A verifier checks
   the team branch, runs the named test, and posts `Sign-off: <sha> - <result>`.
4. **Completion, reflection, and probing:** On sign-off the coordinator calls
   `swarm_finish`, records lessons via `reflect()` / `record_reflection()`, and
   supports contrastive A/B prompt checks (`probe()`).

Run teams headless via `python3 -m harness.swarm run --goal "<task>" --folder <repo> --budget 1800`
and inspect finished boards with `python3 -m harness.swarm read <folder>`. Size
concurrency to available worker slots (4+ active members bottleneck on
single-slot workers; use multi-slot profiles for larger teams).

### Model placement, observability, and limits

- **Constraint-based placement (`fluxibri/placement.py`):** `make placement` or
  `python3 scripts/placement_report.py MANIFEST --explain` assigns functions to
  nodes under RAM (`worker_ram_gb`, defaulting to `max(0, 0.85 * ram_gb - 1 GB)`),
  accelerator, and storage limits, ranking plans by placed weight, weighted fit,
  and fewer active nodes. Functions score by `tokens` (unknown draw earns zero
  background efficiency credit), `service` (resource fit without inferring LLM
  speed), or `task_latency` (reciprocal median seconds for verified runs. See
  [models.md](models.md#bounded-task-latency-and-jetson-energy-2026-12-11)).
  The shared turn plan (`fluxibri/task_profile.py`) and one-way intent layer
  (`fluxibri/tool_intent.py`) propagate floors uniformly across Ask, Voice,
  scheduler, ACP, and direct OpenAI callers
  ([routing decision](decisions.md#2026-12-10-research-and-synthesis-may-use-different-local-models)).
- **Observability at the gate:** Every request gets an `X-Fluxibri-Request` ID
  and bounded `gate.request` and `gate.forward` logs (never prompts,
  credentials, or raw session grants). Callers may also pass an optional
  `X-Fluxibri-Trace` correlation header (`[A-Za-z0-9._-]`, max 64 chars).
  Powergate echoes valid trace IDs, forwards them upstream, and strips invalid
  values. Both Python and Rust gates log prompt-free `trace_id`,
  `prompt_tokens`, and `completion_tokens` in `gate.forward`, extracting usage
  from 2xx JSON or bounded `<= 64 KiB` line-by-line SSE inspection, and
  `scripts/stats.py` aggregates those counts additively. Both MLX workers
  (`workers/apple-text/server.py` and `workers/unsloth-text/worker_contract.py`)
  support `stream_options.include_usage` to emit a final `choices: []` usage
  chunk before `[DONE]`. `/healthz` proves control-plane readiness, not model
  warmth. Doctor and passive fleet views inspect `/healthz`, `/power`, and
  `/channels` without waking `on_demand` workers. Record host, pack, warm/cold
  state, concurrency, and power source in benchmarks, and never co-host two
  large resident models on a 16 GiB workstation.
- **Deliberate limits:** Fluxibri targets loopback or a trusted LAN only, with
  no custom auth layer and no hidden queue inside Powergate. There are no
  weights or auto-downloads in Git, no cluster controller, no web UI, no
  ungated home-automation actions, and no electrical safety claims about
  physical PV hardware.

---

## Part II — Reference contracts and topology

### Rust authority with Python reference and rollback

The workstation runs `fluxibri-gate --production` on loopback `:8091` (cutover
recorded in `docs/decisions.md`, 2026-12-24). The dependency-free stdlib
`powergate/` package stays runnable and parity-tested as the immediate rollback
gate; `--experimental` runs isolated drills on a non-8091 loopback port.

| Contract area | Python reference | Rust production authority | Evidence boundary |
|---|---|---|---|
| Telemetry, freshness & trend | `powergate/telemetry.py`, `server.py` | Production `/power` incl. `burst` verdict | `rust-gate/tests/telemetry_parity.rs`, live doctor checks |
| Policy & config schema | `policy.py`, `config.py` | Full channel metadata, aliases, pools, `POLICY_JSON`, sibling `network.json` | `policy_parity.rs`, `telemetry_parity.rs`, config tests |
| Fleet scheduler | `fleet_scheduler.py`, Lean model | Eligibility, scoring, slots, concurrency, EWMA latency | `fleet_parity.rs` grid & fixed-clock cases |
| Routing & response proxy | `routing.py`, `server.py` | Gated POST, ungated GET, SSE truncation, context counting, room fitting (`413`), `model_loading`, `X-Fluxibri-Trace` correlation, prompt-free `prompt_tokens`/`completion_tokens` `gate.forward` logs | `proxy.rs`, `context_budget.rs`, `proxy_parity.rs`, `context_parity.rs` |
| Reservations & voice leases | `reservations.py` | `/v1/session*` lifecycle, slot acquire/release, `429`, breakers, hashed grant logs | Rust lifecycle & HTTP concurrency tests |
| Artifact promotion policy | `fluxibri/artifact_promotion.py` | Canonical runtime normalization & safety decision theorem | `verification/ArtifactPromotion.lean`, `make verify-lean` |
| `/channels`, `/v1/models`, `/network` | `server.py`, `network.py` | Passive inventory, live inflight, circuits, latency, voice yield, network-profile URL rewriting | Rust inventory/proxy & `network.rs` tests |

See [Operations](operations.md#production-rust-powergate-and-rollback) and
[PRD](prd.md#engineering-release-gate) for rollback steps and release gates.

## The session control API

`fluxibri-sessiond` speaks one JSON object per line over
`~/.fluxibri/session.sock` (mode `0600`); audio uses its own binary socket.

| Method | Purpose |
|---|---|
| `system.hello`, `system.capabilities` | Protocol version, service PID, supported capability flags |
| `config.effective`, `config.reload` | Resolved profile snapshot; re-read user config |
| `status.get` | Full status snapshot including session list |
| `workspace.status`, `workspace.queue` | Compact power fields, persona, optional recent sessions (`1–50`), queue counts, and scheduler retry state |
| `workspace.edgeever.status`, `workspace.edgeever.resolve` | Secret-free EdgeEver config/health probe and single-flight serialized `@fluxibri` comment resolution (replacing hardcoded repo-path subprocess lookups in `Fluxibri.app`; `system.capabilities.workspace_edgeever`) |
| `image.design` | Stateless multimodal slogan/prompt/layout derivation from a local photo |
| `image.submit`, `image.status`, `image.result`, `image.cancel` | Queue `generate` or `edit` renders, inspect queue position/retry time, fetch finished artifacts, or cancel waiting jobs |
| `session.create`, `session.start`, `session.end` | Open a conversation, start voice runtime, or stop runtime and release lease |
| `session.ask`, `session.ask_memory`, `session.ask.cancel` | Submit a question (up to 4,000 chars, optional `request_id` `[A-Za-z0-9_.-]{1,64}`), resume a work ID, query saved local memories, or idempotently cancel in-flight Ask subprocess group(s) via `SIGTERM -> 2 s -> SIGKILL`; `progress: true` streams `ask.output` |
| `conversations.delete` (`session.delete`) | Idempotently delete a saved conversation (`session_id` / `id`), failing closed with `session_active` if running, attached, non-terminal, or referenced by an active session |
| `session.renew`, `session.activity`, `session.tts_voice` | Turn-boundary lease renewal, user-visible stage updates, and active speech tier reporting |
| `session.transcript`, `session.answer`, `session.turn_failed` | Persist turn inputs/outputs or record display-safe turn failures |
| `session.history`, `session.recent`, `session.note` | Durable turns, confirmed note references, conversation summaries, and bounded note reads |
| `session.work_checkpoint`, `session.work_release`, `session.work_recall` | Record confirmed multi-step progress, release active turn claim, or focus saved work by topic |
| `session.get`, `session.list`, `session.attach`, `session.subscribe` | Inspect sessions, hold frontend attachment, and subscribe to events |
| `diagnostics.run` | Sessions plus live power summary |
| `task.list`, `task.get`, `task.create`, `task.cancel`, `task.retry`, `tasks.delete` (`task.delete`), `task.share`, `task.artifact` | Manage background, receipt, and `kind: model3d` tasks; idempotently delete queued/finished tasks (failing closed with `task_active` if running and rejecting path traversal, symlinks, and `m3-*` IDs); read bounded artifact chunks (`shared_only: true` for MCP) |

The shared Rust control client (`clients/control/`) frames single-line JSON
requests with bounded replies, serving AppKit in-process plus `fluxibri status --json`
and the read-only MCP stdio server (no network listener; see
[Connect an MCP client](harness-acp-bridge.md#read-fluxibri-status-from-an-mcp-client)).
Ask receipts include `served_model` so UI layers render model provenance without
parsing terminal copy.

Records persist under `~/.fluxibri/state/sessions/` (directory `0700`, files
`0600`). A **conversation** retains identity, turns, metadata, and planned
work; a **lease** tracks only the live voice grant. Disconnecting a text client
stops its running subprocess while preserving confirmed work; restarting
`fluxibri-sessiond` recovers conversations (`failed` with
`session_owner_restarted`) and never resurrects stale leases.

### Reference node roles

Each host in the reference deployment serves one clear hardware role; concrete
model packs, quantizations, memory budgets, and measured throughput live in
[models.md](models.md):

- **Workstation (Apple Silicon):** Powergate (`:8091`), session service, menu-bar
  app, unified multimodal text+vision lane (`:8090`, `mac-text`/`mac-vision`),
  and optional loopback image/code/pixel-art/text workers (`:8094` `mac-image`,
  `:8095` `mac-code`, `:8096` `mac-pixelart`, `:8099`).
- **Discrete GPU server (ROCm, `fluxibri-server`):** High-throughput on-demand
  burst text and multi-slot swarm lane (`:8088`, channel `gpu-text`).
- **Low-power CUDA edge node (`jetson`):** Always-ready voice brain and small
  text/tool-calling lane (`:8080`, channel `jetson-text`; historical `:8090`
  gate retired).
- **NPU/ARM laptop node (`t14s`):** Runs the multi-session Hexagon NPU
  text/tool lane (`:8087`, `t14s-npu`, `fluxibri-worker@npu.service`), an
  optional SSD-backed ARM64 CPU lane (`:8089`, `t14s-cpu`,
  `fluxibri-worker@cpu.service`), and the on-demand 3D worker (`:8096`,
  `t14s-3d`, `fluxibri-worker@3d.service`). It also hosts the optional
  self-hosted SearXNG search door (`:8092`, outside gate routing). The earlier
  4-HTP 9B lane (`:8098`) is retired.
- **Dedicated vision & audio edge node (`pi`):** NPU vision (`:8082`,
  `pi-vision`), German TTS tiers (`:8186`, `:8185`, `:8085`, `pi-voice` with
  `io_host_group: "pi"`), and resident ASR (`:8086`); legacy CPU text slots
  (`:8083`, `:8084`) retired and removed.
- **Dedicated ARM64 MoE burst node (`pi-worker`):** Optional on-demand sparse
  MoE text worker (`:8191`, `fluxibri-cpu.service`, channel `pi-worker-cpu`).

### Port convention

Powergate is the single inference front door at `http://127.0.0.1:8091/v1`.
Every tracked unit and declarative worker profile under `deploy/` must match
this table (`scripts/check_ports.py`, run in `make verify-local`):

| Port | Who | What |
|---|---|---|
| `8090` | workstation | Unified MLX server (Unsloth Core MLX, Gemma 4 12B — text + vision) |
| `8091` | workstation | Powergate (the sole gate) |
| `9123` | workstation | plant-sim (demo PV) |
| `8080` | Jetson | llama.cpp CUDA (`qwen3.5-2b-unimerge` Q8_0 — voice brain & small text; `qwen3.5-4b` rollback) |
| `8082` | Pi 5 | AX650 NPU vision (`ax-vision`) |
| `8083` | Pi 5 | retired `pi-llama` CPU text (disabled) |
| `8084` | Pi 5 | retired `pi-inkling` (disabled) |
| `8085` | Pi 5 | tiny-voca-de (TTS for saved sessions and rollback) |
| `8086` | Pi 5 | vosk ASR |
| `8087` | T14s (Snapdragon) | on-demand Hexagon NPU 3-HTP (`t14s-npu`, `fluxibri-worker@npu.service`, `qwen3.5-4b`) |
| `8088` | ROCm server | on-demand RDNA3 ROCm GPU (`gpu-text`, `qwen3.5-9b-unimerge` Q8_0, 20 GiB VRAM; `gemma-4-12b` rollback) |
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

On-demand public ports (`:8090`, `:8080`, `:8082`, `:8085`, `:8087`, `:8088`,
`:8089`, `:8094`, `:8095`, `:8096`, `:8098`, `:8185`, `:8186`, `:8191`) run
`fluxibri-on-demand` with `workers/on_demand.py` installed alongside as the
stdlib rollback. `/healthz` answers passively without waking the model. The
first admitted request starts the loopback backend (`82xx`/`180xx`/`8192`), and
an idle window stops it again. Pi Vosk ASR (`:8086`) stays resident because SD
cold load exceeds the voice fallback deadline. Run `fluxibri hosts` to inspect
the live channel routing table directly from Powergate.
