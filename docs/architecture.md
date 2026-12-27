---
description: Fluxibri's solar-powered inference architecture, including Powergate, heterogeneous local workers, and durable text and voice workflows.
updated: 2026-12-23
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Architecture</div>

# Architecture

Fluxibri's solar-powered inference architecture, including Powergate, heterogeneous local workers, and durable text and voice workflows.

</div>

Powergate is the admission and routing authority for Fluxibri's local worker
swarm. It selects a configured worker per model call using energy policy,
capability, and capacity. Requests can run concurrently on different workers
within those limits. The voice runtime composes speech recognition, language
inference, and speech synthesis as separate stages; each stage can run on a
different device. The workstation runs Powergate and can also serve models.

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
  Pi 5 (NPU :8082, audio :8186/:8086) ─┴───────────┘
                          audio frames stay off the gate;
                          the voice session is granted by it
```

## Architectural principles

- **Single decision authority.** Powergate is the only component that decides
  whether and where a model call runs. Workers advertise capability and
  capacity; clients, harnesses and schedulers submit requests and honor the
  verdict. There is no second gate hidden in a client or host adapter.
- **Pure decisions at the center.** Policy, telemetry decoding, routing,
  context accounting and fleet scheduling are small deterministic functions
  with injected inputs and clocks where needed. I/O sits in thin adapters so
  Python/Rust parity and failure cases can be tested without a network.
- **Fail closed with explicit refusals.** Uncertainty refuses or defers with
  a machine-readable type/code and bounded retry guidance. Missing draw,
  stale telemetry, invalid payloads, full capacity and open circuits never
  silently reroute outside the configured local workers.
- **Contracts are the seams.** OpenAI-compatible HTTP, the JSON energy view,
  worker `/healthz`/`/v1/models`, the session socket API and ACP are stable
  boundaries. Host-specific service managers, model paths, device runtimes
  and optional experiments live below or beside those contracts, not inside
  them.
- **One state owner per resource.** Powergate owns in-memory reservations and
  voice grants; the session service owns durable conversations, work records
  and leases; a worker owns its process and model memory; the scheduler owns
  its task queue. Confirm side effects with the owner before reporting
  success.
- **Local by construction.** Inference, household memory and audio stay on
  the installation. There is no cloud fallback, cluster control plane or web
  UI; optional web/speech/model experiments are opt-in and must fall back
  safely.
- **Rust authority with Python reference and rollback.** The Rust Powergate
  is the production authority after contract, safety, failure,
  interoperability and cutover-drill evidence. `powergate/` remains the
  runnable stdlib reference and rollback gate; every contract change keeps
  both implementations and parity tests aligned. `--experimental` stays an
  isolated non-8091 loopback mode for drills.

## Responsibilities

| Component | Responsibility | Code |
|---|---|---|
| **Powergate** | Validate signals, evaluate policy, choose channels, forward or reject; production authority on loopback `:8091` | `rust-gate/src/` |
| **Policy** | Thresholds, classes, aliases, token and session limits | `powergate/policy.py` |
| **Dynamic fleet scheduler** | Lean 4-verified multi-node arbitration (slots, image exclusivity, dynamic voice I/O yield, cold-start spillover, EWMA latency, dynamic `swarm` route) | `powergate/fleet_scheduler.py`, `verification/FleetDispatch.lean` |
| **Configuration** | Validate env file and channel table before opening a port | `powergate/config.py` |
| **Front door** | `fluxibri`, `fluxibri "…"`, `voice`, `status`, `doctor`, `hosts`, `task` from any directory | `bin/fluxibri.py` |
| **Session service** | Own durable conversation and work records, voice leases, runtime and cleanup; exposes local control API | `fluxibri/` |
| **Terminal menu** | Reference client for voice, text, status, queued tasks, and saved chats with notes | `fluxibri/tui.py`; voice uses the session service, text uses `harness/ask.py`, tasks use the CLI scheduler path |
| **Menu-bar app** | Rust/AppKit interface for text, voice, saved conversations, notes, tasks and diagnostics through the session API. Ask displays streamed progress lines, renders Markdown/LaTeX answers as attributed text, and gives every bubble its own Copy and Share actions. The Core Audio library loads on demand. | `app/` |
| **Harness** | Questions, journal, facts, recall, solar-driven tasks; Pi RPC is the default behind adapters for `ask`, managed voice, and background tasks | `harness/`, `voice/`, `fluxibri/` |
| **System prompts** | Share response guidance between Ask and Voice, add delivery guidance for speech, and pass workflow and skill instructions at turn scope | `fluxibri/prompts.py`, `prompts/`, `harness/pi/fluxibri-tools.ts` |
| **Retrieval core** | Pure, deterministic normalization, ranking and passage selection shared by voice and text; effects stay in `fluxibri/tools.py` | `fluxibri/search_core.py` |
| **Skills** | On-demand instructions in the Agent Skills format, discovered by the developer harness and selected per turn by the household chain | `.agents/skills/`, `fluxibri/skills.py` |
| **Placement core** | Exact function-to-node assignment under RAM, accelerator and storage constraints; every plan carries one verdict per function naming the constraint that spoke against a node, and measured speed and draw when available | `fluxibri/placement.py`, `scripts/placement_report.py` |
| **Workers** | Serve native model runtimes behind the channel contract; one worker may span several machines as long as it speaks the same contract and documents draw per node | `workers/` |
| **ACP bridge** | Run editor turns through the gate with request-scoped cancellation | `bridges/acp/bridge.py` |
| **Rust control client** | Share the local socket transport with AppKit and expose read-only workspace summaries over MCP stdio | `clients/control/` |
| **Powergate reference & rollback** | Stdlib Python reference with contract/parity tests and documented rollback path | `powergate/server.py` |
| **Artifact promotion policy** | Pure manifest validation, runtime selection, hash-evidence and promotion/rollback decisions (Lean mirrored); no I/O or authority | `fluxibri/artifact_promotion.py` |
| **Browser bridge** | Open a user-supplied public page in local Chromium for inspection and handoff | `bridges/browser/` |
| **Desktop bridge** | Configure DeskDive to observe and control the local desktop with its local Confirm gate, routing its Brain through Powergate (`fluxibri desktop`) | `fluxibri/desktop.py` |
| **Host profiles** | launchd/systemd units and channel environments | `deploy/hosts/` |
| **Harness profile** | Bind Pi as reference harness to the gate | `deploy/harness/pi/` |
| **Fluxibri Voice** | Native audio client and split speech chain | `voice/` |
| **Archived Haru** | Retired end-to-end research model and upstream implementations | `archive/` |
| **Doctor** | Read the running chain and produce an understandable diagnosis | `scripts/doctor.py` |
| **Product strings** | English display text and the default persona's German spoken messages | `fluxibri/ui_strings.py` for Python, with display checks in `scripts/check_strings.py` |

The active package is `voice`, named for the capability rather than for a
model or persona. Haru package identities remain only inside `archive/` so
the upstream implementations stay recognizable.

The model interprets the user's question and writes the answer. Ask and
Voice share the same response guidance across topics. Turn-scoped
instructions carry the local clock, current workflow and selected skills.
The operator can override a selected skill under `~/.fluxibri/skills`.
`FLUXIBRI_SKILLS_DIR` takes precedence for an individual run. The
harness checks tool permission, completed work and evidence, and Powergate
decides energy admission and placement.

## The text and vision path

1. A caller sends an OpenAI-compatible request to `/v1/chat/completions`.
   `X-Job-Class` distinguishes interactive and background work. Batch refers
   to a surplus threshold and token budget.
2. An image part turns the request into a vision run. A voice model name is
   invalid here; voice begins with `POST /v1/session`.
3. The gate validates the source measurement and its timestamp when supplied.
   The last valid reading may bridge a transport outage up to
   `ENERGY_STALE_MAX`. An invalid measurement closes admission immediately.
4. Policy supplies class, model name, and token ceiling. Background work gets a
   yes only with sufficient surplus; battery buffer and cheap grid power are
   interactive concessions.
5. A known channel model keeps its name. Routing is configuration, not a
   silent model choice by the LLM. A unified multimodal server (such as Gemma 4
   on MLX `:8090`) can back both the `text` and `vision` channels on one base
   URL while keeping distinct capability policies (`decide` vs `decide_vision`).
6. A refusal identifies the reason, its stable `error.code`, and the wait. An
   approval sets a worker and one token limit, forwards the request, and
   returns the decision in `X-Power-*` headers. A stream without its
   completion marker fails the request and updates channel health.

`/power` supplies the same state to humans, menu bar, scheduler, and doctor,
including the separate `voice` and `vision` verdicts when those channels are
configured. A client does not have to guess why it must wait.

## The multi-agent swarm path

1. A task names two or more files. The harness (`harness/swarm.py`) detects
   this and plans one piece per file through the gate: one turn that returns
   a JSON array of `{file, instruction}` pairs. Relevant lessons from past
   runs are retrieved from household memory and injected into the planning
   prompt.
2. Each piece becomes a member brief. Every brief starts with the member's
   own name (`@worker1: ...`) so the board wakes it. The brief forbids
   touching other files and requires a commit, a land on the team branch,
   and a post of the commit SHA to `@verifier`.
3. The coordinator starts the team through the pi-swarm extension. Each
   member gets its own git worktree (`swarm/<run-id>/<member>`). All members
   send the `fleet` alias; Powergate picks the worker per request.
4. Members claim, implement, commit, and post. A member that has landed its
   work parks itself with the `swarm_wait` tool (not a shell command).
   The verifier wakes when commits are posted, checks the latest commit on
   the team branch, runs the named test, and posts `Sign-off: <sha> - <result>`.
5. The coordinator calls `swarm_finish` when all work is done and verified.
   The harness reads the board and result, then calls `reflect()` and
   `record_reflection()` to write lessons into household memory.
6. A contrastive probe (`probe()`) runs two SWARM.md variants on the same
   task and reports which signed off, so prompt changes are evidence-based.

**Key constraints:**
- The gate stays the routing authority; members never name a worker.
- A team of 4+ members creates a bottleneck on single-slot workers
  (SmolSwarm max_inflight=2, MLX max_inflight=1). Use the batch profile
  (4 slots) for multi-member runs.
- Tool errors (swarm_wait as bash command, wrong file operations) are the
  most common failure mode. The prompt layer names tools explicitly.
- Silent members (never posted) waste wakes. The brief must name the member.
- Budget overruns occur when members loop without progress. The default
  budget is 1800s; increase for complex tasks.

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
5. Pure capability questions use the shared tool catalog and stay tool-free.
   Tool rounds are silent; the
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

The default persona is the neutral `default` prompt
(`prompts/personas/default.txt`, displayed as Fluxibri Voice). It is not the
name of the chain's runtime. The runtime is `voice.fluxibri_voice`, started by the
session service; there is no separate standalone server entry point. The
session API is versioned JSON-lines over a user-local Unix socket. The Swift
audio protocol is a binary contract owned in `voice/client/Shared/` and shared
for handshake, status and error parsing by the terminal client and the Mac
app's audio library; each client keeps its own presentation.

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
   The configured large primary or a qualified large peer supplies a large
   text floor. `fluxibri-small` selects the small
   pool and its token cap when the current verdict permits it. Background
   calls still have to clear the batch threshold.
5. **Automatic text chooses an eligible worker before dispatch.** The
   `agent` alias uses the granted tier. `MODEL_POOLS_JSON` can add peers to
   either tier. A tool specialist participates only when the payload offers
   that one tool and explicitly forces it. A peer marked `text_only`
   participates only in plain text chat without tool declarations or a
   tool conversation to continue. Workers have a configured
   `max_inflight`. Among eligible workers, Powergate prefers lower slot
   occupancy, with the primary winning a tie. Powergate skips cooling
   channels and accounts for occupied boards and the continuous voice lease
   against current surplus. A metered voice start or renewal uses that same
   reservation state. The snapshot reports forecast and policy separately
   from the reservation a specific request acquires.
   Mark socket-activated channels `on_demand: true` so diagnostic polling
   reads gate configuration and reservations without waking the worker.
   A caller naming a physical channel forgoes this pool choice.
6. **Dynamic `swarm` route & named aliases (`powergate/fleet_scheduler.py`).**
   Except for hardware-unique host capabilities (such as local MLX), no node is
   statically reserved for a single task by default. The built-in `swarm` route
   automatically spans every configured `text` channel and adapts as nodes join
   or drop out; `aliases` in `MODEL_POOLS_JSON` (such as `fleet`) still offer
   explicitly ordered fallback groups. All admission and heuristic scoring
   (slot occupancy, cold-start `on_demand` spillover with the real
   `backend_running` warm state, EWMA latency steering,
   exclusive image renders, solar watt budgets, and dynamic Voice I/O yield on
   remote audio boards via `io_host_group`) is formally verified in
   `verification/FleetDispatch.lean` (`make verify-lean`).
6. **Dispatch occupies a slot until the request or stream ends.** Aliases that
   share one backend URL also share capacity. If all eligible slots are
   busy, the gate returns `429` with `Retry-After` before calling a model.
   Insufficient power for overlapping requests returns `503`. A failure
   after dispatch goes back to the caller. The gate sends the request to
   only one worker. `X-Power-Model` and `X-Fluxibri-Channel` identify the route.
7. **The answer allowance is what the worker can hold.** The policy budget
   is a ceiling, not a demand. When the prompt and the granted budget do
   not fit a worker's context window, the gate grants the room that is
   left and says so in `X-Power-Tokens`; it refuses only when the prompt
   alone leaves no room. A worker with a wider window is tried first.

The task floor (step 4) comes from `fluxibri/task_profile.py`: a deterministic
prior over the request's shape with named features. A measured table built by
`make routing-report` may override one bucket, but only with enough labelled
turns and a bounded error rate; the gate's energy verdict is never part of that
override.

Model names are deployment data: `MODEL_SMALL`, `MODEL_LARGE`,
`MODEL_VISION` and `VOICE_ALIAS` in the gate's environment file, plus the
channel table in `CHANNELS_JSON` and the optional `MODEL_POOLS_JSON`.
Code-level defaults exist only so a bare
checkout starts, and the gate warns at startup when the tier models are not
set explicitly.

### Local image rendering

`POST /v1/images/generations` and `POST /v1/images/edits` route JSON requests
to the configured `image` channel. The channel runs on loopback with one slot,
a declared draw and an operator-set worker limit. Image rendering reserves
its physical host against other inference on that host and Voice leases
on the Mac. Loopback routes share the local host by default. An explicit
`host_group` identifies remote workers reached through a loopback tunnel.
Powergate applies the solar floor and concurrent draw reservation across
hosts before dispatch.
The image adapter limits input, render dimensions and process duration. The
optional pixel-art worker (`:8096`) has a deterministic high-detail grid path
for 128–2048 logical pixels (snapping a high-resolution reference to the grid,
then integer nearest-neighbour upscale to at most 5120 px, with
`source_grid`/`source_limited` reporting), exposes
structured worker error codes, and asks idle on-demand vision/FLUX proxies to
unload via loopback `POST /_fluxibri/unload` before heavy renders.

The Rust Photo Booth uses `image.submit`, `image.status`, `image.result` and
`image.cancel` on the session socket. The independent image queue runs one
render at a time and keeps explicit pre-dispatch refusals eligible for a later
attempt. The Mac app and `fluxibri photo` share that render path and
use the same system frameworks for camera capture, Vision foreground masking
and PNG composition. The live camera preview stays in the client. A print
uses a small JPEG of the chosen photo in `image.design`, then sends the
selected subject to image editing. The design call uses one stateless
multimodal request through Powergate. The native compositor masks the
generated artwork and adds text and the Lixity mark on separate layers.
The proof uses a garment colour and the export retains transparency.
[Optional image worker setup](operations.md#run-the-optional-mac-image-worker)

## The team path

A team run is a coding task with independent pieces, not a chat answer. The
pi-swarm extension runs it: a coordinator briefs the members, each member
works in its own git worktree, and a verifier checks the result. The board
lives under `.pi/swarms/<run>/` in the target repository.

- **The routing stays with the gate.** Every member sends the `fleet` alias
  and Powergate picks the worker that the granted watts pay for. The team
  never names a worker, and a member that gets a slower answer than
  expected is a capacity question, not a routing question.
- **The prompt layer is a contract.** `.pi/SWARM.md` overrides the bundled
  prompt section by section: a section the project defines replaces the
  bundled one entirely. The project layer therefore carries the operational
  rules itself — how to land a commit, what to do when a push is refused,
  how to sign off, when to wait and when a blocker is real — and
  `harness/test_swarm_prompt.py` names the rules that must survive an edit.
- **The run ends with a sign-off.** The verifier posts a result that starts
  with `Sign-off:` and names the HEAD of the team branch; the coordinator
  recognises that prefix and finishes the run. A member that is still
  working is not a blocker: waiting is the normal case.
- **The tool starts and reads the run.** `python3 -m harness.swarm run
  <plan.json> --folder <repo> --budget <seconds>` starts the team headless,
  answers the extension's questions, and returns the board, the members'
  accounts and the outcome. `python3 -m harness.swarm read <folder>` reads a
  finished run back.

## The session control API

`fluxibri-sessiond` speaks one JSON object per line over
`~/.fluxibri/session.sock` (mode `0600`); audio uses its own binary socket.

| Method | Purpose |
|---|---|
| `system.hello`, `system.capabilities` | protocol version, service pid, what it supports |
| `config.effective`, `config.reload` | resolved profile snapshot; re-read the user file |
| `status.get` | original status response with the full session list |
| `workspace.status` | compact power fields and persona. Optional `recent_sessions` from 1 to 50 adds the active sessions and recent conversation summaries. `include_queue: true` adds queue counts and scheduler state |
| `workspace.queue` | queue counts and the scheduler's state and retry time. Includes image and 3D counts when available. |
| `image.design` | turn a local photo and optional style into a short slogan, bounded illustration prompt, headline placement and ink choice |
| `image.submit`, `image.status` | queue a render with an `operation` of `generate` or `edit` and a `request` payload. Submission returns a job ID. Status reports position or next check time while waiting. |
| `image.result`, `image.cancel` | fetch the finished render by ID or remove a waiting image job |
| `session.create`, `session.start` | open a conversation and start its voice runtime when applicable |
| `session.ask` | submit a nonempty `question` up to 4,000 characters or `resume` an exact work ID. Optional `clarification_reply` appends a follow-up clarification to the original question. `progress: true` streams `ask.output`. Returns exit code, output and receipt. |
| `session.ask_memory` | answer a `question` from saved local memories. Accepts `session_id` and `progress` and returns the regular Ask receipt. Uses a tool-free model request only when evidence exists. |
| `session.renew`, `session.activity` | turn-boundary lease renewal; user-visible state |
| `session.tts_voice` | runtime reports the speech tier that returned audio. Voice session status exposes `tts_tier` for the grant and `tts_voice` for the latest rendered speech |
| `session.transcript`, `session.answer` | record one turn (persisted, see below) |
| `session.turn_failed` | mark the matching pending voice turn as failed with a display-safe reason and optional work ID |
| `session.history` | durable turns, confirmed note references, and optional focused work checkpoint |
| `session.recent`, `session.note` | conversation summaries and bounded text of a confirmed note from the selected conversation |
| `session.work_checkpoint`, `session.work_release` | record progress or release the active turn's claim |
| `session.work_recall` | focus work by topic, or return choices for clarification |
| `session.get`, `session.list` | inspect one session or all of them |
| `session.end` | stop the runtime and release the lease |
| `session.attach`, `session.subscribe` | frontend attachment; event stream |
| `diagnostics.run` | sessions plus the current power state |
| `task.list`, `task.get`, `task.create` | list waiting and finished tasks with scheduler status, open a result by ID, or queue a new background task |
| `task.create` with `kind: model3d` | stage an optional `image_path` before returning an ID. A stable `request_id` makes submission retries idempotent. `task.list` includes recent 3D tasks. |
| `task.cancel`, `task.retry`, `task.share` | manage one 3D task by ID |
| `task.artifact` | read a bounded chunk of `source`, `preview` or `model` by ID and offset. MCP requests require `shared_only: true`. |

The Rust transport writes each request as a single JSON frame and bounds
each reply. AppKit uses it in-process. The optional standalone client
serves `fluxibri status --json` and the MCP tools. MCP receives selected
power fields, queue counts and explicitly shared 3D artifacts. It opens the same user-local socket and has
no network listener. [Connect an MCP client](harness-acp-bridge.md#read-fluxibri-status-from-an-mcp-client)

An Ask receipt includes `served_model` when the runtime reports the model
that served the request. The model panel uses this field and the structured
answer or clarification, so terminal wording can change independently.

Records live under `~/.fluxibri/state/sessions/` (directory `0700`, files
`0600`). The **conversation** retains identity, profile, turns, metadata, and
planned work. The **lease** tracks the live voice grant and deadline. Starting
a voice conversation again keeps its id and issues a new lease id. A text
turn attaches to the same service for work records and sends model requests
through the gate from its own harness. A menu-bar request starts that
harness through the service. Closing the client's connection ends the
running subprocess. Confirmed work remains in its conversation.
A menu-bar voice conversation creates and starts a voice session and holds
the attachment while its shared Core Audio client uses the binary audio
socket. Stopping voice closes the audio connection and releases the session.
A restart recovers the words and never the lease: interrupted sessions return
as `failed` with `session_owner_restarted`, and starting one again asks
Powergate first. Pi's own session file continues the model-side context for
the same session id.

## Integration and host adaptation

The TUI is a reference client. Other clients can use these interfaces directly:

- OpenAI-compatible chat and model endpoints for text and vision;
- a harness adapter boundary: Pi RPC is the default behind adapters for
  `ask`, managed voice, and background tasks (`CHAIN_HARNESS=chat` and
  `ask --runner chat` remain available for direct-chat testing);
- the JSON energy contract for callers and schedulers;
- voice grants and audio workers as separate processes;
- the harness contract and ACP bridge for external agents and editors;
- host profiles for launchd and systemd.

A model server on another host can join through an OpenAI-compatible channel.
The channel can carry request defaults and authentication headers in the local
gate configuration. Host supervision sits below the power and API contracts.

## Migration architecture: Rust authority with Python reference and rollback

The workstation Powergate runs the Rust gate in production mode on loopback
`:8091` (`fluxibri-gate --production`). The packaged Python `powergate/`
implementation remains the dependency-free reference and tested rollback gate.
`--experimental` still requires a non-8091 loopback port for isolated parity
or cutover drills. Every contract change updates both implementations and
their shared parity tests; rollback is a documented service switch, not an
implicit dual authority.

| Contract area | Python reference | Rust status | Evidence boundary |
|---|---|---|---|
| Telemetry decoding, freshness, trend | `powergate/telemetry.py`, `server.py` Sampler | Production authority; `/power` baseline | `rust-gate/tests/telemetry_parity.rs`, production-mode smoke and live doctor checks |
| Policy and config schema | `policy.py`, `config.py` | Production authority incl. channels, aliases, pools, `POLICY_JSON` validation, `POWERGATE_CONTEXT_COUNT_TIMEOUT_S`, and an env file's sibling `network.json` | `policy_parity.rs`, `telemetry_parity.rs`, config unit tests; new fields require golden cases |
| Fleet scheduler | `fleet_scheduler.py`, Lean model | Production authority; eligibility, scoring, slots, concurrency, EWMA tracker | `fleet_parity.rs` grid and fixed-clock cases |
| Routing and response proxy | `routing.py`, `server.py` | Production authority: gated POST inference and ungated GET forwarding, selection, pool candidates, request rewrite, upstream headers/body, retries/refusals, buffered errors, SSE streaming with truncation events, `chat`/`responses` context counting, peer recount/wider selection, room fitting (`413 context_window`), `model_loading` on on-demand count timeout and effective `X-Power-Tokens`, plus bounded `gate.request`/`gate.forward` logs | `rust-gate/src/proxy.rs`, `context_budget.rs`, `tests/proxy_parity.rs`, `context_parity.rs`, HTTP tests; cutover and drill recorded in Operations/Decisions |
| Reservations and voice leases | `reservations.py` | Production authority: voice grant lifecycle and `/v1/session*`, model-slot acquire/release in the inference proxy, busy `429`, circuit refusal, `wanted` counters, context-timeout accounting and bounded `gate.session` logs with hashed grants | Rust lifecycle tests and HTTP slot/stream tests |
| Artifact promotion and rollback | `fluxibri/artifact_promotion.py` | Safety decision theorem plus Python/Lean parity included in `make verify-lean` | `verification/ArtifactPromotion.lean`, `verification/check_artifact_promotion.py` |
| `/channels`, `/v1/models`, `/network`, network profile | `server.py`, `network.py` | Production authority: `/channels` reports models, energy ledger, live inflight, dynamic `max_inflight`, circuit state, latency, voice yield, aliases and swarm summary; `/v1/models` forwards through the default text channel; `/network` returns the active profile; network-profile rewriting applies to upstream URLs and env-file sibling profiles | Rust inventory/proxy tests, `network.rs` tests and production parity checks |

Production cutover to the Rust gate is recorded in `docs/decisions.md`
(2026-12-24). The standard gate continues to require loopback binding,
fail-closed behavior, endpoint/header parity, failure and timeout tests,
reservation/lease race coverage, context and streaming checks, bounded logs
and an exercised rollback path to `powergate/`. See
[Operations](operations.md#production-rust-powergate-and-rollback) and
[PRD](prd.md#engineering-release-gate).

## Port convention

Powergate is the workstation's single inference front door at
`http://127.0.0.1:8091/v1`. Each worker service has a documented port. Voice
uses the configured audio worker URLs after Powergate grants the session.

