---
description: Product requirements and acceptance criteria for Fluxibri's solar-aware local AI assistant, voice sessions, and host integrations.
---

# Product Requirements — Fluxibri

Status: 2026-12-10. This document describes product requirements and
acceptance, not a feature-complete implementation. The technical shape lives in
[architecture.md](architecture.md), and the reasoning in
[decisions.md](decisions.md). Implementation status is summarized in
[vision.md](vision.md); items below are requirements or acceptance targets
unless explicitly marked open.

## 1. Product promise

Fluxibri gives a household private text, image, and voice inference on its own
hardware. It prefers self-generated electricity and refuses work when the
measured situation cannot support it.

The household needs neither a cluster nor trust in a cloud provider. Everyday
operation is a sun icon and a command.

## 2. Terms

| Name | Meaning |
|---|---|
| **Fluxibri** | The complete system: gate, workers, services, installation, and interfaces |
| **Powergate** | The only authority that evaluates energy state and permission |
| **Fluxibri Voice** | The voice interface: audio client, ASR, dialogue and tools, TTS |
| **Günther** | The default German-speaking persona of Fluxibri Voice; configurable, not the runtime |
| **Haru-4B** | The original end-to-end speech model and its upstream implementations; a model, not the product |
| **Worker** | A replaceable model server for text, image, ASR, or TTS |
| **Harness** | The agentic caller, Pi by default, connected through open contracts |
| **Channel** | A policy-named model target with host, port, power draw, and aliases |
| **User profile** | Local voice persona/audio preferences; it cannot change Powergate policy, route around the gate, or name arbitrary workers |

## 3. Audience and value

### Primary: the household

- Ask questions without an account, subscription, or disclosure of data.
- Understand the installation's state at a glance.
- Queue a task for a sunny window.
- Speak with Günther without hearing technical syntax.

### Secondary: the operator

- Install and update services reproducibly.
- Compare models on their own hardware using measurements.
- Diagnose a fault in one pass.
- Add new workers without changing the user interface.

## 4. Requirements

### 4.1 Energy and trust

1. Every non-interactive task and every model answer is subject to the
   Powergate. The decision is not at the model's discretion.
2. Missing, stale, contradictory, or unreadable measurements produce **no
   permission**.
3. A refusal contains a machine-readable reason and, where useful,
   `Retry-After`. The caller queues; the gate builds no hidden queue.
4. There is no automatic switch to a cloud or API provider.
5. Thresholds and channel mappings live in policy configuration, not as
   scattered literals.
6. Voice sessions receive a limited, renewable reservation. Audio itself does
   not run through the gate.

### 4.2 Operation and integration

1. The Mac installation provides `fluxibri` in `PATH` and a native menu-bar
   app. A browser interface is not required. Menu-bar migration to the shared
   session API is still open; the current app uses its earlier HTTP path.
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
9. Host integration belongs below these contracts. Omarchy is an operating
   system and model host; Fluxibri does not replace its native tools or model
   management.

### 4.3 Text and vision

1. The gate endpoint follows the OpenAI shape for Chat Completions and Models.
2. Text and images are treated as different load classes.
3. An explicitly chosen channel name is preserved when it is known to policy.
   The gate decides permission, not a silent renaming.
4. Answers name the actual channel model and carry the energy decision in
   headers.

### 4.4 Fluxibri Voice

1. The runtime and product function are named Fluxibri Voice. The default
   persona is Günther; the persona is data/configuration and can change
   without renaming the service.
2. The spoken language is German for the Günther persona. Other personas must
   not change the technical service identity.
3. The chain is decoupled: ear (ASR), brain, and mouth (TTS) may run on
   different devices.
4. Concrete research requests are deterministically recognized and executed
   through a real tool. No research is claimed without a tool call.
5. Pure capability questions remain tool-free. "Can you search?" is not a
   search request.
6. Tool rounds speak no model announcement and no syntax. After a real web
   call, exactly one short fixed announcement is allowed.
7. That announcement is not part of the answer: it appears neither in history
   nor in the answer log or a later summary.
8. The final answer is streamed and spoken sentence by sentence. The tool
   decision round stays silent.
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

- No Kubernetes, custom cluster, or control-plane layer.
- No web UI and no public multi-tenant service.
- No custom authentication in the gate; loopback or a trusted private network.
- No automatic model download without explicit consent.
- No home automation without a real, separately authorized tool path.
- No replacement for electrical design or a safety assessment of the plant.
- No migration of existing household configuration without a separate,
  explicit assignment.

## 6. Acceptance criteria

| Area | Evidence | Status |
|---|---|---|
| Gate | `make verify-local`: policy, configuration, HTTP, and daily scenarios green | Automated gate/tool/bridge coverage exists; rerun on the final tree before release |
| Fluxibri Voice runtime | `make verify-voice`: active chain tests and imports green; no Haru import or fallback | Automated runtime coverage exists; rerun on the final tree before release |
| Voice routing | Tests for concrete search, capability question, silent tool round, forced-tool release, and one fixed announcement | Covered by automated voice tests; live speech acceptance still open |
| Terminal client / CLI | `fluxibri` opens the voice-first menu; `fluxibri voice/talk` starts managed voice; commands resolve from a foreign directory | Implemented; local path covered, but fresh-install and all-subcommand smoke checks remain open |
| Integration | OpenAI, energy, worker, harness, and ACP contracts are usable without the TUI | Design target; verify with contract tests and no-TUI smoke checks |
| Session service | Managed voice sessions acquire/renew/release Powergate leases, clean up on refusal/expiry/disconnect, and expose a private local API | Unit/session tests run in `make verify-local`; live Powergate/worker/audio acceptance open |
| Pi harness adapter | `ask`, managed voice, and background tasks can use Pi RPC behind adapters; Powergate refusals preserve status/`Retry-After`; legacy chat paths remain available | Mocked-gate and automated tests exist; real model inference and live refusal behavior open |
| Installation | Repetition leaves the household env unchanged; uninstall preserves user data | Partially covered by scripts/tests; fresh-Mac acceptance open |
| Documentation | English-only project documents; links and anchors checked; paths and commands match | Review and `make links` required before claiming complete |
| Operations | `make doctor` shows the real chain; production gate back to `on` | Runtime-dependent; verify on the target installation |

## 7. Open follow-up work

- Run fresh end-to-end acceptance for the Pi adapter: real Powergate-backed
  model inference, real `503`/`Retry-After` refusal handling, interactive and
  background job classes, and no fallback around refusals.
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

These items are open. Automated tests and mocked-gate smoke checks do not count
as live hardware or production acceptance. The source of truth for current
implementation state and evidence is the acceptance snapshot in
[operations.md](operations.md); this table is the product acceptance checklist,
not a second status ledger.
