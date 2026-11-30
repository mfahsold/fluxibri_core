---
title: "Vision"
summary: "What Fluxibri is for, what counts as done, and what it will never be"
updated: 2026-11-30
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
   as a background job, and a harness (one-shot Pi by default) runs only
   inside windows the batch threshold calls affordable.

## Energy, honestly

The gate is not a daily energy budget; it is an instantaneous one. A Jetson
under load draws ~10–15 W, an answer takes seconds, so a single completion
costs a few hundredths of a watt-hour — irrelevant next to a fridge. What
matters is whether the request *adds* load at a moment when production already
covers the house. That is why the policy works on watts of surplus and why the
reserve exists: the point is never to import, not to save joules.

## Stages

| Stage | State | Proof |
|---|---|---|
| Gate and policy on a laptop | Done | 57 gate tests (policy, config, HTTP, day scenarios), synthetic plant, `/power` shows the decision |
| Model on the workstation, ACP into the editor | Done | real 27B answers through the bridge, self-test in ~15 s |
| Harness at the seam | Done | Pi provider template + background scheduler, 18 scheduler tests, contract documented |
| Jetson on the real plant | Open | units written, never run against a live inverter |
| Real exporter (Shelly, HA, Modbus) | Open | contract documented, implementation is the household's |
| Calibration against a week of real signals | Open | thresholds are reasoned, not tuned |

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
