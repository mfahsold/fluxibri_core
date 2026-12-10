---
title: Solar-aware, self-hosted AI assistant
description: Fluxibri runs local AI for voice, text, and scheduled tasks. Powergate uses solar surplus and battery policy to route requests on your own hardware.
updated: 2026-12-10
---

# Fluxibri, a solar-aware local AI assistant

Fluxibri is an open-source, self-hosted AI assistant for voice, text, and
scheduled work on household hardware. **Powergate** uses photovoltaic
generation, household load, and battery policy to decide when local inference
can run and which model fits the available power. Fluxibri uses local model
servers throughout. [Source code](https://github.com/mfahsold/fluxibri_core)

```text
   sun / PV ──► energy meter ──► Powergate ──► the model that fits the surplus
   house load ─►   (JSON)        (decision)     (Mac · Jetson · T14s · Pi)
   battery   ─►                                or: no answer, and why
```

## What can Fluxibri do?

- **Local voice and text.** Use the terminal menu, the macOS menu bar, or
  `fluxibri voice`. Günther is the default German voice persona. The voice
  pipeline connects separate speech recognition, language model, and
  speech synthesis workers. [Household guide](guide.md)
- **Research and save notes.** Ask for a named dossier, report, or comparison.
  Fluxibri can save sources and the confirmed filename, then pick up where it
  left off when you switch between text and voice in the same profile.
  [Resume research and writing](operations.md#resume-research-and-writing-in-text-or-voice)
- **Wait for solar surplus.** Queue background work for a suitable power
  window. Applications can also use the OpenAI-compatible text and vision
  endpoints or the ACP bridge. [Harness contract](harness-contract.md) ·
  [ACP bridge](harness-acp-bridge.md)

## How does power-aware routing work?

Powergate subtracts household use, battery charging, and a reserve from
solar production. Interactive text can use an allowed battery buffer. Voice
sessions and queued work require their own surplus thresholds. In normal
operation, missing or stale measurements cause a refusal. A refusal includes
a reason and retry guidance. [Power signals and thresholds](power-signals.md)

## Where does it run?

The reference setup uses Apple Silicon for workstation inference and
orchestration. Optional workers include NVIDIA Jetson, Raspberry Pi 5, and
a ThinkPad T14s with a Hexagon NPU. Model weights are installed separately.
Web research can contact a configured search service while model inference
runs locally. [Architecture](architecture.md) · [Tested model packs](models.md)

## Quickstart

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
./install.sh                 # local install
make verify-local            # host-independent checks
make up                      # plant + gate for a local try
curl -s localhost:8091/power  # the gate's opinion
```

The gate requires Python 3.9 or later. Installation and model requirements
depend on the host. The simulator lets you try the energy decisions before
connecting a meter. [Installation by host](install.md)

## Where to go next

- [Household guide](guide.md) - no technical background needed
- [Installation](install.md) - Mac, Jetson, T14s, Pi, or a fresh machine
- [Architecture](architecture.md) - components, flows, host roles, ports
- [Models & measurements](models.md) - what runs where, and how fast it really is
- [Power signals](power-signals.md) - the meter's JSON contract
- [Operations](operations.md) - diagnostics, logs, services
- [Decisions](decisions.md) - why the plant has its current shape
- [Documentation sitemap](https://mfahsold.github.io/fluxibri_core/sitemap.xml) - canonical documentation URLs

## Status

The project source code is under the MIT license. Separate runtimes and
model artifacts carry their own terms. Published measurements identify the
tested host, model pack, and runtime. [Licenses](licenses.md) ·
[Models and measurements](models.md)
