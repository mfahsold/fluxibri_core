# Fluxibri

**Local AI that runs only when the power is there for it.**

[![Docs](https://img.shields.io/badge/docs-mfahsold.github.io%2Ffluxibri__core-2ea44f)](https://mfahsold.github.io/fluxibri_core/)
[![Python 3.9+](https://img.shields.io/badge/python-3.9%2B-3776AB)](powergate/)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue)](LICENSE)
[![No cloud fallback](https://img.shields.io/badge/cloud-none-critical)](#the-central-rule)
[![Platforms](https://img.shields.io/badge/platforms-macOS%20%7C%20Linux%20ARM64-lightgrey)](#installation-and-operations)

Fluxibri is a persistent local agent on a household's own hardware - a Mac,
Jetson, Raspberry Pi, ThinkPad T14s, and optional Omarchy VM - behind one
power gate. It measures PV generation, household consumption and battery
state, then answers honestly with **now** or **not now**. No cloud fallback,
no web interface, no cluster.

**Fluxibri Voice** is the voice interface. **Günther** is its configurable
German persona, not the name of the runtime. **Haru-4B** remains the name of
the original end-to-end model and its upstream implementations; it is
archived for research and is not a productive fallback.

## The central rule

**The gate decides, not the model.** A missing, stale, or unreadable energy
signal means no. Without solar power the answer is no - never a silent switch
to a cloud provider. Every uncertain signal leads to "no", never to a silent
allow.

```text
   sun / PV ──► energy meter ──► Powergate ──► the model that fits the surplus
   house load ─►   (JSON)        (decision)     (Mac · Jetson · T14s · Pi)
   battery   ─►                                or: no answer, and why
```

The data-flow diagram, the host roles and the port table are in
[Architecture](docs/architecture.md).

## What you get

- **One energy authority.** Powergate validates measurements, evaluates the
  policy and routes or rejects every request; it depends only on the Python
  standard library.
- **Honest refusals.** Each "no" carries a reason and a retry hint - plain
  German in the household UIs, a stable JSON contract for programs.
- **A household, not a cluster.** Mac MLX, Jetson CUDA, T14s Hexagon NPU,
  Raspberry Pi sensorik - each node keeps one clear role.
- **Voice and text.** Fluxibri Voice (ASR → brain → TTS) runs as a gated
  session with minutes-sized grants; the native client stays in the
  foreground for microphone and speaker access.
- **No hidden fallback.** No hosted model, no web UI, no control plane. If
  the sun is gone, the answer is no.

## Quickstart

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
./install.sh                 # local install
make verify-local            # host-independent checks
make up                      # plant + gate for a local try
curl -s localhost:8091/power  # the gate's opinion
```

Requirements: Python 3.9+ for the gate; macOS or Linux for the household
services. Models are artifacts outside Git.

## For the household

The plain-language [user guide](docs/guide.md) needs no technical background.
After installation there are three ways in:

- the **sun icon** in the menu bar: status, question, diagnosis;
- **`fluxibri`** in a terminal: a lightweight voice-first menu for voice,
  text, status, and tasks;
- explicit commands for scripts and other programs:
  `fluxibri voice`, `fluxibri "…"`, `fluxibri status`,
  `fluxibri doctor`, `fluxibri hosts`, and `fluxibri task "…"`.

`fluxibri voice` remains the direct session-based voice command, and
`fluxibri talk` is its compatibility alias. Voice sessions are owned by the
local `fluxibri-sessiond` service; Powergate remains the sole energy decision
authority. The menu-bar app has not yet migrated to the shared session API.

The assistant's default persona is **Günther**. It answers in German,
briefly and without tool syntax. A concrete internet research request is
executed through a real tool; a question about its capabilities does not
trigger a search.

## Installation and operations

- [Documentation site](https://mfahsold.github.io/fluxibri_core/) - all docs, searchable
- [Installation](docs/install.md) - Mac, Jetson, T14s, Pi and a fresh machine
- [Operations and diagnostics](docs/operations.md) - `make doctor`, logs, services
- [Models and measurements](docs/models.md) - which pack runs on which host
- [Energy signals](docs/power-signals.md) - the meter's JSON contract
- [Harness contract](docs/harness-contract.md) - OpenAI-compatible integration
- [ACP bridge](docs/harness-acp-bridge.md) - integration with DeepAI Code
- [Omarchy host](deploy/hosts/omarchy/README.md) - the host and adapter seam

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
| `workers/` | Replaceable MLX model servers for Apple Silicon (`apple-vision/` unified multimodal MLX, legacy `apple-text/`) |
| `bridges/acp/` | OpenAI-compatible model for DeepAI Code through the gate |
| `deploy/hosts/` | Host profiles: workstation, Jetson, T14s, Pi 5, Omarchy |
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

- **[PRD](docs/prd.md)** - audience, requirements, acceptance criteria, and
  explicit non-goals.
- **[Architecture](docs/architecture.md)** - components, data flows, and
  responsibilities.
- **[Invariants](docs/invariants.md)** - what must always hold in each part,
  the evidence today, and where a formal check would start.
- **[User journey](docs/user-journey.md)** - every path a household member
  takes, played through, with the test that covers each step.
- **[Vision](docs/vision.md)** - where the plant is heading.
- **[Decisions](docs/decisions.md)** - why it took its current shape.

## Status

The documented reference topology uses a workstation for orchestration and
Apple MLX services, optional Jetson/T14s/Pi workers, and an on-demand Omarchy
host. This is deployment context, not a claim that those machines are
currently online or accepted as a complete system. Dated model measurements
in `docs/models.md` identify the tested host, pack and runtime; they should
not be read as live availability. Small models remain small models: a
latency gain is not evidence of intelligence.

Earlier incarnations - a K3s fleet, Go control plane, and custom agent
frameworks - survive only in Git history. The reasons are recorded in
[docs/decisions.md](docs/decisions.md).
