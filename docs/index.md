---
title: Fluxibri — Solar-Powered Local AI
description: Local AI at the rhythm of your sun — one fail-closed energy gateway, open contracts, and replaceable local workers across the devices you already own.
updated: 2026-12-27
---

<div class="fx-hero">
  <div class="fx-hero-top">
    <img class="fx-hero-emblem" src="assets/logo.svg" alt="Fluxibri Solar Hummingbird emblem" width="76" height="76">
    <div class="fx-hero-heading">
      <div class="fx-eyebrow">Local AI at the Rhythm of Your Sun · Fast, Private, Yours</div>
      <h1>Private AI that follows <span>your roof's sun</span>.</h1>
    </div>
  </div>
  <p class="fx-hero-lead">
    Fluxibri pools the computers you already own behind one fail-closed energy gateway and open local contracts — scaling with live solar surplus, sleeping near zero when idle, and keeping every conversation, file, and voice session on your hardware.
  </p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="vision/">Read the Vision</a>
    <a class="fx-btn fx-btn-tech" href="architecture/">Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="#try-the-energy-policy-without-models">60-Second Demo</a>
  </div>
</div>

## One Rhythm Across the Day

Cloud AI hides its electricity draw and your files; always-on local servers keep heavy models awake at midnight. Fluxibri lets live energy and hardware shape every turn.

<div class="fx-solar-grid">
  <div class="fx-solar-card fx-sunny">
    <div class="fx-solar-title">Sunny Hours — Full Capacity</div>
    <p>Surplus power wakes heavier local workers for deep reasoning, multimodal tasks, voice sessions, media renders, and queued research.</p>
  </div>
  <div class="fx-solar-card fx-clouds">
    <div class="fx-solar-title">Clouds &amp; Evening — Quiet Edge</div>
    <p>Everyday turns shift smoothly to low-wattage devices while heavy background jobs checkpoint progress and wait for surplus.</p>
  </div>
  <div class="fx-solar-card fx-night">
    <div class="fx-solar-title">Low Battery — Fail Closed</div>
    <p>Uncertain meters or depleted reserves return an honest explanation and retry window — never a silent cloud fallback.</p>
  </div>
</div>

## Three Timeless Pillars

<div class="grid cards" markdown>

-   :material-solar-power-variant-outline:{ .lg .middle } **Energy-Governed Admission**

    One loopback authority (**Powergate**) evaluates live PV, load, battery, and capacity before any model runs, separating interactive work from surplus-only batch jobs. [Energy signals](power-signals.md)

-   :material-connection:{ .lg .middle } **Open Contracts, Replaceable Workers**

    Clients request logical capabilities behind OpenAI-compatible HTTP, local session sockets, ACP, and MCP. Swap runtimes, accelerators, speech stages, or tools without rewriting clients. [Architecture](architecture.md)

-   :material-shield-lock-outline:{ .lg .middle } **Private, Durable &amp; Verified**

    Conversations, files, audio, and reviewed memory stay local. Long work resumes from checkpoints, core invariants carry Lean 4 proofs, and every benchmark names its host. [Proofs](invariants.md) · [Benchmarks](benchmarks.md)

</div>

## How the System Fits Together

```mermaid
flowchart LR
    Signal["Energy Signal\nPV · Load · Battery"] --> Gate["Powergate\nSingle Decision Authority"]
    Clients["Open Clients\nMenu-Bar App · CLI · Voice · Editors"] --> Gate
    Gate -->|"Admit & Route\nOpenAI HTTP · Leases"| Workers["Replaceable Local Workers\nText · Vision · Speech · Media · 3D"]
    Gate -.->|"Fail Closed\n503 / 429 + Retry-After"| Wait["Explicit Refusal\nor Solar Queue"]
    Clients <-->|"Durable State"| Harness["Session & Harness Layer\nMemory · Tools · Checkpoints"]
```

## Try the energy policy without models

Test the live decision loop against a built-in simulated solar day — no GPU, no model downloads, and no physical inverter required:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Stop cleanly with `make down`. Ready for hardware? [Install Fluxibri](install.md#workstation-macos-apple-silicon) · [Connect a solar meter](power-signals.md)

## Start Exploring

<div class="fx-audience-grid">
  <div class="fx-audience-card fx-aud-home">
    <div class="fx-track-kicker">Overview</div>
    <div class="fx-track-title">Idea &amp; Everyday Use</div>
    <p>Product thesis, household text/voice/file workflows, and daily scenarios.</p>
    <div class="fx-track-links"><a href="vision/">Vision</a> · <a href="guide/">Household guide</a> · <a href="user-journey/">Scenarios</a></div>
  </div>
  <div class="fx-audience-card fx-aud-tech">
    <div class="fx-track-kicker">Architecture &amp; Contracts</div>
    <div class="fx-track-title">Seams &amp; Integrations</div>
    <p>Powergate routing, energy telemetry, OpenAI &amp; session APIs, ACP/MCP, and media contracts.</p>
    <div class="fx-track-links"><a href="architecture/">Architecture</a> · <a href="integration-guide/">Integration</a> · <a href="harness-contract/">API contract</a></div>
  </div>
  <div class="fx-audience-card fx-aud-ops">
    <div class="fx-track-kicker">Install &amp; Evidence</div>
    <div class="fx-track-title">Operate &amp; Verify</div>
    <p>Setup, runbook, measured hardware packs, formal proofs, and architecture decisions.</p>
    <div class="fx-track-links"><a href="install/">Install</a> · <a href="operations/">Operations</a> · <a href="benchmarks/">Benchmarks</a> · <a href="models/">Models</a></div>
  </div>
</div>

!!! quote "House rule"

    If the sun is gone, the answer is no. That is not a missing feature; it is the product.
