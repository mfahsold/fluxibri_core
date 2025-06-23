---
title: ONNX Runtime INT4
summary: Why 4-bit quantization pays off for local models and which benchmarks show the gains.
updated: 2025-07-27
---

# ONNX Runtime INT4

Even lighter than a hummingbird's feather, 4-bit weights let models glide on modest hardware.

ONNX Runtime supports INT4 quantization for transformer models, reducing the memory footprint to roughly 25% of FP16. The ONNX team reports that 4‑bit models can retain over 98% of FP16 accuracy while delivering up to 1.3× higher throughput on CPUs compared to INT8. See the [official quantization guide](https://onnxruntime.ai/docs/performance/model-optimizations/quantization.html) for detailed numbers.

Early community benchmarks show Mistral‑7B INT4 running at ~15 tokens/s on an AMD 7540U CPU, matching llama.cpp's 8‑bit throughput while using less RAM. GPU runs are still faster, but INT4 makes CPU inference feasible for mid‑range laptops.

**Takeaway:** When memory is scarce, ONNX Runtime's INT4 format keeps models nimble without sacrificing much precision.
