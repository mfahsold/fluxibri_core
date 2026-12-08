# Fluxibri

**Local AI that runs only when the power is there for it.**

Fluxibri is a household's private inference plant: a power gate in front of
replaceable models on a Mac, Jetson, Raspberry Pi and the Omarchy VM. It
measures PV generation, household consumption and battery state, then answers
honestly with **now** or **not now**. No cloud fallback, no web interface, no
cluster.

**Fluxibri Voice** is the voice interface. **Günther** is its configurable
German persona, not the name of the runtime. **Haru-4B** remains the name of
the original end-to-end model and its upstream implementations; it is archived
for research and is not a productive fallback.

```text
PV + house + battery ──► energy JSON ──► Powergate ──► local model
                                             │
                                             └── 503 + Retry-After

Mac:     fluxibri TUI / Fluxibri Voice / menu bar
Pi:      Pi harness, ASR, TTS, batch
Jetson:  voice brain and text
Omarchy: optional leased capacity
```

## For the household

The plain-language [user guide](docs/guide.md) needs no technical background.
After installation there are three ways in:

- the **sun icon** in the menu bar: status, question, diagnosis;
- explicit commands for scripts and other programs:
  `fluxibri voice`, `fluxibri ask "…"`, `fluxibri status`,
  `fluxibri doctor`, `fluxibri hosts`, and `fluxibri task "…"`.

The interactive entry point is **`fluxibri`** in a terminal: a lightweight
voice-first menu for voice, text, status, and tasks. `fluxibri voice` remains
the direct session-based voice command, and `fluxibri talk` is its compatibility
alias. Voice sessions are owned by the local `fluxibri-sessiond` service;
Powergate remains the sole energy decision authority, and the native Swift
client stays in the foreground for microphone and speaker access. The menu-bar
app has not yet migrated to the shared session API.

The assistant's default persona is **Günther**. It answers in German, briefly
and without tool syntax. A concrete internet research request is executed
through a real tool; a question about its capabilities does not trigger a
search.

## Installation and operations

- [Installation](docs/install.md) — Mac, Jetson, Pi and a fresh machine
- [Operations and diagnostics](docs/operations.md) — `make doctor`, logs, services
- [Models and measurements](docs/models.md) — which pack runs on which host
- [Energy signals](docs/power-signals.md) — the meter's JSON contract
- [Harness contract](docs/harness-contract.md) — OpenAI-compatible integration
- [ACP bridge](docs/harness-acp-bridge.md) — integration with DeepAI Code
- [Omarchy host](deploy/hosts/omarchy/README.md) — the host and adapter seam

The gate itself depends only on the Python standard library and runs with
Python 3.9 or newer:

```bash
make setup-voice      # optional local ASR environment under voice/.venv
make voice-client     # build the native voice client
make verify           # gate, harness, session/config, ACP and voice tests; build native client
make verify-local     # host-independent checks, including session/config tests
```

## What lives in the repository

| Path | Responsibility |
|---|---|
| `powergate/` | Validate measurements, evaluate policy, route or reject requests |
| `harness/` | Questions, memory, and the solar-driven task scheduler |
| `voice/` | Fluxibri Voice runtime, native client, and voice tests |
| `archive/` | Retired Haru end-to-end model and its PyTorch, MLX and vLLM implementations; never started by `fluxibri voice` |
| `workers/` | Replaceable model and relay services for Apple Silicon and the ASM channel |
| `bridges/acp/` | OpenAI-compatible model for DeepAI Code through the gate |
| `deploy/hosts/` | Host profiles: workstation, Jetson, Pi 5, Omarchy |
| `deploy/harness/` | Reference harness Pi integration |
| `app/`, `bin/fluxibri.py` | Native menu-bar app and the `fluxibri` command |
| `fluxibri/` | Local session service, versioned control API, voice runtime adapter and terminal client |
| `scripts/` | Installer, doctor, exporter check, and host tools |
| `tasks/` | Local tasks and memory; never models or secrets |
| `docs/` | Product, architecture, operations, and decisions |

Models are artifacts outside Git. The voice runtime is part of this same
repository; local environments (`voice/.venv`, `voice/**/.build`) and private
voices stay outside Git.

## Product and architecture

- **[PRD](docs/prd.md)** — audience, requirements, acceptance criteria, and
  explicit non-goals.
- **[Architecture](docs/architecture.md)** — components, data flows, and
  responsibilities.
- **[Vision](docs/vision.md)** — where the plant is heading.
- **[Decisions](docs/decisions.md)** — why it took its current shape.

The central rule remains: **the gate decides, not the model.** A missing,
stale, or unreadable energy signal means no. Without solar power the answer is
no — never a silent switch to a cloud provider.

## Status

The documented reference topology uses a workstation for orchestration and
Apple services, optional Jetson/Pi workers, and an on-demand Omarchy host. This
is deployment context, not a claim that those machines are currently online or
accepted as a complete system. Dated model measurements in `docs/models.md`
identify the tested host, pack and runtime; they should not be read as live
availability. Small models remain small models: a latency gain is not evidence
of intelligence.

Earlier incarnations — a K3s fleet, Go control plane, and custom agent
frameworks — survive only in Git history. The reasons are recorded in
[docs/decisions.md](docs/decisions.md).
