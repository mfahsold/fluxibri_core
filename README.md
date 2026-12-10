# Fluxibri — solar-aware local AI and voice assistant

Fluxibri is an open-source, self-hosted household assistant that runs language
models on local hardware. **Powergate**, its energy-aware inference gateway,
uses solar generation, household demand, battery state, and a configurable policy to
route voice and text requests. When the available energy falls below a task's
requirements, Fluxibri explains the refusal and gives a retry hint.

[Documentation site](https://mfahsold.github.io/fluxibri_core/) ·
[Household guide](docs/guide.md) · [Installation](docs/install.md) ·
[Architecture](docs/architecture.md)

[![Python 3.9+](https://img.shields.io/badge/python-3.9%2B-3776AB)](powergate/)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

## The central rule

**Powergate makes every energy decision.** It reads the meter's JSON feed,
subtracts the household load, battery charging, and power reserve, then applies
the energy policy. The policy can allow small interactive requests on battery
power. Background work waits for the configured solar surplus. Missing or
stale energy data causes a refusal, and model inference stays local.

```text
PV + household demand + battery → Powergate → local model or retry hint
```

[Energy signals and policy](docs/power-signals.md)

## What you get

- **Local model routing.** Powergate selects from the configured model servers.
  The reference topology uses Apple Silicon with MLX, Jetson CUDA, a Snapdragon
  ThinkPad, and Raspberry Pi workers. [Models and measurements](docs/models.md)
- **Voice and text.** Use the terminal menu, a direct text command, or the macOS
  menu-bar app. Managed Fluxibri Voice connects speech recognition, a language
  model, and speech synthesis. Günther is the default German persona.
  [Household guide](docs/guide.md)
- **Resumable research and writing.** Ask for a report or guide, or request a
  current dossier that uses web research. Fluxibri stores confirmed steps and
  the resulting Markdown filename. You can continue the same task by topic in
  a later voice or text turn within the same profile. [Work and tool contract](docs/harness-contract.md)
- **Solar-aware background tasks.** Queue work for a later energy window.
  Powergate checks the request when it runs. [Operations and diagnostics](docs/operations.md)
- **Open interfaces.** Check the energy verdict with `GET /power`, send
  model requests through `/v1/chat/completions`, or integrate an editor through
  ACP. [OpenAI-compatible harness contract](docs/harness-contract.md) ·
  [Agent Client Protocol bridge](docs/harness-acp-bridge.md)

## Quickstart

Try the energy gateway with the included solar simulator. This checkout-only
example exercises the policy verdict using simulated readings.

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
make down
```

The workstation setup for local inference on an Apple Silicon Mac covers
Python 3.9 or newer, the Xcode command line tools, the configurable model server,
and the interactive installer. Model weights are installed separately from Git.
[Workstation installation](docs/install.md#workstation-macos-apple-silicon)

## For the household

After installation, run `fluxibri` to open the voice-first terminal menu or
select the sun icon in the macOS menu bar to type a question. The terminal also
accepts direct commands.

```bash
fluxibri voice
fluxibri "Schreibe einen Bericht zur Dachbegrünung."
fluxibri "Setze den Bericht zur Dachbegrünung fort."
fluxibri task "Fasse meine Notizen zusammen."
fluxibri status
```

You can also speak the continuation request. When sources have been gathered,
Fluxibri can reuse them for writing. When the note is already saved, Fluxibri
reports the existing file. Ambiguous topics prompt a clarification. Powergate
checks remaining model calls as the work progresses. The default Markdown
note directory is `~/.fluxibri/notes/`. `fluxibri talk` is the compatibility
alias for `fluxibri voice`.

## Installation and operations

- Set up the workstation and optional Jetson, ThinkPad, Raspberry Pi, or
  Omarchy hosts. [Installation](docs/install.md)
- Check the runtime with `fluxibri doctor`, inspect logs, and verify a rollout.
  [Operations and diagnostics](docs/operations.md)
- Understand the session owner, the gate, the harness, and the worker contracts.
  [Architecture](docs/architecture.md)
- Look up tested hardware, model packs, and runtime settings.
  [Models and measurements](docs/models.md)

```bash
make verify-local  # Gate, harness, session, ACP, and documentation checks
make verify        # Also test voice and build the native macOS client
make doctor        # Check the configured runtime
```

## What lives in the repository

| Path | Responsibility |
|---|---|
| `powergate/` | Energy measurements, policy, and model routing (Python standard library) |
| `harness/` | Interactive questions, memory, and the solar-driven task scheduler |
| `voice/`, `app/`, `bin/fluxibri.py` | Voice runtime, native audio client, macOS menu-bar app, and CLI |
| `fluxibri/` | Session service, turn planning, and terminal menu |
| `workers/`, `deploy/` | Model servers, host profiles, and harness wiring |
| `bridges/acp/` | Agent Client Protocol integration |
| `docs/` | Product, installation, architecture, and operations |
| `archive/` | Retired upstream Haru voice implementation and license notices |

## Product and architecture

[Product requirements](docs/prd.md) · [User journeys](docs/user-journey.md) ·
[System invariants](docs/invariants.md) · [Project vision](docs/vision.md) ·
[Architecture decisions](docs/decisions.md)

## Status

The workstation is the reference orchestrator. Additional hosts are optional
workers, and the Omarchy virtual machine can run on demand. Published
measurements identify the tested hardware, model pack, and runtime.
[Models and measurements](docs/models.md) · [Acceptance evidence](docs/operations.md#acceptance-evidence)

## License

Fluxibri's own gate, harness, and active voice runtime use the MIT license.
Archived Haru code, other upstream components, and model packs have their own
terms. [MIT license](LICENSE) · [Licenses and attribution](docs/licenses.md)
