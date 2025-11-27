---
title: "Deprecation Notice"
summary: List of deprecated components, architectures, and legacy code paths.
updated: 2025-11-21
---

# Deprecation Notice

This document tracks components and architectures that have been deprecated or archived in favor of the current [KubeAI + Petals Architecture](../technical/architecture/ARCHITECTURE_CURRENT.md).

## 1. CGO / llama.cpp Bindings (Legacy Phase 1)

- **Status:** **ARCHIVED**
- **Replacement:** HTTP-only backends (Ollama for local dev, KubeAI for production).
- **Reason:** CGO bindings introduced significant build complexity (linker errors, cross-compilation issues) and prevented clean separation of concerns. The HTTP-only architecture allows us to swap backends (vLLM, Ollama, TGI) without recompiling the orchestrator.
- **Impact:**
  - `FLUXIBRI_BACKEND=llama.cpp` in `.env` is deprecated.
  - `pkg/llm_service/llama_native.go` is frozen.
  - Build tags `tags=llama` are no longer the default.

## 2. Axera Worker (NPU Integration)

- **Status:** **DEPRECATED / ON HOLD**
- **Replacement:** None (NPU support currently deprioritized).
- **Reason:** The Axera NPU integration (`cmd/axera-worker`, `tests/axera_*`) was an experimental path for edge acceleration. Focus has shifted to the KubeAI gateway and standard vLLM/Ollama backends.
- **Impact:**
  - `cmd/axera-worker/` code is not maintained.
  - `tests/live_inference_harness.py` references to Axera are legacy.

## 3. Legacy Documentation

The following documentation directories have been moved to `docs/archive/legacy_structures/`:
- `docs/phase1/`: Early architectural notes.
- `docs/4_explanation/`: Old Diátaxis structure.

## 4. "llm-d" Terminology

- **Status:** **RENAMED**
- **Replacement:** Fluxibri Core
- **Reason:** The project was renamed from `llm-d` to `Fluxibri`.
- **Impact:**
  - Environment variables like `LLMD_*` are supported for backward compatibility but should be migrated to `FLUXIBRI_*` or service-specific names where possible.
  - `docs/legacy/llm-d/` contains archived docs.
