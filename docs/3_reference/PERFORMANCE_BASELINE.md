---
title: "Performance Baseline"
summary: "Cluster performance baselines and measurements (p50, p95, throughput)"
updated: 2026-01-09
---

# Performance Baseline

This page records canonical performance baselines used for capacity planning and benchmarking in Fluxibri.

## Key Metrics
- Latency (p50, p95) for inference endpoints
- Throughput (requests/sec) for common workloads
- GPU utilization and memory usage
- Power consumption (Kepler metrics)

## Sources & Methodology
- Tests run with `make benchmark` and curated workloads in `tests/benchmarks/`
- Use Prometheus + Grafana for historical charts

## See also
- [Monitoring & Dashboards](../2_how-to/ops/Metrics_Monitoring_Quick_Start.md)
- [INFERENCE_TEST_RESULTS.md](../INFERENCE_TEST_RESULTS.md)
