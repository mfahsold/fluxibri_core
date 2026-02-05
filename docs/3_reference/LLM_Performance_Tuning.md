---
title: "LLM Performance Tuning Guide"
summary: "Canonical reference for optimizing llama.cpp (llama-box) inference on Fluxibri hardware"
updated: 2026-02-06
---


## LLM Performance Tuning Guide

This document documents the optimal configurations for the Fluxibri inference tiers, established through rigorous benchmarking and iterative testing.

> **Note:** For architecture and deployment details, see [deploy/k3s/llama-box/MIGRATION.md](../../deploy/k3s/llama-box/MIGRATION.md).

---

## 1. Distributed Tier (Qwen 2.5 32B)

**Status:** Production (High Performance)
**Hardware:** AMD RX 7900 XTX (Coordinator + Worker 1)
**Backend:** llama.cpp RPC

### Optimal Configuration (Feb 2026)

Through [Experiment Series 7](../../docs/7_archive/status/llama-box-distributed-tuning_2026-02-05.md), we achieved **~187 t/s prompt processing** and **~24 t/s generation** (up from ~0.7 t/s baseline).

| Parameter | Value | Reason |
| :--- | :--- | :--- |
| **`--n-gpu-layers`** | `99` | **Full Offload**. Forces all layers to GPU, bypassing CPU bottlenecks and RPC latency for layer splits. |
| **`--threads`** | `4` | **Optimal CPU**. Reducing threads from 16 to 4 lowered coordinator overhead significantly. |
| **`--ctx-size`** | `8192` | **Full Context**. Enabled by Q8_0 KV cache saving VRAM. |
| **KV Cache** | `-ctk q8_0 -ctv q8_0` | **Quantized Cache**. Reduces VRAM usage, allowing full 8k context on 24GB VRAM. |
| **Flash Attention** | `-fa on` | **Speed**. Massive boost to prompt processing speed (~187 t/s). |
| **Batch Size** | `4096` | Max tokens per batch (logical). |
| **Ubatch Size** | `512` | Physical batch size for GPU execution. |

### Configuration Snippet (`server-distributed.yaml`)

The distributed server uses a shell entrypoint to resolve worker IPs. The optimal arguments are passed to the `exec` command:

```bash
exec /app/llama-server \
  --rpc $WORKERS \
  --n-gpu-layers 99 \
  --ctx-size 8192 \
  --batch-size 4096 \
  --ubatch-size 512 \
  --threads 4 \
  -fa on \
  -ctk q8_0 \
  -ctv q8_0 \
  # ... other args
```

---

## 2. Benchmarking & Validation

To verify performance improvements, use the provided Python benchmark script or `curl`.

### Using `distributed_inference_api.py`

This script (located in `examples/`) provides a quick health and performance check.

```bash
python examples/distributed_inference_api.py
```

### Using raw `curl` (Port Forwarding)

```bash
# 1. Port forward the distributed tier
kubectl port-forward -n llama-box-system svc/llama-box-api-distributed 8080:8080

# 2. Run completion benchmark
curl -X POST http://localhost:8080/completion \
  -d '{"prompt": "Write a short story about AI.", "n_predict": 200}' \
  | jq .timings
```

---

## 3. General Principles

### ROCm Optimization

- **Flash Attention (`-fa on`)**: Essential for RDNA3 GPUs. Drastically improves prompt processing.
- **Full Offload**: If model fits in VRAM, use `--n-gpu-layers 99`. Partial offload introduces significant PCIe/RAM latency.

### CPU / RPC Optimization

- **Thread Count**: More is not better. For coordinator nodes, **4 threads** often outperforms 8 or 16 due to reduced context switching and contention.
- **Topology**: Ensure high-bandwidth availability. For RPC, homogeneous shards (all ROCm or all CUDA) prevent "slowest link" throttling.

---

## 3. History & Benchmarks

| Date | Experiment | Prompt t/s | Gen t/s | Key Change |
| :--- | :--- | :--- | :--- | :--- |
| **2026-02-05** | Baseline (Mixed) | ~5.0 | ~0.7 | Initial RPC setup |
| **2026-02-05** | Homogeneous | ~5.0 | ~2.0 | Isolated ROCm worker |
| **2026-02-05** | Threads=4 | ~7.0 | ~3.9 | Tuning CPU threads |
| **2026-02-05** | **Final (Exp 7)** | **~187.2** | **~24.2** | **Full Offload + FA + Q8 Cache** |

*Detailed logs available in [archive/status/llama-box-distributed-tuning_2026-02-05.md](../../docs/7_archive/status/llama-box-distributed-tuning_2026-02-05.md).*