| Port | Who | What |
|---|---|---|
| `8090` | workstation | Unified MLX server (Unsloth Core MLX, Gemma 4 12B — text + vision) |
| `8091` | workstation | Powergate (the sole gate) |
| `9123` | workstation | plant-sim (demo PV) |
| `8080` | Jetson | llama.cpp CUDA (`qwen3.5-4b` UD-Q4_K_XL — voice brain & small text) |
| `8082` | Pi 5 | AX650 NPU vision (`ax-vision`) |
| `8083` | Pi 5 | retired `pi-llama` CPU text (disabled) |
| `8084` | Pi 5 | retired `pi-inkling` (disabled) |
| `8085` | Pi 5 | tiny-voca-de (TTS for saved sessions and rollback) |
| `8086` | Pi 5 | vosk ASR |
| `8087` | T14s (Snapdragon) | on-demand Hexagon NPU 3-HTP (`qwen3.5-4b`) |
| `8088` | ROCm server | on-demand RDNA3 ROCm GPU (`gemma-4-12b` Q8_0, 20 GiB VRAM) |
| `8089` | T14s (Snapdragon) | on-demand ARM64 CPU + SSD-engram (`qwen4-35b-a3b`, stopped at boot) |
| `8092` | T14s (Snapdragon) | SearXNG metasearch (self-hosted search door, JSON API) |
| `8098` | T14s (Snapdragon) | on-demand Hexagon NPU 4-HTP (`qwen3.5-9b`, 4 virtual HTP sessions) |
| `8094` | Mac (optional loopback worker) | MFLUX image generation and editing |
| `8095` | Mac (optional loopback worker) | llama.cpp GGUF worker (`smolswarm-9b` multi-agent teammate) |
| `8096` | optional image host | Pixel-art image pipeline worker (`workers/pixelart/`) |
| `8097` | optional render host | Sand3D isolated 3D render worker (`workers/sand3d/server.py`) |
| `8099` | Mac (optional loopback pilot) | Unsloth Core MLX text worker behind `on_demand` (`workers/unsloth-text/`) |
| `8185` | Pi 5 | Phonon 40M German (TTS) |
| `8186` | Pi 5 | sanoTTS `de-nano` (TTS) |
| `8191` | spare Pi 5 (loopback) | Optional Tarkh CPU text worker (`fluxibri-on-demand` standby proxy) |
| `8192` | spare Pi 5 (loopback) | on-demand Tarkh `quanta_core` engine behind the `:8191` proxy |
| `8290` | workstation loopback | on-demand Unsloth Core MLX backend behind the `:8090` proxy |
| `8294` | workstation loopback | on-demand MFLUX backend behind the `:8094` proxy |
| `8295` | workstation loopback | on-demand GGUF backend behind the `:8095` proxy |
| `8296` | workstation loopback | on-demand pixel-art backend behind the `:8096` proxy |
| `8299` | workstation loopback | on-demand Unsloth Core MLX backend behind the `:8099` pilot proxy |
| `18080` | Jetson loopback | on-demand llama.cpp backend behind the `:8080` proxy |
| `18082` | Pi 5 loopback | on-demand native `fluxibri-ax-vision` AX650 backend behind the `:8082` proxy |
| `18085` | Pi 5 loopback | on-demand tiny-voca-de TTS backend behind the `:8085` proxy |
| `18087` | T14s loopback | on-demand Hexagon NPU backend behind the `:8087` proxy |
| `18088` | ROCm server loopback | on-demand llama.cpp ROCm backend behind the `:8088` proxy |
| `18089` | T14s loopback | on-demand Qwen4 CPU backend behind the `:8089` proxy |
| `18096` | T14s loopback | on-demand Dust backend behind the `:8096` proxy |
| `18098` | T14s loopback | on-demand Qwen 3.5 9B 4-HTP multi-session NPU backend behind the `:8098` proxy |
| `18185` | Pi 5 loopback | on-demand Phonon TTS backend behind the `:8185` proxy |
| `18186` | Pi 5 loopback | on-demand sanoTTS backend behind the `:8186` proxy |
| `8789` | workstation loopback (optional) | Tachyon place lookup for local 3D maps |

