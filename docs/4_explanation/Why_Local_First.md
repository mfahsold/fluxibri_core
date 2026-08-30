---
title: "Why Local-First Inference?"
summary: "Privacy, resilience, energy, and explicit egress boundaries across Fluxibri runtimes"
updated: 2026-08-30
---

# Why Local-First Inference?

Local-first means the default processing path is controlled by the operator and keeps prompts, model execution, sessions, indexes, and memories on owned hardware. It does not mean every optional integration is magically offline.

## What it provides

- **Data control:** sensitive prompts and artifacts do not require a hosted inference API.
- **Resilience:** native and Compose profiles can work without a reachable cluster; the Cluster profile can operate without a public model provider.
- **Predictable ownership:** model pins, state roots, network listeners, and rollback are explicit.
- **Energy choice:** workloads can use an already-owned workstation or the energy-aware fleet instead of an opaque remote runtime.
- **Inspectability:** requests cross documented loopback, container, or Kubernetes boundaries rather than hidden fallbacks.

## Three different local surfaces

The native workstation profile serves a developer agent through loopback llama.cpp. The Compose profile serves local applications and optional UI/integration services. The K3s profile serves a shared fleet. “Local” describes sovereignty, not one universal process topology.

## Egress is explicit

Normal native inference runs with Pi offline and no cloud fallback. Web search, remote package resolution, model download, and optional cloud burst are controlled egress events. They require an explicit operator or tool action, a named destination or configuration source, and a visible failure when unavailable.

The safe agent profile starts with browser, audio, and unrestricted network extensions disabled. A locally hosted search frontend may still make outbound search requests; documentation must not present that as air-gapped execution.

## Limits

Local hardware constrains model size, context, latency, and concurrency. Fluxibri therefore accepts slower generation and partial GPU offload when correctness and memory safety are better. Capability claims are measured per runtime, and the project does not transfer cluster benchmarks to a laptop.

See [Supported Runtimes](../3_reference/Supported_Runtimes.md) and [Local Workstation Inference](../3_reference/Local_Workstation_Inference.md).
