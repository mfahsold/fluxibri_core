---
title: Fluxibri — Energy-Aware Local AI Infrastructure
description: Energy-governed admission and bare-metal heterogeneous inference across everyday local hardware — one fail-closed gateway, open contracts, and renewable solar or green-grid surplus.
updated: 2026-12-29
---

<div class="fx-hero">
  <div class="fx-hero-top">
    <img class="fx-hero-emblem" src="assets/logo.svg" alt="Fluxibri Solar Hummingbird emblem" width="76" height="76">
    <div class="fx-hero-heading">
      <div class="fx-eyebrow">Energy-Aware Local AI Infrastructure · Bare-Metal Heterogeneous Inference</div>
      <h1>Local AI governed by <span>renewable energy</span>.</h1>
    </div>
  </div>
  <p class="fx-hero-lead">
    Fluxibri is <strong>local AI infrastructure</strong>, not another generic agent framework. One fail-closed loopback gateway (<strong>Powergate</strong> on <code>:8091</code>) evaluates live rooftop or balcony solar, home batteries, and green grid surplus signals before dispatching across bare-metal native workers on everyday affordable hardware (Mac, ROCm GPU, Jetson, Snapdragon Hexagon NPU, Raspberry Pi). Plug in any external agent or coding harness via <code>model="fleet"</code>, or use the lean built-in CLI, Voice, and macOS desktop clients — with zero cloud fallback.
  </p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="vision/">Read the Vision</a>
    <a class="fx-btn fx-btn-tech" href="architecture/">Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="prd/#milestone-plan-m1-m4">Milestones (M1–M4)</a>
    <a class="fx-btn fx-btn-secondary" href="#try-the-energy-policy-without-models">60-Second Demo</a>
  </div>
</div>

## One Rhythm Across the Day

Cloud AI rents intelligence behind remote meters and takes your files; always-on monolithic servers demand costly hardware pinned awake at midnight. Fluxibri composes everyday local devices around live renewable energy.

<div class="fx-solar-grid">
  <div class="fx-solar-card fx-sunny">
    <div class="fx-solar-title">Renewable Surplus — Full Capacity</div>
    <p>Rooftop solar, balcony PV, or green negative-tariff grid windows wake heavier bare-metal workers behind <code>fluxibri-on-demand</code> for deep reasoning, multimodal tasks, voice sessions, and queued background work.</p>
  </div>
  <div class="fx-solar-card fx-clouds">
    <div class="fx-solar-title">Clouds &amp; Standard Tariffs — Quiet Edge</div>
    <p>Everyday turns shift smoothly to low-wattage edge silicon while heavy background jobs checkpoint progress and wait cleanly for surplus.</p>
  </div>
  <div class="fx-solar-card fx-night">
    <div class="fx-solar-title">Low Reserve — Fail Closed</div>
    <p>Uncertain meters, depleted batteries, or tight grid windows return an explicit refusal and <code>Retry-After</code> window — never a silent cloud fallback.</p>
  </div>
</div>

## Core Differentiators &amp; Open Seams

<div class="grid cards" markdown>

-   :material-solar-power-variant-outline:{ .lg .middle } **Energy-Governed Admission (`Powergate`)**

    Production Rust authority + stdlib Python rollback gate on `:8091`. Enforces fail-closed solar, battery, burst, and tariff verdicts, passive `/v1/models` (zero cold wakes), pre-proxy chat validation, declarative channel metadata, and Lean 4 proofs. [Energy signals](power-signals.md) · [Proofs](invariants.md)

-   :material-connection:{ .lg .middle } **Bare-Metal Heterogeneous Bindings**

    Native workers and `fluxibri-on-demand` standby proxies unify Apple Silicon, ROCm GPU, Jetson CUDA, Snapdragon Hexagon NPU, and Raspberry Pi behind `:8091/v1`, `/power`, and `/channels` — sleeping near zero watts until admitted. [Architecture](architecture.md) · [Models](models.md)

-   :material-shield-lock-outline:{ .lg .middle } **Bring-Your-Own-Harness &amp; Calm Clients**

    Connect any external agent or coding framework directly to `:8091/v1` (`model="fleet"`), or use the minimal reference stack: `fluxibri-sessiond`, pure idempotent `turn_budget` metering, live Voice cluster/pipeline status, and native macOS **Models &amp; Benchmarks…** settings. [Integration](integration-guide.md) · [Benchmarks](benchmarks.md)

</div>

## Three-Tier Focus Boundary