Model worker ports (`:8090`, `:8080`, `:8082`, `:8085`, `:8087`, `:8089`,
`:8094`, `:8095`, `:8096`, `:8098`, `:8185`, `:8186`, `:8191`) run the bare-metal
`fluxibri-on-demand` Rust binary directly across macOS LaunchAgents and static
`aarch64-unknown-linux-musl` systemd units (`workers/on_demand.py` remains
installed alongside as the dependency-free stdlib rollback, and Pi 5 NPU vision
runs the native `fluxibri-ax-vision` binary on `:18082` behind `:8082`). The proxy answers `/healthz` itself;
it also answers `/health` except for tiny-voca, where `/health` wakes the
backend and returns its version. The proxy starts the real backend on loopback (`82xx`/`180xx`) on the
first admitted request, and stops it after an idle window. Powergate remains
the only admission and routing authority; on-demand channels are marked
`on_demand: true` so fleet/doctor probes do not wake them. Pi Vosk ASR
(`:8086`) is the documented exception: it stays resident because the big
model takes ~76 s to load from SD, longer than the voice fallback deadline
(2026-12-23). On the T14s,
`:8087` runs Qwen 3.5 4B across three virtual Hexagon HTP v73 sessions (`-ts 3,3,2`)
and `:8098` runs Qwen 3.5 9B across four virtual Hexagon sessions (`-ts 3,3,3,2`,
layer split) with `--no-host`, because a single session's 32-bit FastRPC IOVA
window cannot fit multi-gigabyte packs on its own.

