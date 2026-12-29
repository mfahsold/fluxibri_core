---
title: "Vision & Principles"
description: "Why Fluxibri focuses on energy-aware local AI admission and bare-metal heterogeneous inference behind open contracts — governed by local solar and ubiquitous green grid surplus."
updated: 2026-12-29
---

<div class="fx-page-hero">
  <div class="fx-eyebrow">Vision &amp; Principles</div>
  <h1>Energy-aware local AI infrastructure — powered by <span>renewable surplus</span>.</h1>
  <p>Fluxibri focuses on what generic agent frameworks leave out: a single fail-closed energy admission gateway and bare-metal heterogeneous inference bindings across everyday affordable hardware, exposed through open local contracts so any client or harness plugs in cleanly.</p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#design-principles">Design Principles</a>
    <a class="fx-btn fx-btn-tech" href="../architecture/">Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="../guide/">Household Guide</a>
  </div>
</div>

## The thesis

There is no shortage of generic agent harnesses, prompt loops, and multi-agent frameworks. Almost all of them inherit two data-center assumptions: **infinite flat-rate electricity** and **uniform, expensive server racks**. That forces a false choice between permanent cloud rent and $5,000 always-on monoliths. Neither fits real households, small labs, or renewable energy systems.

<div class="fx-solar-grid">
  <div class="fx-solar-card fx-sunny">
    <div class="fx-solar-title">1. Energy-aware admission &amp; routing (Powergate)</div>
    <p>Clean power arrives in waves: midday rooftop or balcony solar, charged home batteries, and windy, negative-price green grid windows at night. Powergate makes live energy, reserve, and tariff signals a first-class, fail-closed scheduling authority on loopback <code>:8091</code> — with zero cloud fallback, working with or without your own roof.</p>
  </div>
  <div class="fx-solar-card fx-clouds">
    <div class="fx-solar-title">2. Bare-metal heterogeneous bindings &amp; open contracts</div>
    <p>Everyday affordable hardware — a quiet edge board on a shelf, an NPU laptop, a compact CUDA node, an Apple Silicon workstation, and an on-demand discrete GPU — cooperates behind lightweight <code>fluxibri-on-demand</code> standby proxies and standard local contracts (<code>:8091/v1</code>, <code>/power</code>, <code>/channels</code>, session sockets, MCP, ACP). External harnesses connect directly via <code>model="fleet"</code> without bloating Fluxibri Core.</p>
  </div>
</div>

Instead of pretending a home is a cloud rack — or building yet another monolithic agent stack — **Fluxibri treats hardware composition and live renewable energy as first-class scheduling inputs**. A caller asks once for a capability; Powergate checks live energy, privacy boundaries, and active capacity to decide *whether* and *where* work runs right now, or returns an explicit `Retry-After` refusal so durable work can wait for the next surplus window.

## Three-tier focus boundary

Fluxibri stays lean by separating its core infrastructure moat from its reference clients and optional extras:

| Tier | Scope | Direction |
|---|---|---|
| **Tier 1 — Core Layer** *(Primary Investment)* | Powergate (`rust-gate/` + `powergate/`), `/energy` renewable signals, `fluxibri-on-demand` standby proxies, native heterogeneous worker bindings &amp; host deploy profiles, core Lean 4 proofs (`Powergate`, `FleetDispatch`), placement &amp; `Wh/req` accounting | Primary investment — strict Rust↔Python parity, fail-closed guarantees, and hardware-measured efficiency. |
| **Tier 2 — Lean Reference Layer** *(Keep Minimal &amp; Stable)* | OpenAI, energy, session, MCP, and ACP contracts; `fluxibri-sessiond`; minimal CLI, Voice, and macOS Desktop clients; bounded household tools and pure idempotent `harness/turn_budget.py` | Maintain cleanly as a calm reference deployment without expanding into a general-purpose agent framework. |
| **Tier 3 — Frozen Optional Integrations &amp; BYO Harness** | External agent/coding frameworks connect directly over `:8091/v1` (`model="fleet"`). Optional studio/household extras (Media/PixelArt, 3D, EdgeEver, Local Maps, local multi-agent swarm) | Frozen optional integrations outside the core mission (candidates for external extraction); Powergate's `fleet`/`swarm` routing alias remains Tier 1. |

