---
title: Feasibility Assessment
summary: Summary of technical and budget considerations for Fluxibri.
updated: 2026-10-07
---

# Feasibility Assessment

*A curious hummingbird tests if the winds will carry us.*

This short note weighs the viability of building and running Fluxibri on modest budgets and open source tooling.

## Technical Viability

*Wings must be strong before we soar.*

- Proven workers based on `llama.cpp` run on consumer CPUs and small GPUs.
- The orchestrator and retriever communicate over gRPC for minimal overhead.
- Scripts verify model hashes and prerequisites so deployments remain repeatable.
- Optional GPU backends like vLLM and TensorRT-LLM remain under evaluation but are not mandatory.

## Budget Considerations

*Even a tiny bird plans its energy reserves.*

- Nodes aim for a power draw under 20 W during inference.
- Open source components avoid licence fees; costs focus on hardware and support.
- The two-year plan in `docs/business/finance/Investor_Financial_Plan.md` estimates €30k/year for community space and infrastructure.

## Risks

*Storms may appear, yet we prepare.*

- GPU supply constraints could raise hardware prices.
- Development hours may exceed volunteer availability if scope expands.
- Regulatory changes around AI usage may introduce unforeseen compliance work.

**Takeaway:** Current tests show Fluxibri is technically feasible on affordable hardware. Budget forecasts remain within reach if scope and dependencies stay lean.
