---
title: Retrieval Benchmarks
summary: Guide for measuring Recall@k and latency.
updated: 2025-06-06
---

# Retrieval Benchmarks

This script measures the retriever's performance using a small reference dataset.

## Preparation

Ensure all dependencies are installed and the index can be loaded:

```bash
poetry install --with dev
```

## Start the benchmark

The script `scripts/bench_retrieval.py` loads the queries from `tests/pacts/llmservice.json`. It calls the retriever via `fluxibri.retriever.builder.get_retriever()` and measures the time per search.

```bash
poetry run python scripts/bench_retrieval.py --k 4 --format md
```

Results are written to `reports/retrieval_bench.md` by default. Optionally you can specify another dataset or output format:

```bash
poetry run python scripts/bench_retrieval.py --dataset myqueries.json --format csv --output reports/custom.csv
```

The report lists each query with latency and Recall@k along with the average value.
