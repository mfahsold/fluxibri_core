---
title: Fluxibri — Solar-Powered Local AI
description: Local AI at the rhythm of your sun — fast, private, and completely yours, pooling your own computers and scaling with live household solar power.
updated: 2026-12-27
---

<a id="fluxibri-solar-powered-local-ai-inference"></a>

<div class="fx-hero">
  <div class="fx-hero-top">
    <img class="fx-hero-emblem" src="assets/logo.svg" alt="Fluxibri Solar Hummingbird emblem" width="76" height="76">
    <div class="fx-hero-heading">
      <div class="fx-eyebrow">☀ Local AI at the Rhythm of Your Sun · Fast, Private, Yours</div>
      <h1>Private AI that knows <span>when the sun is out</span>.</h1>
    </div>
  </div>
  <p class="fx-hero-lead">
    <strong>Local AI at the rhythm of your sun — fast, private, and completely yours.</strong> Fluxibri pools the computers you already own — Mac, ROCm GPU, Jetson, Snapdragon NPU, Raspberry Pi — scaling effortlessly with live rooftop solar power while keeping every file, voice session, and creative tool on your own hardware.
  </p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#why-we-built-fluxibri">The Pitch</a>
    <a class="fx-btn fx-btn-tech" href="#architecture-and-fleet">Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="benchmarks/">Benchmarks</a>
    <a class="fx-btn fx-btn-secondary" href="#try-the-energy-policy-without-models">60-Second Demo</a>
  </div>
  <div class="fx-stats">
    <div class="fx-stat">
      <span class="fx-stat-value fx-amber">100% On Your Hardware</span>
      <span class="fx-stat-label">Private &amp; local · URL guard</span>
    </div>
    <div class="fx-stat">
      <span class="fx-stat-value fx-mint">18 Tools · 4 Skills</span>
      <span class="fx-stat-label">9 export formats + EdgeEver MCP</span>
    </div>
    <div class="fx-stat">
      <span class="fx-stat-value fx-coral">5.9 s / 8.4 s</span>
      <span class="fx-stat-label">Solar-burst draft / synth p50</span>
    </div>
    <div class="fx-stat">
      <span class="fx-stat-value">7 Lean 4 Proofs</span>
      <span class="fx-stat-label">6.1 MB gate · 0.5 MiB proxy RSS</span>
    </div>
  </div>
</div>

<div class="fx-track-grid">
  <div class="fx-track-card fx-track-everyone">
    <div class="fx-track-kicker">Everyday Use</div>
    <div class="fx-track-title">At Home &amp; In the Studio</div>
    <p>Ask, talk, research with receipts, keep living EdgeEver notebooks beside the chat, export documents, and make images, pixel art, or 3D.</p>
    <div class="fx-track-links"><a href="guide/">Household guide</a> · <a href="user-journey/">Examples</a> · <a href="vision/">Vision</a></div>
  </div>
  <div class="fx-track-card fx-track-tech">
    <div class="fx-track-kicker">Engineering</div>
    <div class="fx-track-title">Systems, Swarm &amp; Telemetry</div>
    <p>Rust Powergate on loopback, non-waking <code>WarmProbe</code>, a 3-stage solar-burst swarm, four-log telemetry, and seven Lean 4 proofs.</p>
    <div class="fx-track-links"><a href="architecture/">Architecture</a> · <a href="benchmarks/">Benchmarks</a> · <a href="models/">Models</a></div>
  </div>
</div>

![Fluxibri — Solar-Aware Local AI Overview](assets/blog/fluxibri-vision-hero.png)

## Why We Built Fluxibri

Cloud AI hides its electricity bill and ships your files somewhere else. Always-on local AI keeps a GPU warm at midnight. Fluxibri does the obvious thing: **let your roof set the pace**.

<div class="fx-solar-grid">
  <div class="fx-solar-card fx-sunny">
    <div class="fx-solar-title">☀ Sunny Hours — Full Fleet</div>
    <p>Surplus power wakes the heavy models and starts a verified solar-burst research run.</p>
  </div>
  <div class="fx-solar-card fx-clouds">
    <div class="fx-solar-title">⛅ Passing Clouds — Quiet Edge Silicon</div>
    <p>Everyday turns stay on 5–20 W NPUs and edge GPUs; heavy jobs checkpoint and wait.</p>
  </div>
  <div class="fx-solar-card fx-night">
    <div class="fx-solar-title">🌙 Low Battery — Honest Protection</div>
    <p>Refusals are explicit, retries are bounded, and nobody quietly calls a cloud provider.</p>
  </div>
</div>

## Everyday Capabilities

<div class="grid cards" markdown>