The workstation's `:8091` Powergate is the sole decision authority, and `:8090`
is owned by the workstation's unified Unsloth Core MLX server (retiring the
separate `:8081` vision server, the legacy `bonsai-serve` worker and the old
`mlx_vlm server` backend; `workers/apple-vision/start.sh` stays as a
compatibility wrapper). The Jetson serves purely as a
CUDA `llama-server` worker on `:8080` — the historical Jetson `:8090` Powergate
is retired and disabled. On the Pi 5, both CPU text slots (`:8083` `pi-llama`
and `:8084` `pi-inkling`) are retired so the Pi serves exclusively as a
dedicated vision and audio node (`:8082` NPU vision, `:8186` sanoTTS,
`:8185` Phonon TTS, `:8085` tiny-voca-de TTS, and `:8086` ASR).
`fluxibri hosts` prints this table from the gate's own channel configuration so
the active routing stays inspectable in one command. `scripts/check_ports.py`
(part of `make verify-local`) fails when a tracked unit binds a public or
backend port missing from this table, when `deploy/hosts/*/install.json`
references a missing file or unit, or when Pi units diverge from the shared
on-demand proxy path or make resident Vosk ASR on-demand.

## Model placement

Run `make placement` for the example inventory or
`python3 scripts/placement_report.py MANIFEST --explain` to compare nodes.
For each function the report holds the rest of the selected plan fixed.
It shows the first blocking constraint or the fit calculation and resulting
number of active nodes. The solver ranks complete plans by placed weight,
weighted fit and then fewer active nodes. Exact ties keep the first plan in
deterministic search order. Use `--json` for the structured verdicts.

