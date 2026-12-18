# Fluxibri — solar-powered local AI

Fluxibri runs AI on your own computers and decides when there is enough spare
power to do the work. Ask a short question by voice or text, or queue something
that can wait for the next period of solar surplus. **Powergate** checks the
household energy budget and sends each admitted request to an available local
device.

[Website](https://mfahsold.github.io/fluxibri_core/) ·
[Try the solar demo](#try-the-energy-policy-without-models) ·
[Household guide](docs/guide.md) ·
[Install on Apple Silicon](docs/install.md#workstation-macos-apple-silicon) ·
[Status and roadmap](docs/prd.md)

[![Python 3.9+](https://img.shields.io/badge/python-3.9%2B-3776AB)](powergate/)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

## When to use Fluxibri

- **Run AI on household solar surplus.** Queue a meal plan in the evening.
  When there is enough surplus and a local model is free, Fluxibri runs the
  job and keeps the answer under its task number. Check why work is waiting
  in the meantime. [Energy policy](docs/power-signals.md)
- **Put different devices to work together.** A Mac or a Jetson can run a
  language model while a Raspberry Pi handles speech. The gateway checks
  energy, model capabilities and free slots before it routes the work.
  [How routing works](docs/architecture.md)
- **Continue work after an interruption.** A tracked report keeps its confirmed
  sources and finished sections. Later, continue from there or read a saved
  note while new model work waits. [Resume research and writing](docs/operations.md#resume-research-and-writing-in-text-or-voice)
- **Compare two receipts when the sun returns.** Attach them in Tasks or queue
  their file paths. Fluxibri keeps the first checked receipt during a pause
  and returns the total and earliest due date under the same task ID.
  [Compare receipts](docs/guide.md#compare-two-receipts)

For one model on an always-powered computer, a local model server is enough.
For appliance control, use a home automation platform. Work with firm
deadlines needs a service designed for continuous availability.
[Where Fluxibri fits](docs/vision.md#where-fluxibri-fits)

## Quickstart

| I want to… | Start here |
|---|---|
| See how the power decisions work | [Run a simulated solar day without model downloads](#try-the-energy-policy-without-models) |
| Use an installation at home | [Ask, talk and find saved answers](docs/guide.md) |
| Set it up on an Apple Silicon Mac | [Mac requirements and installation](docs/install.md#workstation-macos-apple-silicon) |
| Update a Mac and its workers | [Update one device at a time and verify it](docs/operations.md#upgrades) |
| Connect a client to the local LLM gateway | [OpenAI-compatible API and energy decisions](docs/harness-contract.md) or [connect an ACP editor](docs/harness-acp-bridge.md) |

On a configured Mac, open **☀ Fluxibri** in the menu bar or type
`fluxibri` in Terminal. Use **Ask** to type, **Conversations** to find
earlier answers and **Tasks** to check background work. In the terminal
menu, Enter starts Voice, `2` opens text, `3` shows the energy status and
`4` opens tasks. In the development version, **Ask saved memories** answers
from local memories. On a new Mac, the development checkout can check
requirements with `bash install.sh --check`. The controls are in English
and the default assistant speaks German.
[Everyday examples](docs/user-journey.md)

### Try the energy policy without models

On a computer without running Fluxibri services, use Git, Make, curl and
Python 3.9 or later to try the power decision with a simulated meter.

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Look at `decision.allowed` and `decision.reason`. Run the curl command again
as the simulation moves from daylight to night. When finished, run `make down`.
[What to look for in the solar demo](docs/index.md#try-the-energy-policy-without-models)

## Connect an application

The [OpenAI-compatible API](docs/harness-contract.md) serves text and vision.
`GET /power` reports the energy decision. Editors can use the
[Agent Client Protocol bridge](docs/harness-acp-bridge.md). The
[optional read-only MCP client](docs/harness-contract.md) exposes power,
queue and explicitly shared 3D files.

## Local workers and the Mac profile

Powergate routes text and vision to a unified MLX worker (`:8090`), images to
an optional MFLUX worker (`:8094`), and a GGUF worker (`:8095`, llama.cpp)
serves a swarm pack for multi-agent work. The GGUF worker is opt-in and can be
stopped when idle: it keeps the pack resident (several GB) while running.
Image and GGUF workers load their weights lazily or on start, so idle cost is
RAM, not CPU. The channel table, draw per worker and measurements are in
[models](docs/models.md) and [resource hotspots](docs/resource-hotspots.md).

## Installation and operations

Start with the workstation. Add devices for the roles you need. The reference
profiles cover Apple Silicon, NVIDIA Jetson, a Snapdragon ThinkPad and
Raspberry Pi 5. Each profile lists its services, model packs and supervision.
[Installation by device](docs/install.md) · [Model catalog](docs/models.md#catalog)

To explore how Fluxibri assigns work, run the example on any checkout. It
prints why each candidate fits or is ruled out, without changing any devices.

```bash
python3 scripts/placement_report.py deploy/placement.example.json --explain
```

Hardware comparisons use a particular task and model pack. For example, on a
Jetson Orin Nano Super running Gemma 4 E2B QAT UD-Q4_K_XL, two short lookups
finished in a median of 0.30 seconds together and 0.45 seconds when run one
after the other. Individual requests took longer under concurrency. The
experiment used real inference and a simulated solar decision. [Placement method](docs/architecture.md#model-placement) · [Task timings and measured module energy](docs/models.md#bounded-task-latency-and-jetson-energy-2026-12-11)

For a running system, `fluxibri doctor` checks the configured services. For a
development checkout, verify the code and compare the rollout with the
running devices. `fluxibri fleet` shows worker availability and distinguishes a
loading model from a ready one when the worker reports that state.
[Operations and troubleshooting](docs/operations.md)

```bash
make verify-local  # Gate, harness, session, ACP, and repository checks
make verify        # Also verify voice and build its native audio client
make doctor        # Check the configured runtime
make release-audit # Compare the Linux worker checkout revisions with this one
```

## What lives in the repository

| Path | Responsibility |
|---|---|
| `powergate/` | Energy measurements, policy and model routing (Python standard library) |
| `harness/` | Interactive questions, memory and the solar-driven task scheduler |
| `voice/`, `app/`, `bin/fluxibri.py` | Voice runtime, native audio client, macOS menu bar and CLI |
| `fluxibri/` | Session service, turn planning and terminal menu |
| `workers/`, `deploy/` | Model servers (MLX, GGUF/llama.cpp, MFLUX, NPU, TTS, 3D), host profiles and harness wiring |
| `bridges/` | ACP integration and local browser handoff |
| `docs/` | Household guide, product, installation, architecture and operations |
| `archive/` | Retired upstream Haru voice implementation and license notices |

## Product and architecture

[Product requirements](docs/prd.md) · [User journeys](docs/user-journey.md) ·
[System invariants](docs/invariants.md) · [Project vision](docs/vision.md) ·
[Architecture decisions](docs/decisions.md)

## Status

[Fluxibri 0.0.3](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.3)
includes the Rust menu bar, shared receipt tasks, optional adaptive speech,
Photo Booth and optional 3D export. The roadmap distinguishes development
checks and installed-system checks. Real solar operation, clean Mac
installation and physical audio and camera acceptance remain open.
[Status and roadmap](docs/prd.md) · [Changelog](CHANGELOG.md) ·
[Acceptance evidence](docs/operations.md#acceptance-evidence)

## License

Fluxibri's own gate, harness and active voice runtime use the MIT license.
Archived Haru code, other upstream components and model packs have their own
terms. [MIT license](LICENSE) · [Licenses and attribution](docs/licenses.md)
