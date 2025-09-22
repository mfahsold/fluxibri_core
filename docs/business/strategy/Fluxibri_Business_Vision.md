---
title: Fluxibri Vision and Goals
summary: High-level mission with short-, medium- and long-term milestones.
updated: 2026-09-01
---

# Vision

Fluxibri – Energy-aware AI. Local. Private. Renewable.

Fluxibri envisions a federated network of lightweight AI nodes powered by renewable energy. By running large language models locally, communities retain control over their data and energy use. The cooperative model ensures profits and governance stay with members rather than distant shareholders.


## Values & Goals

A hummingbird skims the flux stream, showing how light yet connected each node should be.

- **Vision** – small local LLM nodes as agile as Kolibris, powered by renewable energy.
- **Short-term (0–12 m)** – deliver the minimal stack, recruit 100 operators and open the community space.
 - **Medium-term (12–24 m)** – scale to 300 nodes and reach break-even; any marketplace concepts are optional and deferred pending validation.
- **Long-term (24+ m)** – expand under the SCE framework with optional on-chain voting and more renewable sources.
- **Cooperative model** – profits and decisions stay with contributing members.
- **Technical approach** – modular gRPC services in Go plus energy-aware orchestration.
- **Licensing plan** – Apache-2.0 core with commercial modules under a binary license and optional dual-license deals for large integrators.
- **Development principles** – test-driven workflows, cross-compilation and regular dependency updates.
- **Current focus** – stabilising the stack, containerising services and shipping
  an improved Energy Manager with graceful shutdown. We now stream responses via
  the OpenAI-compatible API server, experiment with a Redis-backed `worker_batcher`
  and renamed the remote inference variable to `LLAMA_SERVER_ENDPOINT`.

We aim to empower local communities with renewable-powered AI.

## Short-term (0–12 months)

- Register the cooperative and collect the required share capital.
- Deliver a minimal working stack with Energy Manager and Retriever.
- Recruit the first 100 paying node operators.
- Open a small community space to demonstrate the hardware setup.

## Medium-term (12–24 months)

- Scale to 300 paying nodes across at least two EU countries.
- Launch the token marketplace for surplus compute capacity.
- Reach break-even as outlined in the financial plan.

## Long-term (24+ months)

- Operate under the SCE framework for cross-border growth.
- Introduce optional on-chain voting once regulations stabilise.
- Integrate additional energy sources like small wind and storage systems.

These milestones give investors and members a clear picture of how Fluxibri intends to grow from a small cooperative into a resilient network of local AI hubs.

## Conservative Path (Alignment)

*A measured hover avoids headwinds.*

For the next 12–18 months we follow a services‑first open‑source approach—support subscriptions, enablement, and managed update packs—while keeping the core fully usable under Apache‑2.0. Token or on‑chain ideas remain long‑term options rather than commitments.

Takeaway: Focus on reliable delivery and operator success now; consider experimental mechanisms only after product–market fit.
