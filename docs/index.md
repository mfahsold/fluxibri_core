---
title: Fluxibri — Energy-Aware Local AI Infrastructure
description: Energy-governed admission and bare-metal local inference across everyday hardware — one fail-closed gateway, open contracts, and renewable solar or green-grid surplus.
updated: 2026-12-30
---

<div class="fx-hero">
  <div class="fx-hero-top">
    <img class="fx-hero-emblem" src="assets/logo.svg" alt="Fluxibri Solar Hummingbird emblem" width="76" height="76">
    <div class="fx-hero-heading">
      <div class="fx-eyebrow">Energy-Aware Local AI Infrastructure · Bare-Metal Local Inference</div>
      <h1>Local AI governed by <span>renewable energy</span>.</h1>
    </div>
  </div>
  <p class="fx-hero-lead">
    Fluxibri is <strong>local AI infrastructure</strong>, not another generic agent framework. One fail-closed loopback gateway (<strong>Powergate</strong> on <code>:8091</code>) checks live rooftop or balcony solar, home battery state, and green grid surplus before admitting a request. Admitted calls run on native workers across everyday hardware (Mac, ROCm GPU, Jetson, Snapdragon Hexagon NPU, Raspberry Pi). Point any external coding tool at <code>model="fleet"</code>, or use the built-in CLI, Voice, and macOS apps with zero cloud fallback.
  </p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="vision/">Read the Vision</a>
    <a class="fx-btn fx-btn-tech" href="architecture/">Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="prd/#milestone-plan-m1-m4">Milestones (M1–M4)</a>
    <a class="fx-btn fx-btn-secondary" href="#try-the-energy-policy-without-models">60-Second Demo</a>
  </div>
</div>

## One rhythm across the day

Cloud AI rents intelligence behind remote meters and takes your files. Always-on monolithic servers demand costly hardware pinned awake at midnight. Fluxibri runs everyday local devices around live renewable power instead.

<div class="fx-solar-grid">
  <div class="fx-solar-card fx-sunny">
    <div class="fx-solar-title">Renewable surplus: full capacity</div>
    <p>Rooftop solar, balcony PV, or green negative-tariff grid windows wake heavier native workers behind <code>fluxibri-on-demand</code>. Use them for deep answers, multimodal tasks, voice sessions, and queued background work.</p>
  </div>
  <div class="fx-solar-card fx-clouds">
    <div class="fx-solar-title">Clouds &amp; standard tariffs: quiet edge</div>
    <p>Everyday turns shift to low-wattage edge silicon. Heavy background jobs checkpoint progress and wait cleanly for surplus.</p>
  </div>
  <div class="fx-solar-card fx-night">
    <div class="fx-solar-title">Low reserve: fail closed</div>
    <p>Stale meters, depleted batteries, or tight grid windows return an explicit refusal and a <code>Retry-After</code> window, never a silent cloud fallback.</p>
  </div>
</div>

## Core capabilities and open seams

<div class="grid cards" markdown>

-   :material-solar-power-variant-outline:{ .lg .middle } **Energy-governed admission (`Powergate`)**

    Production Rust authority and stdlib Python rollback gate on `:8091`. Enforces fail-closed solar, battery, burst, and `/energy` v2 green-grid CO₂ veto rules. Includes passive `/v1/models` (zero cold wakes), pre-proxy validation, channel metadata, and Lean 4 proofs ([Energy signals](power-signals.md) · [Proofs](invariants.md)).

-   :material-connection:{ .lg .middle } **Bare-metal workers and grid exporters**

    Native workers and `fluxibri-on-demand` standby proxies keep Apple Silicon, ROCm GPU, Jetson CUDA, Snapdragon Hexagon NPU, and Raspberry Pi asleep near zero watts until admitted. Pair them with the bare-metal Rust exporter (`fluxibri-energy-exporter`, ~1.2 MiB stripped) or stdlib Python `scripts/grid_energy_exporter.py` behind `:8091/v1`, `/power`, and `/channels`. Read [Architecture](architecture.md) and [Models](models.md) for details.

