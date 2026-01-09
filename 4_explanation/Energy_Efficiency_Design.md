---
title: "Energy Efficiency Design"
summary: "Design principles for energy-aware scheduling and per-pod power attribution"
updated: 2026-01-09
---

# Energy Efficiency Design

Fluxibri uses Kepler for per-pod energy metrics and applies scheduling policies to favor energy-efficient placement.

Key concepts:
- Per-pod power attribution (Watt)
- Carbon intensity × Power = Carbon footprint
- Scheduler rules to prefer nodes with lower carbon intensity or higher efficiency for a given workload

See [Kepler Energy Monitoring Guide](../docs/2_how-to/ops/Kepler_Energy_Monitoring_Guide.md).
