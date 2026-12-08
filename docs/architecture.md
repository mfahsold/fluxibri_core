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
| **Session service** | Own voice session lifecycle, lease handle, runtime and cleanup; exposes local control API | `fluxibri/` |
| **Terminal menu** | Voice-first client with voice, text, status and tasks | `fluxibri/tui.py`; voice uses the session service, text uses `harness/ask.py`, tasks use the CLI scheduler path |
| **Menu-bar app** | Native status and question field on the Mac; migration to shared session API remains open | `app/` |
| **Harness** | Questions, journal, facts, recall, solar-driven tasks; Pi RPC is the default behind adapters for `ask`, managed voice, and background tasks, with legacy/direct paths retained | `harness/`, `voice/`, `fluxibri/` |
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
5. Pure capability questions stay tool-free. Tool rounds are silent; the
   brief announcement after an actual web call is spoken but stays out of
   history and the answer record.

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

## Integration and host adaptation

The TUI is one consumer of the system, not its integration layer. The stable
seams are:

- OpenAI-compatible chat and model endpoints for text and vision;
- a harness adapter boundary: Pi RPC is the default behind adapters for
  `ask`, managed voice, and background tasks; `CHAIN_HARNESS=chat` and
  `ask --runner chat` keep legacy direct-chat paths available;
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
is the only decision authority; every remote host is a channel behind its
single `http://127.0.0.1:8091/v1` gate.

| Port | Who | What |
|---|---|---|
| `8090` | workstation | MLX model server |
| `8091` | workstation | Powergate (the gate) |
| `8081` | workstation | vision (MLX) |
| `9123` | workstation | plant-sim (demo PV) |
| `8080` | Jetson | llama.cpp CUDA (bonsai-9b) |
| `8090` | Jetson | Powergate (legacy fallback, see below) |
| `8082` | Pi 5 | AX650 NPU vision (`ax-vision`) |
| `8083` | Pi 5 | CPU text (bonsai-4b) |
| `8084` | Pi 5 | inkling-iq2 (parked, batch class) |
| `8085` | Pi 5 | tiny-voca-de (TTS) |
| `8086` | Pi 5 | vosk ASR |
| `11435` | Omarchy VM | qwen3:4b (lease) |

`:8090` means **the model server on the workstation and the gate on the
Jetson** — the single port number means two things across hosts. That is a
deliberate legacy of when the Jetson was the only GPU-backed host and the
workstation held no gate of its own. The workstation is now the canonical
authority; the Jetson's `:8090` gate is a legacy fallback, not a second
source of routing truth. `fluxibri hosts` prints this table from the gate's
own channel table, so the table cannot drift from the configuration.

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