-   :material-shield-lock-outline:{ .lg .middle } **Bring your own client, or use the lean reference stack**

    Point any external agent or coding tool at `:8091/v1` (`model="fleet"`). Or run the lean stack: `fluxibri-sessiond`, pure `turn_budget` metering, live Voice status, and built-in stdlib `.docx`/`.xlsx`/`.odt` reading with PDF 1.4 export fallback. The native macOS `Fluxibri.app` adds `⌘K` Command Palette, `System / Light / Dark` appearance switching, and **Models &amp; Benchmarks…** ([Integration](integration-guide.md) · [Benchmarks](benchmarks.md)).

</div>

## Three-tier focus boundary

| Tier | Scope | Posture |
|---|---|---|
| **Tier 1: Core layer** *(primary investment)* | Powergate (`rust-gate/` + `powergate/`), `/energy` v2 renewable signals and bare-metal exporters, `fluxibri-on-demand` standby proxies, native worker bindings and host deploy profiles, core Lean 4 proofs (`Powergate`, `FleetDispatch`), placement and `Wh/req` accounting | Active core investment: strict Rust↔Python parity, fail-closed safety, and hardware-measured claims. |
| **Tier 2: Lean reference layer** *(minimal and stable)* | OpenAI, energy, session, MCP, and ACP contracts, `fluxibri-sessiond`, CLI, Voice, and macOS desktop clients, stdlib document readers and exports, pure idempotent `harness/turn_budget.py` | Kept lean and stable as a working reference over the public contracts. |
| **Tier 3: Frozen optional extras &amp; BYO client** | External agent or coding tools connect over `:8091/v1` (`model="fleet"`). Optional extras: Photo Booth / PixelArt, 3D, EdgeEver, Local 3D Maps, local `harness/swarm.py` | Frozen optional integrations outside the core mission. Powergate's `fleet`/`swarm` routing alias stays Tier 1. |

## What is ready today (and what is open)

- Production-ready core: Rust Powergate and Python rollback gate, `/energy` v2 green-grid policy and CO₂ veto, and `fluxibri-on-demand` standby proxies. Both bare-metal Rust and stdlib Python grid exporters (`make energy-exporter`), the CLI, `fluxibri-sessiond`, and host deploy profiles are ready today.
- Usable with sharp edges: The native macOS `Fluxibri.app` and Voice run day-to-day on the reference Mac. The app includes the Studio Glossy layout, `⌘K` Command Palette, live `System / Light / Dark` theme synced to EdgeEver, dropzone, Ask **Stop**, and conversation or task controls. Clean-VM checks and physical audio sign-off remain open.
- Open or experimental: Live real-meter `POWERGATE_MODE=on` runs and hardware-rail `Wh/req` measurements remain open (green suites use fixtures and simulated solar curves). `make verify-lean` requires a local Lean 4 (`lean`/`lake`) install. Opt-in neural turn detection (`smart_turn_v3`, `atd_nano`) stays behind `"dsp"` until German benchmark qualification, and Tier-3 media and workspace extras remain frozen.

## How the system fits together

```mermaid
flowchart LR
    Signal["Energy Signal\nSolar · Battery · Green Grid"] --> Gate["Powergate (:8091)\nSingle Decision Authority"]
    Clients["External Harnesses (model=fleet)\n& Lean Reference Clients"] --> Gate
    Gate -->|"Admit & Route\nOpenAI HTTP · Leases"| Workers["Bare-Metal Local Workers\nfluxibri-on-demand · GPU · NPU · CPU"]
    Gate -.->|"Fail Closed\n503 / 429 + Retry-After"| Wait["Explicit Refusal\nor Surplus Queue"]
    Clients <-->|"Optional Session Socket"| Session["Lean Reference Layer\nsessiond · Voice · Tools · turn_budget"]
```

