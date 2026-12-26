---
title: Fluxibri — Solar-Powered Local AI
description: Private AI on your own computers, governed by live household solar power and battery reserve.
updated: 2026-12-26
---

<a id="fluxibri-solar-powered-local-ai-inference"></a>

<div class="fx-hero">
  <div class="fx-hero-top">
    <img class="fx-hero-emblem" src="assets/logo.svg" alt="Fluxibri Solar Hummingbird emblem" width="76" height="76">
    <div class="fx-hero-heading">
      <div class="fx-eyebrow">☀ Solar-Aware Local AI · 100% On Your Hardware</div>
      <h1>Private AI that knows <span>when the sun is out</span>.</h1>
    </div>
  </div>
  <p class="fx-hero-lead">
    <strong>Fluxibri</strong> runs your models on the machines you already own — Mac, ROCm GPU, Jetson, Snapdragon NPU, Raspberry Pi — and lets live household solar power decide what wakes up. <strong>No cloud fallback. No subscription. No pretending the electricity is free.</strong>
  </p>
  <div class="fx-actions">
    <a class="fx-btn fx-btn-primary" href="#why-we-built-fluxibri">The Pitch</a>
    <a class="fx-btn fx-btn-tech" href="#architecture-and-fleet">Architecture</a>
    <a class="fx-btn fx-btn-secondary" href="benchmarks/">Benchmarks</a>
    <a class="fx-btn fx-btn-secondary" href="#try-the-energy-policy-without-models">60-Second Demo</a>
  </div>
  <div class="fx-stats">
    <div class="fx-stat">
      <span class="fx-stat-value fx-amber">0 Cloud Calls</span>
      <span class="fx-stat-label">Fail-closed privacy + URL guard</span>
    </div>
    <div class="fx-stat">
      <span class="fx-stat-value fx-mint">17 Tools · 4 Skills</span>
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
- **17 harmonized tools &amp; 4 skills** cover web research, notes, EdgeEver, document export in nine formats, voice, images, 3D, and system status.
- **3-stage solar-burst swarm:** `rocm` draft → cross-family verifier → `rocm` synth; four-log telemetry in `scripts/stats.py` stays prompt-free.
- **Seven Lean 4 proof suites** pin down admission, fleet dispatch, memory, swarm, receipts, tool access, and artifact promotion.

| Platform | Native lane | What it does |
|---|---|---|
| **GPU server** | ROCm 7.2.4 `llama.cpp` | `qwen3.5-9b-unimerge` Q8_0 on RX 7900 XT, two 16K slots |
| **Apple Silicon Mac** | Unsloth MLX, Metal, MFLUX, Sand3D | Text/vision, media, 3D, `fluxibri-sessiond`, Powergate |
| **Jetson Orin Nano** | CUDA `llama.cpp` | `qwen3.5-2b-unimerge`, 20 W budget |
| **ThinkPad T14s** | Hexagon NPU + Oryon CPU | `4B`/`9B` NPU lanes and `Qwen4-35B-A3B` MoE |
| **Raspberry Pi 5** | AX8850 vision, Vosk, sanoTTS/Phonon, Tarkh | 5 W vision, German ASR, TTS, and a 35B MoE worker |

[Benchmarks &amp; model selection](benchmarks.md) · [Models &amp; hardware](models.md) · [Unsloth workflow](unsloth-workflow.md) · [System invariants](invariants.md)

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