## Design principles

<div class="fx-principle-grid">
  <div class="fx-principle-card">
    <span class="fx-principle-num">1</span>
    <div>
      <div class="fx-principle-title">One decision authority</div>
      <p>A single loopback energy gateway owns admission, capacity, and routing across solar, battery, burst, and green-grid signals. Every app, voice session, editor bridge, external harness, and background queue respects its verdict — never inventing a second policy.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">2</span>
    <div>
      <div class="fx-principle-title">Fail closed, degrade explicitly</div>
      <p>Missing telemetry, low reserves, invalid inputs, or busy slots return a clear machine-readable reason and bounded retry window — never a silent cloud route, hidden queue, or unannounced model downgrade.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">3</span>
    <div>
      <div class="fx-principle-title">Open seams, bring your own harness</div>
      <p>Models, accelerators, speech stages, tools, external coding harnesses, and native UIs connect across standard local contracts (<code>:8091/v1</code>, <code>/power</code>, <code>/channels</code>, session sockets, MCP, ACP). Any worker or client swaps independently without rewriting the core.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">4</span>
    <div>
      <div class="fx-principle-title">Sleep by default, wake on demand</div>
      <p>Quiet edge silicon handles everyday turns while heavier native workers rest near zero watts behind bare-metal <code>fluxibri-on-demand</code> proxies and wake only when admitted — keeping fans silent, RAM free, and discovery probes strictly passive.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">5</span>
    <div>
      <div class="fx-principle-title">Work that survives pauses</div>
      <p>Interactive requests use available surplus, battery buffers, or opted-in tariffs; batch research, benchmarks, and future consolidation wait strictly for verified renewable surplus — daytime solar or windy green-grid windows — checkpointing confirmed state across pauses.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">6</span>
    <div>
      <div class="fx-principle-title">Private, measured, and verified</div>
      <p>Conversations, documents, voice audio, and memory remain on your hardware unless you explicitly request web lookup. Core invariants carry Lean 4 proofs, and published numbers always state host, workload, concurrency, and power source.</p>
    </div>
  </div>
</div>

<a id="where-fluxibri-fits"></a>

## Where Fluxibri fits