## Milestone plan (M1-M4)

| Milestone | Status | Scope |
|---|---|---|
| **M1: Hardened energy-aware core &amp; hygiene** | Completed (2026-12-29) | Rust↔Python Powergate hardening (passive `/v1/models`, pre-proxy validation, channel metadata), P0/P1 security and leak cleanup, drain-safe NPU rollouts, lean `.gitattributes` edge exports, pure `turn_budget` + prompt/schema diet, `DESIGN.md`, and refreshed native macOS UI. |
| **M2: Ubiquitous renewable grid signals (`/energy` v2)** | Software complete (live measurements open) | Shipped: `/energy` v2 (`grid_renewable_pct`, `grid_co2_g_kwh`, `surplus_price_eur_kwh`), fail-closed green-grid CO₂ veto with Python↔Rust parity and Lean 4 theorems, bare-metal Rust exporter (`bridges/energy-exporter-rust/`, `fluxibri-energy-exporter`) and stdlib Python reference (`scripts/grid_energy_exporter.py`) for Fraunhofer Energy-Charts, SMARD, aWATTar, and local `evcc`. Open: live real-meter `POWERGATE_MODE=on` and hardware `Wh/req` measurements. |
| **M3: Bare-metal hardware qualification &amp; fleet efficiency** | Planned | Sustained 5-node `Wh/req`, thermal, cold-start, and memory-ceiling qualification, unified model hot-swap and quality gates, and selective bare-metal hardening backed by measured ROI. |
| **M4: Deferred horizon** | Deferred (post-M2/M3) | Verifiable + `sqlite-vec` associative memory, calibrated `logprobs` escalation (`routing-calibration.json`), and Surplus-Nap LoRA cartridges (`llama-server /lora-adapters` + atomic epochs). Tier-3 extras remain frozen. |

See acceptance criteria and release gates in [Status &amp; Milestone Plan](prd.md#milestone-plan-m1-m4).

## Try the energy policy without models

Test the live decision loop against a built-in simulated solar day with no GPU, no model downloads, and no physical inverter:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Stop cleanly with `make down`. Ready for hardware? [Install Fluxibri](install.md#workstation-macos-apple-silicon) · [Connect a solar meter or tariff signal](power-signals.md)

## Start exploring

<div class="fx-audience-grid">
  <div class="fx-audience-card fx-aud-home">
    <div class="fx-track-kicker">Overview</div>
    <div class="fx-track-title">Vision &amp; everyday use</div>
    <p>Core infrastructure thesis, 3-tier focus boundary, household workflows, and daily scenarios.</p>
    <div class="fx-track-links"><a href="vision/">Vision</a> · <a href="guide/">Household guide</a> · <a href="user-journey/">Scenarios</a></div>
  </div>
  <div class="fx-audience-card fx-aud-tech">
    <div class="fx-track-kicker">Architecture &amp; contracts</div>
    <div class="fx-track-title">Seams &amp; integrations</div>
    <p>Powergate routing, energy telemetry, OpenAI and session APIs, ACP/MCP, and external client integration.</p>
    <div class="fx-track-links"><a href="architecture/">Architecture</a> · <a href="integration-guide/">Integration</a> · <a href="harness-contract/">API contract</a></div>
  </div>
  <div class="fx-audience-card fx-aud-ops">
    <div class="fx-track-kicker">Install &amp; evidence</div>
    <div class="fx-track-title">Operate &amp; verify</div>
    <p>Setup, runbook, measured hardware packs, formal proofs, milestones, and architecture decisions.</p>
    <div class="fx-track-links"><a href="install/">Install</a> · <a href="operations/">Operations</a> · <a href="benchmarks/">Benchmarks</a> · <a href="models/">Models</a> · <a href="prd/">Milestones</a></div>
  </div>
</div>

!!! quote "House rule"

    When verified renewable surplus or reserve is gone, the answer is no. That is not a missing feature; it is the product.
