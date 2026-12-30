---
title: "Vision & Principles"
description: "Why Fluxibri focuses on energy-aware local AI admission and bare-metal heterogeneous inference behind open contracts, governed by local solar and green grid surplus."
updated: 2026-12-30
---

<div class="fx-page-hero">
  <div class="fx-eyebrow">Vision &amp; Principles</div>
  <h1>Energy-aware local AI infrastructure, powered by <span>renewable surplus</span>.</h1>
  <p>Fluxibri focuses on what generic agent frameworks leave out: one fail-closed energy admission gateway and bare-metal local workers across everyday hardware. Everything sits behind open local contracts so any client plugs in cleanly.</p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#design-principles">Design Principles</a>
    <a class="fx-btn fx-btn-tech" href="../architecture/">Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="../guide/">Household Guide</a>
  </div>
</div>

## The thesis

There is no shortage of generic agent frameworks and prompt loops. Almost all of them assume **infinite flat-rate electricity** and **uniform, expensive server racks**. That forces a false choice between permanent cloud rent and $5,000 always-on monoliths. Neither fits real households, small labs, or renewable energy systems.

<div class="fx-solar-grid">
  <div class="fx-solar-card fx-sunny">
    <div class="fx-solar-title">1. Energy-aware admission &amp; routing (Powergate)</div>
    <p>Clean power arrives in waves: midday rooftop or balcony solar, charged home batteries, and windy, negative-price green grid windows at night. Powergate makes live energy, reserve, and tariff signals a fail-closed authority on loopback <code>:8091</code> with zero cloud fallback, with or without your own roof.</p>
  </div>
  <div class="fx-solar-card fx-clouds">
    <div class="fx-solar-title">2. Bare-metal workers &amp; open contracts</div>
    <p>Quiet edge boards, NPU laptops, compact CUDA nodes, Apple Silicon Macs, and on-demand GPUs cooperate behind lightweight <code>fluxibri-on-demand</code> standby proxies. Standard local contracts (<code>:8091/v1</code>, <code>/power</code>, <code>/channels</code>, session sockets, MCP, ACP) let external tools connect via <code>model="fleet"</code> without bloating Fluxibri Core.</p>
  </div>
</div>

Fluxibri does not treat a home like a cloud rack or build another monolithic agent stack. It makes hardware composition and live renewable power scheduling inputs. A caller asks once for a capability. Powergate checks live energy, privacy boundaries, and active capacity to decide *whether* and *where* work runs right now. When power is tight, it returns an explicit `Retry-After` refusal so durable work waits for the next surplus window.

## Three-tier focus boundary

Fluxibri stays lean by separating its core infrastructure from its reference clients and frozen optional extras.

<figure class="fx-visual-figure fx-diagram" markdown>
![Three-Tier Scope Boundary](assets/diagrams/three-tier-boundary.svg){ loading=lazy }

<figcaption>Tier 1 holds the core energy gateway, exporter, proxies, and proofs. Tier 2 stays lean and stable. Tier 3 welcomes external harnesses and freezes vertical extras.</figcaption>
</figure>

| Tier | Scope | Direction |
|---|---|---|
| **Tier 1 (Core layer)** *(primary investment)* | Single Rust Powergate (`rust-gate/`), `/energy` v2 renewable signals and bare-metal Rust grid exporter (`bridges/energy-exporter-rust/`), `fluxibri-on-demand` standby proxies, native worker bindings and host deploy profiles, core Lean 4 proofs (`Powergate`, `FleetDispatch`), placement and `Wh/req` accounting | Primary investment: single-authority Rust reliability, fail-closed guarantees, and hardware-measured efficiency. |
| **Tier 2 (Lean reference layer)** *(keep minimal and stable)* | OpenAI, energy, session, MCP, and ACP contracts, `fluxibri-sessiond`, minimal CLI, Voice, and macOS desktop clients, stdlib document readers and exports, pure idempotent `harness/turn_budget.py` | Maintain cleanly as a calm reference deployment without expanding into a general-purpose agent framework. |
| **Tier 3 (Frozen optional extras &amp; BYO client)** | External agent or coding tools connect directly over `:8091/v1` (`model="fleet"`). Optional studio and household extras (Photo Booth / PixelArt, 3D, EdgeEver, Local 3D Maps, local multi-agent swarm) | Frozen optional integrations outside the core mission and candidates for external extraction. Powergate's `fleet`/`swarm` routing alias remains Tier 1. |