| Ecosystem / Need | Role Compared to Fluxibri |
|---|---|
| **External agent &amp; coding harnesses** | Point any OpenAI-compatible agent or coding tool at `http://127.0.0.1:8091/v1` with `model="fleet"`. Fluxibri governs energy admission, standby wake/sleep, and heterogeneous dispatch instead of competing as another agent framework. |
| **[Ollama](https://docs.ollama.com/faq) / [LocalAI](https://localai.io/docs/start/overview/index.html) / `llama.cpp` / MLX** | Strong runtimes for serving weights on a single always-powered machine. Fluxibri sits *in front of* bare-metal native workers when renewable budgets, passive standby, and composed multi-device routing matter. |
| **[Home Assistant Energy](https://www.home-assistant.io/docs/energy/solar-panels/) &amp; [Assist](https://www.home-assistant.io/voice_control)** | Home Assistant visualizes meters and actuates physical relays, heaters, or wallboxes. Fluxibri consumes solar and tariff signals to govern *AI compute* — never physical electrical loads. |
| **24/7 SLA APIs &amp; multi-tenant cloud** | Out of scope by design. Workloads that cannot pause during an energy deficit belong on continuously powered server infrastructure. |
| **Cluster orchestrators &amp; web control planes** | Deliberately excluded. Small native system services, calm local clients, and inspectable loopback contracts beat fragile orchestration layers. |

You can test the full energy policy on any laptop before connecting a physical inverter or dynamic tariff feed: [Try the simulated solar day](index.md#try-the-energy-policy-without-models).

## Built for

<div class="fx-audience-grid">
  <div class="fx-audience-card fx-aud-home">
    <div class="fx-track-kicker">Homes, Renters &amp; Labs</div>
    <div class="fx-track-title">Solar &amp; Green-Grid Households</div>
    <p>Private voice, text, and local-document workflows running on rooftop solar, balcony PV, or clean grid windows with every file kept at home.</p>
    <div class="fx-track-links"><a href="../guide/">Household guide</a> · <a href="../user-journey/">Scenarios</a></div>
  </div>
  <div class="fx-audience-card fx-aud-ops">
    <div class="fx-track-kicker">Home Fleets</div>
    <div class="fx-track-title">Bare-Metal Local Operators</div>
    <p>Deterministic energy rules, near-zero standby footprint, native bindings across affordable mixed silicon, and repeatable diagnostics.</p>
    <div class="fx-track-links"><a href="../install/">Install</a> · <a href="../operations/">Operations</a></div>
  </div>
  <div class="fx-audience-card fx-aud-tech">
    <div class="fx-track-kicker">Integrations</div>
    <div class="fx-track-title">Harness &amp; Tool Builders</div>
    <p>OpenAI-compatible HTTP (<code>model="fleet"</code>), live energy verdicts, declarative channel metadata, and local socket/MCP/ACP contracts behind one stable authority.</p>
    <div class="fx-track-links"><a href="../harness-contract/">API contract</a> · <a href="../integration-guide/">Integration guide</a></div>
  </div>
</div>

## Engineering direction (M1–M4)

Fluxibri evolves by strengthening its energy inputs, bare-metal seams, and hardware evidence in four deliberate milestones rather than chasing model churn or agent bloat:

1. **M1 — Hardened Energy-Aware Core &amp; Hygiene *(Active / Completing)*:** Lock down Rust↔Python Powergate parity (passive `/v1/models`, pre-proxy chat validation, declarative channel metadata, `/power["burst"]`), close P0/P1 security and resource-leak findings, ship lean `.gitattributes` edge exports, keep turn hygiene pure (`harness/turn_budget.py`), and polish the native reference UI.
2. **M2 — Ubiquitous Renewable Grid Signals (`/energy` v2, *Next Primary Milestone*):** Extend `/energy` and Powergate policy with fail-closed `grid_renewable_pct`, `grid_co2_g_kwh`, and `surplus_price_eur_kwh` via a tiny bare-metal Rust exporter + stdlib Python reference (Fraunhofer Energy-Charts, SMARD, aWATTar, optional local `evcc`), paired with real-inverter and hardware-rail `Wh/req` calibration.
3. **M3 — Bare-Metal Hardware Qualification &amp; Fleet Efficiency:** Measure sustained 5-node `Wh/req`, thermal bounds, cold-start latency, and memory ceilings across GPU, NPU, Apple Silicon, and edge CPU nodes; qualify unified model hot-swap and offline regression gates; harden selectively where ROI is measured.
4. **M4 — Deferred Horizon *(Post-M2/M3)*:** After Tier-1 energy signals and hardware qualification are proven, revisit hybrid verifiable + `sqlite-vec` associative memory, calibrated `logprobs` confidence escalation (`routing-calibration.json`), and Surplus-Nap LoRA cartridges (`llama-server /lora-adapters` + atomic epoch snapshots) while keeping safety and tool guards strictly deterministic in code.

Current hardware measurements, evaluated packs, milestone acceptance gates, and formal verification suites live separately from this thesis so the core design stays timeless:
[Benchmarks &amp; model selection](benchmarks.md) · [Models &amp; hardware](models.md) · [Formal proofs (Lean 4)](invariants.md) · [Status &amp; milestones (PRD)](prd.md#milestone-plan-m1-m4) · [Decisions (ADR)](decisions.md)
