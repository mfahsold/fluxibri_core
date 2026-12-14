---
description: Requirements and acceptance criteria for Fluxibri's solar-powered inference layer, local worker swarm, and reference clients.
updated: 2026-12-14
---

# Product Requirements — Fluxibri

This document defines requirements and acceptance targets. [Vision](vision.md)
sets the direction. [Architecture](architecture.md) describes the runtime,
and [Operations](operations.md#acceptance-evidence) defines what counts as
evidence for a deployment.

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

## 2. Terms

| Name | Meaning |
|---|---|
| **Fluxibri** | The local inference layer and its reference deployment, including Powergate, worker contracts, the harness, session service, and clients |
| **Powergate** | The sole authority for energy admission and model dispatch |
| **Worker swarm** | Configured CPU, GPU, and NPU workers running native runtimes. Distribution is per request or stage |
| **Fluxibri Voice** | The voice interface: audio client, ASR, dialogue and tools, TTS |
| **Günther** | The default German-speaking persona of Fluxibri Voice; configurable, not the runtime |
| **Haru-4B** | The original end-to-end speech model and its upstream implementations; a model, not the product |
| **Worker** | A replaceable model server for text, image, ASR, or TTS |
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
   the microphone from the popover and read the current transcript and reply.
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
   Extraction uses an allowed path and local tools. Plain text and tables
   work directly. PDF text extraction and text recognition in images need
   their respective installed converters. Output identifies the extraction
   method and marks an excerpt when the page or text budget is exceeded.
   Reading printed words from an image and interpreting a picture are
   separate capabilities. [Document journey](user-journey.md#j-hand-over-a-document-from-disk)

### 4.4 Fluxibri Voice

1. The runtime and product function are named Fluxibri Voice. The default
   persona is Günther; the persona is data/configuration and can change
   without renaming the service.
2. The spoken language is German for the Günther persona. Other personas must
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
    Processing requires a running scheduler and a background grant.
11. A long dossier saves its plan and each completed section before starting
    the next. When a deadline, refusal or restart interrupts writing, status
    reports the confirmed progress. Resuming the same work in the same profile
    continues from that progress. The finished note meets the requested word
    range and is published once. Verify this by interrupting a 2,000–4,000 word
    dossier during writing, restarting, and checking the saved note and its
    receipts after resumption.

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

Fluxibri v0.0.1 is the named release as of December 11, 2026.
[Release](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.1)

The documentation site builds from the repository's main branch. The deploy
history identifies the source of the live site. The changelog's **Unreleased**
section records development changes. Check the deployed commit separately
when verifying a local installation. [Pages deploy history](https://github.com/mfahsold/fluxibri_core/actions/workflows/pages.yml)
· [Changelog](https://github.com/mfahsold/fluxibri_core/blob/main/CHANGELOG.md#unreleased)
· [Deployment audit](operations.md#upgrades)

| Area | Evidence | Status |
|---|---|---|
| Gate | `make verify-local`: policy, configuration, HTTP, and daily scenarios green | Automated gate/tool/bridge coverage exists; rerun on the release commit |
| Fluxibri Voice runtime | `make verify-voice`: active chain tests and imports green; no Haru import or fallback | Automated runtime coverage exists; rerun on the release commit |
| Voice routing | Tests for evidence-backed search, tool-free capability questions, bounded tool rounds, and progress tied to execution | Automated voice tests cover routing. The reference operator reports successful day-to-day Voice use. |
| Speech recognition | Retry submitted audio on the Pi recognizer if the local one produces no words. Keep any nonempty local transcript | Automated fallback tests passed. A synthetic German replay went from an empty local transcript to a Pi transcript with recognition errors. Check device permissions and playback on a clean install. |
| Terminal client / CLI | Open the menu and managed voice, resolve commands from outside the checkout, and read a confirmed note in the requesting conversation | In a local terminal run with simulated power, the original conversation displayed the note after resumption in a separate text turn. The release workflow checks command resolution from outside the checkout on clean macOS. Interactive audio and individual subcommands are checked separately |
| Integration | OpenAI, energy, worker, harness, and ACP contracts are usable without the TUI | Automated HTTP, harness, and ACP coverage. Verify no-TUI access on the target installation |
| Session service | Managed voice sessions acquire/renew/release Powergate leases, clean up on refusal/expiry/disconnect, and expose a private local API | Automated coverage, injected audio, and simulated lease admission and release. |
| Pi harness adapter | `ask`, managed voice, and background tasks can use Pi RPC behind adapters; local inference and refusals preserve the gate contract | Local Ask and voice inference exercised under simulated power. Live refusal handling and background execution on a real plant remain open |
| Tool evidence | Exercise varied phrasing, capability questions, declined writes, absent records, and interrupted work. Inspect saved content and source applicability | A local run with simulated power recovered from a connection interruption after fetching an official museum page. It saved the dated closure in one note and returned that same file on repetition. Wider coverage of dates and sources remains open |
| Reviewed memory | Show the exact source excerpt and any prior fact. Approve a replacement from the terminal and check recall, history, and export | Synthetic replacement and upstream OKF tool checks passed in the development checkout |
| Installation | Repetition leaves the household env unchanged. Uninstall preserves user data. | Staged install, repeat, launch, PATH, and uninstall passed on the reference Mac. The [macOS release workflow](https://github.com/mfahsold/fluxibri_core/actions/workflows/release-check.yml) checks a fresh install and an upgrade from 0.0.1 in separate Apple Silicon VMs. |
| Documentation | English-only project documents; links and anchors checked; paths and commands match | Review and `make links` required before claiming complete |
| Operations | `make doctor` shows the real chain; production gate back to `on` | Runtime-dependent; verify on the target installation |

### Fluxibri 0.0.2 candidate

1. Expose whether the background scheduler is available. Verify that a queued
   task stays pending during refusal and produces one result after admission.
2. Carry the original question through a clarification in the Mac app and
   expose confirmed notes through the result view. Exercise the copy actions
   and resume a dossier after interrupting the write.
3. Use a single release version in the app, CLI, and release notes.
   The macOS release workflow checks install, upgrade, repeat install, and
   uninstall in clean Apple Silicon VMs.
   Use the deployment audit to match installed workers to the release commit.

Run the household scenarios with simulated plant data and normal admission.
Record the exact candidate revision and the result of each required check
before tagging.

### Household acceptance on a configured installation

For 0.0.2 preparation, use simulated plant readings with
`POWERGATE_MODE=on` to qualify energy admission, refusals, voice leases,
and background job recovery. Record day-to-day Voice feedback separately
from the policy replay. Real exporter and energy measurements can follow
once the installation has a live data source.
[Simulated policy replay](operations.md#simulated-policy-replay)

The following checks have observable outcomes. Run them with a disposable
conversation, task and document. Record the software revision, the power
source used and any optional services present. The scenarios describe what
to verify on an installation. Automated and simulated results are listed
separately above.

| Try this | Record as evidence |
|---|---|
| Ask for a value in a small local text file, then try a long document | Compare the returned value against the file. For a limited read, record the excerpt or page limit and which converter was used. |
| Ask for a note based on one public page and interrupt after the page is read | Inspect the stored progress, resume the same request, open the confirmed note in the original conversation and check its contents. Repeating the request to continue that work should return the same note. |
| Queue a self-contained question while background work is refused | Record the task number. Check it stays pending. With the scheduler running and a subsequent grant, read the matching answer from the finished list. |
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

- Verify Pi with real plant readings when available, including
  `503`/`Retry-After` refusal handling, interactive and background job
  classes, and no fallback around refusals.
- Exercise interruption, lease renewal and refusal, expiry, disconnect, and
  cleanup against simulated readings. Check microphone permissions and audio
  playback during clean installation acceptance.
- Calibrate the model router from evidence before replacing the task prior:
  join `task.requirement` and the gate's served model with explicit
  `fluxibri feedback` labels, estimate per-bucket failure rates with their
  confidence bounds, and only then move a bucket to the small model.
- Complete installation and acceptance on a genuinely fresh Mac, including menu
  bar, PATH, session service, repetition, and `--uninstall-gate`.
- Review the active language-model portfolio against current open-weight
  candidates, including Qwen4, on fixed German tasks and per-host runtimes.
  Record host, checkpoint, quantization, engine/kernel, memory, latency,
  quality, and energy; do not promote a candidate from release notes alone.
- Check the T14s platform's firmware provenance and Qualcomm telemetry.
  [Open issue #3368](https://github.com/mfahsold/fluxibri_core/issues/3368)
- Evaluate Günther persona changes on fixed German tasks, not a single
  impression.
- Add home-automation actions only with an explicit tool, feedback, and their
  own policy.
- Evaluate how to refresh the operator manifest with current worker
  measurements and compare a proposed plan with the installed services.
  Keep applying a new service or channel configuration an explicit operator
  action.
- Assess signing/notarization and a global shortcut for the menu-bar app.
- Reassess stable SenseNova Loop operation once the required llama.cpp support
  is available.

Record further acceptance evidence in
[Operations](operations.md#acceptance-evidence). Separate automated checks,
simulated power, real plant readings, and physical audio tests.
