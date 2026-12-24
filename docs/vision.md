---
title: "Vision"
description: "Fluxibri's direction for solar-powered inference across a swarm of heterogeneous local workers."
updated: 2026-12-25
---

# Vision

Fluxibri makes changing energy and hardware availability part of a local
inference request. A client submits a task. Powergate uses the measured
energy budget, the required capability and model tier, and live worker
capacity to decide whether and where it runs. The client can keep the same
interface as the model or device changes.

A household solar installation is the reference deployment. Production,
load, and battery state vary over the day, and the devices have different
memory, accelerators, and power draws. The same setup supports text and
vision requests, stages of a voice conversation, and work queued for a later
solar window.

## Product thesis

Fluxibri is a **local, energy-aware inference layer** that turns a household's
uneven solar power and mixed hardware into one predictable contract. The goal
is not to hide the machines or run the biggest model; it is to make every
admitted request explainable, bounded and useful at the moment the house can
afford it.

- **Energy is a first-class input.** The same prompt can be admitted now,
  deferred to a sunnier window, or refused because the signal is stale. The
  reason is visible to the person and usable by a client's retry logic.
- **Heterogeneity is normal.** A Mac MLX server, Jetson CUDA worker, Pi audio
  and vision boards, and a Snapdragon NPU/GPU/CPU laptop contribute through
  native runtimes rather than a lowest-common-denominator cluster runtime.
- **Local and legible by default.** Decisions, models and work stay on the
  installation; the gate is small, auditable and fail-closed; clients show
  refusals, progress and saved state without pretending work happened.
- **Evidence over enthusiasm.** A faster model or a new runtime is promoted
  only after fixed-task measurements, failure tests and documented limits.

## Product principles

1. **One authority.** Powergate decides admission, capacity and routing; other
   components own their state and honor the verdict.
2. **Fail closed, degrade explicitly.** No silent cloud fallback, hidden queue
   or unannounced downgrade. Optional experiments stay opt-in with safe
   fallbacks.
3. **Contracts at the seams.** OpenAI-compatible HTTP, JSON energy, worker
   health/models, session API and ACP let clients, models and hosts evolve
   independently.
4. **Born local.** No cloud dependency, cluster control plane or web UI in the
   runtime path. Web search/read tools and model downloads are explicit
   operator or user actions.
5. **Durable useful work.** Conversations, dossiers, background tasks and
   voice grants survive interruptions and resume from confirmed state.
6. **Measured, not assumed.** Numbers carry host, pack, workload, concurrency,
   warm/cold state and power source; unmeasured paths remain named gaps.
7. **Boring operations.** One gate, native service managers, a clear runbook,
   versioned releases and rollback matter more than orchestration novelty.

## A swarm of native workers

A workstation, a Jetson, a Raspberry Pi, and a Snapdragon laptop can each
contribute capabilities through their native CPU, GPU, or NPU runtime.
Powergate assigns one model request to one eligible worker. A conversation
or a multi-step task can use several workers in sequence. Independent
requests can run concurrently when both the power and slot budgets allow.

Multi-agent work rides the same gate. The pi-swarm extension coordinates
a local team: a coordinator plans the run, workers implement in isolated
git worktrees, and a verifier signs off. Every member sends the `fleet`
alias and Powergate picks the worker; a member never names a model. The
gate serialises naturally: a waiting member makes no model call at all.
After a run finishes, the harness extracts lessons (sign-off verdict, silent
members, tool errors, budget outcome) and writes them as bi-temporal facts
into household memory. The next run retrieves relevant lessons through the
harness library index and injects them into its planning prompt. A
contrastive probe runs two prompt variants on the same task and reports
which signed off, so prompt changes are evidence-based.

Voice is a concrete example. Speech recognition, language inference, and
speech synthesis can run on separate devices. The session owner manages the
voice grant and conversation; Powergate owns the energy decision. Workers
keep their own models and use the host's service manager. This model of a
swarm operates through configured channels. An operator can put a distributed
worker behind one channel. Its runtime owns the split across devices, and
its power budget must cover all participating hardware.
[Architecture](architecture.md)

## Who it is for

- **Operators** run an installation they control, attach workers and
  telemetry, and see why a request ran or had to wait.
- **Integrators** use OpenAI-compatible requests, the energy endpoint, or ACP.
  Pi is the reference agent harness. Harnesses own tool loops and queues.
  [Harness contract](harness-contract.md)
- **People using the reference clients** can ask or speak, check why work
  is paused, and reopen the saved conversation or note. The household
  workflow is a practical test of the underlying layer.
  [User journeys](user-journey.md)

