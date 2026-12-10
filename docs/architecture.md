---
description: Fluxibri architecture covering the Powergate router, local model workers, voice pipeline, and shared work state for text and voice.
---

# Architecture

Fluxibri is a small distributed inference plant with one decision authority.
The workstation controls and serves; it does not have to hold every weight.
Models are replaceable; the energy promise is not.

```text
                 ┌─────────────────────────────┐
  PV, house,     │ Exporter: one JSON snapshot │
  battery ──────►│ pv, load, soc, charging, price│
                 └──────────────┬──────────────┘
                                │ HTTP, cached
                                ▼
  fluxibri / Pi / ACP ──► ┌─────────────────────┐
  Scheduler / Voice       │ Powergate (:8091)   │
                          │ check → decide      │
                          │ route → measure     │
                          └───┬────────┬────┬───┘
                              │Text    │Image│Voice grant
                              ▼        ▼    ▼
                         ┌────────┐┌──────┐┌───────────────┐
  Mac (MLX unified :8090)►│ Text   ││Vision││ Fluxibri Voice│
  Jetson (CUDA :8080) ───►│ Worker ││Worker││ ASR→Brain→TTS │
  T14s (Hexagon :8087) ──►└────────┘└──▲───┘└──────▲────────┘
  Omarchy (lease) ──────► optional    │           │
  Pi 5 (NPU :8082, audio :8085/:8086) ─┴───────────┘
                          audio frames stay off the gate;
                          the voice session is granted by it
```

## Responsibilities

| Component | Responsibility | Code |
|---|---|---|
| **Powergate** | Validate signals, evaluate policy, choose channels, forward or reject | `powergate/server.py` |
| **Policy** | Thresholds, classes, aliases, token and session limits | `powergate/policy.py` |
| **Configuration** | Validate env file and channel table before opening a port | `powergate/config.py` |
| **Front door** | `fluxibri`, `fluxibri "…"`, `voice`, `status`, `doctor`, `hosts`, `task` from any directory | `bin/fluxibri.py` |
| **Session service** | Own durable conversation and work records, voice leases, runtime and cleanup; exposes local control API | `fluxibri/` |
| **Terminal menu** | Voice-first client with voice, text, status and tasks | `fluxibri/tui.py`; voice uses the session service, text uses `harness/ask.py`, tasks use the CLI scheduler path |
| **Menu-bar app** | Native status and question field on the Mac; migration to shared session API remains open | `app/` |
| **Harness** | Questions, journal, facts, recall, solar-driven tasks; Pi RPC is the default behind adapters for `ask`, managed voice, and background tasks | `harness/`, `voice/`, `fluxibri/` |
| **Retrieval core** | Pure, deterministic normalization, ranking and passage selection shared by voice and text; effects stay in `fluxibri/tools.py` | `fluxibri/search_core.py` |
| **Skills** | On-demand instructions in the Agent Skills format, discovered by the developer harness and selected per turn by the household chain | `.agents/skills/`, `fluxibri/skills.py` |
| **Placement core** | Exact function-to-node assignment under RAM, accelerator and storage constraints; measured speed and draw when available | `fluxibri/placement.py` |
| **Workers** | Load and serve exactly one model service | `workers/` |
| **ACP bridge** | Offer the gate as a DeepAI Code model | `bridges/acp/bridge.py` |
| **Host profiles** | launchd/systemd units and channel environments | `deploy/hosts/` |
| **Harness profile** | Bind Pi as reference harness to the gate | `deploy/harness/pi/` |
| **Fluxibri Voice** | Native audio client and split speech chain | `voice/` |
| **Archived Haru** | Retired end-to-end research model and upstream implementations | `archive/` |
| **Doctor** | Read the running chain and produce an understandable diagnosis | `scripts/doctor.py` |

The active package is `voice`, named for the capability rather than for a
model or persona. Haru package identities remain only inside `archive/` so
the upstream implementations stay recognizable.

## The text and vision path

1. A caller sends an OpenAI-compatible request to `/v1/chat/completions`.
   `X-Job-Class` distinguishes interactive, background, and batch work.
2. An image part turns the request into a vision run. A voice model name is
   invalid here; voice begins with `POST /v1/session`.
3. The gate uses a fresh measurement. If it is too old, it reads again. If that
   fails and the snapshot is older than `ENERGY_STALE_MAX`, the answer is
   **no**.
4. Policy supplies class, model name, and token ceiling. Background work gets a
   yes only with sufficient surplus; battery buffer and cheap grid power are
   interactive concessions.