-   :material-chat-processing-outline:{ .lg .middle } **Ask, Talk &amp; Honest Answers**

    Native macOS menu-bar app, CLI, and hands-free voice. Answers carry checks for unverified URLs and explicit write-honesty guards.

    [Household guide](guide.md) · [Examples](user-journey.md) · [Talk to the house](guide.md#talk-to-the-house)

-   :material-notebook-edit-outline:{ .lg .middle } **Living EdgeEver Notebooks**

    Optional external `AGPL-3.0` workspace beside the chat (`⇄ Fluxibri`) with Keychain login, `@fluxibri:` comments, and dossier/image/3D mirroring.

    [Capabilities](features.md) · [Integration guide](integration-guide.md)

-   :material-lightning-bolt-outline:{ .lg .middle } **Solar-Burst Research &amp; Exports**

    At `>= 500 W`, public lookups run `draft -> cross-family verify -> synth` (**5.9 / 8.4 s** p50). Export to `docx`, `odt`, `rtf`, `html`, `pdf`, `xlsx`, `csv`, `svg`, or `drawio`.

    [Capabilities](features.md) · [Benchmarks](benchmarks.md)

-   :material-palette-outline:{ .lg .middle } **Media Lab: Images, Pixel Art, 3D &amp; Maps**

    Local image edits, `/cheese` portraits, print-ready 2048 px RGBA pixel art, verified `.glb` 3D exports, and offline 3D maps.

    [Media pipelines](pixelart-pipeline.md) · [Make a 3D design](guide.md#make-a-3d-design)

</div>

!!! tip "Bring your own model shelf"

    **Home Assistant** switches appliances; **Fluxibri** governs *AI compute*. **Ollama / `llama.cpp` / MLX** serve one node; Fluxibri adds solar admission, multi-host routing, lazy standby proxies, voice leases, and durable queues across them.

    Read [Vision &amp; thesis](vision.md) or [When Your AI Follows the Sun](blog/solar-aware-local-ai.md).

<div class="fx-section-break"></div>

<a id="architecture-and-fleet"></a>

## Architecture &amp; Fleet

One loopback authority, many native workers.

- **Rust Powergate (`:8091`)** decides admission, capacity, and routing: **6.1 MB peak RSS**, **3,768 rps** on `/power`, fail-closed `503`/`429`, and a Python rollback gate with 100 % parity.
- **Bare-metal standby proxies** (`workers/on-demand-rust/`) wake cold models lazily: **0.44–1.7 MiB RSS**, SSE streaming, idle reaping.
- **18 harmonized tools &amp; 4 skills** cover structured weather (`weather_forecast`), web research, notes, EdgeEver, document export in nine formats, voice, images, 3D, and system status.
- **Pluggable model abstraction:** clients request capability aliases (`fleet`, `small`, `large`, `swarm`, `vision:*`, `image:*`) — swap any local MLX, GGUF, CUDA, ROCm, or NPU pack behind Powergate's contract with zero client changes.
- **3-stage solar-burst swarm:** fast burst draft → cross-family verifier → synthesis across healthy large-tier workers; four-log telemetry in `scripts/stats.py` stays prompt-free.
- **Seven Lean 4 proof suites** pin down admission, fleet dispatch, memory, swarm, receipts, tool access, and artifact promotion.

| Platform | Pluggable native runtime | Capability role |
|---|---|---|
| **GPU server** | ROCm `llama.cpp` (GGUF) | High-throughput burst text &amp; swarm lane (concurrent 16K slots) |
| **Apple Silicon Mac** | MLX, Metal `llama.cpp`, MFLUX, XPixel, Sand3D | Multimodal text + vision, media, 3D, `fluxibri-sessiond`, Powergate |
| **Jetson Orin Nano** | CUDA `llama.cpp` (GGUF) | Compact 20 W interactive text, voice brain &amp; tool lane |
| **ThinkPad T14s** | Hexagon HTP NPU + Oryon CPU | Quiet 15 W multi-HTP NPU text &amp; CPU MoE lanes with idle handoff |
| **Raspberry Pi 5** | AX8850 NPU, Vosk, sanoTTS/Phonon, Tarkh | 5 W edge vision, ASR/TTS audio &amp; dedicated ARM64 MoE burst worker |

Measured reference packs &amp; hardware figures: [Benchmarks &amp; model selection](benchmarks.md) · [Models &amp; hardware](models.md) · [Unsloth workflow](unsloth-workflow.md) · [System invariants](invariants.md)

## Try the energy policy without models

No GPU, no downloads, no vibes.

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Stop cleanly with `make down`. [Connect a real solar meter](power-signals.md) · [Install](install.md#workstation-macos-apple-silicon)

## Open contracts, not lock-in

- **OpenAI-compatible HTTP** on `:8091`: `/v1/chat/completions`, `/v1/images/*`, `/v1/session*`, `/power`, `/channels`, `/network`, `/healthz`. [API contract](harness-contract.md)
- **Bridges:** ACP editor bridge (`fluxibri acp`), read-only Rust MCP server (`fluxibri mcp`), optional DeskDive bridge (`fluxibri desktop`), and the external EdgeEver MCP workspace (`deploy/optional/edgeever/`). [Integration guide](integration-guide.md) · [Decisions](decisions.md) · [Licenses](licenses.md)

!!! quote "House rule"

    If the sun is gone, the answer is no. That is not a missing feature; it is the product.
