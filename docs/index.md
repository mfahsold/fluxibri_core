---
title: Solar-powered local AI and LLM gateway
description: Run local AI on your own devices when your household has power to spare. Ask by voice or text, or queue a task for the next period of solar surplus.
updated: 2026-12-14
---

# Fluxibri — solar-powered local AI inference

Fluxibri runs local AI on the computers you already have, when your household
has power to spare. Ask by voice or text when power is available. If a job can
wait, leave it in the queue. The scheduler can run it when solar surplus is
available and save the result for you. Other apps can use the same power rules
through the [OpenAI-compatible API](harness-contract.md).

<div class="grid cards" markdown>

-   **Use an existing installation**

    Type `fluxibri` on the Mac. The household guide shows how to ask your
    first question and find the answer again.

    [Ask your first question](guide.md#ask-questions)

-   **Try it without solar panels**

    Follow a simulated solar day and see the decision change. You can do
    this before connecting an inverter or downloading a model.

    [Try the power demo](#try-the-energy-policy-without-models)

-   **Set it up at home**

    Start with an Apple Silicon Mac. The install guide lists what you need
    for text, voice and any other devices you want to add.

    [Install Fluxibri on a Mac](install.md#workstation-macos-apple-silicon)

</div>

## What Fluxibri does well

**Tell you what can run now.** A short text question may fit when a voice
session or a background job has to wait. Powergate explains the decision
using your household's current power readings and the available devices.
[Understand an energy refusal](power-signals.md)

**Keep work you can come back to.** If the power budget closes while you are
working on a tracked report, its confirmed sources and finished sections are
saved. Resume the report when work is available again, or open a note you
already saved. [Resume a report](operations.md#resume-research-and-writing-in-text-or-voice)

## When to use something else

For a single model on an always-powered computer, a local model server is
enough. For switches, heating or inverter control, use a home automation
platform. For emergency assistance or any task with a firm deadline, use a
service designed for continuous availability. Fluxibri's processing depends
on available power and configured workers. [Where Fluxibri fits](vision.md#where-fluxibri-fits)

## Use Fluxibri

### How do I talk to the assistant?

On a configured Mac, type `fluxibri`, then press **Enter**. Speak to Günther,
Fluxibri's default German voice, and pause for the reply. Press **Ctrl+C**
to finish. For a quiet conversation, choose **2** to type instead. The sun
icon in the Mac menu bar also opens the text and voice controls. The controls
are in English and the default voice speaks German. [Voice and conversation controls](guide.md#talk-to-the-house)

### Why is my request waiting?

Choose **3** in the terminal menu to read the energy status. It shows what
the solar panels are producing, what the house is using and whether there is
enough left for your request. If the local service is unavailable, run
`fluxibri doctor` for the cause and next step. [Help when something does not work](guide.md#when-something-does-not-work)

### Can I leave something to run later?

Choose **4**, then **n** and describe the job. For example, paste a recipe
and ask for a shopping list. The background scheduler can pick up the task
when the available solar power meets its threshold. Later, choose **4** again
and enter the result number to read the answer. On a Mac, the person
maintaining the installation can start the service with `fluxibri scheduler start`.
[Tasks for later](guide.md#tasks-for-later)

### Where are my saved notes and conversations?

Choose **v** in the main menu when there is a saved conversation. Select the
conversation and type `/results` to read, copy or open a note saved during
it. These are ordinary Markdown files in `~/.fluxibri/notes/` by default.
You can review a saved note while new model work is paused. Choose **r** in
the main menu to pick up interrupted work. [Walk through a saved conversation](user-journey.md#f-review-a-saved-conversation-in-pi)

## Quickstart

### Save a short note from a public source

On a workstation with a local model and the Pi agent harness configured,
try planning a museum visit. This command asks Fluxibri to read the visitor
information and save a short note about it. [Workstation setup](install.md#workstation-macos-apple-silicon) · [Install Pi](https://docs.pi.dev/latest/quickstart)

```bash
fluxibri "Lies https://www.deutsches-museum.de/museumsinsel/besuch/oeffnungszeiten und schreibe ein kurzes Dossier zum Museumsbesuch."
```

If the work pauses, use `fluxibri "Setze das Dossier zum Museumsbesuch fort."`
in the same profile. A confirmed page read can be reused. If the note was
already saved, Fluxibri returns its filename. A long dossier keeps its
completed sections if you pause. After the save confirmation, open the
original conversation with **v**. [Resume research and writing](operations.md#resume-research-and-writing-in-text-or-voice)

### Try the energy policy without models

Use a computer with Git, Make, curl and Python 3.9 or later and no running
Fluxibri installation. This starts a simulated solar day and a local copy of
the component that makes power decisions, **Powergate**.

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

In the reply, find `decision.allowed` and `decision.reason` to see whether
the current reading permits a text request and why. Run the `curl` command
again as the simulated day passes. When you are finished, stop the demo.

```bash
make down
```

To generate an actual answer, install a local model. To base power decisions
on your home, connect the inverter's readings. [Workstation installation](install.md) · [Connect the inverter](guide.md#connect-the-inverter)

## How does power-aware routing work?

When a request comes in, Powergate subtracts household use, battery charging
and a reserve from solar production. A short typed question can fit in a
smaller power window than a voice session. Policy can also allow short text
questions on a battery buffer or at an explicitly enabled cheap tariff.
Background jobs wait for solar surplus.

If work can run, Powergate looks for a configured computer that can handle
the request and has room for it. If the meter reading is missing, invalid
or too old, it pauses model work. The next request gets a fresh decision.
[How energy decisions work](power-signals.md)

### What stays on my computer?

Your own devices run the models, and the household's notes and conversations
are stored locally. Web research can send search terms to providers and visit
public websites to read sources. Fluxibri keeps the source address with a
tracked report so you can check what it read. [How research and notes work](operations.md#resume-research-and-writing-in-text-or-voice)

## Where does it run?

An Apple Silicon Mac runs the reference setup. Extra devices can help with
particular jobs. For example, a Raspberry Pi 5 can run speech synthesis while
another machine prepares the words. The project includes profiles for Jetson,
Snapdragon ThinkPad and Raspberry Pi devices. The hardware measurements show
which tasks were tested, how long they took and which model pack was used.
[Installation by device](install.md) · [Measured task times and power use](models.md#bounded-task-latency-and-jetson-energy-2026-12-11)

<a id="integrate-a-client-or-worker"></a>

## Connect to the OpenAI-compatible API

Applications can submit text and vision through OpenAI-compatible HTTP or
read the energy decision at `GET /power`. Editors can use ACP. Pi is the
reference agent harness. Operators declare what their local workers can serve
and can compare placements on a sample inventory before changing anything.
[Harness contract](harness-contract.md) · [Editor bridge](harness-acp-bridge.md) · [Model placement](architecture.md#model-placement)

## Where to go next

- **For daily use**, the household guide follows the menu and the user journeys show a sunny morning, a low battery and resuming after a restart. [Household guide](guide.md) · [User journeys](user-journey.md)
- **For the person maintaining the installation**, the runbook covers diagnostics, services and rollout checks. [Operations](operations.md) · [Hardware and models](models.md)
- **For contributors**, the project records its requirements, design decisions and interfaces. [Project vision](vision.md) · [Product requirements](prd.md) · [Architecture](architecture.md) · [Decisions](decisions.md)

## Status

These pages describe the `main` branch. The acceptance record identifies tests
with simulated power, real meter readings and physical audio equipment. Use
it alongside the changelog to see which checks apply to your installation.
[Latest release](https://github.com/mfahsold/fluxibri_core/releases/latest) · [Acceptance evidence](operations.md#acceptance-evidence) · [Changelog](https://github.com/mfahsold/fluxibri_core/blob/main/CHANGELOG.md) · [Source code](https://github.com/mfahsold/fluxibri_core) · [Licenses](licenses.md) · [Documentation sitemap](https://mfahsold.github.io/fluxibri_core/sitemap.xml)
