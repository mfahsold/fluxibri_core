[![Fluxibri: Local AI at the rhythm of your sun, fast, private, yours](docs/assets/brand/fluxibri-banner.svg)](https://mfahsold.github.io/fluxibri_core/)

[![Powergate: Rust · Single Authority](https://img.shields.io/badge/Powergate-Rust%20%C2%B7%20Single%20Authority-d8487f?style=flat-square&labelColor=0c0f16)](rust-gate/)
[![Energy: /energy v2 Rust Exporter](https://img.shields.io/badge/Energy-%2Fenergy%20v2%20Rust%20Exporter-d96c36?style=flat-square&labelColor=0c0f16)](bridges/energy-exporter-rust/)
[![Formal Proofs](https://img.shields.io/badge/Verification-Lean%204%20Proofs-24a676?style=flat-square&labelColor=0c0f16)](verification/)
[![License: MIT](https://img.shields.io/badge/License-MIT-7b6cd8?style=flat-square&labelColor=0c0f16)](LICENSE)

# Fluxibri: Energy-aware local AI infrastructure

**Energy-governed admission and bare-metal local inference across everyday hardware: fast, private, and yours.**

Fluxibri is local AI infrastructure, not another generic agent framework. One fail-closed Rust gateway (**Powergate** on loopback `:8091`) checks rooftop or balcony solar, home battery state, and green grid surplus before admitting a request. Admitted calls run on native workers across everyday hardware (Apple Silicon, ROCm GPU, Jetson CUDA, Snapdragon Hexagon NPU, Raspberry Pi). Point any external coding tool at `http://127.0.0.1:8091/v1` with `model="fleet"`, or use the built-in CLI, Voice, and native macOS app. There is zero cloud fallback.

[Website & Docs](https://mfahsold.github.io/fluxibri_core/) ·
[Vision](docs/vision.md) ·
[Architecture](docs/architecture.md) ·
[Milestones (M1–M4)](docs/prd.md#milestone-plan-m1-m4) ·
[Install](docs/install.md#workstation-macos-apple-silicon) ·
[Benchmarks](docs/benchmarks.md) ·
[Models](docs/models.md)

## Native macOS app (Light & Dark)

<table>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screens/ask-empty-dark.png">
        <img src="docs/assets/screens/ask-empty-light.png" alt="Fluxibri Ask empty state with four starter cards and unified titlebar" width="420">
      </picture>
      <br><sub><strong>Studio Glossy Ask:</strong> Unified titlebar, clickable solar pill, 1-click Models button, starter cards, and inline Voice composer.</sub>
    </td>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screens/openui-dark.png">
        <img src="docs/assets/screens/openui-light.png" alt="Fluxibri native AppKit OpenUI-Lang KPI cards, bar chart, and table" width="280">
      </picture>
      <br><sub><strong>Native OpenUI-Lang widgets (zero JS/WebView):</strong> AppKit KPI cards, gradient bars, TSV-copy tables, callouts, and badges.</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screens/ask-live-dark.png">
        <img src="docs/assets/screens/ask-live-light.png" alt="Fluxibri Ask live telemetry and solar bar" width="420">
      </picture>
      <br><sub><strong>Live Ask &amp; turn budget:</strong> Solar bar, active route, KV meter, and Stop.</sub>
    </td>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screens/models-benchmarks-dark.png">
        <img src="docs/assets/screens/models-benchmarks-light.png" alt="Fluxibri Models and Benchmarks comparison view" width="420">
      </picture>
      <br><sub><strong>Models &amp; Benchmarks:</strong> Side-by-side Pareto table, Wh/req, and passive fleet status.</sub>
    </td>
  </tr>
</table>

## How the pieces fit

<img src="docs/assets/diagrams/architecture-topology.svg" alt="Fluxibri System Topology — single Rust Powergate on :8091, Rust /energy v2 exporter, on-demand local workers, and open contracts" width="100%">

- **Renewable surplus** (solar, balcony PV, or green negative-tariff grid windows) wakes heavier native workers behind `fluxibri-on-demand` for deep answers, multimodal tasks, voice sessions, and queued background work.
- **Clouds or standard tariffs** shift interactive turns to quiet edge silicon while heavy background jobs checkpoint progress and wait.
- **Low battery, tight grid, or a stale meter** produces a machine-readable refusal and `Retry-After` guidance, never a silent cloud fallback.

## Try the energy policy in 60 seconds

Test the production Rust gate against a built-in simulated solar day with no GPU, no model downloads, and no physical inverter:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Build the standalone bare-metal Rust `/energy` v2 grid exporter (Energy-Charts, SMARD, aWATTar, local `evcc`) with:

```bash
make energy-exporter
build/cargo.noindex/release/fluxibri-energy-exporter --energy-charts-country de --awattar-region de
```

Stop the local demo cleanly with `make down`. Next: [Install on your workstation](docs/install.md#workstation-macos-apple-silicon) or [connect a solar meter or tariff signal](docs/power-signals.md).

## What works today (and what is open)

- Tier 1 core (production-ready): Single Rust Powergate (`rust-gate/` on `:8091`) with passive `/v1/models` (zero cold wakes) and pre-proxy `400`/`404` checks. It adds declarative channel tags, `/power["burst"]`, `X-Fluxibri-Trace` token logs, `/energy` v2 CO₂ veto, bare-metal Rust `fluxibri-energy-exporter` (~1.2 MiB stripped), and `fluxibri-on-demand` proxies.
- Tier 2 lean reference stack: `fluxibri-sessiond` owns conversations, SQLite WAL + FTS5/RRF memory, and the sealed **Shared Context Capsule** across GUI, TUI/CLI, Voice, and ACP. The stack also includes pure `harness/turn_budget.py`, live Voice status, and stdlib `.docx`/`.xlsx`/`.odt` reading with PDF 1.4 export fallback. Native macOS `Fluxibri.app` adds a unified titlebar, Power and Models shortcuts, Ask starter cards, searchable Conversations, Tasks filters, and a **Memory Inspector** (`⌘K`) with provenance, pinning, soft-forget, and undo. It also ships live appearance switching, file dropzone, Ask Stop, and native AppKit OpenUI-Lang v1 widgets with zero JS or WebView (KPI cards, bar charts, TSV-copy tables, callouts, badges). The Terminal TUI and CLI draw the same widgets as Unicode boxes, while Voice strips widget blocks before speech. Clean-VM checks and physical audio sign-off remain open.
- Verification &amp; benchmarking tooling: `scripts/eval_memory.py --gate` runs 40 offline bilingual memory checks (`0 W`, `<2 s`, 40/40 pass) alongside a live `--bench-prefix-cache` A/B harness. `scripts/bench_campaign.py` runs 28 deterministic fleet tasks (`Logic / Math / Coding / Business`, zero LLM-as-judge) and prints `--community-cmd` commands for `lm_eval`, `evalplus`, and `bfcl` against `:8091/v1`.
- Open, experimental, or frozen: Live real-meter `POWERGATE_MODE=on` runs, hardware-rail `Wh/req` numbers, live `--bench-prefix-cache` deltas, and live 28-task hardware campaigns remain **OPEN** until measured on target nodes. Running `make verify-lean` requires a local Lean 4 (`lean`/`lake`) install (**OPEN** in CI). Opt-in neural turn detection (`smart_turn_v3`, `atd_nano`) stays behind `"dsp"` until German qualification, and Tier-3 extras (Photo Booth, 3D, EdgeEver, Local 3D Maps, `harness/swarm.py`) remain frozen.

## Milestone plan (M1-M4)

| Milestone | Status | Focus |
|---|---|---|
| **M1: Hardened energy-aware core & hygiene** | Completed (2026-12-30) | Single-authority Rust Powergate hardening, security and leak cleanup, drain-safe NPU rollouts, lean `.gitattributes` edge exports, pure `turn_budget`, `DESIGN.md`, and refreshed macOS UI. |
| **M2: Ubiquitous renewable grid signals (`/energy` v2)** | Software complete (**OPEN:** hardware & Lean CI) | Shipped `/energy` v2 (`grid_renewable_pct`, `grid_co2_g_kwh`, `surplus_price_eur_kwh`), fail-closed CO₂ veto with Lean 4 proofs, and bare-metal Rust `fluxibri-energy-exporter` (Energy-Charts, SMARD, aWATTar, local `evcc`). **OPEN:** live real-meter `POWERGATE_MODE=on`, hardware `Wh/req`, and `lake` / `make verify-lean` CI. |
| **M3: Persistent user memory, Shared Context Capsule & fleet efficiency** | Software core & eval gate landed (**OPEN:** hardware qualification) | Landed SQLite WAL + Hybrid FTS5/RRF memory engine, sealed Carrier/Residual Context Capsule + Memory Inspector (`⌘K`) across GUI/TUI/Voice/ACP, 40-case bilingual eval gate (`scripts/eval_memory.py --gate`), opt-in `--kv-invariant-targets` LoRA flag, and 28-task fleet benchmark campaign runner (`scripts/bench_campaign.py`). **OPEN:** sustained 5-node `Wh/req`, thermal, cold-start, prefix-cache, and live fleet campaign hardware runs. |
| **M4: Deferred horizon** | Deferred (post-M2/M3) | Staged local neural embedding scaling (`sqlite-vec`), calibrated `logprobs` escalation (`routing-calibration.json`), and Surplus-Nap LoRA cartridge promotion (`artifact_promotion.py` + `~/.fluxibri/epochs/<id>.json`). Tier-3 extras stay frozen. |

Details and acceptance gates: [Milestone Plan (M1-M4)](docs/prd.md#milestone-plan-m1-m4).

## Repository layout

| Path | Tier and role |
|---|---|
| `rust-gate/` | **Tier 1:** Single-authority Rust Powergate (`fluxibri-gate`, loopback `:8091`, `--check`, `--eval-policy`, `--eval-fleet`). Legacy Python `powergate/` is retired. |
| `bridges/energy-exporter-rust/` | **Tier 1:** Single bare-metal Rust `/energy` v2 renewable-grid exporter (`fluxibri-energy-exporter`). Duplicate Python exporter is retired. |
| `workers/`, `deploy/hosts/` | **Tier 1:** Bare-metal `fluxibri-on-demand` standby proxies, native worker bindings, and per-host deployment profiles |
| `verification/` | **Tier 1:** Formal Lean 4 proof suites (`Powergate`, `FleetDispatch`, `ArtifactPromotion`, and harness invariants) |
| `fluxibri/`, `harness/`, `voice/`, `app/`, `clients/`, `bridges/` | **Tier 2 / Tier 3:** Session service, thin `gate_config.py` and `network_profile.py`, pure `turn_budget`, CLI/Voice/macOS clients, stdlib doc readers, MCP/ACP seams, and frozen optional extras |
| `docs/`, `DESIGN.md` | GitHub Pages documentation, Minimalist Studio Glossy standard, measured hardware evidence, PRD milestones, and ADRs |

## Documentation map

| Section | Start here |
|---|---|
| **Overview** | [Vision & principles](docs/vision.md) · [Household guide](docs/guide.md) · [Everyday scenarios](docs/user-journey.md) |
| **Architecture & contracts** | [Architecture & routing](docs/architecture.md) · [Energy signals & policy](docs/power-signals.md) · [Integration guide](docs/integration-guide.md) · [API & harness contract](docs/harness-contract.md) · [Editor (ACP) & MCP](docs/harness-acp-bridge.md) · [Media & 3D contracts](docs/pixelart-pipeline.md) |
| **Install & operations** | [Install](docs/install.md) · [Operations & runbook](docs/operations.md) · [Fine-tuning & promotion](docs/unsloth-workflow.md) |
| **Reference & evidence** | [Benchmarks & model selection](docs/benchmarks.md) · [Models & hardware](docs/models.md) · [Formal proofs (Lean 4)](docs/invariants.md) · [Status & milestones (PRD)](docs/prd.md) · [Decisions (ADR)](docs/decisions.md) · [Launch essay](docs/blog/solar-aware-local-ai.md) |

## Verification and license

```bash
make verify-local  # Rust Powergate & exporter, harness, session, ACP, strings, links, ports
make verify-lean   # Formal Lean 4 proof suites against Rust Powergate & harness models
make doctor        # Live health across Powergate, sessiond, and workers
```

`make verify-lean` requires a local Lean 4 (`lean` / `lake`) installation. Fluxibri's core runtime is **MIT-licensed**. Optional external services and third-party weights keep their own licenses behind open local seams.
[LICENSE](LICENSE) · [Licenses](docs/licenses.md) · [CHANGELOG.md](CHANGELOG.md)
