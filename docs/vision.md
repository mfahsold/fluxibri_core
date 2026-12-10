---
title: "Vision"
description: "Fluxibri's vision for household-owned model inference, energy-aware scheduling, and composable local voice workers."
updated: 2026-12-08
---

# Vision

Fluxibri is a persistent local agent on heterogeneous hardware that spends
only the power a balcony solar plant produces. *Persistent* is the part that
matters: conversations, their turns and the model-side context survive a
restart. *Heterogeneous* is a household, not a cluster: a Mac, a Jetson, a Pi
and a Snapdragon laptop are model channels behind one gate. And the gate reads
the inverter, subtracts the house and the battery, and answers honestly: *now
there is surplus, here is a model and a token budget* — or *now there is not,
come back in five minutes*. Not "green AI" as a certificate.

## The problem it solves

A household with a balcony plant has, on a good day, a few hundred watts it
does not know what to do with, and in the evening none at all. Running a local
agent on that surplus is attractive (private, no API bill, no data leaving the
flat) and awkward (the model is slow, the machines draw power, and nobody
wants the coffee machine to dim because a chat completion started).

The usual answer is a scheduler, a queue, a cluster, or a cloud fallback. All
of them add a component that must itself be powered and understood. Fluxibri's
answer is smaller: one gate in front of the household's local model
channels — text requests, vision turns, voice sessions — deciding per request
or per session, and refusing instead of borrowing from the grid.

## Who it is for

One owner-operator with one plant, one household, and a handful of model
channels. The operator is also the developer, and brings their own harness:
Fluxibri is the persistent local layer — sessions, memory, the watts answer —
while the harness above it (Pi is the reference; anything OpenAI-speaking
works) owns the model loop, the tools, and the queue. There is no tenant
model, no sign-up, no billing, no support rotation — and therefore no reason
to build any of them. The seam between undercarriage and harness is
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
7. A conversation survives a restart: its turns and model context are still
   there, and continuing it acquires a new lease from the gate first.

## Energy, honestly

The gate is not a daily energy budget; it is an instantaneous one. A Jetson
under load draws ~10–16 W, an answer takes seconds, so a single completion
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
| Workstation model and ACP | Refreshed to unified Gemma 4 12B MLX (`:8090`) | `mlx-community/gemma-4-12B-it-4bit` serves both text and vision behind Powergate with `logit_bias` leak suppression; verify MTP speculative decoding once upstream `mlx-vlm` applies `logits_processors` during verification |
| Jetson CUDA voice brain | Refreshed to Gemma 4 E2B QAT (`:8080`) | Measured 4-way A/B on Orin Nano Super (33.6–37.1 tok/s, 2.23–2.72 tok/J, 1.7 GiB free RAM); validate against the real exporter and calibrated policy |
| Harness at the seam | Implemented; live success acceptance open | Pi adapters cover ask, voice, and scheduler with mocked refusals; real allowed model inference, retry headers, and no-bypass behavior still need acceptance |
| Managed voice session ownership | Implemented; hardware acceptance open | Session/config/API tests cover lease lifecycle, cleanup, durable turn records and resume-after-restart; live Powergate/ASR/brain/TTS plus microphone/speaker acceptance remains open |
| T14s Snapdragon X Elite | Active NPU text worker; 35B CPU/Vulkan evaluated | Patched `libcdsprpc` Queue Monitor unblocked Hexagon NPU (`lfm3-1.7b` at 45.2 tok/s decode behind Powergate on `:8087`); native Vulkan + ARM64 CPU builds verified (including `Qwen4-35B-A3B` via lazy mmap); hardware rail power telemetry remains open |
| Pi 5 Sensorik & I/O | Consolidated | Retired CPU text (`pi-llama`, `pi-inkling`); serves AX650 NPU vision (`:8082`), TTS (`:8085`), and ASR (`:8086`) |
| Real exporter (Shelly, HA, Modbus) | Household integration | Contract documented; verify the installed exporter and its signal quality |
| Calibration against a week of real signals | Open | Thresholds remain reasoned until measured household history supports calibration |

## Near-term plan

1. **Configuration and safety:** keep session settings failing clearly, keep
   every brain request on the Powergate origin, and run the full local and
   voice verification suites on every change.
2. **Hardware power calibration:** calibrate real rail power draw on the T14s
   (`draw_w` is currently a conservative 15 W estimate) and the workstation
   (35 W estimate), and validate sustained thermal/charger behavior under
   continuous workloads.
3. **Upstream MLX speculative fix:** track `mlx-vlm` applying
   `logits_processors`/`logit_bias` during MTP speculative verification so
   `gemma-4-12B-it-qat-assistant-4bit` (measured 15.3–23.9 tok/s) can be
   enabled cleanly without `<audio|>` token leaks.
4. **Product acceptance:** test allowed Ask/task/voice behavior when the real
   gate permits it; separately finish microphone/speaker checks and migrate
   the menu-bar client to the shared session API.

This ordered list is a short execution plan. Acceptance evidence remains in
[operations.md](operations.md), not duplicated here.

## What it will never be

- **A cluster or a control plane.** Several machines, yes — each a channel
  behind one household gate, with no shared scheduler, no orchestration layer,
  and no second decision authority.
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
