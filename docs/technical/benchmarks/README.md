---
title: Benchmarks
summary: Snapshot of performance tests across the stack.
updated: 2025-10-02
---

# Benchmarks

Each flutter of our wings yields a new metric. This folder gathers those numbers for easy comparison.

## Latest Warp-Core Results (2025-10-02)

**Full Report**: [Warp_Core_Benchmark_Results_2025-10-02.md](./Warp_Core_Benchmark_Results_2025-10-02.md)

| Metric | Baseline | Optimized | Improvement |
|--------|----------|-----------|-------------|
| **GPU Decodes** | 3,069/query | 0/query | **100% reduction** ✓ |
| **Energy** | 30.7 mJ | 0.006 mJ | **5,115× better** ✓ |
| **Memory** | 9.77 MB | 0.079 MB | **128× compression** ✓ |
| **Insert Rate** | 7,224/s | 7,117/s | -1.5% (maintained) |
| **Query p95** | 7.56 ms | 7.66 ms | +1.3% (acceptable) |
| **Recall@10** | 95% | 95% | **Maintained** ✓ |

### Quick Start
```bash
# Run benchmarks
go test -bench=BenchmarkWarp -benchtime=1s ./tests/

# Generate charts
python3 scripts/visualize_benchmarks.py

# View results
cat docs/technical/benchmarks/warp_insert_results.csv
cat docs/technical/benchmarks/warp_query_results.csv
```

**Data Files**:
- [warp_insert_results.csv](./warp_insert_results.csv) - Insert metrics
- [warp_query_results.csv](./warp_query_results.csv) - Query metrics

## Other Benchmarks

See [Doc_Server_Startup.md](Doc_Server_Startup.md) for the latest desktop app timings.
The [Warp_Core_Competitive_Landscape](Warp_Core_Competitive_Landscape.md) file lists relevant projects in the vector compression space so we track our unique position.
