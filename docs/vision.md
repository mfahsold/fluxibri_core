---
title: "Vision & Principles"
description: "Why Fluxibri composes everyday affordable hardware around local solar and ubiquitous green grid surplus behind one fail-closed gateway and open contracts."
updated: 2026-12-27
---

<div class="fx-page-hero">
  <div class="fx-eyebrow">Vision &amp; Principles</div>
  <h1>Intelligence through composition — powered by <span>renewable surplus</span>.</h1>
  <p>Fluxibri composes everyday, affordable computers and fluctuating renewable energy — rooftop solar, balcony PV, home batteries, or green grid surplus — into one calm, private, living AI system governed by a single authority.</p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#design-principles">Design Principles</a>
    <a class="fx-btn fx-btn-tech" href="../architecture/">Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="../guide/">Household Guide</a>
  </div>
</div>

## The thesis

Most AI software inherits two data-center assumptions: **infinite flat-rate electricity** and **uniform, expensive server racks**. That forces a false choice between permanent cloud rent and $5,000 always-on monoliths. Neither fits real households, studios, or renewable energy systems.

<div class="fx-solar-grid">
  <div class="fx-solar-card fx-sunny">
    <div class="fx-solar-title">1. Intelligence through composition, not monoliths</div>
    <p>Everyday affordable hardware — a quiet edge board on a shelf, a laptop, a compact NPU, and a desktop workstation waking only when needed — combined with verifiable memory, calibrated confidence escalation, and small pluggable adaptations outperforms brittle brute-force setups in cost, privacy, and watt-hours.</p>
  </div>
  <div class="fx-solar-card fx-clouds">
    <div class="fx-solar-title">2. Local solar and ubiquitous grid renewables</div>
    <p>Clean power arrives in waves: midday rooftop or balcony solar, charged home batteries, and windy, negative-price green grid windows at night. Treating compute as a flexible renewable sink makes energy-governed local AI accessible to homeowners and renters alike — with or without your own roof.</p>
  </div>
</div>

Instead of pretending a home is a cloud rack — or forcing every machine through one lowest-common-denominator stack — **Fluxibri treats hardware composition and live renewable energy as first-class scheduling inputs**. A caller asks once for a capability; the gateway checks live energy, privacy boundaries, and active capacity to decide *whether* and *where* work runs right now, or when it checkpoints and waits for the next surplus window.

## Design principles

<div class="fx-principle-grid">
  <div class="fx-principle-card">
    <span class="fx-principle-num">1</span>
    <div>
      <div class="fx-principle-title">One decision authority</div>
      <p>A single local energy gateway owns admission, capacity, and routing across solar, battery, and green-grid signals. Every app, voice session, editor bridge, and background queue respects its verdict — never inventing a second policy.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">2</span>
    <div>
      <div class="fx-principle-title">Fail closed, degrade explicitly</div>
      <p>Missing telemetry, low reserves, or busy slots return a clear reason and bounded retry window — never a silent cloud route, hidden queue, or unannounced model downgrade.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">3</span>
    <div>
      <div class="fx-principle-title">Open seams, zero lock-in</div>
      <p>Models, accelerators, pluggable adapters, speech stages, tools, notebooks, and UIs connect across standard local contracts. Any worker or client can be replaced independently as hardware and models evolve.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">4</span>
    <div>
      <div class="fx-principle-title">Sleep by default, wake on demand</div>
      <p>Quiet edge silicon handles everyday turns while heavier runtimes rest near zero behind lightweight standby proxies and wake only when admitted — keeping fans silent, RAM free, and standby draw tiny.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">5</span>
    <div>
      <div class="fx-principle-title">Work that survives pauses</div>
      <p>Interactive requests use available surplus, battery buffers, or opted-in tariffs; batch research, consolidation, and adaptation wait strictly for verified renewable surplus — daytime solar or windy green-grid windows — checkpointing confirmed state across pauses.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">6</span>
    <div>
      <div class="fx-principle-title">Private, measured, and verified</div>
      <p>Conversations, documents, voice audio, and memory remain on your hardware unless you explicitly request web lookup. Core invariants carry formal proofs, and published numbers always state host, workload, and power source.</p>
    </div>
  </div>
</div>

<a id="where-fluxibri-fits"></a>

