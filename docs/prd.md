# Product Requirements — Fluxibri

Status: 2026-12-02. This document describes the product, not the
implementation. The technical shape lives in
[architecture.md](architecture.md), and the reasoning in
[decisions.md](decisions.md).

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
   app. A browser interface is not required.
2. `fluxibri` starts the TUI with voice selected by default. The TUI switches
   between voice, text, status, and tasks without owning a second runtime.
3. `fluxibri voice` is the direct, scriptable voice entry point. `talk` is a
   compatibility alias.
4. `fluxibri` resolves its checkout from any directory.
5. `fluxibri doctor` ends with a comprehensible statement: what runs, what is
   missing, and which command helps next.
6. Installation is repeatable. It asks for consent before model downloads and
   never overwrites an existing `~/.fluxibri/powergate.env`.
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
9. A voice session ends with an audible, honest goodbye when permission is
   revoked.
10. The active voice runtime has no Haru import or end-to-end fallback. Haru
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

| Area | Evidence |
|---|---|
| Gate | `make verify-local`: policy, configuration, HTTP, and daily scenarios green |
| Fluxibri Voice | `make verify-guenther`: active chain tests and imports green; no Haru import or fallback |
| Voice routing | Tests for concrete search, capability question, silent tool round, and one fixed announcement |
| TUI/CLI | Voice is the TUI default; mode switching is tested; direct voice command works from a foreign directory |
| Integration | OpenAI, energy, worker, harness, and ACP contracts are usable without the TUI |
| Operation | Menu-bar app builds reproducibly; `fluxibri` runs from a foreign directory |
| Installation | Repetition leaves the household env unchanged; uninstall preserves user data |
| Documentation | English-only project documents; links and anchors checked; paths and commands match |
| Operations | `make doctor` shows the real chain; production gate back to `on` |

## 7. Open follow-up work

- Implement the default-voice TUI and the in-TUI mode switch; until then this
  is a product requirement, not an existing capability.
- Complete installation on a genuinely fresh Mac, including menu bar, PATH,
  repetition, and `--uninstall-gate`.
- Evaluate Günther persona and Qwen model choice on fixed German tasks, not a
  single impression.
- Add home-automation actions only with an explicit tool, feedback, and their
  own policy.
- Assess signing/notarization and a global shortcut for the menu-bar app.
- Reassess stable SenseNova Loop operation once the required llama.cpp support
  is available.

The TUI implementation is not part of the documentation cleanup. The other
points also remain outside the current cleanup acceptance.
