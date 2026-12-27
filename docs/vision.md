---
title: "Vision & Principles"
description: "Why Fluxibri treats household solar energy and mixed local devices as first-class inputs behind one fail-closed gateway and open contracts."
updated: 2026-12-27
---

<div class="fx-page-hero">
  <div class="fx-eyebrow">Vision &amp; Principles</div>
  <h1>AI built around <span>your roof's sun</span> — not a data center.</h1>
  <p>Fluxibri turns fluctuating local energy and heterogeneous personal computers into one calm, private AI system — governed by a single authority and decoupled from any one model, runtime, or client.</p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#design-principles">Design Principles</a>
    <a class="fx-btn fx-btn-tech" href="../architecture/">Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="../guide/">Household Guide</a>
  </div>
</div>

## The thesis

Most AI software inherits two data-center assumptions: **infinite flat-rate electricity** and **uniform server racks**. Neither holds in a real home or independent studio.

<div class="fx-solar-grid">
  <div class="fx-solar-card fx-clouds">
    <div class="fx-solar-title">1. Energy rises and falls all day</div>
    <p>Solar generation, household appliances, battery reserve, and electricity tariffs shift continuously from morning to midday surplus to overnight backup.</p>
  </div>
  <div class="fx-solar-card fx-sunny">
    <div class="fx-solar-title">2. Home hardware is naturally mixed</div>
    <p>A workstation on a desk, a compact edge board on a shelf, a quiet laptop, and a low-wattage audio node each excel at different workloads and power envelopes.</p>
  </div>
</div>

Instead of pretending a home is a cloud rack — or forcing every machine through one lowest-common-denominator stack — **Fluxibri treats energy and hardware diversity as first-class scheduling inputs**. A caller asks once for a capability; the system checks live energy, privacy boundaries, and active capacity to decide *whether* and *where* work runs right now, or when it should wait.

## Design principles

<div class="fx-principle-grid">
  <div class="fx-principle-card">
    <span class="fx-principle-num">1</span>
    <div>
      <div class="fx-principle-title">One decision authority</div>
      <p>A single local energy gateway owns admission, capacity, and routing. Every app, voice session, editor bridge, and background queue respects its verdict — never inventing a second policy.</p>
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
      <p>Models, accelerators, speech stages, tools, notebooks, and UIs connect across standard local contracts. Any worker or client can be replaced independently as hardware and models evolve.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">4</span>
    <div>
      <div class="fx-principle-title">Sleep by default, wake on demand</div>
      <p>Heavy runtimes rest near zero when idle behind lightweight standby proxies and wake only when admitted — keeping fans quiet, RAM free, and standby draw tiny.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">5</span>
    <div>
      <div class="fx-principle-title">Work that survives pauses</div>
      <p>Interactive requests use available surplus, battery buffers, or opted-in tariffs; batch work waits strictly for surplus. Long tasks checkpoint confirmed local state and resume cleanly after clouds pass.</p>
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
| **[Ollama](https://docs.ollama.com/faq) / [LocalAI](https://localai.io/docs/start/overview/index.html) / `llama.cpp` / MLX** | Strong runtimes for serving weights on a single always-powered machine. Fluxibri sits *in front of* native workers when solar budgets, lazy wake/sleep, and multi-device routing matter. |
| **[Home Assistant Energy](https://www.home-assistant.io/docs/energy/solar-panels/) &amp; [Assist](https://www.home-assistant.io/voice_control)** | Home Assistant visualizes meters and actuates physical relays, heaters, or wallboxes. Fluxibri consumes energy readings to govern *AI compute* — never physical electrical loads. |
| **24/7 SLA APIs &amp; multi-tenant cloud** | Out of scope by design. Workloads that cannot pause during an energy deficit belong on continuously powered server infrastructure. |
| **Cluster orchestrators &amp; web control planes** | Deliberately excluded. Small native system services, calm local clients, and inspectable loopback contracts beat fragile orchestration layers. |

You can test the full solar policy on any laptop before connecting a physical inverter: [Try the simulated solar day](index.md#try-the-energy-policy-without-models).

## Built for

<div class="fx-audience-grid">
  <div class="fx-audience-card fx-aud-home">
    <div class="fx-track-kicker">Homes &amp; Studios</div>
    <div class="fx-track-title">Solar Households</div>
    <p>A private voice, text, document, and creative assistant that explains its energy state honestly and keeps files at home.</p>
    <div class="fx-track-links"><a href="../guide/">Household guide</a> · <a href="../user-journey/">Scenarios</a></div>
  </div>
  <div class="fx-audience-card fx-aud-ops">
    <div class="fx-track-kicker">Home Fleets</div>
    <div class="fx-track-title">Local Operators</div>
    <p>Deterministic energy rules, near-zero standby footprint, native runtimes per board, and repeatable diagnostics.</p>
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

Fluxibri evolves by strengthening its seams and evidence rather than chasing model churn:

1. **Live-plant and real-room calibration:** Broaden recorded evidence on physical inverter telemetry alongside simulated solar baselines, pairing hardware rail power checks with end-to-end microphone-to-speaker drills and strict offline qualification gates for optional acoustic experiments.
2. **Sustained heterogeneous profiling:** Characterize long-context memory bounds, accelerator stability, cold-start latency, and energy per completed request (`Wh/req`) across mixed GPU, NPU, CPU, and edge nodes as local packs and runtimes mature.
3. **Evidence-driven routing and selection:** Replace guesswork with paired quality, latency, and energy evaluations on fixed reference scales, while keeping safety and destructive-action guards deterministic in code rather than in prompts.
4. **Calm native craft:** Keep provenance, live routing state, energy verdicts, and recovery actions immediately legible across terminal, desktop, and open API clients.

Current hardware measurements, evaluated packs, and formal verification suites live separately from this thesis so the core design stays timeless:
[Benchmarks &amp; model selection](benchmarks.md) · [Models &amp; hardware](models.md) · [Formal proofs (Lean 4)](invariants.md) · [Status &amp; roadmap](prd.md) · [Decisions (ADR)](decisions.md)