5. A known channel model keeps its name. Routing is configuration, not a
   silent model choice by the LLM. A unified multimodal server (such as Gemma 4
   on MLX `:8090`) can back both the `text` and `vision` channels on one base
   URL while keeping distinct capability policies (`decide` vs `decide_vision`).
6. A refusal produces `503` with reason and `Retry-After`. An approval sets
   model and token limit, forwards the request, and returns the decision in
   `X-Power-*` headers.

`/power` supplies the same state to humans, menu bar, scheduler, and doctor. A
client does not have to guess why it must wait.

## The voice path

Fluxibri Voice consists of three decoupled workers:

```text
Microphone → ASR → brain through the gate → TTS → speaker
             local/Pi     Jetson             Pi
```

1. A per-user `fluxibri-sessiond` owns each application session and calls
   Powergate to acquire, renew, and release the voice grant. Powergate alone
   decides eligibility and grant duration; the service stores no energy policy.
2. The daemon starts and monitors the voice server. The terminal frontend
   attaches over the private Unix control socket and starts the native Swift
   client in the foreground, preserving microphone and speaker access.
3. Session lease renewals happen only at turn boundaries. Activity updates
   are separate; expiry stops the runtime immediately, while renewal refusal
   allows a short bounded grace for the voice client to receive the refusal,
   then reaps it. Both paths release the grant. Binary audio stays on the voice
   socket, apart from the control API.
4. The voice harness carries the recent dialogue into each model turn and
   lets the model choose tools and formulate arguments. Explicit search intent
   can require the search tool, but the user's question is not rewritten into
   a query by transcript-specific rules; missing details can be clarified.
   A planned tool advances the turn only after its result is confirmed. A
   research-and-write plan opens the write step after sources arrive and
   closes the tool list after the write. Completed turns are written to the
   session record, and Pi's own session file keeps the model-side context: a
   restarted service recovers the conversation, while a resumed session
   acquires a new lease first. Planned work keeps its original request,
   required steps and confirmed results under its originating conversation.
   Another conversation of the same profile can select that work by topic
   and continue from the last confirmed step in voice or Ask.
5. Pure capability questions stay tool-free. Tool rounds are silent; the
   brief announcement after an actual web call is spoken but stays out of
   history and the answer record. The client shows the server's stage codes
   (`thinking`, `tool`, `speaking`) instead of guessing progress from the
   microphone meter.
6. Voice submits the shared turn plan. A read-only preparation step may
   select the small route; synthesis and a planned write retain the declared
   floor. Powergate evaluates each call against the live budget. The session
   keeps its conversation while the served route can change between calls.
7. A skill is instruction, not authority. The chain selects at most two
   bodies from `.agents/skills/` per turn and appends them to the prompt; a
   skill can never add a tool or leave the sandbox. Pi's own skill loading
   stays off (`--no-skills`) so the same library has one loader per harness.

Web search is one seam with two providers: a self-hosted SearXNG on the T14s
(`:8092`) when `runtime.searxng_url` names one, otherwise the Bing-RSS
fallback. Wikipedia is the labelled encyclopedic floor, and a fetched page is
reduced to the passages that match the query before it enters the prompt.

Günther is the default persona used by this chain. It is not the name of the
chain's runtime. The runtime is `voice.fluxibri_voice`, started by the
session service for managed sessions. `voice/talk.sh` remains a standalone
development/compatibility path. The session API is versioned JSON-lines over
a user-local Unix socket; the Swift audio protocol remains a separate binary
contract.

Haru-4B and its upstream PyTorch, MLX and vLLM implementations are archived
under `archive/`. Haru is not a productive fallback: the chain has exactly one
mode and no `--native` switch. The active package has no `haru` or `haru_mlx`
import, and installation does not install the archived model packages. The
Swift client survives because it is only the audio surface, not the model.

## How a request picks a model

