---
title: "Integration Testing (Archived)"
summary: Archived multi-backend testing guide; llama-box RPC testing is now canonical
updated: 2026-01-23
---

## Integration Testing (Archived)

This guide documented a legacy multi-backend test harness (llama.cpp, vLLM, and
other adapters). That system has been retired in favor of the llama.cpp
RPC-based inference stack.

## Current Testing

Use the canonical llama-box validation flows:

- [deploy/k3s/llama-box/RPC-TESTING.md](../../deploy/k3s/llama-box/RPC-TESTING.md)
- [docs/3_reference/LLM_Inference_Stack_Guide.md](../../docs/3_reference/LLM_Inference_Stack_Guide.md)
