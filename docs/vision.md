---
title: "Vision"
summary: "What Fluxibri is for, what counts as done, and what it will never be"
updated: 2026-12-07
---

# Vision

Fluxibri is an inference layer that runs on the power a balcony solar plant
produces. Not "green AI" as a certificate, but a gate that reads the inverter,
subtracts the house and the battery, and answers honestly: *now there is
surplus, here is a model and a token budget* — or *now there is not, come back
in five minutes*.

## The problem it solves

A household with a balcony plant has, on a good day, a few hundred watts it
does not know what to do with, and in the evening none at all. Running a local
model on that surplus is attractive (private, no API bill, no data leaving the
flat) and awkward (the model is slow, the machine draws power, and nobody
wants the coffee machine to dim because a chat completion started).

The usual answer is a scheduler, a queue, a cluster, or a cloud fallback. All
three add a component that must itself be powered and understood. Fluxibri's
answer is smaller: one gate in front of the household's local model
channels — text requests, vision turns, voice sessions — deciding per request
or per session, and refusing instead of borrowing from the grid.

## Who it is for

One owner-operator with one plant, one small host, and a handful of model
channels. The operator is also the developer, and brings their own agent:
Fluxibri is the undercarriage — the watts answer — while the harness above
it (Pi is the reference; anything OpenAI-speaking works) owns the
conversation, the tools, and the queue. There is no tenant model, no
sign-up, no billing, no support rotation — and therefore no reason to
build any of them. The seam between undercarriage and harness is
[harness-contract.md](harness-contract.md).

## What "works" means

1. A prompt at noon is answered locally, without a cloud round trip.
2. A prompt at midnight with an empty battery is refused in well under a
   second, with a `Retry-After` the client can honour.
3. The decision follows the physical surplus, not a schedule: when a cloud
   passes and production drops 80 %, the next request is refused.
4. The client speaks OpenAI and does not need to know that power is involved.
5. Nothing is imported from the grid to answer a prompt the gate refused.
6. Queued background work needs no schedule: the scheduler asks `/power`
   as a background job, and a Pi-backed harness runs only inside windows the
   batch threshold calls affordable. Legacy direct-chat runners remain
   available for compatibility.

## Energy, honestly

The gate is not a daily energy budget; it is an instantaneous one. A Jetson
under load draws ~10–15 W, an answer takes seconds, so a single completion
costs a few hundredths of a watt-hour — irrelevant next to a fridge. What
matters is whether the request *adds* load at a moment when production already
covers the house. That is why the policy works on watts of surplus and why the
reserve exists: the point is never to import, not to save joules.

## Stages

This is the roadmap, not a second live-acceptance ledger. Current detailed
observations and exact open checks live in [operations.md](operations.md); the
product acceptance checklist lives in [prd.md](prd.md).

| Stage | State | Proof / next gate |
|---|---|---|
| Gate and policy on a laptop | Implemented; automated coverage | Standard-library policy/config/HTTP/day-scenario tests; live gate and refusal observations are recorded separately in operations |
| Workstation model and ACP | Implemented; model review stale | Previously measured packs and an ACP path exist; refresh model candidates (including Qwen4) per supported host/runtime before promoting anything |
| Harness at the seam | Implemented; live success acceptance open | Pi adapters cover ask, voice, and scheduler with mocked refusals; real allowed model inference, retry headers, and no-bypass behavior still need acceptance |
| Managed voice session ownership | Implemented; hardware acceptance open | Session/config/API tests cover lease lifecycle and cleanup; live Powergate/ASR/brain/TTS plus microphone/speaker acceptance remains open |
| T14s Snapdragon X Elite | Experimental; disabled as a worker | One QNN graph and Vulkan presentation smoke tests; isolated llama.cpp/Hexagon binaries now version-check in the test directory, but HTP model use, generation, sustained safety and repeatability remain unproven |
| Jetson on the real plant | Open | Units exist; validate against the real exporter and calibrated policy |
| Real exporter (Shelly, HA, Modbus) | Household integration | Contract documented; verify the installed exporter and its signal quality |
| Calibration against a week of real signals | Open | Thresholds remain reasoned until measured household history supports calibration |

## Near-term plan

1. **Configuration and safety:** make session settings fail clearly, keep every
   brain request on the Powergate origin, and test the session suite in the
   default local verification target.
2. **Model refresh:** compare Qwen4 and current production candidates on each
   plausible host/runtime. Use fixed German tool-use and instruction tasks;
   measure memory, latency, quality, and energy. Keep production aliases
   unchanged until a candidate passes and live Powergate routing is verified.
3. **Hardware acceptance:** the isolated Hexagon binaries are deployed outside
   the production llama.cpp directory and version-check successfully. Perform a
   bounded smoke generation only after charger/power telemetry is trustworthy;
   expand workloads only after DSP health and the first run are reviewed.
4. **Product acceptance:** test allowed Ask/task/voice behavior when the real
   gate permits it; separately finish microphone/speaker checks and migrate
   the menu-bar client to the shared session API.

This ordered list is a short execution plan. Acceptance evidence remains in
[operations.md](operations.md), not duplicated here.

## What it will never be

- **A cluster or a control plane.** One host, a few channels, one household.
- **A multi-tenant service.** No accounts, no quotas, no isolation.
- **A web UI.** Any OpenAI client is the UI.
- **A training or fine-tuning stack.** It serves a model; it does not make one.
- **A cloud fallback.** When the sun is gone, the honest answer is "no", not a
  bill in a data centre. The Colab/GCP paths that once did this were removed
  on purpose.
- **A scheduler with a queue.** A queue would only hide the refusal from the
  client that has to wait anyway.

## The one number that matters

*Share of daytime prompts answered from surplus.* If it is high in summer and
the refusals in winter are honest, the layer does its job. A high number with
a few silent imports would be worse than a lower one with none.
