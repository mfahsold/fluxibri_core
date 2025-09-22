---
title: Fluxi Kiosk — Offline Voice Business Case
summary: A conservative case for an energy‑aware, offline ordering kiosk.
updated: 2026-10-18
---

# Fluxi Kiosk — Offline Voice Business Case

A small bird greets each guest, softly and on time.

Fluxi Kiosk is a lightweight, offline‑first ordering flow powered by Fluxibri’s orchestrator and voice stack. It targets food trucks, small cafés and pop‑up stands that value resilience, privacy and predictable energy use.

## Product Snapshot

- Local stack on Raspberry Pi 5 (16 GB recommended) with optional GPU helper on LAN.
- Speech‑in/speech‑out loop: Whisper.cpp (ASR), LibreTranslate/Argos (optional), Piper (TTS).
- Queue bridging: parallel “skip‑the‑line” smartphone flow via LAN without internet.
- Energy‑aware: speech path kept responsive in Eco mode; heavy tasks defer to surplus windows.

Takeaway: A self‑reliant assistant that works where the cloud cannot.

## Customer Value

- Continuity: accepts orders during connectivity outages and festivals with poor coverage.
- Privacy: voice never leaves the venue; no third‑party transcripts.
- Cost control: stable, one‑time hardware + optional support subscription; energy draw capped by `energy budget`.

Takeaway: Predictable operations with minimal overhead.

## Economics (Conservative)

- Hardware: Pi 5 + mic/speaker enclosure + screen; reuse existing POS where possible.
- Support: Basic/Standard/Enterprise tiers per the OSS business model; training available.
- Energy: kiosk idles lean; speech path runs within Eco thresholds; batch updates scheduled for solar surplus.

Takeaway: Keep TCO low by reusing hardware and aligning updates with sunshine.

## Risks and Mitigations

- Acoustic environments: validate microphones and noise suppression on‑site.
- Thermal limits: ensure airflow in kiosks; monitor via simple Grafana panels.
- Language coverage: ship minimal models by default; allow curated upgrades.

Takeaway: Field checklists and small pilot kits reduce surprises.

## Roadmap Fit

- Today: offline speech loop, local retrieval, Honey Badger modes, Wake‑on‑LAN.
- Next: QoS governor for peak queues, tokens‑per‑joule dashboards, policy prompts to defer heavy tasks.

Takeaway: Start useful, grow carefully with operator feedback.

