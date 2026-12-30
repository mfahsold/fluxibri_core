---
title: Project status and release roadmap
description: See which Fluxibri features are released, what is in development, and what needs testing before the next release.
updated: 2026-12-30
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Product</div>

# Product Requirements — Fluxibri

See which Fluxibri features are released, what is in development, and what needs testing before the next release.

</div>

This document defines requirements and acceptance targets. [Vision](vision.md)
sets the direction. [Architecture](architecture.md) describes the runtime,
and [Operations](operations.md#acceptance-evidence) defines what counts as
evidence for a deployment.

[Published release and test status](#published-and-development-versions) ·
[Milestone Plan (M1–M4)](#milestone-plan-m1-m4) ·
[Checklist for the next release](#7-open-follow-up-work) ·
[Household acceptance](#household-acceptance-on-a-configured-installation)

## 1. Product promise

A person at home can ask a question, speak to the house, or leave a job
for a sunnier hour. They can see why a request has to wait and find the
answer after coming back. They should be able to do all three without
knowing which computer runs the model. The [everyday guide](guide.md)
walks through these tasks in the reference clients.

Powergate admits and routes each model call against the installation's
current energy policy and configured local workers. Text, vision and
voice use stable interfaces as the suitable device, model and available
energy change. A different client can use the same underlying contracts.
[Architecture](architecture.md) · [Integration contract](harness-contract.md)

### Product thesis and principles

Fluxibri is **energy-aware local AI infrastructure and bare-metal heterogeneous
inference bindings behind open contracts** for a trusted household or small
lab. It is not another generic agent-harness framework, model trainer, cloud
gateway, or multi-tenant serving platform. Its core value combines live
renewable energy (rooftop/balcony solar, home battery, and green grid surplus),
affordable mixed hardware (Mac, ROCm GPU, Jetson, Snapdragon Hexagon NPU, and
Raspberry Pi behind `fluxibri-on-demand`), and durable local contracts
(`:8091/v1`, `/power`, `/channels`, session sockets, MCP, and ACP). Both the
lean built-in clients and any external harness (`model="fleet"`) run honestly
without cloud fallback. See the
[3-Tier focus boundary](architecture.md#three-tier-focus-boundary).

1. **Energy is a scheduling input, not a dashboard afterthought.** The current
   signal, policy, and reservation state explain every model call.
2. **The gate is auditable and fail-closed.** The decision authority stays
   small, dependency-free and testable; uncertain signals refuse.
3. **Native runtimes, common contracts.** CPU, GPU and NPU workers use their
   best local runtime behind stable OpenAI-style and session contracts.
4. **Work survives interruption.** Conversations, dossiers, background tasks
   and voice leases checkpoint confirmed state and resume under a fresh grant.
5. **Evidence beats configuration.** Claims about quality, throughput, draw
   or parity carry host, pack, workload and power conditions; unmeasured paths
   stay marked open.
6. **Local privacy and calm clients.** Data stays on the installation unless a
   user explicitly invokes a web tool; clients show state and reasons without
   pretending an unavailable worker or refusal succeeded.

## 2. Terms

| Name | Meaning |
|---|---|
| **Fluxibri** | The local inference layer and its reference deployment, including Powergate, worker contracts, the harness, session service, and clients |
| **Powergate** | The sole authority for energy admission and model dispatch |
| **Worker swarm** | Configured CPU, GPU, and NPU workers running native runtimes. Distribution is per request or stage |
| **Fluxibri Voice** | The voice interface: audio client, ASR, dialogue and tools, TTS |
| **Default persona (`default`)** | Neutral default German-speaking voice prompt (displayed as Fluxibri Voice); configurable data, not the runtime |
| **Haru-4B** | The original end-to-end speech model and its upstream implementations; a model, not the product |
| **Worker** | A replaceable model server for text, vision, image generation, 3D design, ASR, or TTS |
| **Harness** | Owns task planning, model and tool loops, and its own queue. Pi is the reference implementation |
| **Channel** | A policy-named model target with host, port, power draw, and aliases |
| **User profile** | Local voice persona/audio preferences; it cannot change Powergate policy, route around the gate, or name arbitrary workers |

## 3. Audience and value

| Who | What they need to accomplish | What they should be able to check |
|---|---|---|
| A person using a configured home | Ask about a letter, have a conversation, or leave a task for later | How much of the file was read, whether speaking is available, where the conversation or completed result was saved |
| The person maintaining the installation | Connect real plant readings, add a worker and diagnose a refusal | Which signal and policy decided admission, what the worker can do, and whether it served the request |
| Someone integrating another application | Send a request, handle a pause and resume useful work | The served model and channel on success, the reason and any retry guidance on refusal |

Model inference and stored conversations stay on the household installation.
Web research can send search terms to providers and contact external
websites. The household guide must make that distinction visible before
someone asks about private material. [Everyday guide](guide.md#what-is-it)

## 4. Requirements

### 4.1 Energy and trust

1. Every model call is subject to Powergate, including retries, tool-related
   preparation, and model calls in a voice or background task.
2. Normal operation fails closed without a valid, fresh energy reading.
   The signal contract defines the validity window and optional defaults.
3. A refusal contains a machine-readable reason and, where useful,
   `Retry-After`. The caller queues; the gate builds no hidden queue.
   At the tested eight-client burst, excess requests receive a refusal with
   retry guidance. Worker slots and power reservations provide the
   admission limits.
4. There is no automatic switch to a cloud or API provider.
5. Thresholds and channel mappings live in policy configuration, not as
   scattered literals.
6. Voice sessions receive a limited, renewable reservation. Audio itself does
   not run through the gate.
7. Background work requires configured solar surplus. Policy can admit small
   interactive text on a battery buffer or an explicitly enabled cheap tariff.
8. The runtime exposes development mode explicitly. Simulated readings
   support testing; user-facing energy answers identify the simulation and
   make no claims about real appliance readiness from it.
9. The energy view and inference proxy must agree on stale data. An old
   reading cannot grant a worker, even if its recorded surplus was high.
   Retry guidance comes from the applicable policy and job class. It is
   an interval for another check, never a promise of service at that time.

### 4.2 Operation and integration

1. The Mac installation provides `fluxibri` in `PATH` and a native menu-bar
   app. The app shows the product and persona names and uses the shared
   session API for diagnostics, Ask and voice. The user can start or stop
   the microphone from the workspace window and read the current transcript and reply.
   The native interface gives the visible composer keyboard focus on opening.
2. `fluxibri` opens a lightweight voice-first terminal menu. It offers voice,
   text, status, and tasks without owning a second model runtime; voice goes
   through the local session service, while text and tasks use the existing
   harness/CLI paths. Both clients distinguish live responses, saved
   conversations and notes, and queued and finished tasks. Copying an answer,
   note or task result preserves its plain text, including line breaks and
   indentation.
3. `fluxibri voice` is the direct, scriptable voice entry point. `talk` is a
   compatibility alias.
4. `fluxibri` resolves its checkout from any directory.
5. `fluxibri doctor` ends with a comprehensible statement: what runs, what is
   missing, and which command helps next.
6. Installation is repeatable. It asks for consent before model downloads and
   never overwrites an existing `~/.fluxibri/powergate.env` or
   `~/.fluxibri/config.json`.
7. Uninstalling the gate removes only the services it manages, not models,
   tasks, memories, or recordings.
8. The TUI is optional for integrators. OpenAI-compatible HTTP, the energy
   contract, worker endpoints, the harness contract, and ACP remain usable
   without starting or embedding it.
9. Host integration belongs below these contracts. Host-native services own
   worker processes and models. Powergate uses their declared endpoints.
10. A browser handoff can open a public URL the user supplies and leave the
    rendered page available for inspection in Chromium.
11. A failed operation leaves its technical cause in local diagnostics and
    returns a machine-readable reason over a live client connection. A
    conversation or task enters the shared list after its first save succeeds.
    Ending voice stops the local audio runtime. The session reports the lease
    as released only when Powergate confirms it.

### 4.3 Text and vision

1. The gate endpoint follows the OpenAI shape for Chat Completions and Models.
2. Text and images use distinct capability policies. Each model call goes
   to one eligible worker. A multi-step task can use distinct routes, and
   independent requests can overlap within slot and power limits.
3. An explicitly chosen channel name is preserved when it is known to policy.
   The gate decides permission, not a silent renaming.
4. Response headers identify the served model, channel, and energy verdict.
5. A task may declare its minimum model tier. Powergate evaluates that tier
   against energy and worker availability. An automatically routed, read-only
   Ask turn that reaches the small model's output limit can retry once at the
   large tier before any tool executes. Browser handoffs and saved work have
   their own execution paths.
6. A person can ask about a named local file through the text client.
   Extraction uses an allowed path and local tools. Plain text, tables, and
   `.docx`, `.xlsx`, and `.odt` archives work directly with Python stdlib,
   enforcing zip-bomb and XXE limits. PDF text extraction, bounded local OCR of
   image-only PDF pages, and image OCR use installed local converters
   (`pdftotext`, `pdftoppm`, `tesseract`, with `pdfinfo` fallback for
   compressed page trees). `.pptx` files still require an optional external
   converter. Exports neutralize spreadsheet formula prefixes across `.xlsx`,
   `.ods`, and `.csv`, and fall back to pure-stdlib PDF 1.4 when no external
   PDF converter is available. Output identifies the extraction method and
   marks an excerpt when the page or text budget is exceeded. Reading printed
   words from an image and interpreting a picture are separate capabilities.
   [Document journey](user-journey.md#j-hand-over-a-document-from-disk)
7. The optional Photo Booth can preview a camera frame or local file, isolate
   the subject, and export a PNG. It shows a queued render's position or
   reason for waiting and supports cancellation before dispatch. The
   session service holds pending renders in memory. Powergate admits each
   attempt and accounts for physical host contention across tunneled workers.
   [Photo Booth](guide.md#photo-booth-on-the-mac)

### 4.4 Fluxibri Voice

1. The runtime and product function are named Fluxibri Voice. The default
   persona is the neutral `default` prompt; the persona is data/configuration
   and can change without renaming the service.
2. The spoken language is German for the default persona. Other personas must
   not change the technical service identity.
3. The chain is decoupled: ear (ASR), brain, and mouth (TTS) may run on
   different devices.
4. Current factual claims rely on tool evidence that supports the location
   and requested date. The model states when the evidence is insufficient.
5. Capability questions use the configured tool catalog and stay tool-free.
6. During tool rounds a short progress announcement can report an actual
   stage, without reading model names or tool syntax aloud.
7. That announcement is not part of the answer: it appears neither in history
   nor in the answer log or a later summary.
8. Voice validates the completed model reply before starting answer audio.
   It can synthesize and play the validated reply sentence by sentence.
   Tool progress comes from observed execution events.
9. A forced tool is released after its first success: the turn may chain one
   further tool (for example search, then note) without reopening an
   unbounded tool menu.
10. A heavy request declares its model floor. It is either served at that
    tier or answered with an explicit limit or refusal - never silently
    downgraded to a weaker model.
11. A voice session ends with an audible, honest goodbye when permission is
    revoked.
12. The active voice runtime has no Haru import or end-to-end fallback. Haru
    remains archived upstream research; ASR and TTS are separate workers.
13. A person can ask about a detail they supplied in the same utterance.
    Acceptance checks the transcript and reply separately. When the detail
    was omitted, the assistant asks for it.
14. Operators can select a local German TTS worker for new sessions. Saved
    Voice sessions retain their endpoint. A worker change must be checked
    from a fresh session through recognized speech, the answer, and valid
    audio frames. The release check adds physical capture and playback.
15. Optional local CPU neural turn detection (`profile.voice.turn_detector`:
    `"dsp"` default, `"smart_turn_v3"`, `"atd_nano"`) runs inside an isolated
    workstation sidecar (`voice/turn_worker_process.py`) with offline SHA-256
    weight verification and fail-closed fallback to `"dsp"`. Barge-in
    cancellation (`INTERRUPT 0x05`, guarded by opt-in `profile.audio.aec: true`
    for `atd_nano`) may abort TTS playback or brain generation, never
    mid-write during durable tool execution (`note_write`, `work_checkpoint`).
    Graduating either adapter from opt-in experiment to default requires
    passing the offline German qualification gate
    (`scripts/bench_turn_detection.py`: `false_stop_side_talk < 10%`,
    `false_stop_backchannel < 15%`, `premature_eot < 5%`,
    `step_p95_ms < 200 ms`) on the target workstation.

### 4.5 Tasks and memory

1. `fluxibri task` creates a numbered JSON file without overwriting existing
   results or completed tasks.
2. The scheduler asks `/power` in the background and respects `Retry-After`.
3. An unreachable gate means no.
4. Unknown minimum tiers are not accidentally executed as small tasks.
5. Memories, tasks, and private recordings remain local data and are not
   replaced by updates.
6. A research-and-write workflow keeps its confirmed source and saved
   filename as durable work state. A later text or voice turn in the same
   profile can resume from that checkpoint.
7. A saved chat exposes confirmed notes under the turns that wrote them.
   Reading or opening a saved note can work without a new inference grant.
8. Tool results distinguish confirmed writes, absent data, and execution
   failures. Notes and memory require authorization from the user's request
   or the saved work plan.
9. A compiled memory proposal shows the exact source excerpt and any fact it
   would replace. Each proposal requires separate approval. An approved
   replacement retains the previous version and the approved source reference.
10. The household task list distinguishes a queued request from a finished
    answer. A person can close the menu and return with the task number.
    The scheduler publishes the result before moving the task to completed.
11. A two-receipt comparison appears in the shared task list from the Mac,
    terminal menu or CLI. Interrupt after the first valid receipt and resume
    with the same ID. Only the missing receipt is requested. Duplicate or
    conflicting documents require review. One completed task has one result.
12. Opening Photo Booth preserves the current Ask conversation. Camera,
    preview and export controls fit in the chat and can be dismissed. An
    explicit local map request adds an excerpt to the same conversation.
    Processing requires a running scheduler and a background grant.
13. A long dossier saves its plan and each completed section before starting
    the next. When a deadline, refusal or restart interrupts writing, status
    reports the confirmed progress. Resuming the same work in the same profile
    continues from that progress. The finished note meets the requested word
    range and is published once. Verify this by interrupting a 2,000–4,000 word
    dossier during writing, restarting, and checking the saved note and its
    receipts after resumption.
14. An optional 3D design keeps its task ID, confirmed source and exported
    artifacts across restarts. A retry of a failed export reuses the saved
    source. The UI shows the current phase and any refusal or failure. An
    operator can explicitly share a task's status and artifacts with a
    read-only MCP client. [3D task operation](operations.md#run-the-optional-3d-worker)
15. `fluxibri-sessiond` owns durable user memory in SQLite WAL
    (`~/.fluxibri/state/memory.db`, mode `0600`) with lossless idempotent
    migration from legacy JSONL files, hybrid FTS5 (`word` + `trigram`) and
    optional local int8 embedding RRF recall, SHA-256 provenance, `source_kind`
    authority protection, fail-closed credential rejection, bi-temporal
    `as_of`, soft tombstone `forget` + atomic `undo`, and strict scope
    isolation (`private`, `household`, `project:<id>`).
16. Shared Context Capsules split static `Carrier` content (`messages[0]`,
    zero wall-clock timestamps/ages/scores, prompt-injection escaped, verified
    by `capsule_rev`, `carrier_sha256`, and `facts_merkle_sha256`) from
    per-turn `Residual` hits (excluding `carrier_fact_ids`), keeping identical
    capsule hashes across `Fluxibri.app` (`⌘K` Memory Inspector), CLI/TUI,
    Voice, and ACP.
17. Stage-1 bilingual capture runs only on explicit user turns (rejecting
    questions, hypotheticals, negations, and credentials), Stage-2
    `memory_dream` consolidation creates SHA-256 SQLite snapshots and
    auto-rolls back to `pre_capsule_rev` on eval regression, and the 40-case
    bilingual gate (`scripts/eval_memory.py --gate`) enforces `Recall@3 >= 0.90`
    on Cat A and `100%` on Cat B–E.

### 4.6 Operations and measurement

1. Every production host has its own deployment profile.
2. `make doctor` checks the whole chain, not only a port.
3. Performance figures name host, model, quantization, and measurement setup.
4. A small speed improvement is not presented as a general intelligence gain.
5. Models, tokens, and private voices do not live in Git.
6. A placement plan respects node availability, the shared RAM budget,
   accelerator requirements, storage and exclusivity. An operator can
   declare the RAM actually available to workers. An omitted budget uses
   the existing estimate from installed RAM.
7. For a task with a qualified latency measurement, compare the time to
   complete that task on eligible nodes. A non-inference service such as
   search consumes its declared resources without earning a model speed
   score. Each proposed assignment must explain the feasible alternatives
   and the first constraint that ruled out each other node while holding
   the rest of the assignment fixed. The operator applies the plan.
8. Claims of a better inference configuration must name the workload,
   correctness check, model pack, concurrency and hardware. Report the
   energy sensor and its scope for energy claims. Whole-house savings
   require evidence at that boundary. [Measured task panel](models.md#bounded-task-latency-and-jetson-energy-2026-12-11)

### 4.7 Engineering quality, security and migration

1. **Contracts before implementations.** OpenAI-compatible HTTP, the JSON
   energy contract, worker endpoints, the session socket API and ACP remain
   usable without the TUI or menu-bar app. Host paths, service managers and
   model names stay below those boundaries.
2. **Explicit ownership and failure codes.** Each owner (gate, session service,
   worker, scheduler) confirms its own state changes. Expected failures are
   caught around the failing operation with concrete error types and bounds;
   unexpected boundary failures are contained with local diagnostics. Do not
   claim a save, release or tool effect before the owning service confirms it.
3. **Single Rust Powergate authority.** `rust-gate/` (`fluxibri-gate`) is the
   sole Powergate implementation and production authority on loopback `:8091`
   (legacy Python `powergate/` and duplicate `scripts/grid_energy_exporter.py`
   retired on 2026-12-30). `fluxibri/network_profile.py` owns host URL
   substitution, thin `fluxibri/gate_config.py` delegates env checks to
   `fluxibri-gate --check --json --env-only`, Lean 4 checks run directly
   against `fluxibri-gate --eval-policy` / `--eval-fleet`, and `--experimental`
   stays isolated off `:8091`. Roll back by deploying the last known-good Git
   revision or pinned release binary.
4. **Verification is layered.** Pure policy, routing, fleet, and exporter tests
   run locally (`make verify-local`, including `verify-rust` and real-binary
   `tests/gate_fixture.py`); voice/runtime checks run with `make verify`;
   isolated journeys run with `make doctor-dev`; live installs are checked with
   `make doctor`, `release-audit`, and a bounded request. Failure paths get an
   injected failure in the nearest suite.
5. **Documentation is part of the change.** Architecture changes update
   architecture and decisions; operational behavior updates this runbook;
   measurements update models; acceptance changes update this PRD; product
   direction updates vision; user-visible behavior updates CHANGELOG. Stale
   working papers are archived under `archive/working-papers/`, not left as
   current guidance.
6. **Public repository and secret hygiene.** No credentials, private keys,
   real hostnames/LAN addresses, user paths, live inventories, household
   telemetry, logs or local env files in Git. Secrets are never printed or
   passed in arguments or chat; exposed credentials are rotated. Optional
   experiments such as Webxtract and Pokka remain default-off with safe
   fallbacks and no model weights in Git.
7. **Measurement discipline.** Separate warm and cold-start timings,
   simulated/development energy from real readings, and sequential from
   concurrent load. Record host, pack, quantization, mode and workload. Do not
   run two large resident workers on a 16 GiB workstation for a comparison. A
   200 response alone does not prove NPU execution, output quality or energy
   savings.
8. **Model artifact governance.** Keep operator inventories local and ignored,
   and catalog active, legacy and experimental packs before deleting anything.
   Remove only disposable logs, caches, or stale locks, and keep weights outside
   Git.
9. **Release and rollback.** Verify before pushing or deploying, and deploy a
   known commit through host profiles. Confirm readiness and installed revision,
   leave no development override or stale secret behind, and roll back by
   deploying the last known-good revision.
10. **Optionality stays honest.** Experiments are disabled by default, do not
    enter production routes implicitly and document their license and resource
    boundaries. A feature flag must not create an unreported security or
    fallback path.

## 5. Non-goals

- Cluster administration and automatic discovery are outside the worker
  contract. A distributed worker manages its own shards behind one endpoint.
- The runtime serves a trusted local installation. The public website hosts
  documentation.
- No custom authentication in the gate; loopback or a trusted private network.
- No automatic model download without explicit consent.
- No home automation without a real, separately authorized tool path.
- No replacement for electrical design or a safety assessment of the plant.
- No migration of existing household configuration without a separate,
  explicit assignment.

## 6. Acceptance criteria

### Published and development versions

Fluxibri 0.0.3 includes the Rust/AppKit menu app, receipt comparisons,
Photo Booth, optional 3D tasks and read-only MCP tools. On the Pi 5, earlier
reference runs exercised the optional German sanoTTS and Phonon workers with
injected audio. Clean Apple Silicon VM checks with simulated plant readings
were completed for 0.0.2. The results below distinguish that historical
qualification from 0.0.3 checks. Clean-machine, physical audio and camera,
and real-plant acceptance for 0.0.3 remain open.
[0.0.3 release](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.3) ·
[Changelog](https://github.com/mfahsold/fluxibri_core/blob/main/CHANGELOG.md#003---2026-12-16)

The documentation site builds from the repository's main branch. The Pages
deploy history identifies the source revision of the live site. Verify the
installed services and worker commits separately.
[Pages deploy history](https://github.com/mfahsold/fluxibri_core/actions/workflows/pages.yml) ·
[Deployment audit](operations.md#upgrades)

The workstation production Powergate is the single Rust gate (`rust-gate/`),
covered by Rust unit, HTTP, streaming, and direct Lean 4 checks
(`--eval-policy`, `--eval-fleet`) for telemetry, configuration, network
profiles, policy, fleet scheduling, voice grants, proxy helpers, and context
budgeting. It proxies gated POST inference with SSE streaming, model-slot
reservations, and `chat`/`responses` context counting/peer fitting, writes
bounded `gate.request`/`gate.forward`/`gate.session` logs, and exposes
`/channels`, `/v1/models`, `/network`, and `/healthz`. Legacy Python
`powergate/` and `scripts/grid_energy_exporter.py` are retired (2026-12-30 ADR
in [decisions.md](decisions.md)); `--experimental` remains available for
isolated non-8091 drills. Optional experiments outside release acceptance are
the default-off Webxtract article extractor, the isolated Pokka TTS worker, the
optional small Unsloth Core MLX text pilot, and the opt-in neural
turn-detection sidecar (`smart_turn_v3`, `atd_nano`). The unified Mac Gemma
worker uses Unsloth Core MLX in production.

| Area | Evidence | Status |
|---|---|---|
| Gate | `make verify-local` &amp; `make verify-rust`: single Rust Powergate (`rust-gate/`) policy (incl. `burst_min_surplus_w` / `/power["burst"]`, `/energy` v2 green-grid CO₂ veto), configuration (`--check --json --env-only`, `Channel.default`, `Channel.io_host_group`, declarative `family`/`accelerator`/`size_class` tags), passive `GET /v1/models` (zero cold wakes), pre-proxy `POST /v1/chat/completions` and `404 unsupported_endpoint` guards, `X-Fluxibri-Trace` correlation and prompt-free `prompt_tokens`/`completion_tokens` `gate.forward` logging (`scripts/stats.py`), MLX SSE `stream_options.include_usage` (`workers/apple-text`, `workers/unsloth-text`), and daily scenarios green | Automated Rust gate/exporter, tool/bridge, worker usage, and real-binary `tests/gate_fixture.py` coverage green; **OPEN:** live real-meter `POWERGATE_MODE=on` &amp; hardware-rail `Wh/req` measurements and local/CI `lake` / `make verify-lean` proof execution |
| Turn hygiene &amp; core harness | Pure stdlib `harness/turn_budget.py` metering and idempotent pruning mirrored verbatim in `harness/pi/fluxibri-tools.ts` (`pi.on("context")`, protecting durable write receipts), −32% prompt/schema token diet, natural German prompts (`prompts/*.txt`), strict `boolean`/`array` validation in `fluxibri/tool_access.py`, bounded memory supersession in `harness/memory_facts.py`, true SSE streaming and HTTP `429`/`503` `Retry-After` handling in `bridges/acp/bridge.py`, and stale-run cursor/tempdir fixes in `harness/swarm.py` | Automated unit, Pi extension, ACP, and regression coverage green (`harness/test_turn_budget.py`, `test_pi_adapter.py`, `test_memory.py`, `bridges/acp/test_bridge.py`, `harness/test_swarm.py`). `harness/swarm.py` remains an optional Tier-3 prototype (not a `claude-flow` replacement). **OPEN:** live fleet `Wh/req` and pass-rate deltas measured on hardware |
| Documents &amp; exports | Pure-stdlib `.docx`/`.xlsx`/`.odt` reading (`fluxibri/documents.py`) with zip-bomb and XXE limits, spreadsheet formula-injection neutralization across `.xlsx`/`.ods`/`.csv`, and pure-stdlib PDF 1.4 export fallback (`fluxibri/exports.py`) | Automated extraction, security-limit, formula-neutralization, and PDF 1.4 tests green (`harness/test_documents.py`, `tests/session/test_exports.py`); `.pptx` still requires an optional external converter |
| Formal proofs (Lean 4) | Lean 4 policy, fleet-dispatch, artifact-promotion, memory, swarm, receipt, and tool-access models under `verification/` (`make verify-lean`) | Lean sources tracked alongside Python models; **OPEN:** `lake` / `lean` toolchain is not installed by default locally and `make verify-lean` is not wired into GitHub Actions CI |
| Model benchmarks &amp; hot-swap | `fluxibri models` CLI, `models.*` sessiond RPCs (`models.inventory`, streaming `models.benchmark`, `models.routing.save_apply`, loopback `models.local.{unload,swap}`, `models.rollback`), and native **Models &amp; Benchmarks…** Settings window | Automated tests in `tests/session/test_models_ctl.py`, `test_api.py`, `clients/control/`, and AppKit layout snapshots; remote Linux updates stay behind SSH profiles |
| Fluxibri Voice runtime | `make verify-voice`: active chain tests and imports green; no Haru import or fallback | Automated runtime coverage exists; rerun on the release commit |
| Voice routing | Tests for evidence-backed search, tool-free capability questions, bounded tool rounds, and progress tied to execution | Automated voice tests cover routing. The reference operator reports successful day-to-day Voice use. |
| Speech recognition | Retry submitted audio on the Pi recognizer if the local one produces no words. Keep any nonempty local transcript | Automated fallback tests passed. A synthetic German replay went from an empty local transcript to a Pi transcript with recognition errors. Check device permissions and playback on a clean install. |
| Speech synthesis | Switch workers through the existing TTS contract and verify both voice aliases | The Pi 5 served 12 valid 24 kHz WAV responses using both sanoTTS aliases. A managed Voice session recognized a German clock question through Vosk and returned 6.56 seconds of 48 kHz audio. The Phonon run also produced spoken German from injected audio. **OPEN:** physical microphone and speaker qualification. [Measurements](models.md#pi-5-shared-voice-cpu-2026-12-10) |
| Opt-in neural turn detection | Offline German qualification (`scripts/bench_turn_detection.py`): `false_stop_side_talk < 10%`, `false_stop_backchannel < 15%`, `premature_eot < 5%`, `step_p95_ms < 200 ms`, plus unit/failure tests (`test_turn_worker.py`, Swift `protocol`/`turn_audio` tests) and safe tool-boundary cancellation | Opt-in experiment (default `"dsp"`): unit, config, SHA-256 verification, and cancellation-guard tests covered; **OPEN:** Mac M2 Pro latency, RSS, CPU %, draw, and German household qualification benchmarks ([Operations](operations.md#opt-in-neural-turn-detection), [Models](models.md#opt-in-local-neural-turn-detection-experimental-2026-12-27)) |
| Mac app | Studio Glass layout, Markdown bubbles, `⌘K` Command Palette, live Light/Dark/System theme switcher, file dropzone, Ask Stop/Cancel, Conversation Continue/Delete, Task Delete, and RPC-backed EdgeEver panel (`app/EdgeEverPanel.swift`, hardened `--bind` and Keychain reuse in `scripts/install_edgeever.py`) | The reference Mac built and ran the Rust/AppKit app, with automated layout checks and `tests/session/test_ergonomics_rpc.py` green (zero hardcoded repo-path subprocesses in `workspace_panel.rs`). **OPEN:** 0.0.3 clean-VM installation, physical audio/camera, and release-candidate verification. |
| Terminal client / CLI | Open the menu and managed voice, resolve commands from outside the checkout, and read a confirmed note in the requesting conversation | In a local terminal run with simulated power, the original conversation displayed the note after resumption in a separate text turn. The release workflow checks command resolution from outside the checkout on clean macOS. Interactive audio and individual subcommands are checked separately |
| Integration | OpenAI, energy, worker, harness, and ACP contracts are usable without the TUI | Automated HTTP, harness, and ACP coverage. Verify no-TUI access on the target installation |
| Session service | Managed voice leases plus `session.ask.cancel` (`SIGTERM -> 2 s -> SIGKILL`), `conversations.delete` (`session_active`), `tasks.delete` (`task_active`/traversal rejection), and `workspace.edgeever.{status,resolve}` single-flight RPCs over the private local socket | Automated coverage (`tests/session/test_ergonomics_rpc.py`), injected audio, and simulated lease admission and release. |
| Failure and recovery | Fail a local write and a lease release. Check the client error, shared state and a retry or repeated close | Local socket tests inject storage failure, then verify one saved task or conversation on retry. Session tests cover explicit stop and audio runtime exit with an unconfirmed release. |
| Pi harness adapter | `ask`, managed voice, and background tasks can use Pi RPC behind adapters; local inference and refusals preserve the gate contract | Local Ask and voice inference exercised under simulated power. Live refusal handling and background execution on a real plant remain open |
| Tool evidence | Exercise varied phrasing, capability questions, declined writes, absent records, and interrupted work. Inspect saved content and source applicability | A local run with simulated power recovered from a connection interruption after fetching an official museum page. It saved the dated closure in one note and returned that same file on repetition. Wider coverage of dates and sources remains open |
| Reviewed memory | Show the exact source excerpt and any prior fact. Approve a replacement from the terminal and check recall, history, and export | Synthetic replacement and upstream OKF tool checks passed in the development checkout |
| Persistent memory &amp; Shared Context Capsule | `scripts/eval_memory.py --gate` (40 bilingual cases: Cat A `Recall@3 >= 0.90`, Cat B–E `100%`), `tests/session/test_memory_engine.py`, `verification/check_memory.py`, and `--bench-prefix-cache` | Offline 40/40 gate (`0 W`, `<2 s`), SQLite WAL hybrid FTS5/RRF engine, Stage-1 capture, snapshot auto-rollback, and Lean 4 parity green; **OPEN:** live hardware `--bench-prefix-cache` TTFT and `prefix_cache_hit_ratio` runs |
| Fleet benchmark campaign | `scripts/bench_campaign.py` (28 deterministic EN/DE tasks across Logic, Math, Coding, Business + `--community-cmd` for `lm_eval`, `evalplus`, `bfcl`) | Automated runner and verifier tests green (`scripts/test_bench_campaign.py`); **OPEN:** live multi-node hardware campaign scores and `Wh/req` measurements |
| Memory-only Ask | Answer from saved evidence and preserve that scope during retry and after restart | Isolated Gate and session tests cover evidence, an empty lookup, and a power refusal followed by a scoped retry. A live local-model run answered from the synthetic fact store. |
| Photo Booth &amp; Media Lab (Tier-3 experimental) | Explain why a render is waiting and allow cancellation before dispatch | **Experimental Tier-3 integration.** A Mac image render and T14s Dust inference overlapped with simulated surplus in development mode, and a queued image could be cancelled while the active image completed. **OPEN:** verify configured limits with real plant readings. |
| 3D design (Tier-3 experimental) | Verify saved source, one GLB and PNG preview, and explicit artifact sharing | **Experimental Tier-3 integration.** Under simulated power, the AppKit and CLI restart journey recovered a failed export from the saved source. MCP returned the same GLB as the CLI, and its scene measured 40 × 30 × 20 mm. **OPEN:** real-plant refusal acceptance. [3D acceptance](operations.md#cross-client-3d-acceptance) |
| Installation | Preserve household configuration and data during fresh install, upgrade, repeat install and uninstall | Staged fresh and 0.0.2 upgrade runs passed with a signed app and data-preserving uninstall on the reference Mac. **OPEN:** clean Apple Silicon VM qualification for 0.0.3, physical audio/camera checks, and optional workers. [Release evidence](operations.md#staged-macos-installation-check) |
| Documentation | English-only project documents; links and anchors checked; paths and commands match | Review and `make links` required before claiming complete |
| Operations | `make doctor` shows the real chain; production gate back to `on` | Runtime-dependent; verify on the target installation |
| Worker rollouts | Verify remote checkout revisions, model readiness and a completed request | The installer records a revision after its readiness probe. The workstation separately checks explicit MLX model readiness. An enrolled SSH key and a healthy endpoint verify the deploy path. Generation and physical I/O have separate acceptance checks. [Upgrade procedure](operations.md#upgrades) |

### Release verification

Run `make verify`, `make verify-native` and `make doctor-dev` for the source
revision, and run live `make doctor` for installation acceptance. Exercise the
native layout and typing checks.

Check fresh install, upgrade from the previous release, repeat install, and
uninstall on clean Apple Silicon VMs using the candidate revision (the manual
macOS release workflow covers these paths). Before tagging, verify version
agreement among the CLI, session service and Mac app, and match deployed worker
revisions to the candidate with `make release-audit`. Record physical audio and
plant tests separately. [Release evidence](operations.md#staged-macos-installation-check)

### Engineering release gate

A release candidate must satisfy all applicable gates before tagging or
cutover:

- [ ] `make verify` (or `make verify-local` on non-Mac), including `make verify-rust`,
  theme, strings, links, anchors, and ports; `make verify-native` when the
  native control client changed.
- [ ] `make doctor-dev` passes against the real Rust gate (`tests/gate_fixture.py`)
  and failure-path tests assert client outcome, persisted state, and retry semantics.
- [ ] Live `make doctor`, `make release-audit` and a bounded request through
  Powergate pass on the target; any unreachable node is reported.
- [ ] `make dev-status` shows production mode restored; docs, changelog,
  decisions and archived working papers are current; no secrets/operator
  data/model weights are staged.
- [ ] Measurements name host, pack, workload, concurrency, warm/cold state and
  power source; unmeasured or simulated claims are labeled as such.
- [ ] The single production Rust gate runs from the verified revision with
  contract tests, bounded logs, a verified Git-revision/release-binary rollback
  path, and matching deployment stamps; `--experimental` remains isolated off `:8091`.

### Household acceptance on a configured installation

Use simulated plant readings with `POWERGATE_MODE=on` to qualify energy
admission, refusals, voice leases and background job recovery. Record the
revision, power source and optional services for each run. Keep day-to-day
Voice feedback and real-plant measurements with their own test conditions.
[Simulated policy replay](operations.md#simulated-policy-replay)

The [automated user journeys](user-journey.md#coverage-today) cover the
household, hands-free, operator and integration roles with scripted inputs.
Use a disposable conversation, task and document for the installed-system
checks below.

| Try this | Record as evidence |
|---|---|
| Ask for a value in a small local text file, then try a long document | Compare the returned value against the file. For a limited read, record the excerpt or page limit and which converter was used. |
| Interrupt a source-backed report after its first saved section | Resume the same report. Verify that it reuses confirmed work, meets the requested length and produces one note. Open and copy the note from the original conversation. |
| Queue a self-contained question while background work is refused | Record the task number. Check it stays pending. With the scheduler running and a subsequent grant, read the matching answer from the finished list. |
| Compare two receipts and interrupt the job after the first extraction | Reopen the same task ID after restarting. Check that the first receipt remains and the next grant produces one result. |
| Submit an optional 3D design from the app and close it | Reopen the same ID in the CLI after restarting sessiond. Test night-time refusal, a failed export and recovery from the saved source. Read the one shared GLB over MCP and verify a known object's dimensions. |
| Queue one Photo Booth render while another runs | Check the wait status, cancel the waiting request, and verify that the active image remains available. In a separate run, compare same-host contention and overlap with a remote 3D worker. |
| Start voice, speak, end it and reopen the saved conversation | Check the actual transcript and speaker output. Confirm a fresh grant before speaking again. Record whether audio came from a physical microphone or a replay file. |
| Compare the proposed worker for a bounded tool call on two eligible devices | Run the same task and correctness check on both packs. Use qualified timings in the plan, inspect the alternatives and verify the applied route separately on the target installation. |

[Walk through the household scenarios](user-journey.md#the-scenarios-played-through)
· [Deployment evidence and its limits](operations.md#acceptance-evidence)

### Reviewed memory evidence

Under simulated power, local Qwen on a Snapdragon ThinkPad proposed a
replacement from a synthetic note and showed the exact quote. Interactive
approval retained the previous fact in history. A piped preview changed zero
facts. Knowledge Compiler v1.4.2 linted populated and empty OKF 0.3 exports
in strict mode, and its query tool found the approved fact.
[Review and export memories](guide.md#review-memories)

## 7. Open follow-up work

### Milestone Plan (M1-M4)

Fluxibri sequences active engineering around its core differentiators:
**Powergate energy admission** and **bare-metal heterogeneous inference
bindings up to open contracts**. The reference layer stays lean, and Tier-3
vertical extras stay frozen (see
[Architecture — Three-tier focus boundary](architecture.md#three-tier-focus-boundary)
and the 2026-12-29 alignment record in [Decisions](decisions.md)):

| Milestone | Status | Core scope & exit criteria |
|---|---|---|
| **M1: Hardened Energy-Aware Core & Project Hygiene** | Completed (2026-12-30) | 5/5 fleet synced. Consolidated onto the single-authority Rust Powergate (`rust-gate/`, retiring legacy Python `powergate/`), with passive `GET /v1/models` (zero cold wakes), pre-proxy `POST /v1/chat/completions` validation, locked unknown-model handling, declarative channel metadata, `/power["burst"]`, `X-Fluxibri-Trace` correlation and prompt-free token telemetry (`scripts/stats.py`), and MLX SSE `stream_options.include_usage`. Landed security and reliability hardening across `tool_access.py`, `harness/pi/fluxibri-tools.ts` (`pi.on("context")` pruning matching `turn_budget.py`), `memory_facts.py`, `bridges/acp/bridge.py`, stdlib Office reading + formula-safe exports + PDF 1.4 fallback, `sessiond` ergonomics RPCs, and refreshed native macOS UI (Studio Glass, Markdown bubbles, `⌘K` palette, theme switcher, dropzone, hardened EdgeEver bind). **Exit:** Automated checks green. Rerun live `make verify`, `make verify-native`, and `make doctor-dev` at release. |
| **M2: Ubiquitous Renewable Grid Signals (`/energy` v2)** | In Progress: Software Complete (**OPEN:** Hardware &amp; Lean CI) | Landed `/energy` v2 optional fail-closed fields (`grid_renewable_pct`, `grid_co2_g_kwh`, `surplus_price_eur_kwh`), green-grid CO₂ veto in `rust-gate/`, Lean 4 policy sources in `verification/Powergate.lean` (verified directly against `fluxibri-gate --eval-policy`), pre-proxy `404 unsupported_endpoint`, and the single bare-metal Rust exporter (`bridges/energy-exporter-rust/`, `fluxibri-energy-exporter`, `cargo --locked`, retiring duplicate `scripts/grid_energy_exporter.py`). **OPEN to close M2:** (1) live real-meter `POWERGATE_MODE=on` &amp; hardware-rail `Wh/req` measurements alongside simulated baselines; (2) automated `lake` / `make verify-lean` proof checking locally and in CI. |
| **M3: Persistent User Memory, Shared Context Capsule &amp; Fleet Efficiency** | In Progress: Software Core &amp; Eval Gate Landed (**OPEN:** Hardware Qualification) | Landed SQLite WAL + Hybrid FTS5/RRF memory engine (`fluxibri/memory_store.py`), sealed Carrier/Residual Context Capsule (`fluxibri/memory_capsule.py`), Stage-1 bilingual capture (`fluxibri/memory_capture.py`), snapshot-backed `memory_dream` auto-rollback, 40-case bilingual eval gate (`scripts/eval_memory.py --gate`), opt-in Stage-3 `--kv-invariant-targets` LoRA flag (`scripts/unsloth_train.py`), and 28-task deterministic fleet benchmark campaign runner (`scripts/bench_campaign.py`). **OPEN to close M3:** sustained 5-node `Wh/req`, thermal, cold-start, prefix-cache (`--bench-prefix-cache`), 28-task live fleet campaign, and memory-ceiling qualification across Mac, ROCm GPU, Jetson CUDA, T14s Hexagon NPU / Oryon CPU, and Raspberry Pi workers, plus `scripts/bench_turn_detection.py` German qualification before any change to `"dsp"`. **Exit:** Host- and pack-attributed measurements documented in `docs/models.md` and `docs/benchmarks.md`. |
| **M4: Deferred Horizon** | Deferred (Post-M2/M3) | Clean-room follow-on slices deferred until M2 and M3 hardware qualification are proven: (1) staged local neural embedding lane (`sqlite-vec` / 256-d int8 semantic recall at scale); (2) calibrated `logprobs` confidence escalation &amp; feedback-driven `routing-calibration.json` (keeping `ToolAccess` and Powergate strictly deterministic); (3) Surplus-Nap LoRA cartridges (`llama-server /lora-adapters`, `mlx-lm --adapter-path` with `--kv-invariant-targets`) gated by `scripts/eval_memory.py --gate`, `quality_gate.py`, and Lean-4-checked `artifact_promotion.py` into atomic SHA-256 `~/.fluxibri/epochs/<id>.json` rollback snapshots. **Exit:** Independent qualification gate, rollback drill, and zero regression on Tier-1 energy invariants before promotion. |

**Tier-3 Freeze Policy (Explicit Non-Expansion):** Optional studio and
household vertical extras (Photo Booth / PixelArt / PxlTshirt, Sand3D,
EdgeEver Workspace, Local 3D Maps / Tachyon, DeskDive, and local
`harness/swarm.py` / `harness/burst_swarm.py` loops) are **frozen as optional
integrations** and candidates for external extraction. Existing contracts and
tests stay intact, while new investment stays in Tier 1 (Core Layer) and M2/M3.
External agent and coding harnesses connect directly to
`http://127.0.0.1:8091/v1` with `model="fleet"`, and Powergate's
`fleet`/`swarm` routing alias remains Tier 1.

### Remaining acceptance work

1. **Qualify the current Mac bundle.** Exercise fresh install, upgrade
   from 0.0.2 to 0.0.3, repeat install, and data-preserving uninstall. Check one
   installed app, text entry and clipboard, permission prompts, and
   loading an existing conversation from the menu.
2. **Check the reference household with physical audio and real readings.**
   Run a managed Voice turn from microphone to speaker with the selected
   microphone and verify recovery from a lost grant. Repeat interactive and
   background admission, stale-meter refusal, and the next retry on the
   real plant. Keep the synthetic results as a baseline.
3. **Run optional workflows on the metered installation.** Repeat the
   cross-client 3D refusal and recovery check. Measure image waiting and
   host contention with the configured workers and live power readings.
4. **Record the candidate and deployment.** Run the local release checks,
   verify worker revisions on the target installation and publish only
   the evidence that applies to that candidate.

### Ongoing evaluation

- Calibrate the model router from evidence before replacing the task prior.
  Join `task.requirement` and the gate's served model with explicit
  `fluxibri feedback` labels, estimate per-bucket failure rates with confidence
  bounds, and only then move a bucket to the small model.
- Review the active language-model portfolio against current open-weight
  candidates, including Qwen4, on fixed German tasks and per-host runtimes.
  Record host, checkpoint, quantization, engine/kernel, memory, latency,
  quality, and energy; do not promote a candidate from release notes alone.
  Use capability-role discovery (`scripts/benchmark_placement.py --capability`)
  and local JSONL observations (`--record`) so new nodes and candidate models
  are measured repeatedly without hardcoding hostnames; keep promotion an
  explicit evidence-based decision.
- Check the T14s platform's firmware provenance and Qualcomm telemetry.
  [Open issue #3368](https://github.com/mfahsold/fluxibri_core/issues/3368)
- Evaluate shared response guidance and default persona changes on a separate
  German task panel. Score factual content, delivery format and tool effects
  independently. Ask and Voice share tool authorization. Use it in paired
  tests of model-selected and forced search before removing the remaining
  phrase rules. Include paraphrased Voice requests, clarification and
  capability questions, and measure each supported worker separately.
  [Evaluation procedure](operations.md#qualifying-models-and-routing-changes)
- Evaluate how to refresh the operator manifest with current worker
  measurements and compare a proposed plan with the installed services.
  Keep applying a new service or channel configuration an explicit operator
  action.
- Assess signing/notarization and a global shortcut for the menu-bar app.
- Reassess stable SenseNova Loop operation once the required llama.cpp support
  is available.
- Operate the single Rust Powergate (`rust-gate/`) as the sole authority and
  keep Lean 4 (`--eval-policy`, `--eval-fleet`) and real-binary integration
  checks (`tests/gate_fixture.py`) green. Review remaining central Python
  components for high-value Rust ports only where measured ROI warrants it, and
  record each migration slice with contract, failure, and rollback evidence.
- Measure the 16 GiB workstation co-residency boundary for large local
  packs. On-demand cold-start context counting is now surfaced as a bounded
  `model_loading` state (see [Operations](operations.md#benchmark-and-capacity-test-protocol)).
- Qualify the T14s Adreno Rusticl/Vulkan and Hexagon NPU paths under sustained
  load with hardware power telemetry, including the FastRPC fork patches and
  firmware/package baseline.
- Qualify the opt-in local turn-detection adapters (`smart_turn_v3` pause EOT
  and `atd_nano` AEC-guarded barge-in) on Apple M2 Pro with
  `scripts/bench_turn_detection.py` against German household recordings.
  Confirm `false_stop_side_talk < 10%`, `false_stop_backchannel < 15%`,
  `premature_eot < 5%`, and `step_p95_ms < 200 ms` before considering any
  change to the `"dsp"` default.

Record further acceptance evidence in
[Operations](operations.md#acceptance-evidence). Separate automated checks,
simulated power, real plant readings, and physical audio tests.

*(Note: The clean-room slices previously listed as a flat "Planned Horizon" now
live in **M2** (Ubiquitous Renewable Grid Signals, in progress) and **M4**
(Deferred Horizon, post-M2/M3) in the
[Milestone Plan (M1-M4)](#milestone-plan-m1-m4) above and in
[Decisions](decisions.md).)*

## 8. Delivery and prioritization strategy

Work proceeds in small vertical slices ordered by user risk and evidence
value:

1. **Correctness and safety first.** Gate policy, telemetry freshness,
   reservations/voice leases, persistence and failure behavior are fixed
   before optimizing throughput or adding optional models.
2. **Operator-visible honesty.** Refusals, diagnostics, doctor/fleet views,
   release stamps and documentation must describe the installed system
   accurately, including simulated power and unmeasured paths.
3. **Parity before cutover.** Port a contract only with golden/failure tests,
   interop checks and rollback; never run two decision authorities for live
   traffic.
4. **Measure before promoting.** Evaluate model/runtime candidates on fixed
   tasks, then update docs/models and placement evidence; keep experiments
   opt-in until qualified.
5. **Keep the repository maintainable.** Archive superseded working papers,
   keep configs/gitignore/verification checks current, and leave operator
   files outside Git.
