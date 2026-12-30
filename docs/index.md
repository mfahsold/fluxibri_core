---
title: Fluxibri — Energy-Aware Local AI Infrastructure
description: Energy-governed admission and bare-metal local inference across everyday hardware — one fail-closed Rust gateway, open contracts, and renewable solar or green-grid surplus.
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
    Fluxibri is <strong>local AI infrastructure</strong>, not another generic agent framework. One fail-closed Rust gateway (<strong>Powergate</strong> on <code>:8091</code>) checks live rooftop or balcony solar, home battery state, and green grid surplus before admitting a request. Admitted calls run on native workers across everyday hardware (Mac, ROCm GPU, Jetson, Snapdragon Hexagon NPU, Raspberry Pi). Point any external coding tool at <code>model="fleet"</code>, or use the built-in CLI, Voice, and macOS apps with zero cloud fallback.
  </p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="vision/">Read the Vision</a>
    <a class="fx-btn fx-btn-tech" href="architecture/">Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="prd/#milestone-plan-m1-m4">Milestones (M1–M4)</a>
    <a class="fx-btn fx-btn-secondary" href="#try-the-energy-policy-without-models">60-Second Demo</a>
  </div>
</div>

## One rhythm across the day

Cloud AI rents intelligence behind remote meters. Always-on servers burn power at midnight. Fluxibri schedules your own devices around live renewable energy instead.

<figure class="fx-visual-figure fx-diagram" markdown>
![24-Hour Solar and Green-Grid Operating Rhythm](assets/diagrams/solar-day-rhythm.svg){ loading=lazy }

<figcaption>Powergate adapts every call to real-time solar surplus, battery reserve, and opt-in clean grid windows with a hard CO₂ veto.</figcaption>
</figure>

## Desktop app preview