## Where Fluxibri fits

A solar household may have enough power for a short question at breakfast,
more for a batch job at midday, and a different set of devices free in the
evening. Fluxibri uses one policy to decide whether that work can run and
which local worker can take it. Background tasks wait for a grant. A tracked
report can resume from confirmed work when its next step is admitted.

Ollama runs and serves local models. LocalAI serves several inference
backends behind a common API. Home Assistant uses energy data in
dashboards and automations, and its Assist feature controls home devices by
voice. Fluxibri applies a household energy decision to model requests and
lets people see the effect on their voice, text and queued work.
[Ollama](https://docs.ollama.com/faq) · [LocalAI](https://localai.io/docs/start/overview/index.html) · [Home Assistant energy](https://www.home-assistant.io/docs/energy/solar-panels/) · [Home Assistant Assist](https://www.home-assistant.io/voice_control)

Use a model server directly for a single always-powered endpoint. Fit Fluxibri
to work that can pause when power or capacity is unavailable. Services with
guaranteed response times, emergency assistance, and deployments that serve
multiple independent tenants require infrastructure designed for those uses.
The solar simulator lets you exercise the policy before connecting a meter.
[Try the simulated solar day](index.md#try-the-energy-policy-without-models)

## What "works" means

1. An admitted request runs on an eligible local model. The client can
   observe the served model and channel.
2. Missing valid energy data or insufficient capacity produces a specific
   refusal. A client can use the reason and any retry guidance to decide
   what to do next.
3. The next request follows the current valid energy data and the active
   policy. Background work waits for solar surplus; the policy can allow
   limited interactive text on a battery buffer or an explicitly enabled
   cheap tariff.
4. Fluxibri shows what completed, what is waiting, and what needs attention.
   A conversation or task appears as saved after its local write succeeds.
   Work resumes from the last confirmed step, and resuming voice acquires a
   fresh grant.
5. The same local inference and energy contracts work with or without the
   reference clients. Inference stays on local workers.

## Strategy and near-term plan

1. **Validate admission on a real plant.** Record allowed and refused text,
   vision and background requests under changing measured surplus. Complete
   the managed voice check from physical microphone to speaker, including
   refusal and recovery. Keep simulated runs labeled as baselines.
2. **Measure native workers under load.** Compare throughput, latency, quality
   and energy on fixed tasks, separating warm and cold starts. Calibrate draw
   estimates and concurrency on shared devices; avoid benchmarking two large
   resident workers together on a 16 GiB host. Qualify the T14s Hexagon NPU
   (Qwen3.5-4B/Qwen3.5-9B), Oryon CPU lane and Adreno X1-85 Vulkan/Rusticl compute
   with sustained tests and hardware telemetry.
3. **Improve task-to-model routing from evidence.** Test varied requests, tool
   use and interrupted work. Use reviewed outcomes and placement measurements
   to calibrate model floors and candidate packs; never promote from release
   notes alone.
4. **Finish the Rust migration with a real cutover gate.** Port the remaining
   proxy/routing, slot reservation, context, network-profile and inventory
   contracts under parity and failure tests. Python stays authoritative until
   a documented cutover drill, benchmark and rollback are proven.
5. **Keep clients usable and work durable.** Make saved artifacts,
   interruptions, refusals and next actions legible in the terminal and native
   menu-bar app through the shared session API. Keep the optional small text pilot and specialist
   experiments (Webxtract, Pokka speech) opt-in and outside default routes
   until qualified; the unified Mac Gemma worker uses Unsloth Core MLX in
   production.
6. **Recursive harnessing.** Continue feeding extracted experience into the
   planning prompt and make prompt/configuration improvements evidence-based
   through contrastive probes.

The [product requirements](prd.md) define acceptance. Reproducible
[model measurements](models.md) and the [operations runbook](operations.md#acceptance-evidence)
distinguish automated coverage, simulated-power generation, and checks
against real energy and audio hardware. The
[architecture](architecture.md) records decision boundaries and migration
gates; [AGENTS.md](https://github.com/mfahsold/fluxibri_core/blob/main/AGENTS.md) records the working method.

## Deliberate limits

Fluxibri serves inference on a trusted local installation. Its scope leaves
out cluster management, hosted inference fallback, multi-tenancy, model
training, and an application web UI. The harness owns its queue. Public
documentation can be hosted independently of the runtime.

## What to measure

Track the share of requests served within the measured solar budget together
with refusal reasons, time to result, output quality, and energy per completed
task. Report the workload, hardware, model, and power source with any result.
