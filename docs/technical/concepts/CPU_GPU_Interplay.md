---
title: CPU/GPU Interplay
summary: Strategies to combine CPUs and GPUs efficiently with energy-awareness in mind.
updated: 2025-07-12
---

# Balancing CPU and GPU Inference

Running large language models locally means juggling different hardware capabilities. Small models run well on modern CPUs using vectorised libraries such as oneDNN or XNNPACK. Bigger models benefit from GPU runtimes like vLLM or TensorRT‑LLM.

Energy usage differs drastically between both approaches. CPUs sip power at low load, while GPUs can draw over 200 W under full utilisation. The Energy Manager therefore decides which backend is active.

## When the CPU shines

 - **Low‑power mode** – Gemma‑3n or Phi‑3 Mini fit in RAM and deliver reasonable throughput without a discrete GPU. Earlier drafts referenced TinyLlama but the micro worker has since standardised on Gemma‑3n.
- **Cross‑platform support** – oneDNN and XNNPACK cover x86, ARM and even WebAssembly. This keeps the stack portable across desktops and the Raspberry Pi 5.
- **Granular scaling** – CPU threads can scale from 2 to 16+ cores depending on the device, avoiding idle GPU wattage on light workloads.

## When the GPU wins

- **Large models** – Mistral 7B or Llama 3 need more memory bandwidth than CPUs typically provide. vLLM or TensorRT‑LLM accelerate them significantly.
- **Batching** – GPUs handle many prompts at once. If energy is abundant, batching improves tokens/s per Watt.
- **Future optimisations** – frameworks like tinygrad and TVM make it easier to target new accelerators without rewriting the stack.

## Proposed strategy

1. **Start on CPU** with oneDNN/XNNPACK for all models. Measure baseline speed and power draw.
2. **Enable GPUs** only when solar power or cheap grid energy is available. The Energy Manager can expose a `gpu_allowed` flag.
3. **Benchmark both paths** for each model architecture. Some 7B models might already be fast enough on high‑end CPUs, while 70B clearly require a GPU.
4. **Document per‑model recommendations** so users know which backend to prefer on their hardware.

A hummingbird cross-checks every memory. CPU-only LoRA meta-generation weaves existing adapters into a new one without GPU acceleration. Memvid stores dataset embeddings for quick similarity checks, guiding which adapters combine best.

The sweet spot is often a mix: keep small daily tasks on the CPU and schedule heavy jobs when the GPU can run at high efficiency. This approach avoids wasting energy while still unlocking the speed of modern accelerators when conditions permit.


## meta-LoRA combinations

A hummingbird flits from bloom to bloom. meta-LoRA follows the same pattern by merging multiple LoRA adapters on demand. [arXiv:2507.01806](https://arxiv.org/abs/2507.01806) shows that fusing existing adapters can boost CPU-only prompts without extra training.

**Takeaway:** mix small adapters to raise quality while the GPU stays asleep.

See [Mixer Workflow](Mixer_Workflow.md) for a step-by-step look at how Memvid guides adapter selection.


## Mitigating CPU/GPU interference

Running CPU-bound jobs while the GPU crunches large tensors can starve the host of memory bandwidth. A few tweaks help both subsystems stay responsive:

- **Pin memory** for GPU transfers so the DMA engine doesn't compete with the OS paging system.
- **Schedule heavy CPU work** outside of peak GPU usage windows. A dedicated thread can handle prompt batching without contending with other processes.
- **Avoid oversubscription** of CPU cores when GPU kernels rely on host callbacks. Reserve at least two logical cores for the driver stack.
- **Stagger workloads** if multiple GPUs share the same PCIe lanes. Interleaving tasks keeps the bus from saturating.

Model architecture also plays a role: transformers with long context windows create larger activation tensors and thus more traffic between host and GPU. Measure each model's utilisation to decide whether the extra complexity of a GPU backend is worth the energy cost.

### Energy-aware orchestration

The Energy Manager reports its chosen mode via a gRPC call `SetEnergyMode` so the orchestrator can schedule jobs accordingly.

The `cmd/energy_manager` binary now reports its chosen mode via a gRPC call `SetEnergyMode`. The orchestrator stores this value and uses it when scheduling jobs:

1. `energy_manager` analyses battery state and PV forecast.
2. When the mode changes, it invokes `SetEnergyMode` on the orchestrator.
3. The orchestrator selects CPU or GPU workers based on that mode.

**Takeaway:** CPU and GPU resources respond instantly to changing conditions, letting Fluxibri sip power or soar at full speed.