The native macOS `Fluxibri.app` follows [Minimalist Studio Glossy](https://github.com/mfahsold/fluxibri_core/blob/main/DESIGN.md) in Light and Dark modes, speaking strictly to `fluxibri-sessiond` and Powergate without waking sleeping workers.

<div class="fx-screen-grid" markdown>
<figure class="fx-screen-card" markdown>
![Fluxibri Ask live telemetry](assets/screens/ask-live-light.png#only-light){ loading=lazy }
![Fluxibri Ask live telemetry](assets/screens/ask-live-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Live Ask &amp; turn budget:</strong> Real-time solar surplus bar, active route badge, KV usage meter, and instant Stop control.</figcaption>
</figure>

<figure class="fx-screen-card" markdown>
![Fluxibri System Overview](assets/screens/system-overview-light.png#only-light){ loading=lazy }
![Fluxibri System Overview](assets/screens/system-overview-dark.png#only-dark){ loading=lazy }

<figcaption><strong>Passive System Overview:</strong> Solar share, battery state, daily watt-hour budget, and sleeping devices without triggering cold starts.</figcaption>
</figure>
</div>

Explore the `⌘K` Command Palette, drag-and-drop files, and **Models &amp; Benchmarks…** views in the [Household guide](guide.md).

## Core capabilities and open seams

<div class="grid cards" markdown>

-   :material-solar-power-variant-outline:{ .lg .middle } **Single Rust admission authority (`Powergate`)**

    One loopback Rust gateway (`rust-gate/`) on `:8091`. Enforces fail-closed solar, battery, burst, and `/energy` v2 green-grid CO₂ veto rules. Includes passive `/v1/models` (zero cold wakes), pre-proxy validation, channel tags, and Lean 4 proofs ([Energy signals](power-signals.md) · [Proofs](invariants.md)).

-   :material-connection:{ .lg .middle } **Bare-metal workers and Rust grid exporter**

    Native workers and `fluxibri-on-demand` standby proxies keep Apple Silicon, ROCm GPU, Jetson CUDA, Snapdragon Hexagon NPU, and Raspberry Pi asleep near zero watts until admitted. Pair them with the single bare-metal Rust `/energy` v2 exporter (`fluxibri-energy-exporter`, ~1.2 MiB stripped) behind `:8091/v1`, `/power`, and `/channels` ([Architecture](architecture.md) · [Models](models.md)).

-   :material-shield-lock-outline:{ .lg .middle } **Bring your own client, or use the lean stack**

    Point any external agent or coding tool at `:8091/v1` (`model="fleet"`). Or run the lean stack: `fluxibri-sessiond`, pure `turn_budget` metering, live Voice status, stdlib `.docx`/`.xlsx`/`.odt` reading with PDF 1.4 export fallback, and `Fluxibri.app` ([Integration](integration-guide.md) · [Benchmarks](benchmarks.md)).

</div>

## How the system fits together

<figure class="fx-visual-figure fx-diagram" markdown>
![Fluxibri System Topology](assets/diagrams/architecture-topology.svg){ loading=lazy }

<figcaption>Rust Powergate (:8091) mediates between the Rust /energy v2 exporter, local clients or external coding harnesses, and on-demand workers.</figcaption>
</figure>

## What is ready today (and what is open)

- Tier 1 core (production-ready): Single Rust Powergate (`rust-gate/`), `/energy` v2 green-grid policy with CO₂ veto, and bare-metal Rust `fluxibri-energy-exporter` (`make energy-exporter`). Also ready: `fluxibri-on-demand` standby proxies, `fluxibri-sessiond`, CLI, and host deploy profiles.
- Tier 2 reference clients (usable today): Native macOS `Fluxibri.app` (`⌘K` palette, live `System / Light / Dark` theme, dropzone, Ask **Stop**, conversation and task controls) and split Voice run day-to-day on the reference Mac. Clean-VM checks and physical audio sign-off remain open.
- Open or frozen: Live real-meter `POWERGATE_MODE=on` runs and hardware-rail `Wh/req` measurements remain **OPEN** (green suites run on fixtures and simulated curves). Local and CI `lake` / `make verify-lean` proof checks remain **OPEN**. Opt-in neural turn detection (`smart_turn_v3`, `atd_nano`) stays behind `"dsp"` until German qualification, and Tier-3 extras remain frozen.

## Milestone plan (M1-M4)

| Milestone | Status | Scope |
|---|---|---|
| **M1: Hardened energy-aware core &amp; hygiene** | Completed (2026-12-30) | Single-authority Rust Powergate hardening (passive `/v1/models`, pre-proxy validation, channel metadata, `X-Fluxibri-Trace` + prompt-free token logs), security/leak cleanup, lean `.gitattributes` exports, pure `turn_budget`, `DESIGN.md`, and refreshed macOS UI. |
| **M2: Ubiquitous renewable grid signals (`/energy` v2)** | Software complete (**OPEN:** hardware &amp; Lean CI) | Shipped `/energy` v2 (`grid_renewable_pct`, `grid_co2_g_kwh`, `surplus_price_eur_kwh`), fail-closed green-grid CO₂ veto with Lean 4 theorems, and the single bare-metal Rust exporter (`fluxibri-energy-exporter`, Energy-Charts, SMARD, aWATTar, local `evcc`). **OPEN:** live real-meter `POWERGATE_MODE=on`, hardware-rail `Wh/req`, and `lake` / `make verify-lean` CI. |
| **M3: Bare-metal hardware qualification &amp; fleet efficiency** | Planned | Sustained 5-node `Wh/req`, thermal, cold-start, and memory-ceiling qualification, unified model hot-swap and quality gates, and ROI-backed bare-metal hardening. |
| **M4: Deferred horizon** | Deferred (post-M2/M3) | Verifiable + `sqlite-vec` associative memory, calibrated `logprobs` escalation (`routing-calibration.json`), and Surplus-Nap LoRA cartridges (`llama-server /lora-adapters`). Tier-3 extras stay frozen. |

See acceptance gates in [Status &amp; Milestone Plan](prd.md#milestone-plan-m1-m4).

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
