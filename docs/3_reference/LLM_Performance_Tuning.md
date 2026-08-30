---
title: "LLM Performance Tuning"
summary: "Runtime-specific measurement policy for native workstation and K3s llama.cpp profiles"
updated: 2026-08-30
---

# LLM Performance Tuning

Performance settings belong to the hardware and runtime where they were measured. Never copy a cluster result into the native workstation profile, or the reverse, without repeating correctness and resource tests.

## Native Snapdragon X1E workstation

The local acceptance matrix starts with the `stable` 16K profile and the pinned Qwen3.8 GGUF. The `extended-deferred-disabled` profile is not measured or activatable in Phase A.

| Order | Backend | GPU layers | Flash Attention | K cache | V cache | Purpose |
|---:|---|---:|---|---|---|---|
| 1 | CPU | 0 | off | F16 | F16 | correctness reference |
| 2 | Vulkan | measured | off | F16 | F16 | backend correctness and partial-offload baseline |
| 3 | Vulkan | measured | on | F16 | F16 | isolated Flash Attention comparison |
| 4 | Vulkan | selected | selected | optionally Q8_0 | F16 | candidate steady profile |

Each candidate must pass backend tests, exact model/context checks, a normal response, tool-call roundtrips, available-memory floor, swap-growth ceiling, and repeated benchmark samples. Partial offload is valid; maximum layer offload is not an objective by itself. Quantized V cache remains excluded until the Adreno failure mode is independently resolved and retested.

Results will be written only after the host build/model Tasks and benchmark Task are complete. At this checkpoint there are no accepted X1E throughput numbers.

See [Local Workstation Inference](Local_Workstation_Inference.md) for pins and status.

## K3s cluster

Cluster tuning, service arguments, and RPC procedures are owned by:

- [llama-box migration guide](../../deploy/k3s/llama-box/MIGRATION.md)
- [RPC testing](../../deploy/k3s/llama-box/RPC-TESTING.md)
- [dynamic cluster state](../../deploy/k3s/CLUSTER_STATE.md)

Query the current model and endpoint before benchmarking. Archived experiment reports may explain earlier decisions but are not current configuration.

## Minimum report

Record the commit/model digest, backend, context, batch/ubatch, thread count, GPU layers, cache types, prompt tokens/second, generation tokens/second, peak RSS, available memory, swap delta, temperature, and correctness result. A faster candidate that fails tool calls or resource limits is rejected.
