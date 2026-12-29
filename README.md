[![Fluxibri — Local AI at the rhythm of your sun · fast, private, yours](docs/assets/brand/fluxibri-banner.svg)](https://mfahsold.github.io/fluxibri_core/)

[![Powergate: Rust + Python parity](https://img.shields.io/badge/Powergate-Rust%20%2B%20Python%20parity-d8487f?style=flat-square&labelColor=0c0f16)](rust-gate/)
[![Fail-Closed & Local](https://img.shields.io/badge/Policy-Fail--Closed%20%C2%B7%20Local--Only-d96c36?style=flat-square&labelColor=0c0f16)](docs/vision.md)
[![Formal Proofs](https://img.shields.io/badge/Verification-Lean%204%20Proofs-24a676?style=flat-square&labelColor=0c0f16)](verification/)
[![License: MIT](https://img.shields.io/badge/License-MIT-7b6cd8?style=flat-square&labelColor=0c0f16)](LICENSE)

# Fluxibri — Energy-Aware Local AI Infrastructure

**Energy-governed admission and bare-metal heterogeneous inference across everyday local hardware — fast, private, and yours.**
Fluxibri is **local AI infrastructure**, not another generic agent framework. One fail-closed loopback gateway (**Powergate** on `:8091`) gates every request against live rooftop/balcony solar, home batteries, and green grid surplus signals, then dispatches across native workers on affordable mixed silicon (Apple Silicon, ROCm GPU, Jetson CUDA, Snapdragon Hexagon NPU, Raspberry Pi) behind open contracts (`:8091/v1`, `/power`, `/channels`, `fluxibri-on-demand`). Plug in any external agent or coding harness with `model="fleet"`, or use the lean reference CLI, Voice, and macOS desktop clients — with zero cloud fallback.

[Website & Docs](https://mfahsold.github.io/fluxibri_core/) ·
[Vision](docs/vision.md) ·
[Architecture](docs/architecture.md) ·
[Milestones (M1–M4)](docs/prd.md#milestone-plan-m1-m4) ·
[Install](docs/install.md#workstation-macos-apple-silicon) ·
[Benchmarks](docs/benchmarks.md) ·
[Models](docs/models.md)

## Why Fluxibri Exists

There are countless generic agent-harness and multi-agent frameworks, yet almost all assume infinite flat-rate cloud power or a single expensive server pinned awake 24/7. Fluxibri builds the missing **energy-aware local infrastructure layer** underneath them:

1. **Energy-Aware Admission & Routing (`Powergate`):** Driven by real rooftop/balcony PV, home battery state, and verified green grid surplus signals — fail-closed, loopback-only, and zero cloud fallback.
2. **Bare-Metal Heterogeneous Bindings up to Open Contracts:** Native runtimes behind `fluxibri-on-demand` standby proxies keep mixed edge and desktop silicon asleep near zero draw until admitted, exposing OpenAI-compatible HTTP (`:8091/v1`), `/power`, `/channels`, session sockets, MCP, and ACP.

- **Renewable surplus (solar, balcony PV, or green/negative-tariff grid windows):** Verified surplus wakes heavier local workers for deep answers, multimodal tasks, voice sessions, and queued background work.
- **Clouds, evening, or standard tariffs:** Interactive turns route to quiet, low-wattage edge silicon while heavy jobs checkpoint progress and wait cleanly.
- **Low battery, tight grid, or stale meter:** Powergate refuses explicitly with bounded `Retry-After` guidance — never silently calling a cloud API.

## Three-Tier Focus Boundary

| Tier | Scope | Posture |
|---|---|---|
| **Tier 1 — Core Layer** *(Primary Investment)* | Powergate (`rust-gate/` + `powergate/`), `/energy` renewable signals, bare-metal standby proxies (`fluxibri-on-demand`), native heterogeneous worker bindings & host deploy profiles, core Lean 4 proofs (`Powergate`, `FleetDispatch`), fleet placement & `Wh/req` accounting | Active core investment — strict Rust↔Python parity, fail-closed guarantees, and measured hardware evidence. |
| **Tier 2 — Lean Reference Layer** *(Minimal & Stable)* | OpenAI / energy / session / MCP / ACP contracts, `fluxibri-sessiond`, minimal CLI / Voice / macOS Desktop clients, bounded household tools, and pure idempotent `harness/turn_budget.py` | Keep minimal, calm, and reliable without expanding into a monolithic agent framework. |
| **Tier 3 — Frozen Optional Integrations & Bring-Your-Own-Harness** | External agent/coding harnesses connect directly to `http://127.0.0.1:8091/v1` (`model="fleet"`). Optional studio/household extras (Media/PixelArt, 3D, EdgeEver, Local Maps, local `harness/swarm.py`) | Frozen optional integrations outside the core mission; Powergate's `fleet`/`swarm` routing alias stays Tier 1. |

## Hardened Core Capabilities

- **Zero-wake control plane & strict validation:** Passive `GET /v1/models` checks `WarmProbe` `/healthz` so cold `on_demand` workers never wake during discovery; `POST /v1/chat/completions` validates request JSON and `messages` before signal sampling, leasing, or waking hardware.
- **Declarative fleet & burst admission:** `GET /channels` exposes declarative `family`, `accelerator`, and `size_class` tags alongside live inflight/warm state, while `GET /power["burst"]` keeps burst surplus thresholds inside Powergate policy with Rust↔Python parity.
- **Pure, observable turn hygiene:** Stdlib-only, idempotent `harness/turn_budget.py` surfaces estimated KV usage, tool rounds, stale-tool pruning, and Powergate headers (`X-Power-Tier`, `X-Power-Tokens`, `X-Power-Surplus-W`) without duplicating energy policy.
- **Calm reference tooling:** Unified live Voice pipeline & cluster visibility (`Ear → Brain → Tool → Mouth`) across macOS, CLI, and TUI, plus the native **Models & Benchmarks…** settings window and `fluxibri models` CLI for gated local benchmarks and rollback-safe swaps.

## How the Pieces Fit

```mermaid
flowchart LR
    Signal["Energy Signal\nSolar · Battery · Green Grid"] --> Gate["Powergate (:8091)\nSingle Decision Authority"]
    Clients["External Harnesses (model=fleet)\n& Lean Reference Clients"] --> Gate
    Gate -->|"Admit & Route\nOpenAI HTTP · Leases"| Workers["Bare-Metal Local Workers\nfluxibri-on-demand · GPU · NPU · CPU"]
    Gate -.->|"Fail Closed\n503 / 429 + Retry-After"| Wait["Explicit Refusal\nor Surplus Queue"]
    Clients <-->|"Optional Session Socket"| Session["Lean Reference Layer\nsessiond · Voice · Tools · turn_budget"]
```

| Need | Best Tool |
|---|---|
| Energy-governed local AI routing across mixed everyday hardware | **Fluxibri** |
| Running an external coding or agent harness on local solar/green-grid silicon | **Bring your own harness → `http://127.0.0.1:8091/v1` (`model="fleet"`)** |
| Switching physical relays, heaters, or wallboxes | **Home Assistant** / inverter EMS *(Fluxibri governs compute only)* |
| Serving one always-on model on flat-rate grid power | **Local runtime directly** (MLX, `llama.cpp`, Ollama) |

## Milestone Plan (M1-M4)

| Milestone | Status | Focus |
|---|---|---|
| **M1 — Hardened Energy-Aware Core & Hygiene** | Active / Completing | Rust↔Python Powergate hardening (passive `/v1/models`, pre-proxy validation, channel metadata), P0/P1 security & resource-leak cleanup, drain-safe NPU rollouts, lean `.gitattributes` edge exports, pure `turn_budget` + prompt/schema diet, refreshed native UI. |
| **M2 — Ubiquitous Renewable Grid Signals (`/energy` v2)** | Next Primary | Optional `grid_renewable_pct`, `grid_co2_g_kwh`, `surplus_price_eur_kwh` via tiny bare-metal Rust exporter + stdlib Python reference (Fraunhofer Energy-Charts, SMARD, aWATTar, optional local `evcc`), fail-closed Powergate parity, and real-inverter `Wh/req` calibration. |
| **M3 — Bare-Metal Hardware Qualification & Fleet Efficiency** | Planned | Sustained 5-node `Wh/req`, thermal/cold-start/memory qualification, unified model hot-swap & quality gates, and selective bare-metal hardening where ROI is measured. |
| **M4 — Deferred Horizon** | Deferred (Post-M2/M3) | Verifiable + `sqlite-vec` associative memory, calibrated `logprobs` escalation (`routing-calibration.json`), and Surplus-Nap LoRA cartridges (`llama-server /lora-adapters` + atomic epoch snapshots). Tier-3 extras remain frozen. |

Details and acceptance gates: [Milestone Plan (M1-M4)](docs/prd.md#milestone-plan-m1-m4).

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
| **Reference & Evidence** | [Benchmarks & model selection](docs/benchmarks.md) · [Models & hardware](docs/models.md) · [Formal proofs (Lean 4)](docs/invariants.md) · [Status & milestones (PRD)](docs/prd.md) · [Decisions (ADR)](docs/decisions.md) · [Launch essay](docs/blog/solar-aware-local-ai.md) |

## Repository Layout

| Path | Tier & Role |
|---|---|
| `rust-gate/`, `powergate/` | **Tier 1:** Production Rust Powergate and dependency-free stdlib Python reference & rollback gate |
| `workers/`, `deploy/hosts/` | **Tier 1:** Bare-metal `fluxibri-on-demand` standby proxies, native worker bindings, and per-host deployment profiles |
| `verification/` | **Tier 1:** Formal Lean 4 proof suites (`Powergate`, `FleetDispatch`, `ArtifactPromotion`) |
| `fluxibri/`, `harness/`, `voice/`, `app/`, `clients/`, `bridges/` | **Tier 2 / Tier 3:** Session service, pure `turn_budget`, minimal CLI/Voice/macOS clients, MCP/ACP seams, and frozen optional extras |
| `docs/` | GitHub Pages documentation, measured hardware evidence, PRD milestones, and ADRs |

## Verification & License

```bash
make verify-local  # Gate, harness, session, ACP, Rust parity, strings, links, ports
make verify-lean   # Formal Lean 4 proof suites + parity checkers
make doctor        # Live health across Powergate, sessiond, and workers
```

Fluxibri's core runtime is **MIT-licensed**. Optional external services and third-party model weights keep their own licenses behind open local seams.
[LICENSE](LICENSE) · [Licenses](docs/licenses.md) · [CHANGELOG.md](CHANGELOG.md)
