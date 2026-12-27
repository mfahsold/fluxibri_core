[![Fluxibri — Local AI at the rhythm of your sun · fast, private, yours](docs/assets/brand/fluxibri-banner.svg)](https://mfahsold.github.io/fluxibri_core/)

[![Powergate: Rust + Python parity](https://img.shields.io/badge/Powergate-Rust%20%2B%20Python%20parity-d8487f?style=flat-square&labelColor=0c0f16)](rust-gate/)
[![Fail-Closed & Local](https://img.shields.io/badge/Policy-Fail--Closed%20%C2%B7%20Local--Only-d96c36?style=flat-square&labelColor=0c0f16)](docs/vision.md)
[![Formal Proofs](https://img.shields.io/badge/Verification-Lean%204%20Proofs-24a676?style=flat-square&labelColor=0c0f16)](verification/)
[![License: MIT](https://img.shields.io/badge/License-MIT-7b6cd8?style=flat-square&labelColor=0c0f16)](LICENSE)

# Fluxibri — Solar-Powered Local AI

**Local AI at the rhythm of your sun — fast, private, and completely yours.**
Fluxibri turns uneven solar power and the mixed computers you already own into one local AI layer. One fail-closed energy gateway sits in front of replaceable workers, speech stages, local tools, and open clients — scaling with live rooftop surplus and never silently falling back to the cloud.

[Website & Docs](https://mfahsold.github.io/fluxibri_core/) ·
[Vision](docs/vision.md) ·
[Architecture](docs/architecture.md) ·
[Install](docs/install.md#workstation-macos-apple-silicon) ·
[Benchmarks](docs/benchmarks.md) ·
[Models](docs/models.md)

## The Core Idea

Cloud AI hides both its electricity draw and your private files in remote data centers. Always-on self-hosted setups keep data local, yet pin heavy models in memory around the clock. **Fluxibri treats live energy and mixed local hardware as first-class inputs:**

- **Sunny hours:** Surplus generation wakes heavier local workers for deep answers, multimodal tasks, voice sessions, media renders, and queued research.
- **Clouds or evening:** Interactive turns route to quiet, low-wattage hardware while heavy background jobs checkpoint and wait cleanly.
- **Low battery or stale meter:** Fluxibri refuses explicitly with bounded `Retry-After` guidance — never silently calling an external API.

## Three Timeless Pillars

| Pillar | What It Guarantees |
|---|---|
| **1. Energy-Governed Admission** | One loopback gateway (**Powergate**) evaluates live PV, load, battery, and tariff signals before every call, separating interactive turns from surplus-only background work and failing closed on uncertainty. |
| **2. Open Seams, Replaceable Parts** | Clients, editors, voice stages, tools, notebooks, and model runtimes speak standard local contracts (OpenAI-compatible HTTP, JSON energy snapshots, session sockets, ACP, MCP). Swap any model or device without rewriting clients. |
| **3. Private, Durable & Verified** | Conversations, files, voice audio, and reviewed household memory stay on your own machines. Long work checkpoints across solar pauses, core safety invariants carry Lean 4 proofs, and published numbers name host and workload. |

## How the Pieces Fit

```mermaid
flowchart LR
    Signal["Energy Signal\nPV · Load · Battery"] --> Gate["Powergate\nSingle Decision Authority"]
    Clients["Open Clients\nMenu-Bar App · CLI · Voice · Editors"] --> Gate
    Gate -->|"Admit & Route\nOpenAI HTTP · Leases"| Workers["Replaceable Local Workers\nText · Vision · Speech · Media · 3D"]
    Gate -.->|"Fail Closed\n503 / 429 + Retry-After"| Wait["Explicit Refusal\nor Solar Queue"]
    Clients <-->|"Durable State"| Harness["Session & Harness Layer\nMemory · Tools · Checkpoints"]
```

| Need | Best Tool |
|---|---|
| Private local AI across mixed devices governed by solar & battery power | **Fluxibri** |
| Switching physical relays, heaters, or wallboxes | **Home Assistant** / inverter EMS *(Fluxibri governs compute only)* |
| Serving one always-on model on flat-rate grid power | **Local runtime directly** (MLX, `llama.cpp`, Ollama) |

## Try the Energy Policy in 60 Seconds

No GPU, no model downloads, and no physical inverter required — run the production gate against a built-in simulated solar day:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Stop cleanly with `make down`. Next: [Install on your workstation](docs/install.md#workstation-macos-apple-silicon) or [connect a real solar meter](docs/power-signals.md).

## Documentation Map

| Section | Start Here |
|---|---|
| **Overview** | [Vision & principles](docs/vision.md) · [Household guide](docs/guide.md) · [Everyday scenarios](docs/user-journey.md) |
| **Architecture & Contracts** | [Architecture & routing](docs/architecture.md) · [Energy signals & policy](docs/power-signals.md) · [Integration guide](docs/integration-guide.md) · [API & harness contract](docs/harness-contract.md) · [Editor (ACP) & MCP](docs/harness-acp-bridge.md) · [Media & 3D contracts](docs/pixelart-pipeline.md) |
| **Install & Operations** | [Install](docs/install.md) · [Operations & runbook](docs/operations.md) · [Fine-tuning & promotion](docs/unsloth-workflow.md) |
| **Reference & Evidence** | [Benchmarks & model selection](docs/benchmarks.md) · [Models & hardware](docs/models.md) · [Formal proofs (Lean 4)](docs/invariants.md) · [Status & roadmap](docs/prd.md) · [Decisions (ADR)](docs/decisions.md) · [Launch essay](docs/blog/solar-aware-local-ai.md) |

## Repository Layout

| Path | Role |
|---|---|
| `rust-gate/`, `powergate/` | Production Rust Powergate and dependency-free Python reference & rollback gate |
| `workers/` | Replaceable local workers and bare-metal on-demand standby proxies |
| `fluxibri/`, `harness/` | Session service, turn planning, tools, memory, checkpoints, and solar queue |
| `voice/`, `app/`, `clients/`, `bridges/` | Split speech pipeline, native macOS app, terminal menu, MCP server, and ACP bridge |
| `verification/`, `docs/` | Formal Lean 4 proof suites and GitHub Pages documentation |

## Verification & License

```bash
make verify-local  # Gate, harness, session, ACP, Rust parity, links, ports
make verify-lean   # Formal Lean 4 proof suites + parity checkers
make doctor        # Live health across Powergate, sessiond, and workers
```

Fluxibri's core runtime is **MIT-licensed**. Optional external services and third-party model weights keep their own licenses behind open local seams.
[LICENSE](LICENSE) · [Licenses](docs/licenses.md) · [CHANGELOG.md](CHANGELOG.md)
