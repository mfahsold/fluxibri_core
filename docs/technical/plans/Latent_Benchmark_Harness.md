---
title: "Latent Benchmark Harness"
summary: Outline of the LSP-03 benchmarking harness, metrics, and usage for Honey Badger dashboards.
updated: 2025-09-30
---

This note outlines the initial benchmarking harness for LSP-03 and how it feeds Honey Badger metrics.

Scope
- Compare latent vs. classic reasoning paths on fixed seeds and task sets (GSM8k subset, ARC-like puzzles, Sudoku/maze, and one internal planning scenario).
- Record per-run tokens, latency, energy estimates, and derive tokens/Joule. Treat latent outputs as final-only (no verbose CoT).

Interfaces
- Go API: `pkg/latentreasoner/bench` exports `Compare(ctx, latent, classic)`.
  - ExecFunc signature: `func(ctx) (answer string, tokens int, energyJ float64, err error)`.
  - The caller estimates energy (e.g., Honey Badger budget or backend telemetry). If unknown, pass 0 and energy metrics will be skipped.

Metrics (Prometheus)
- `latent_benchmark_tokens{mode}` — histogram of output tokens.
- `latent_benchmark_latency_seconds{mode}` — end‑to‑end latency.
- `latent_benchmark_energy_joules{mode}` — estimated energy per run.
- `latent_benchmark_tokens_per_joule{mode}` — derived efficiency metric.
- `latent_benchmark_result_total{mode,result}` — run outcomes.

Usage Example
```go
res := bench.Compare(ctx, latentExec, classicExec)
fmt.Println("latent vs classic tokens:", res.Latent.Tokens, res.Classic.Tokens)
```

Dashboards
- Add a Honey Badger Grafana row with: TPJ comparison, latency, tokens, energy, and outcome rate. Break down by dataset/tag when available.

Next Steps
- Wire dataset runners and seeds, persist summaries under `metrics/agents/` in CI.
- Add a small verifier hook to compare final answers (acc@1) where ground truth exists.
