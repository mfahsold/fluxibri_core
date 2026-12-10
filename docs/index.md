# Fluxibri

**Local AI that runs only when the power is there for it.**

Fluxibri is a persistent local agent on a household's own hardware - a Mac,
Jetson, Raspberry Pi, ThinkPad T14s, and optional Omarchy VM - behind one
power gate. It measures PV generation, household consumption and battery
state, then answers honestly with **now** or **not now**. No cloud fallback,
no web interface, no cluster.

```text
   sun / PV ──► energy meter ──► Powergate ──► the model that fits the surplus
   house load ─►   (JSON)        (decision)     (Mac · Jetson · T14s · Pi)
   battery   ─►                                or: no answer, and why
```

## The central rule

**The gate decides, not the model.** A missing, stale, or unreadable energy
signal means no. Without solar power the answer is no - never a silent
switch to a cloud provider. The gate fails closed: every uncertain signal
leads to "no", never to a silent allow.

## What you get

- **One energy authority.** `powergate/` validates measurements, evaluates
  the policy and routes or rejects every request; it depends only on the
  Python standard library.
- **Honest refusals.** Each "no" carries a reason and a retry hint, in plain
  German in the household UIs and as a stable JSON contract for programs.
- **A household, not a cluster.** Mac MLX, Jetson CUDA, T14s Hexagon NPU,
  Raspberry Pi sensorik - each node keeps one clear role.
- **Voice and text.** Fluxibri Voice (ASR → brain → TTS) runs as a gated
  session; Günther is the configurable German persona, not the runtime.
- **No hidden fallback.** No hosted model, no web UI, no control plane. If
  the sun is gone, the answer is no.

## Quickstart

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
./install.sh                 # local install
make verify-local            # host-independent checks
make up                      # plant + gate for a local try
curl -s localhost:8091/power  # the gate's opinion
```

Requirements: Python 3.9+ for the gate; macOS or Linux for the household
services. Models are artifacts outside Git.

## Where to go next

- [Household guide](guide.md) - no technical background needed
- [Installation](install.md) - Mac, Jetson, T14s, Pi, or a fresh machine
- [Architecture](architecture.md) - components, flows, host roles, ports
- [Models & measurements](models.md) - what runs where, and how fast it really is
- [Power signals](power-signals.md) - the meter's JSON contract
- [Operations](operations.md) - diagnostics, logs, services
- [Decisions](decisions.md) - why the plant has its current shape

## Status

The documented reference topology uses a workstation for orchestration and
Apple MLX services, optional Jetson/T14s/Pi workers, and an on-demand
Omarchy host. That is deployment context, not a claim that those machines
are currently online or accepted as a complete system. Dated measurements
in [Models & measurements](models.md) name the tested host, pack and
runtime; they are not live availability. Small models remain small models:
a latency gain is not evidence of intelligence.
