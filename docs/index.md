---
title: Fluxibri — local AI that works around solar power
description: Run AI on your own computers. Talk to a local assistant, queue a job for solar surplus, or try Fluxibri's energy decisions without downloading a model.
updated: 2026-12-16
---

<a id="fluxibri-solar-powered-local-ai-inference"></a>

# Fluxibri — solar-powered local AI

Fluxibri lets your own computers run AI when your home has power to spare.
Ask by voice or text, or queue a job that can wait for the next stretch of
sunshine. **Powergate** checks the household energy budget and picks an
available device that can do the work.

<div class="grid cards" markdown>

-   **Try a solar day**

    Watch the decision change as sunlight and household demand vary.

    [Try the demo without models](#try-the-energy-policy-without-models)

-   **Use Fluxibri at home**

    Ask a question, talk to the assistant or open a saved note.

    [Read the household guide](guide.md)

-   **Set it up on a Mac**

    Start with an Apple Silicon Mac and simulated power.

    [Install Fluxibri](install.md#workstation-macos-apple-silicon)

-   **Connect an app or editor**

    Send a request to your local model or read the energy decision.

    [Choose an integration](#connect-to-the-openai-compatible-api)

</div>

## What Fluxibri does well

**Leave work for a sunny period.** Queue a meal plan in the evening. When
there is enough solar surplus and a local model is free, Fluxibri runs the
task and keeps the answer under its task number. A short question may fit
in a smaller power window while the queued job waits.
[Tasks for later](guide.md#tasks-for-later)

**Keep work you can come back to.** A tracked report keeps its confirmed
sources and completed sections. You can resume from there or read a saved
note while new requests are waiting.
[Resume an interrupted report](operations.md#resume-research-and-writing-in-text-or-voice)

**Share the work across devices.** A Mac or a Jetson can run the language
model while a Raspberry Pi handles speech. Powergate uses available energy,
worker capabilities and free slots to decide where each request runs.
[How routing works](architecture.md)

## What can I do with it at home?

| I want to… | Where to start |
|---|---|
| Ask a question or speak to the assistant | Open **☀ Fluxibri** on a configured Mac, or type `fluxibri` in Terminal. [Household guide](guide.md) |
| Find out why a request is waiting | Open the power status to see the current decision and its reason. [Energy decisions](power-signals.md) |
| Find an earlier answer or a task result | Open **Conversations** or **Tasks** in the menu bar. [Everyday examples](user-journey.md) |
| Check an update | Open **More → Diagnostics** on the Mac or run `fluxibri fleet` in Terminal. [Update and check your devices](operations.md#upgrades) |

## When to use something else

For a single model on an always-powered computer, a local model server is
enough. Use a home automation platform for appliances or inverter control.
Emergency assistance and jobs with hard deadlines need a service designed for
continuous availability. [Where Fluxibri fits](vision.md#where-fluxibri-fits)

## Try the energy policy without models

Use Git, Make, curl and Python 3.9 or later on a computer without running
Fluxibri services. These commands start a simulated meter and Powergate.
They need no model download.

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Look at `decision.allowed` to see whether a text request can run, and
`decision.reason` to see why. Try the curl command again as the simulated
clock advances. A sunny reading can let a queued task run. A reading with
no solar output and a low battery can produce a refusal. Both outcomes show
the meter and energy policy working together.

```bash
make down
```

[Connect a real solar meter](power-signals.md) · [Install a model on the Mac](install.md#workstation-macos-apple-silicon)

## Where does it run?

The reference setup uses an Apple Silicon Mac. Optional Linux workers include
NVIDIA Jetson, Raspberry Pi 5 and a Snapdragon ThinkPad. You can start with one
computer and add workers for text, vision or speech.
[Installation by device](install.md) · [Hardware and measured results](models.md)

The models run on your own hardware, and Fluxibri stores notes and
conversations on your installation. When asked to research the web, it can
send search terms to providers and visit public pages.
[How research is saved](guide.md#find-a-saved-result)

<a id="integrate-a-client-or-worker"></a>

## Connect to the OpenAI-compatible API

- [OpenAI-compatible HTTP](harness-contract.md) sends text or vision requests.
  Use `GET /power` to read the current energy decision.
- [Agent Client Protocol](harness-acp-bridge.md) connects an editor to a local
  model through Powergate.
- [Model Context Protocol](harness-contract.md) exposes read-only status,
  queue information and explicitly shared 3D files.

## Status

**Fluxibri 0.0.3** includes the Rust Mac app, receipt tasks and optional
speech, image and 3D workers. The development branch also checks whether the
Mac model is ready after an update and bounds uploads to the Pi speech
recognizer. See the acceptance evidence for what was exercised with a
simulated meter, a real model or physical hardware.
[Get Fluxibri 0.0.3](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.3) ·
[Status and roadmap](prd.md) ·
[Acceptance evidence](operations.md#acceptance-evidence) ·
[Source code](https://github.com/mfahsold/fluxibri_core) ·
[Licenses](licenses.md)
