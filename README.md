[![Fluxibri: Local AI at the rhythm of your sun, fast, private, yours](docs/assets/brand/fluxibri-banner.svg)](https://mfahsold.github.io/fluxibri_core/)

[![Powergate: Rust + Python parity](https://img.shields.io/badge/Powergate-Rust%20%2B%20Python%20parity-d8487f?style=flat-square&labelColor=0c0f16)](rust-gate/)
[![Fail-Closed & Local](https://img.shields.io/badge/Policy-Fail--Closed%20%C2%B7%20Local--Only-d96c36?style=flat-square&labelColor=0c0f16)](docs/vision.md)
[![Formal Proofs](https://img.shields.io/badge/Verification-Lean%204%20Proofs-24a676?style=flat-square&labelColor=0c0f16)](verification/)
[![License: MIT](https://img.shields.io/badge/License-MIT-7b6cd8?style=flat-square&labelColor=0c0f16)](LICENSE)

# Fluxibri: Energy-aware local AI infrastructure

**Energy-governed admission and bare-metal local inference across everyday hardware: fast, private, and yours.**

Fluxibri is local AI infrastructure, not another generic agent framework. One fail-closed loopback gateway (**Powergate** on `:8091`) checks rooftop or balcony solar, home battery state, and green grid surplus before admitting a request. Admitted calls run on native workers across everyday hardware (Apple Silicon, ROCm GPU, Jetson CUDA, Snapdragon Hexagon NPU, Raspberry Pi). Everything sits behind open contracts (`:8091/v1`, `/power`, `/channels`, `fluxibri-on-demand`). Connect any external agent or coding tool with `model="fleet"`, or use the built-in CLI, TUI, Voice, and macOS desktop clients. There is zero cloud fallback.

[Website & Docs](https://mfahsold.github.io/fluxibri_core/) ·
[Vision](docs/vision.md) ·
[Architecture](docs/architecture.md) ·
[Milestones (M1–M4)](docs/prd.md#milestone-plan-m1-m4) ·
[Install](docs/install.md#workstation-macos-apple-silicon) ·
[Benchmarks](docs/benchmarks.md) ·
[Models](docs/models.md)

## Why Fluxibri exists

Almost all agent frameworks assume flat-rate cloud power or one expensive server pinned awake 24/7. Fluxibri supplies the missing energy-aware local infrastructure underneath them:

1. Energy-aware admission and routing (`Powergate`): Live rooftop or balcony PV, home battery state, and verified green grid signals decide every call. The gate runs loopback-only, fails closed, and never falls back silently to a cloud API.
2. Bare-metal local workers behind open contracts: `fluxibri-on-demand` standby proxies keep mixed edge and desktop silicon asleep near zero draw until admitted. Every worker sits behind OpenAI-compatible HTTP (`:8091/v1`), `/power`, `/channels`, session sockets, MCP, and ACP.

How the system responds through the day:

- Renewable surplus (solar, balcony PV, or green negative-tariff grid windows) wakes heavier local workers for deep answers, multimodal tasks, voice sessions, and queued background work.
- Clouds, evening, or standard tariffs route interactive turns to quiet, low-wattage edge silicon while heavy jobs checkpoint progress and wait cleanly.
- Low battery, tight grid, or a stale meter causes Powergate to refuse with a machine-readable reason and bounded `Retry-After` guidance, never silently calling a cloud API.

## Three-tier focus boundary

| Tier | Scope | Posture |
|---|---|---|
| **Tier 1: Core layer** *(primary investment)* | Powergate (`rust-gate/` + `powergate/`), `/energy` v2 renewable signals and bare-metal grid exporters, `fluxibri-on-demand` standby proxies, native worker bindings and host deploy profiles, core Lean 4 proofs (`Powergate`, `FleetDispatch`), placement and `Wh/req` accounting | Active core investment: strict Rust↔Python parity, fail-closed guarantees, and measured hardware evidence. |
| **Tier 2: Lean reference layer** *(minimal and stable)* | OpenAI, energy, session, MCP, and ACP contracts, `fluxibri-sessiond`, minimal CLI, TUI, Voice, and macOS desktop clients, stdlib document readers and exports, pure idempotent `harness/turn_budget.py` | Kept minimal, calm, and reliable without expanding into a monolithic agent framework. |
| **Tier 3: Frozen optional extras & BYO client** | External agent or coding tools connect directly to `http://127.0.0.1:8091/v1` (`model="fleet"`). Optional extras: Photo Booth / PixelArt, 3D, EdgeEver, Local 3D Maps, local `harness/swarm.py` | Frozen optional integrations outside the core mission. Powergate's `fleet`/`swarm` routing alias stays Tier 1. |

## What works today (and what is still open)

Production-ready core (Tier 1):

- Passive `GET /v1/models` checks `WarmProbe` `/healthz` so cold `on_demand` workers never wake during discovery. `POST /v1/chat/completions` validates request JSON and `messages` (and rejects unsupported `/v1/*` routes with `404`) before sampling signals or waking hardware.
- `GET /channels` exposes declarative `family`, `accelerator`, and `size_class` tags alongside live inflight and warm state. `GET /power["burst"]` enforces burst thresholds inside Powergate policy with Rust↔Python parity.
- M2 `/energy` v2 green-grid signals (`grid_renewable_pct`, `grid_co2_g_kwh`, `surplus_price_eur_kwh`) and the CO₂ veto run in both gates. Pair them with the bare-metal Rust exporter (`bridges/energy-exporter-rust/`, `make energy-exporter`, `fluxibri-energy-exporter`, ~1.2 MiB stripped) or the stdlib Python reference (`scripts/grid_energy_exporter.py`). Both support Fraunhofer Energy-Charts, SMARD, aWATTar, and local `evcc`.

Usable reference clients and local documents (Tier 2):

- Pure, stdlib-only `harness/turn_budget.py` tracks estimated KV usage, tool rounds, stale-tool pruning, and Powergate headers (`X-Power-Tier`, `X-Power-Tokens`, `X-Power-Surplus-W`) without duplicating energy policy.
- Unified live Voice status (`Ear → Brain → Tool → Mouth`) runs across macOS, CLI, and TUI alongside `fluxibri models` and the native **Models & Benchmarks…** window.
- `Fluxibri.app` follows `DESIGN.md` (Minimalist Studio Glossy) with the `⌘K` Command Palette and live `System / Light / Dark` appearance switching synced into the EdgeEver window. It adds a file dropzone overlay, Ask **Stop** (`⌘.`), **Continue in Ask** and **Delete** in Conversations, **Cancel** and **Remove** in Tasks, and hanging-indent Markdown bubbles.
- Local `.docx`, `.xlsx`, and `.odt` reading works out of the box using Python stdlib (with zip-bomb and XXE limits). Spreadsheets neutralize formula injection, and PDF exports fall back cleanly to pure-stdlib PDF 1.4 when LibreOffice or Pandoc+Typst are absent. Clean-VM release checks and physical audio sign-off remain open.

Open, experimental, or frozen (not claimed as finished):

- Live real-meter `POWERGATE_MODE=on` runs and hardware-rail `Wh/req` measurements remain open. Current green suites run on boundary fixtures and simulated solar days.
- Running `make verify-lean` requires a local Lean 4 (`lean` / `lake`) installation.
- Opt-in neural turn detection (`smart_turn_v3`, `atd_nano`) stays off behind `"dsp"` until it passes the offline German benchmark gate (`scripts/bench_turn_detection.py`).
- Tier-3 studio and household extras (Photo Booth, 3D, EdgeEver, Local 3D Maps, `harness/swarm.py`) remain frozen optional integrations.

## How the pieces fit

```mermaid
flowchart LR
    Signal["Energy Signal\nSolar · Battery · Green Grid"] --> Gate["Powergate (:8091)\nSingle Decision Authority"]
    Clients["External Harnesses (model=fleet)\n& Lean Reference Clients"] --> Gate
    Gate -->|"Admit & Route\nOpenAI HTTP · Leases"| Workers["Bare-Metal Local Workers\nfluxibri-on-demand · GPU · NPU · CPU"]
    Gate -.->|"Fail Closed\n503 / 429 + Retry-After"| Wait["Explicit Refusal\nor Surplus Queue"]
    Clients <-->|"Optional Session Socket"| Session["Lean Reference Layer\nsessiond · Voice · Tools · turn_budget"]
```

| Need | Best tool |
|---|---|
| Energy-governed local AI routing across mixed everyday hardware | **Fluxibri** |
| Running an external coding or agent tool on local solar or green-grid silicon | **Bring your own client → `http://127.0.0.1:8091/v1` (`model="fleet"`)** |
| Switching physical relays, heaters, or wallboxes | **Home Assistant** / inverter EMS *(Fluxibri governs compute only)* |
| Serving one always-on model on flat-rate grid power | **Local runtime directly** (MLX, `llama.cpp`, Ollama) |

## Milestone plan (M1-M4)

| Milestone | Status | Focus |
|---|---|---|
| **M1: Hardened energy-aware core & hygiene** | Completed (2026-12-29) | Rust↔Python Powergate hardening (passive `/v1/models`, pre-proxy validation, channel metadata), P0/P1 security and leak cleanup, drain-safe NPU rollouts, lean `.gitattributes` edge exports, pure `turn_budget` + prompt/schema diet, `DESIGN.md`, and refreshed native macOS UI. |
| **M2: Ubiquitous renewable grid signals (`/energy` v2)** | Software complete (live hardware measurements open) | Shipped: `/energy` v2 (`grid_renewable_pct`, `grid_co2_g_kwh`, `surplus_price_eur_kwh`), fail-closed green-grid CO₂ veto with Python↔Rust parity and Lean 4 theorems, bare-metal Rust exporter (`bridges/energy-exporter-rust/`, `fluxibri-energy-exporter`) and stdlib Python reference (`scripts/grid_energy_exporter.py`) for Fraunhofer Energy-Charts, SMARD, aWATTar, and local `evcc`. Open: live real-meter `POWERGATE_MODE=on` and hardware `Wh/req` measurements. |
| **M3: Bare-metal hardware qualification & fleet efficiency** | Planned | Sustained 5-node `Wh/req`, thermal, cold-start, and memory-ceiling qualification, unified model hot-swap and quality gates (including German turn-detection qualification), and selective bare-metal hardening backed by measured ROI. |
| **M4: Deferred horizon** | Deferred (post-M2/M3) | Verifiable + `sqlite-vec` associative memory, calibrated `logprobs` escalation (`routing-calibration.json`), and Surplus-Nap LoRA cartridges (`llama-server /lora-adapters` + atomic epoch snapshots). Tier-3 extras remain frozen. |

Details and acceptance gates: [Milestone Plan (M1-M4)](docs/prd.md#milestone-plan-m1-m4).

## Try the energy policy in 60 seconds

Test the production gate against a built-in simulated solar day with no GPU, no model downloads, and no physical inverter:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Stop cleanly with `make down`. Next: [Install on your workstation](docs/install.md#workstation-macos-apple-silicon) or [connect a solar meter or tariff signal](docs/power-signals.md).

## Documentation map

| Section | Start here |
|---|---|
| **Overview** | [Vision & principles](docs/vision.md) · [Household guide](docs/guide.md) · [Everyday scenarios](docs/user-journey.md) |
| **Architecture & contracts** | [Architecture & routing](docs/architecture.md) · [Energy signals & policy](docs/power-signals.md) · [Integration guide](docs/integration-guide.md) · [API & harness contract](docs/harness-contract.md) · [Editor (ACP) & MCP](docs/harness-acp-bridge.md) · [Media & 3D contracts](docs/pixelart-pipeline.md) |
| **Install & operations** | [Install](docs/install.md) · [Operations & runbook](docs/operations.md) · [Fine-tuning & promotion](docs/unsloth-workflow.md) |
| **Reference & evidence** | [Benchmarks & model selection](docs/benchmarks.md) · [Models & hardware](docs/models.md) · [Formal proofs (Lean 4)](docs/invariants.md) · [Status & milestones (PRD)](docs/prd.md) · [Decisions (ADR)](docs/decisions.md) · [Launch essay](docs/blog/solar-aware-local-ai.md) |

## Repository layout

| Path | Tier and role |
|---|---|
| `rust-gate/`, `powergate/` | **Tier 1:** Production Rust Powergate and dependency-free stdlib Python reference and rollback gate |
| `bridges/energy-exporter-rust/`, `scripts/grid_energy_exporter.py` | **Tier 1:** Bare-metal Rust (`fluxibri-energy-exporter`) and stdlib Python `/energy` v2 renewable-grid exporters |
| `workers/`, `deploy/hosts/` | **Tier 1:** Bare-metal `fluxibri-on-demand` standby proxies, native worker bindings, and per-host deployment profiles |
| `verification/` | **Tier 1:** Formal Lean 4 proof suites (`Powergate`, `FleetDispatch`, `ArtifactPromotion`) |
| `fluxibri/`, `harness/`, `voice/`, `app/`, `clients/`, `bridges/` | **Tier 2 / Tier 3:** Session service, pure `turn_budget`, CLI/Voice/macOS clients, stdlib doc readers/exports, MCP/ACP seams, and frozen optional extras |
| `docs/`, `DESIGN.md` | GitHub Pages documentation, Minimalist Studio Glossy design standard, measured hardware evidence, PRD milestones, and ADRs |

## Verification and license

```bash
make verify-local  # Gate, harness, session, ACP, Rust parity, strings, links, ports
make verify-lean   # Formal Lean 4 proof suites + parity checkers
make doctor        # Live health across Powergate, sessiond, and workers
```

`make verify-lean` requires a local Lean 4 (`lean` / `lake`) installation. Fluxibri's core runtime is **MIT-licensed**. Optional external services and third-party model weights keep their own licenses behind open local seams.
[LICENSE](LICENSE) · [Licenses](docs/licenses.md) · [CHANGELOG.md](CHANGELOG.md)