## Where Fluxibri fits

| Ecosystem / Need | Role Compared to Fluxibri |
|---|---|
| **[Ollama](https://docs.ollama.com/faq) / [LocalAI](https://localai.io/docs/start/overview/index.html) / `llama.cpp` / MLX** | Strong runtimes for serving weights on a single always-powered machine. Fluxibri sits *in front of* native workers when renewable budgets, lazy wake/sleep, and composed multi-device routing matter. |
| **[Home Assistant Energy](https://www.home-assistant.io/docs/energy/solar-panels/) &amp; [Assist](https://www.home-assistant.io/voice_control)** | Home Assistant visualizes meters and actuates physical relays, heaters, or wallboxes. Fluxibri consumes solar and tariff signals to govern *AI compute* — never physical electrical loads. |
| **24/7 SLA APIs &amp; multi-tenant cloud** | Out of scope by design. Workloads that cannot pause during an energy deficit belong on continuously powered server infrastructure. |
| **Cluster orchestrators &amp; web control planes** | Deliberately excluded. Small native system services, calm local clients, and inspectable loopback contracts beat fragile orchestration layers. |

You can test the full energy policy on any laptop before connecting a physical inverter or dynamic tariff feed: [Try the simulated solar day](index.md#try-the-energy-policy-without-models).

## Built for

<div class="fx-audience-grid">
  <div class="fx-audience-card fx-aud-home">
    <div class="fx-track-kicker">Homes, Renters &amp; Studios</div>
    <div class="fx-track-title">Solar &amp; Green-Grid Households</div>
    <p>A private voice, text, document, and creative assistant that runs on rooftop solar, balcony PV, or clean grid windows and keeps every file at home.</p>
    <div class="fx-track-links"><a href="../guide/">Household guide</a> · <a href="../user-journey/">Scenarios</a></div>
  </div>
  <div class="fx-audience-card fx-aud-ops">
    <div class="fx-track-kicker">Home Fleets</div>
    <div class="fx-track-title">Local Operators</div>
    <p>Deterministic energy rules, near-zero standby footprint, native runtimes across affordable mixed silicon, and repeatable diagnostics.</p>
    <div class="fx-track-links"><a href="../install/">Install</a> · <a href="../operations/">Operations</a></div>
  </div>
  <div class="fx-audience-card fx-aud-tech">
    <div class="fx-track-kicker">Integrations</div>
    <div class="fx-track-title">Client &amp; Tool Builders</div>
    <p>OpenAI-compatible HTTP, live energy verdicts, editor bridges, and local socket/MCP contracts behind one stable authority.</p>
    <div class="fx-track-links"><a href="../harness-contract/">API contract</a> · <a href="../integration-guide/">Integration guide</a></div>
  </div>
</div>

## Engineering direction

Fluxibri evolves by strengthening its seams, energy inputs, and composition rather than chasing model churn:

1. **Local solar and ubiquitous green-grid calibration:** Pair real inverter telemetry and hardware rail power checks with verified renewable grid signals (dynamic or negative spot tariffs and low-CO₂ windows) alongside simulated solar baselines and strict offline qualification gates.
2. **Sustained heterogeneous profiling:** Characterize memory bounds, accelerator stability, cold-start latency, and energy per completed request (`Wh/req`) across everyday GPU, NPU, CPU, and edge nodes as local packs and runtimes mature.
3. **Verifiable memory, calibrated escalation, and surplus-window adaptation:** Pair immutable quote-grounded recall with lightweight local semantic indexing, replace static intent heuristics with calibrated uncertainty escalation and feedback-driven routing, and gate small hot-swappable local adaptations to verified renewable surplus windows with atomic rollback snapshots — keeping safety and tool guards deterministic in code.
4. **Calm native craft:** Keep provenance, live fleet and routing state, energy verdicts, and recovery actions immediately legible across terminal, desktop, and open API clients.

Current hardware measurements, evaluated packs, and formal verification suites live separately from this thesis so the core design stays timeless:
[Benchmarks &amp; model selection](benchmarks.md) · [Models &amp; hardware](models.md) · [Formal proofs (Lean 4)](invariants.md) · [Status &amp; roadmap](prd.md) · [Decisions (ADR)](decisions.md)