## Design principles

<div class="fx-principle-grid">
  <div class="fx-principle-card">
    <span class="fx-principle-num">1</span>
    <div>
      <div class="fx-principle-title">One decision authority</div>
      <p>A single loopback energy gateway owns admission, capacity, and routing across solar, battery, burst, and green-grid signals. Every app, voice session, editor bridge, external client, and queue follows its verdict instead of inventing a second policy.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">2</span>
    <div>
      <div class="fx-principle-title">Fail closed, degrade explicitly</div>
      <p>Missing telemetry, low reserves, invalid inputs, or busy slots return a machine-readable reason and bounded retry window. Fluxibri never falls back silently to a cloud route, hidden queue, or weaker model.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">3</span>
    <div>
      <div class="fx-principle-title">Open seams, bring your own client</div>
      <p>Models, accelerators, speech stages, tools, and UIs share open local contracts (<code>:8091/v1</code>, <code>/power</code>, <code>/channels</code>, session sockets, MCP, ACP). Swap any worker or client without rewriting the core.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">4</span>
    <div>
      <div class="fx-principle-title">Sleep by default, wake on demand</div>
      <p>Quiet edge silicon handles everyday turns while heavier native workers rest near zero watts behind bare-metal <code>fluxibri-on-demand</code> proxies. They wake only when admitted, keeping fans quiet, RAM free, and discovery probes strictly passive.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">5</span>
    <div>
      <div class="fx-principle-title">Work that survives pauses</div>
      <p>Interactive turns can use surplus, battery buffers, or opted-in green or cheap tariffs. Batch research, benchmarks, and future consolidation wait strictly for verified renewable surplus and checkpoint confirmed state across pauses.</p>
    </div>
  </div>
  <div class="fx-principle-card">
    <span class="fx-principle-num">6</span>
    <div>
      <div class="fx-principle-title">Private, measured, and honest</div>
      <p>Conversations, documents, voice audio, and memory stay on your hardware unless you explicitly ask for web lookup. Core invariants carry Lean 4 proofs (verified locally with <code>make verify-lean</code>), numbers state host and power source, and open paths stay marked open.</p>
    </div>
  </div>
</div>

<a id="where-fluxibri-fits"></a>

## Where Fluxibri fits

