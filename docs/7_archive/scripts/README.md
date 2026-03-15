# Archived Scripts

Archived on: 2026-03-15

## Rationale

These scripts have been archived because they reference deprecated technology or are no longer used in the current Fluxibri architecture.

## Archived Files

| File | Reason for Archive |
|------|-------------------|
| `lib/redis.sh` | Redis removed from architecture (replaced by LiteLLM/KEDA); kept compatibility shim reference in CHANGELOG |
| `test_ttft_eco.py` | Hardcoded incorrect URL and model; no references in codebase; superceded by `scripts/bench/` |
| `ops/deploy_twingate.sh` | Twingate connector disabled (scaled to 0); no active references |
| `bench/cluster_benchmark.py` | Unused duplicate; superceded by `scripts/bench/llm_inference_benchmark.py` |
| `bench/hard_benchmark.py` | Unused duplicate; superceded by `scripts/bench/llm_inference_benchmark.py` |
| `bench/llama_bench.py` | Unused duplicate; superceded by `scripts/bench/llm_inference_benchmark.py` |
| `bench/benchmark_eco.py` | Was at root level; unused duplicate |

## New Consolidated Scripts

The following new scripts replace archived duplicates:

| File | Description |
|------|-------------|
| `bench/e2e_ingest_benchmark.py` | E2E benchmark for document ingestion pipeline |
| `bench/llm_inference_benchmark.py` | Unified LLM inference benchmark for all tiers (eco/perf/heavy) |

## Restoration

If needed, restore with:
```bash
git checkout HEAD~1 -- docs/7_archive/scripts/<path>
```

Or copy directly from the archive directory.
