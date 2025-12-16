---
title: "Benchmarks Archive Summary"
summary: Consolidated benchmark index and doc-server startup timing snapshot.
updated: 2025-12-16
---

# Benchmarks Archive Summary

## Warp-Core highlights (2025-10-02)

- See `Warp_Core_Benchmark_Results_2025-10-02.md` for full tables (GPU decodes, energy, memory, insert/query rates).
- Quick commands (historical):
  - `go test -bench=BenchmarkWarp -benchtime=1s ./tests/`
  - `python3 scripts/visualize_benchmarks.py`
  - Data files: `warp_insert_results.csv`, `warp_query_results.csv`

## Doc server startup timings (historical)

| Version     | ns/op | allocs |
|-------------|-------|--------|
| sequential  | 227,911 | 591 |
| concurrent  | 426,239 | 604 |

Takeaway: on the measured machine the sequential path was faster; concurrency overhead outweighed benefits for the small doc set.

## Other archived benchmarks (rolled up)

The following detailed reports have been consolidated into this summary. See git history if you need the full text:

- Chatbot energy comparison
- External ANN harness and competitive landscape
- Local hardware performance snapshot
- vLLM vs. llama.cpp comparison
- Research paper links
