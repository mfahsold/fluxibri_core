---
title: Solar-powered local AI inference
description: Run AI on your own hardware with Fluxibri. Its open-source gateway routes text, vision, and voice requests based on available solar power and local workers.
updated: 2026-12-11
---

# Fluxibri — solar-powered local AI inference

Fluxibri runs AI on your own hardware and uses your household's solar surplus
to decide when to run it. Its open-source gateway, **Powergate**, routes each
request to an available local model server that fits the task and energy
budget. Use the included text and voice assistant, or connect an existing
OpenAI-compatible application for text and vision.

[Try the solar simulator](#quickstart) · [Install Fluxibri](install.md) ·
[Integrate an application](harness-contract.md) ·
[Source code on GitHub](https://github.com/mfahsold/fluxibri_core)

```text
energy readings + model request → Powergate → eligible local worker
                                            ↘ refusal with retry guidance
```

## How does power-aware routing work?

Powergate subtracts household use, battery charging, and a reserve from
measured solar production. A queued task such as summarizing your notes can
run when there is enough surplus and an eligible worker has a free slot.
Powergate checks again on the next request, so work can wait when household
demand rises.

Interactive text can use an allowed battery buffer or an explicitly enabled
cheap tariff. Voice and background work have their own surplus thresholds.
If the energy reading is missing, invalid, or too old, Powergate refuses
the request and explains why. [Power signals and thresholds](power-signals.md)

## Use Fluxibri

- **Local voice and text.** Use the terminal menu, the macOS menu bar, or
  `fluxibri voice`. Günther is the default German voice persona. The voice
  pipeline connects separate speech recognition, language model, and
  speech synthesis workers. [Household guide](guide.md)
- **Research and save notes.** Ask for a named dossier, report, or comparison.
  Continue from the confirmed source or saved note when you switch between text
  and voice in the same profile. Review the note from its saved conversation.
  [Resume research and writing](operations.md#resume-research-and-writing-in-text-or-voice)
- **Queue work for solar surplus.** The harness waits for a suitable power
  window and reports the results. [Household guide](guide.md#tasks-for-later)

## Integrate a client or worker

Send text and vision requests through OpenAI-compatible HTTP, check
`GET /power`, or connect an editor over ACP. Pi is the reference agent
harness. Model servers run on their own devices. The operator declares
their capabilities in the channel table.
[Harness contract](harness-contract.md) · [ACP bridge](harness-acp-bridge.md)

## Where does it run?

The reference setup uses Apple Silicon for workstation inference and
routing. Optional workers include NVIDIA Jetson, Raspberry Pi 5, and
a Snapdragon ThinkPad. Separate devices can serve different requests or
stages of a voice turn. Model weights are installed separately. Web research
can contact external search providers and websites. Model inference stays
local. [Architecture](architecture.md) · [Models and measurements](models.md)

## Quickstart

Try the gateway on a machine without running Fluxibri services. You need
Git, Make, curl, and Python 3.9 or later. A solar installation and model
weights are unnecessary for this example.

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
make down
```

The `/power` response shows the admission decision for the simulated reading.
To generate a model response, set up and start a local model worker.
[Installation by host](install.md)

## Where to go next

- [Household guide](guide.md) - no technical background needed
- [Installation](install.md) - Mac, Jetson, T14s, Pi, or a fresh machine
- [Architecture](architecture.md) - components, flows, host roles, ports
- [Models & measurements](models.md) - what runs where, and how fast it really is
- [Power signals](power-signals.md) - the meter's JSON contract
- [Operations](operations.md) - diagnostics, logs, services
- [Vision](vision.md) and [Product requirements](prd.md) - direction and acceptance criteria
- [Decisions](decisions.md) - recorded architectural choices
- [Documentation sitemap](https://mfahsold.github.io/fluxibri_core/sitemap.xml) - canonical documentation URLs

## Status

Published measurements identify the host, model pack, and runtime.
Check the acceptance evidence for the distinction between simulated power
and real plant operation. The project source uses the MIT license.
[Acceptance evidence](operations.md#acceptance-evidence) · [Licenses](licenses.md)
