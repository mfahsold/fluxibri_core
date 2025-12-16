---
title: "Test Environment and GPU Benchmark (Archive)"
summary: Consolidated local test environment snapshot and legacy vLLM GPU benchmark instructions.
updated: 2025-12-16
---

# Test Environment and GPU Benchmark (Archive)

## Local test environment (historical)

- OS: Ubuntu 24.04.2 LTS, Kernel 6.12.13
- CPU: 5 vCPUs (x86_64), GPU: none (`nvidia-smi` not available)
- Container runtime: Docker, Hostname `b0827da93844`

### Test history

| Date       | Commit   | Command          | Result/Notes                         |
|------------|----------|------------------|--------------------------------------|
| 2025-06-07 | fcfd04a  | `go test ./...`  | All tests passed                     |
| 2025-07-05 | 82d447d1 | `go test ./...`  | Build failed: CGO binding errors     |

## GPU benchmark prototype (historical)

Purpose: launch an 8-bit model with vLLM and record token rate.

Prereqs: CUDA GPU (≥8 GB), internet/HF token if needed. Install once:

```bash
pip install "vllm[cu118]"
```

Run benchmark from repo root:

```bash
bash scripts/extras/run_vllm_benchmark.sh mistralai/Mistral-7B-Instruct-v0.2
```

Outputs: first generation, model load time, tokens/sec. Use to compare GPUs or quantization. Record results in your own notes; this archive preserves only the procedure.
