# Architecture

Fluxibri is a small distributed inference plant with one decision authority.
The workstation controls and serves; it does not have to hold every weight.
Models are replaceable; the energy promise is not.

```text
                 ┌──────────────────────────────┐
  PV, house,     │ Exporter: one JSON snapshot  │
  battery ──────►│ pv, load, soc, charging, price│
                 └──────────────┬───────────────┘
                                │ HTTP, cached
                                ▼
  fluxibri / Pi / ACP ──► ┌─────────────────────┐
  Scheduler / Voice       │ Powergate           │
                          │ check → decide      │
                          │ route → measure     │
                          └───┬────────┬────┬───┘
                              │Text    │Image│Voice grant
                              ▼        ▼    ▼
                         ┌────────┐┌──────┐┌───────────────┐
  Mac (MLX) ────────────►│ Text   ││Vision││ Fluxibri Voice│
  Jetson (CUDA) ────────►│ Worker │└──────┘│ ASR→Brain→TTS │
  Pi 5 (CPU/NPU) ───────►└────────┘        └───────────────┘
  Omarchy (lease) ──────► optional          Audio bypasses the gate
```

## Responsibilities

| Component | Responsibility | Code |
|---|---|---|
| **Powergate** | Validate signals, evaluate policy, choose channels, forward or reject | `powergate/server.py` |
| **Policy** | Thresholds, classes, aliases, token and session limits | `powergate/policy.py` |
| **Configuration** | Validate env file and channel table before opening a port | `powergate/config.py` |
| **Front door** | `fluxibri`, `voice`, `ask`, `status`, `doctor`, `task` from any directory | `bin/fluxibri.py` |
| **TUI** | Interactive voice-first client; switches voice, text, status and tasks | Target interface; not yet implemented as a unified TUI |
| **Menu-bar app** | Native state and German shortcuts on the Mac | `app/` |
| **Harness** | Questions, journal, facts, recall, solar-driven tasks | `harness/` |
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
   silent model choice by the LLM.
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

1. The client asks the gate for a voice reservation. The gate grants the one
   household slot and returns destination and duration.
2. ASR and TTS run as separate processes; the brain is a normal gate channel.
   Audio is not looped through the gate.
3. The reservation is renewed at turn boundaries. Revocation or loss ends the
   session audibly.
4. Fully specified research requests are translated directly into real tool
   calls. This avoids a slow model decision.
5. Pure capability questions stay tool-free. Tool rounds are silent; only the
   fixed announcement after a real web call is spoken, and it stays out of
   history and the answer record.

Günther is the default persona used by this chain. It is not the name of the
chain's runtime. The runtime is `voice.fluxibri_voice`, started as
`python -m voice.fluxibri_voice` by `voice/talk.sh`.

Haru-4B and its upstream PyTorch, MLX and vLLM implementations are archived
under `archive/`. Haru is not a productive fallback: the chain has exactly one
mode and no `--native` switch. The active package has no `haru` or `haru_mlx`
import, and installation does not install the archived model packages. The
Swift client survives because it is only the audio surface, not the model.

## Integration and host adaptation

The TUI is one consumer of the system, not its integration layer. The stable
seams are:

- OpenAI-compatible chat and model endpoints for text and vision;
- the JSON energy contract for callers and schedulers;
- voice grants and audio workers as separate processes;
- the harness contract and ACP bridge for external agents and editors;
- host profiles for launchd, systemd, and Omarchy.

Omarchy is the operating system, agent launcher, and model-server environment.
Fluxibri adapts to its standard model verbs and endpoint descriptions rather
than replacing them. A lease or channel adapter is host integration below the
power and API contracts; it must not become a dependency of the TUI or of
other harnesses.

## Model placement

- **Mac:** control, menu bar, Fluxibri command, Apple text/vision, and local
  development. There is no production requirement to hold the voice brain
  here.
- **Jetson:** the measured voice brain and a CUDA text channel.
- **Pi 5:** ASR, TTS, CPU text, NPU vision, and the reference harness.
- **Omarchy:** an optional channel or a time-limited lease; when permission is
  missing, the machine is stopped.

Actual models, quantizations, and measurements are in [models.md](models.md).
A faster small answer is not evidence of generally higher intelligence.

## Why this shape

- **One gate instead of a cluster.** A household needs a comprehensible
  decision, not an orchestration product.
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