| Tier | Scope | Posture |
|---|---|---|
| **Tier 1 — Core Layer** *(Primary Investment)* | Powergate (`rust-gate/` + `powergate/`), `/energy` renewable signals, `fluxibri-on-demand` standby proxies, native heterogeneous worker bindings &amp; host deploy profiles, core Lean 4 proofs (`Powergate`, `FleetDispatch`), placement &amp; `Wh/req` accounting | Primary engineering investment — strict Rust↔Python parity, fail-closed safety, and hardware-measured claims. |
| **Tier 2 — Lean Reference Layer** *(Minimal &amp; Stable)* | OpenAI / energy / session / MCP / ACP contracts, `fluxibri-sessiond`, minimal CLI / Voice / macOS Desktop clients, bounded household tools, pure idempotent `harness/turn_budget.py` | Kept lean, readable, and stable as a working reference over the public contracts. |
| **Tier 3 — Frozen Optional Integrations &amp; BYO Harness** | External agent/coding frameworks connect over `:8091/v1` (`model="fleet"`). Optional studio/household extras (Media/PixelArt, 3D, EdgeEver, Local Maps, local `harness/swarm.py`) | Frozen optional integrations outside the core mission; Powergate's `fleet`/`swarm` routing alias stays Tier 1. |

## How the System Fits Together

```mermaid
flowchart LR
    Signal["Energy Signal\nSolar · Battery · Green Grid"] --> Gate["Powergate (:8091)\nSingle Decision Authority"]
    Clients["External Harnesses (model=fleet)\n& Lean Reference Clients"] --> Gate
    Gate -->|"Admit & Route\nOpenAI HTTP · Leases"| Workers["Bare-Metal Local Workers\nfluxibri-on-demand · GPU · NPU · CPU"]
    Gate -.->|"Fail Closed\n503 / 429 + Retry-After"| Wait["Explicit Refusal\nor Surplus Queue"]
    Clients <-->|"Optional Session Socket"| Session["Lean Reference Layer\nsessiond · Voice · Tools · turn_budget"]
```

## Milestone Plan (M1-M4)

| Milestone | Status | Scope |
|---|---|---|
| **M1 — Hardened Energy-Aware Core &amp; Hygiene** | Active / Completing | Rust↔Python Powergate hardening (passive `/v1/models`, pre-proxy validation, channel metadata), P0/P1 security &amp; leak cleanup, drain-safe NPU rollouts, lean `.gitattributes` edge exports, pure `turn_budget` + prompt/schema diet, refreshed native UI. |
| **M2 — Ubiquitous Renewable Grid Signals (`/energy` v2)** | Next Primary | Optional `grid_renewable_pct`, `grid_co2_g_kwh`, `surplus_price_eur_kwh` via tiny bare-metal Rust exporter + stdlib Python reference (Fraunhofer Energy-Charts, SMARD, aWATTar, optional local `evcc`), fail-closed Powergate parity, and real-inverter `Wh/req` calibration. |
| **M3 — Bare-Metal Hardware Qualification &amp; Fleet Efficiency** | Planned | Sustained 5-node `Wh/req`, thermal/cold-start/memory qualification, unified model hot-swap &amp; quality gates, and selective bare-metal hardening where ROI is proven. |
| **M4 — Deferred Horizon** | Deferred (Post-M2/M3) | Verifiable + `sqlite-vec` associative memory, calibrated `logprobs` escalation (`routing-calibration.json`), and Surplus-Nap LoRA cartridges (`llama-server /lora-adapters` + atomic epochs). Tier-3 extras remain frozen. |

See acceptance criteria and release gates in [Status &amp; Milestone Plan](prd.md#milestone-plan-m1-m4).

## Try the energy policy without models

Test the live decision loop against a built-in simulated solar day — no GPU, no model downloads, and no physical inverter required:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Stop cleanly with `make down`. Ready for hardware? [Install Fluxibri](install.md#workstation-macos-apple-silicon) · [Connect a solar meter or tariff signal](power-signals.md)

## Start Exploring

<div class="fx-audience-grid">
  <div class="fx-audience-card fx-aud-home">
    <div class="fx-track-kicker">Overview</div>
    <div class="fx-track-title">Vision &amp; Everyday Use</div>
    <p>Core infrastructure thesis, 3-tier focus boundary, household workflows, and daily scenarios.</p>
    <div class="fx-track-links"><a href="vision/">Vision</a> · <a href="guide/">Household guide</a> · <a href="user-journey/">Scenarios</a></div>
  </div>
  <div class="fx-audience-card fx-aud-tech">
    <div class="fx-track-kicker">Architecture &amp; Contracts</div>
    <div class="fx-track-title">Seams &amp; Integrations</div>
    <p>Powergate routing, energy telemetry, OpenAI &amp; session APIs, ACP/MCP, and bring-your-own-harness integration.</p>
    <div class="fx-track-links"><a href="architecture/">Architecture</a> · <a href="integration-guide/">Integration</a> · <a href="harness-contract/">API contract</a></div>
  </div>
  <div class="fx-audience-card fx-aud-ops">
    <div class="fx-track-kicker">Install &amp; Evidence</div>
    <div class="fx-track-title">Operate &amp; Verify</div>
    <p>Setup, runbook, measured hardware packs, formal proofs, milestones, and architecture decisions.</p>
    <div class="fx-track-links"><a href="install/">Install</a> · <a href="operations/">Operations</a> · <a href="benchmarks/">Benchmarks</a> · <a href="models/">Models</a> · <a href="prd/">Milestones</a></div>
  </div>
</div>

!!! quote "House rule"

    When verified renewable surplus or reserve is gone, the answer is no. That is not a missing feature; it is the product.