| Ecosystem or need | Role compared to Fluxibri |
|---|---|
| **External agent &amp; coding clients** | Point any OpenAI-compatible agent or coding tool at `http://127.0.0.1:8091/v1` with `model="fleet"`. Fluxibri governs energy admission, standby wake/sleep, and mixed-device dispatch instead of competing as another agent framework. |
| **[Ollama](https://docs.ollama.com/faq) / [LocalAI](https://localai.io/docs/start/overview/index.html) / `llama.cpp` / MLX** | Strong runtimes for serving weights on one always-powered machine. Fluxibri sits *in front of* bare-metal native workers when renewable budgets, passive standby, and multi-device routing matter. |
| **[Home Assistant Energy](https://www.home-assistant.io/docs/energy/solar-panels/) &amp; [Assist](https://www.home-assistant.io/voice_control)** | Home Assistant visualizes meters and switches physical relays, heaters, or wallboxes. Fluxibri reads solar and tariff signals to govern *AI compute* only, never physical electrical loads. |
| **24/7 SLA APIs &amp; multi-tenant cloud** | Out of scope by design. Workloads that cannot pause during an energy deficit belong on continuously powered server infrastructure. |
| **Cluster orchestrators &amp; web control planes** | Deliberately excluded. Small native system services, calm local clients, and inspectable loopback contracts beat fragile orchestration layers. |

You can test the full energy policy on any laptop before connecting a physical inverter or dynamic tariff feed: [Try the simulated solar day](index.md#try-the-energy-policy-without-models).

## Built for

<div class="fx-audience-grid">
  <div class="fx-audience-card fx-aud-home">
    <div class="fx-track-kicker">Homes, renters &amp; labs</div>
    <div class="fx-track-title">Solar &amp; green-grid households</div>
    <p>Private voice, text, and local documents on rooftop solar, balcony PV, or clean grid windows with every file kept at home.</p>
    <div class="fx-track-links"><a href="../guide/">Household guide</a> · <a href="../user-journey/">Scenarios</a></div>
  </div>
  <div class="fx-audience-card fx-aud-ops">
    <div class="fx-track-kicker">Home fleets</div>
    <div class="fx-track-title">Bare-metal local operators</div>
    <p>Deterministic energy rules, near-zero standby footprint, native bindings across affordable mixed silicon, and repeatable diagnostics.</p>
    <div class="fx-track-links"><a href="../install/">Install</a> · <a href="../operations/">Operations</a></div>
  </div>
  <div class="fx-audience-card fx-aud-tech">
    <div class="fx-track-kicker">Integrations</div>
    <div class="fx-track-title">Client &amp; tool builders</div>
    <p>OpenAI-compatible HTTP (<code>model="fleet"</code>), live energy verdicts, and local socket, MCP, and ACP contracts.</p>
    <div class="fx-track-links"><a href="../harness-contract/">API contract</a> · <a href="../integration-guide/">Integration guide</a></div>
  </div>
</div>

## Engineering direction (M1-M4)

Fluxibri advances in four milestones focused on energy inputs, bare-metal seams, and measured evidence:

1. **M1: Hardened energy-aware core &amp; hygiene *(completed 2026-12-30)*.** Consolidated onto the single-authority Rust Powergate with passive `/v1/models`, pre-proxy chat validation, declarative channel tags, `/power["burst"]`, and `X-Fluxibri-Trace` token telemetry. Fixed P0/P1 security and leak bugs, trimmed `.gitattributes` edge exports, and shipped `harness/turn_budget.py`, `DESIGN.md`, and the refreshed native macOS UI.
2. **M2: Ubiquitous renewable grid signals (`/energy` v2, *software complete, live hardware measurements open*).** Extended `/energy` and Rust Powergate with fail-closed `grid_renewable_pct`, `grid_co2_g_kwh`, `surplus_price_eur_kwh`, a CO₂ veto, and Lean 4 policy theorems. Shipped the single bare-metal Rust exporter (`bridges/energy-exporter-rust/`, `fluxibri-energy-exporter`, ~1.2 MiB stripped) for Fraunhofer Energy-Charts, SMARD, aWATTar, and local `evcc`. Live real-meter `POWERGATE_MODE=on`, hardware-rail `Wh/req`, and automated `lake` / `make verify-lean` CI checks remain open to close M2.
3. **M3: Bare-metal hardware qualification &amp; fleet efficiency *(planned)*.** Measure sustained 5-node `Wh/req`, thermal bounds, cold-start latency, and memory ceilings across GPU, NPU, Apple Silicon, and edge CPU nodes. Qualify unified model hot-swap, offline regression gates (including the German turn-detection gate `scripts/bench_turn_detection.py`), and selective bare-metal hardening backed by measured ROI.
4. **M4: Deferred horizon *(post-M2/M3)*.** After Tier-1 energy signals and hardware qualification pass, revisit hybrid verifiable + `sqlite-vec` associative memory, calibrated `logprobs` escalation (`routing-calibration.json`), and Surplus-Nap LoRA cartridges (`llama-server /lora-adapters` + atomic epoch snapshots). Safety and tool guards stay deterministic in code.

Hardware measurements, evaluated packs, milestone gates, and formal proofs live separately so this thesis stays readable.
Explore [Benchmarks &amp; model selection](benchmarks.md), [Models &amp; hardware](models.md), [Formal proofs (Lean 4)](invariants.md), [Status &amp; milestones (PRD)](prd.md#milestone-plan-m1-m4), and [Decisions (ADR)](decisions.md).
