[![Fluxibri — Local AI at the rhythm of your sun · fast, private, yours](docs/assets/brand/fluxibri-banner.svg)](https://mfahsold.github.io/fluxibri_core/)

[![Powergate: Rust + Python parity](https://img.shields.io/badge/Powergate-Rust%20%2B%20Python%20parity-d8487f?style=flat-square&labelColor=0c0f16)](rust-gate/)
[![Fail-Closed & Local](https://img.shields.io/badge/Policy-Fail--Closed%20%C2%B7%20Local--Only-d96c36?style=flat-square&labelColor=0c0f16)](docs/vision.md)
[![Formal Proofs](https://img.shields.io/badge/Verification-Lean%204%20Proofs-24a676?style=flat-square&labelColor=0c0f16)](verification/)
[![License: MIT](https://img.shields.io/badge/License-MIT-7b6cd8?style=flat-square&labelColor=0c0f16)](LICENSE)

# Fluxibri — Renewable-Powered Local AI

**Intelligence through composition, at the rhythm of renewable energy — fast, private, and yours.**
Fluxibri composes everyday, affordable hardware — quiet edge silicon for daily tasks, stronger devices waking only when needed — into one living local AI system governed by any verified renewable surplus: rooftop or balcony solar, home battery, or green grid surplus and negative spot tariffs. One fail-closed gateway sits in front of replaceable workers, speech stages, local tools, and open clients — working with or without your own roof, and never silently falling back to the cloud.

[Website & Docs](https://mfahsold.github.io/fluxibri_core/) ·
[Vision](docs/vision.md) ·
[Architecture](docs/architecture.md) ·
[Install](docs/install.md#workstation-macos-apple-silicon) ·
[Benchmarks](docs/benchmarks.md) ·
[Models](docs/models.md)

## The Core Idea

Cloud AI rents intelligence behind remote meters and takes your private files with it; monolithic self-hosted boxes demand expensive hardware pinned awake around the clock. **Fluxibri builds intelligence through composition — treating everyday mixed hardware and live renewable energy as first-class inputs:**

- **Renewable surplus (solar, balcony PV, or green/negative-tariff grid windows):** Verified surplus wakes heavier local workers for deep answers, multimodal tasks, voice sessions, media renders, and queued background work.
- **Clouds, evening, or standard tariffs:** Interactive turns route to quiet, low-wattage edge silicon while heavy jobs checkpoint progress and wait cleanly.
- **Low battery, tight grid, or stale meter:** Fluxibri refuses explicitly with bounded `Retry-After` guidance — never silently calling an external API.

## Three Timeless Pillars

| Pillar | What It Guarantees |
|---|---|
| **1. Energy-Governed Admission** | One loopback gateway (**Powergate**) evaluates live PV, load, battery, and tariff/grid signals before every call, separating interactive turns from surplus-only background work and failing closed on uncertainty. |
| **2. Composed Hardware, Open Seams** | Everyday devices cooperate behind standard local contracts (OpenAI-compatible HTTP, JSON energy snapshots, session sockets, ACP, MCP) — quiet edge nodes handle routine turns, stronger hardware wakes on demand, and any worker or model swaps without rewriting clients. |
| **3. Private, Durable & Verified** | Conversations, files, voice audio, and reviewed household memory stay on your own machines. Long work checkpoints across energy pauses, core safety invariants carry Lean 4 proofs, and published numbers name host and workload. |

## How the Pieces Fit

```mermaid
flowchart LR
    Signal["Energy Signal\nSolar · Battery · Green Grid"] --> Gate["Powergate\nSingle Decision Authority"]
    Clients["Open Clients\nMenu-Bar App · CLI · Voice · Editors"] --> Gate
    Gate -->|"Admit & Route\nOpenAI HTTP · Leases"| Workers["Replaceable Local Workers\nText · Vision · Speech · Media · 3D"]
    Gate -.->|"Fail Closed\n503 / 429 + Retry-After"| Wait["Explicit Refusal\nor Surplus Queue"]
    Clients <-->|"Durable State"| Harness["Session & Harness Layer\nMemory · Tools · Checkpoints"]
```

| Need | Best Tool |
|---|---|
| Private local AI composing everyday devices around solar, battery, or green grid surplus | **Fluxibri** |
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

Stop cleanly with `make down`. Next: [Install on your workstation](docs/install.md#workstation-macos-apple-silicon) or [connect a solar meter or tariff signal](docs/power-signals.md).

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
