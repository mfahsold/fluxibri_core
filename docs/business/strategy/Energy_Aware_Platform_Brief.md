---
title: Energy‑Aware Platform Brief
summary: Business value of PV/battery forecasting, energy‑adaptive AI modes, and budget APIs.
updated: 2026-10-18
---

# Energy‑Aware Platform Brief

A sun‑hungry hummingbird plans each wingbeat before it flies.

Fluxibri aligns AI service quality with local renewable energy. By forecasting PV output and battery state, the platform schedules and scales workloads to respect a power budget—delivering useful answers without over‑drawing the grid.

## What Fluxibri Measures and Predicts

- PV production and battery SoC via inverter/smart‑meter sensors (`pv_w`, `battery_soc`).
- Local context (time, weather forecasts, recurring load patterns) to estimate a near‑term energy envelope.
- Operator limits: a global power budget and mode preferences (Eco, Balanced, Performance).

Takeaway: A lightweight forecast sets the guard‑rails for each job.

## How Services Adapt

- Mode control: Eco prefers small models and CPU paths; Balanced opens standard GPU workers; Performance can wake sleeping high‑end nodes via Wake‑on‑LAN when surplus is expected.
- Availability: non‑urgent jobs (batch extraction, fine‑tunes, updates) shift to sunny windows; critical assistants remain available in a lean mode.
- Quality: model size, quant level and device placement adapt to stay within the budget.

Takeaway: The same request gets a fit‑for‑power answer instead of failing or draining batteries.

## Operator Controls

- CLI budget: `fluxibri energy budget --set <value>` updates the global cap; `energy mode` switches Eco/Balanced/Performance.
- Policy hooks (roadmap): a simple policy engine and QoS governor to prioritise sessions, protect SLAs, and surface defer/continue choices to users when energy is scarce.
- Observability (roadmap): tokens‑per‑joule and discharge slope as plain Prometheus metrics.

Takeaway: Operators steer with two simple levers; deeper policy stays optional.

## Example: Fluxi Kiosk (Offline)

One Pi 5 anchors speech services on‑site: Whisper.cpp for ASR, LibreTranslate/Argos for translation, Piper for TTS. The kiosk runs fully offline and leans on Fluxibri’s orchestrator for model lifecycle and energy‑aware prioritisation. During cloudy hours, speech remains responsive while heavy background tasks defer to the next surplus window.

Takeaway: Practical value on modest hardware—no cloud, predictable power use.

## Evidence and Caution

Pilot projects suggest self‑consumption improves when workloads shift into solar windows (e.g., from ~20% without control to materially higher levels with forecasting and scheduling). Results depend on site and hardware; we avoid guarantees until broader trials conclude.

Takeaway: The principle is sound; we publish measured gains as datasets mature.

## Business Implications

- Differentiation: energy‑adaptive orchestration focuses on useful outcomes under local constraints.
- Monetisation: services‑first (support, enablement, update packs). The core remains Apache‑2.0; no paywalled critical features.
- Partnerships: home‑energy vendors and installers benefit from predictable, offline AI workloads that respect storage limits.

Takeaway: We sell reliability and stewardship; partners gain stable, power‑aware AI on site.