The client names a model; the gate decides whether and where it runs. The
order is fixed, and every step is visible in the decision log
([operations.md](operations.md#reading-a-gate-decision)):

1. **Content picks the capability.** Any `image_url` part makes it a vision
   request (`decide_vision`). Voice is never a chat request: the voice model
   name on `/v1/chat/completions` is a 400 that points at `/v1/session`.
2. **Surplus picks the tier.** `policy.decide()` maps the current surplus to
   small, large or batch for interactive work, and to the batch bar for
   background work. The battery buffer and a cheap tariff are interactive
   doors only; voice has its own continuous-watt threshold.
3. **A named model stays only within the granted watts.**
   `channel:model` (or a name the channel table advertises) is kept when its
   channel is no dearer than the granted one. A dearer or unmeasured channel
   is not run; the log's `named=` field says which case applied.
4. **A declared floor is a requirement, not a reservation.**
   `X-Required-Tier: small|large` names the weakest model the caller accepts.
   If the verdict pays for it, the request is served normally; if not, it is a
   `503` naming the tier, the verdict and `Retry-After`. The floor never
   changes the energy verdict and never buys watts.
   The configured large model supplies a large text floor, including when a
   caller supplies a different model name. Interactive text can request
   `fluxibri-small` to prefer the configured small route and its token cap
   within the same verdict.
5. **The channel table routes the name.** `routes` maps the served model to
   one channel; an unknown name rides the default text channel. The
   `X-Power-Model` header tells the client what the upstream actually saw.

The task floor (step 4) comes from `fluxibri/task_profile.py`: a deterministic
prior over the request's shape with named features. A measured table built by
`make routing-report` may override one bucket, but only with enough labelled
turns and a bounded error rate; the gate's energy verdict is never part of that
override.

Model names are deployment data: `MODEL_SMALL`, `MODEL_LARGE`,
`MODEL_VISION` and `VOICE_ALIAS` in the gate's environment file, plus the
channel table in `CHANNELS_JSON`. Code-level defaults exist only so a bare
checkout starts, and the gate warns at startup when the tier models are not
set explicitly.

## The session control API

`fluxibri-sessiond` speaks one JSON object per line over
`~/.fluxibri/session.sock` (mode `0600`); audio uses its own binary socket.

| Method | Purpose |
|---|---|
| `system.hello`, `system.capabilities` | protocol version, service pid, what it supports |
| `config.effective`, `config.reload` | resolved profile snapshot; re-read the user file |
| `session.create`, `session.start` | open a conversation and start its voice runtime when applicable |
| `session.renew`, `session.activity` | turn-boundary lease renewal; user-visible state |
| `session.transcript`, `session.answer` | record one turn (persisted, see below) |
| `session.history` | durable turns and optional focused work checkpoint |
| `session.work_checkpoint`, `session.work_release` | record progress or release the active turn's claim |
| `session.work_recall` | focus work by topic, or return choices for clarification |
| `session.get`, `session.list` | inspect one session or all of them |
| `session.end` | stop the runtime and release the lease |
| `session.attach`, `session.subscribe` | frontend attachment; event stream |
| `diagnostics.run` | sessions plus the current power state |

Records live under `~/.fluxibri/state/sessions/` (directory `0700`, files
`0600`). The **conversation** retains identity, profile, turns, metadata, and
planned work. The **lease** tracks the live voice grant and deadline. Starting
a voice conversation again keeps its id and issues a new lease id. A text
turn attaches to the same service for work records and sends model requests
through the gate from its own harness.
A restart recovers the words and never the lease: interrupted sessions return
as `failed` with `session_owner_restarted`, and starting one again asks
Powergate first. Pi's own session file continues the model-side context for
the same session id.

## Integration and host adaptation

The TUI is one consumer of the system, not its integration layer. The stable
seams are:

- OpenAI-compatible chat and model endpoints for text and vision;
- a harness adapter boundary: Pi RPC is the default behind adapters for
  `ask`, managed voice, and background tasks (`CHAIN_HARNESS=chat` and
  `ask --runner chat` remain available for direct-chat testing);
- the JSON energy contract for callers and schedulers;
- voice grants and audio workers as separate processes;
- the harness contract and ACP bridge for external agents and editors;
- host profiles for launchd, systemd, and Omarchy.

Omarchy is the operating system, agent launcher, and model-server environment.
Fluxibri adapts to its standard model verbs and endpoint descriptions rather
than replacing them. A lease or channel adapter is host integration below the
power and API contracts; it must not become a dependency of the TUI or of
other harnesses.

## Port convention

One gate, one front door, one port per role — not per host. The workstation
is the sole decision authority; every remote host is a worker channel behind
its single `http://127.0.0.1:8091/v1` gate.

| Port | Who | What |
|---|---|---|
| `8090` | workstation | Unified MLX server (`mlx_vlm`, Gemma 4 12B — text + vision) |
| `8091` | workstation | Powergate (the sole gate) |
| `9123` | workstation | plant-sim (demo PV) |
| `8080` | Jetson | llama.cpp CUDA (`gemma4-e2b` QAT — voice brain & small text) |
| `8082` | Pi 5 | AX650 NPU vision (`ax-vision`) |
| `8083` | Pi 5 | retired `pi-llama` CPU text (disabled) |
| `8084` | Pi 5 | retired `pi-inkling` (disabled) |
| `8085` | Pi 5 | tiny-voca-de (TTS) |
| `8086` | Pi 5 | vosk ASR |
| `8087` | T14s (Snapdragon) | llama.cpp Hexagon NPU (`lfm3-1.7b`) |
| `8089` | T14s (Snapdragon) | on-demand ARM64 CPU + SSD-engram (`qwen4-35b-a3b`, stopped at boot) |
| `8092` | T14s (Snapdragon) | SearXNG metasearch (self-hosted search door, JSON API) |
| `11435` | Omarchy VM | `qwen3:4b` (lease) |

The workstation's `:8091` Powergate is the sole decision authority, and `:8090`
is owned by the workstation's unified MLX server (retiring the separate `:8081`
vision server and legacy `bonsai-serve` worker). The Jetson serves purely as a
CUDA `llama-server` worker on `:8080` — the historical Jetson `:8090` Powergate
is retired and disabled. On the Pi 5, both CPU text slots (`:8083` `pi-llama`
and `:8084` `pi-inkling`) are retired so the Pi serves exclusively as a
dedicated Sensorik & I/O node (`:8082` NPU vision, `:8085` TTS, `:8086` ASR).
`fluxibri hosts` prints this table from the gate's own channel configuration so
the active routing stays inspectable in one command. `scripts/check_ports.py`
(part of `make verify-local`) fails when a tracked unit binds a port that is
missing from this table.

## Model placement

Placement chooses where a function can live. The shared turn plan
(`fluxibri/task_profile.py`) describes the model floor, a small-model
preference and ordered tool steps for one request. The household intent
rules (`fluxibri/tool_intent.py`) are shared by text and voice. The tool
bridge carries evidence between model calls in the same conversation.

| Entry point | How it uses the plan |
|---|---|
| Terminal and menu-bar questions | The same Ask harness renders progress and reports the saved artifact |
| Managed and standalone voice | The voice runtime feeds the plan to Pi or the legacy chat runner and reports stages to the audio client |
| Queued tasks | The scheduler carries the recorded floor into the actual request and records the model served |
| ACP | Automatic mode applies the floor to each editor request; explicit model selection remains available |
| Direct OpenAI clients | Powergate honors the model preference and floor supplied by the caller |
| Vision and energy status | Images select the vision capability; status reads the gate without model inference |

See [the routing decision](decisions.md#2026-12-10-research-and-synthesis-may-use-different-local-models)
for the research and acceptance criteria.

One clear role per node:

- **Mac (M2 Pro, 16 GB, MLX):** control, Powergate (`:8091`), menu bar,
  Fluxibri command, and one unified multimodal MLX worker (`:8090`,
  `mlx-community/gemma-4-12B-it-4bit`) serving both large text/reasoning/tool
  calling and vision.
- **Jetson Orin Nano Super (8 GB, CUDA):** the measured voice brain and
  always-ready small text/tool-calling worker (`:8080`, `gemma4-e2b` QAT).
- **T14s (Snapdragon X Elite):** ultra-fast Hexagon HTP v73 NPU text/tool
  worker (`:8087`, `lfm3-1.7b`), plus an on-demand native ARM64 CPU lane
  (`:8089`, `qwen4-35b-a3b` via SSD-backed mmap/lazy-engram offload).
- **Pi 5 (Sensorik & I/O):** AX650 NPU vision (`:8082`), TTS (`:8085`),
  ASR (`:8086`), and the reference harness — no CPU LLM workers.
- **Omarchy:** an optional channel or a time-limited lease; when permission is
  missing, the machine is stopped.

The T14s also hosts the optional SearXNG search door on `:8092`; it is a web
service for the search tool, not a model channel, and the gate never routes to
it. Actual models, quantizations, and measurements are in
[models.md](models.md). A faster small answer is not evidence of generally
higher intelligence.

## Why this shape

- **One gate instead of a cluster.** A household needs a comprehensible
  decision, not an orchestration product.
- **One role per node.** Every host runs its strongest hardware accelerator
  instead of duplicating slow CPU or overlapping small-model tiers.
- **Fail closed.** A silent false yes costs power and trust.
- **Open seams.** OpenAI HTTP, a JSON energy contract, and simple process
  boundaries keep models and harnesses replaceable.
- **No cloud.** If no local worker may run, the answer is no.
- **Standard library in the gate.** The policy authority gets no new runtime
  dependency; heavy dependencies stay with workers.

## Deliberate limits

- No custom authentication: loopback or trusted network.
- No hidden queue: the caller's scheduler owns it.
- No models in Git and no automatic weight downloads.
- No web UI, no home-automation actions without their own tool contract.
- No statement about the electrical safety of the real installation.
