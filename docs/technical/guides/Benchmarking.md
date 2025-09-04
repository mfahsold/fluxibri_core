---
title: Benchmarking
summary: Measure token throughput and energy use on each worker.
updated: 2026-07-10
---

A short flutter tells us how swiftly each worker responds. The `benchmark_tokens.sh` script sends a sample prompt through the orchestrator and records tokens per second, the time to the first token and optional energy usage.

## Usage

```bash
bash scripts/benchmark_tokens.sh "Hello world"
```

The script reads worker names from `infra/nodes.yaml` and prints a CSV table:

```
worker,tokens_per_s,first_token_s,energy_mJ
worker_small,8.5,2.0,30
worker_big,55.1,0.6,150
```

Energy values rely on `intel-rapl` counters and show `N/A` when unavailable.

Methodology notes
- Measure cold and warm runs; report a median and P90.
- Include CPU+GPU energy when available; otherwise declare the scope (GPU‑only) and the sampling cadence.
- Publish hardware/dataset footnotes next to each KPI.

Add the new numbers to [Local Hardware Performance](../benchmarks/Local_Hardware_Performance.md) so the entire flock stays up to date.

## Takeaway

Run the benchmark after major updates or hardware changes to keep your nodes humming at peak efficiency.
