---
description: Requirements and acceptance criteria for Fluxibri's solar-powered inference layer, local worker swarm, and reference clients.
updated: 2026-12-11
---

# Product Requirements — Fluxibri

This document defines requirements and acceptance targets. [Vision](vision.md)
sets the direction. [Architecture](architecture.md) describes the runtime,
and [Operations](operations.md#acceptance-evidence) defines what counts as
evidence for a deployment.

## 1. Product promise

Fluxibri makes self-hosted text, vision, and voice inference available through
stable interfaces as the suitable model, worker, and energy budget change.
Powergate is the admission and routing authority for a swarm of heterogeneous
local workers. It prefers solar surplus and reports a reason when it cannot
admit work. The terminal, voice, and menu-bar clients exercise the system in
the reference household installation.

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

- **Operator.** Install services reproducibly, add workers through stable
  contracts, measure energy and inference outcomes, and diagnose refusals
  and broken dependencies.
- **Integrator.** Submit requests from an independent application, observe
  the served model and channel, and respond to refusals or defer work.
- **Household user.** Ask or speak without an account, see why work is paused,
  queue a task, and find the result in its conversation. Inference and
  stored conversations stay local. Web research can contact external
  search providers and websites.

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

### 4.2 Operation and integration

1. The Mac installation provides `fluxibri` in `PATH` and a native menu-bar
   app. The current menu-bar app uses its earlier path for energy and Ask;
   migration to the shared session API remains open.
2. `fluxibri` opens a lightweight voice-first terminal menu. It offers voice,
   text, status, and tasks without owning a second model runtime; voice goes
   through the local session service, while text and tasks use the existing
   harness/CLI paths.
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

### 4.6 Operations and measurement

1. Every production host has its own deployment profile.
2. `make doctor` checks the whole chain, not only a port.
3. Performance figures name host, model, quantization, and measurement setup.
4. A small speed improvement is not presented as a general intelligence gain.
5. Models, tokens, and private voices do not live in Git.
6. Function placement is computed as an exact assignment under RAM,
   accelerator, storage, and exclusivity constraints from an operator
   manifest with measured speed and draw where available. The plan prints its
   reasons; applying it (units, gate table) remains a human step.

## 5. Non-goals

- Cluster administration, automatic discovery, and sharding one inference
  across multiple devices are outside the worker contract.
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
| Voice routing | Tests for evidence-backed search, tool-free capability questions, bounded tool rounds, and progress tied to execution | Covered by automated voice tests; physical capture-to-playback acceptance remains open |
| Speech recognition | Retry submitted audio on the Pi recognizer if the local one produces no words. Keep any nonempty local transcript | Automated fallback tests passed. A synthetic German replay went from an empty local transcript to a Pi transcript with recognition errors. Physical microphone and speaker acceptance remain open |
| Terminal client / CLI | Open the menu and managed voice, resolve commands from outside the checkout, and read a confirmed note from its receipt | Local menu and note read exercised with real inference under simulated power; fresh-install and all-subcommand checks remain open |
| Integration | OpenAI, energy, worker, harness, and ACP contracts are usable without the TUI | Automated HTTP, harness, and ACP coverage. Verify no-TUI access on the target installation |
| Session service | Managed voice sessions acquire/renew/release Powergate leases, clean up on refusal/expiry/disconnect, and expose a private local API | Automated coverage and a session using injected audio under simulated power; physical microphone and speaker acceptance open |
| Pi harness adapter | `ask`, managed voice, and background tasks can use Pi RPC behind adapters; local inference and refusals preserve the gate contract | Local Ask and voice inference exercised under simulated power. Live refusal handling and background execution on a real plant remain open |
| Tool evidence | Exercise varied phrasing, capability questions, declined writes, absent records, and interrupted work. Inspect saved content and source applicability | Automated regressions cover preview-only results, direct fetch errors, and a source with the wrong year. Correct interpretation of dated sources in live answers remains open |
| Reviewed memory | Show the exact source excerpt and any prior fact. Approve a replacement from the terminal and check recall, history, and export | Synthetic replacement and upstream OKF tool checks passed in the development checkout |
| Installation | Repetition leaves the household env unchanged; uninstall preserves user data | Partially covered by scripts/tests; fresh-Mac acceptance open |
| Documentation | English-only project documents; links and anchors checked; paths and commands match | Review and `make links` required before claiming complete |
| Operations | `make doctor` shows the real chain; production gate back to `on` | Runtime-dependent; verify on the target installation |

### Reviewed memory evidence

Under simulated power, local Qwen on a Snapdragon ThinkPad proposed a
replacement from a synthetic note and showed the exact quote. Interactive
approval retained the previous fact in history. A piped preview changed zero
facts. Knowledge Compiler v1.4.2 linted populated and empty OKF 0.3 exports
in strict mode, and its query tool found the approved fact.
[Review and export memories](guide.md#review-memories)

## 7. Open follow-up work

- Verify Pi with real plant readings, including `503`/`Retry-After` refusal
  handling, interactive and background job classes, and no fallback around
  refusals.
- Run fresh managed-voice hardware acceptance: microphone, ASR, TTS, streaming,
  interruption, lease renewal/refusal, expiry, disconnect, and cleanup.
- Calibrate the model router from evidence before replacing the task prior:
  join `task.requirement` and the gate's served model with explicit
  `fluxibri feedback` labels, estimate per-bucket failure rates with their
  confidence bounds, and only then move a bucket to the small model.
- Migrate the menu-bar app to the shared session API; until then it remains on
  its older HTTP path.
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
- Feed the placement plan with live node and function data and design the
  application step (units, gate channel table) so Fluxibri can configure
  itself without a human editing every host by hand.
- Assess signing/notarization and a global shortcut for the menu-bar app.
- Reassess stable SenseNova Loop operation once the required llama.cpp support
  is available.

Record further acceptance evidence in
[Operations](operations.md#acceptance-evidence). Separate automated checks,
simulated power, real plant readings, and physical audio tests.