Each node may declare `worker_ram_gb`, the total RAM available for its
planned functions after reserving memory for the OS and other processes.
For example, a 16 GB workstation with 6 GB reserved has a 10 GB worker
budget. The planner charges all colocated functions against that one limit.
The field accepts a finite number from zero through `ram_gb`. When omitted,
the node estimates its worker budget as `max(0, 0.85 × ram_gb − 1 GB)`.

The default function metric, `tokens`, uses the manifest's token rate or
fallback score. For background inference, unknown draw earns zero efficiency
credit. A helper such as SearXNG can set `"metric": "service"` to apply
resource constraints and the node-count tie-break without inferring search
performance from LLM token rates. A tied service assignment is one feasible
location, not evidence that moving a deployed service will speed it up.

For a benchmarked role, use `"metric": "task_latency"` with a `latency_s`
object mapping node names to median seconds for correct completions. Include
only nodes that passed all required checks with the intended request settings.
A missing entry makes that node ineligible for the role. The score is the
reciprocal of the median in seconds. Use this for roles on available worker
packs and budget their resident RAM in the manifest. The model and runtime
behind each entry must match the benchmark. The objective mixes workload
units according to operator weights, so scores from different manifests
are not comparable performance measurements.
[Placement experiment](models.md#bounded-task-latency-and-jetson-energy-2026-12-11)

The shared turn plan
(`fluxibri/task_profile.py`) describes the model floor, a small-model
preference and ordered tool steps for one request. The household intent
rules (`fluxibri/tool_intent.py`) are shared by text and voice. The tool
bridge carries evidence between model calls in the same conversation.

| Entry point | How it uses the plan |
|---|---|
| Terminal and menu-bar questions | The same Ask harness renders progress and reports the saved artifact |
| Managed voice | The voice runtime feeds the plan to Pi by default (explicit `CHAIN_HARNESS=chat` is a regression/direct-chat path) and reports stages to the audio client |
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
  calling and vision. An optional bare-metal Unsloth Core text pilot may run
  separately on loopback `:8099` behind the on-demand proxy, but it is not
  the production `:8090` worker and must not overlap the Gemma heap.
- **Jetson Orin Nano Super (8 GB, CUDA):** the measured voice brain and
  always-ready small text/tool-calling worker (`:8080`, `qwen3.5-4b` UD-Q4_K_XL),
  with two independent 16K context slots.
- **T14s (Snapdragon X Elite):** ultra-fast Hexagon HTP v73 NPU text/tool
  worker (`:8087`, `qwen3.5-4b`) serving overflow for qualified forced
  status calls, plus an on-demand native ARM64 CPU lane
  (`:8089`, `qwen4-35b-a3b` via SSD-backed mmap/lazy-engram offload).
- **Pi 5 (vision and audio):** AX650 NPU vision (`:8082`), sanoTTS
  (`:8186`), Phonon (`:8185`), tiny-voca-de (`:8085`), ASR (`:8086`), and the reference
  harness — no CPU LLM workers.

The T14s also hosts the optional SearXNG search door on `:8092`; it is a web
service for the search tool, not a model channel, and the gate never routes to
it. Actual models, quantizations, and measurements are in
[models.md](models.md). A faster small answer is not evidence of generally
higher intelligence.

## Observability and diagnostics

Operational truth is exposed at the gate, not inferred from a green port:

- **Decision trail.** Each request carries an `X-Fluxibri-Request` id and
  bounded `gate.request` / `gate.forward` lines with capability, requested
  and served model, channel, tier, refusal reason, duration and status. Logs
  never include prompts, credentials or raw session grants; voice grants are
  fingerprinted.
- **State snapshots.** `/healthz` reports mode/image availability, `/power`
  reports signals, trend, decision, energy ledger and baseline voice/vision
  verdicts, and `/channels` reports live inflight, circuit, last outcome,
  latency and wanted counters. Doctor and the passive fleet snapshot read
  these views without waking on-demand workers.
- **Readiness vs work.** `/healthz` or an `on_demand` proxy answering proves
  the control surface, not that a model finished loading or can answer.
  Distinguish control-plane readiness, backend loading, and a completed
  bounded request. Check logs for upstream errors and circuit transitions.
- **Failure containment.** Expected failures return explicit types/codes and
  `Retry-After`; circuit breakers open per channel; request bodies and reply
  sizes are bounded; unknown energy is refused rather than guessed. Local
  diagnostics preserve the cause while clients receive a stable outcome.
- **Known measurement boundaries.** Cold-start context checks can fail on a
  slow on-demand load; 16 GiB workstations cannot benchmark two large local
  workers resident at once; an HTTP 200 on an NPU lane does not alone prove
  which subgraph ran on the NPU. Record those limits in benchmark reports.

## Why this shape

- **One gate instead of a cluster.** A household needs a comprehensible
  decision, not an orchestration product.
- **Hardware-specific placement.** Use native runtimes and measured draw,
  memory, and performance to assign capabilities. A host can contribute
  several channels within one physical power and capacity budget.
- **Fail closed.** A silent false yes costs power and trust.
- **Open seams.** OpenAI HTTP, a JSON energy contract, and simple process
  boundaries keep models and harnesses replaceable.
- **Local inference.** An unavailable local route returns a refusal.
  Search and page reads use separate tool interfaces.
- **Standard library in the gate.** The policy authority gets no new runtime
  dependency; heavy dependencies stay with workers.

## Deliberate limits

- No custom authentication: loopback or trusted network.
- No hidden queue: the caller's scheduler owns it.
- No models in Git and no automatic weight downloads.
- No web UI, no home-automation actions without their own tool contract.
- No statement about the electrical safety of the real installation.
