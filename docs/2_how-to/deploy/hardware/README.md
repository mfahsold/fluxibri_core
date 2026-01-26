---
title: "Hardware Integration Guides"
summary: "Entry point for hardware-specific optimizations and setup"
updated: 2026-01-26
---

# Hardware Integration Guides

This directory contains the canonical setup and integration guides for specialized hardware in the Fluxibri cluster.

## 🚀 Key Hardware Support

### [Axera AX8850 NPU Integration](./Axera_NPU_Integration_Guide.md)

Complete guide for integrating the Axera AX8850 NPU (M5Stack LLM-8850). Includes:

- Native engine setup (`ax-llm`)
- Kubernetes Device Plugin installation
- Standard resource allocation (`axera.com/npu`)

### [Raspberry Pi 5 System Setup](./Raspberry_Pi_5_Setup_Guide.md)

Optimization guide for Raspberry Pi 5 nodes. Includes:

- ZRAM configuration (4GB)
- SD-Card ext4 tuning
- General kernel optimizations for stability

---

## 🔍 Other Hardware Considerations

For general GPU node onboarding (AMD ROCm, NVIDIA CUDA), refer to the **[Canonical Deployment Guide](../CANONICAL_DEPLOYMENT.md)**.
