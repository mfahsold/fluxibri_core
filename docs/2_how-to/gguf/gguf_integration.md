---
title: "GGUF Integration and Testing"
summary: "A consolidated guide to Fluxibri's GGUF implementation, including architecture, testing, and usage."
updated: 2025-11-06
---

This guide provides a complete overview of the Axera GGUF integration, covering architecture, testing procedures, and file locations.

## 1. Architecture and Implementation

The GGUF integration allows Fluxibri to load and run inference on models stored in the GGUF format, with support for both CPU fallback and NPU acceleration (pending SDK fixes).

### Key Source Code Files

- **Main Inference Engine**: `cmd/axera_gguf_inference.py` (880 lines)
- **GGUF Parser/Bridge**: `pkg/worker/backends/gguf_bridge.py` (340 lines)
- **Test Suite**: `tests/axera_gguf_integration_test.py` (480 lines)

### Current Capabilities

- **Working (Offline)**:
  - GGUF file parsing and metadata extraction.
  - Backend selection logic (NPU vs. CPU).
  - NPU initialization with a graceful CPU fallback.
  - Offline validation via an automated test suite.
- **Pending (Requires Network)**:
  - Model downloading.
  - Full end-to-end inference pipeline.
  - Performance benchmarking.

### Known Issues

- **High Priority**: NPU initialization fails with **error 127**, likely due to an Axera SDK or kernel module mismatch. The current workaround is a stable CPU fallback that achieves 2-5 tokens/second.

## 2. Testing

The integration includes a comprehensive, multi-phase test suite.

### Automated Tests

- **Offline Test Suite (Recommended First Step)**:

  ```bash
  python3 test_offline.py
  ```

  This script validates the core logic without requiring model downloads. It should pass 5 out of 6 tests.

- **Full Integration Test (Requires Model Files)**:

  ```bash
  python3 tests/axera_gguf_integration_test.py --all
  ```

- **Run Specific Test Phases**:

  ```bash
  # Phase 0: Environment validation
  python3 tests/axera_gguf_integration_test.py --phases 0

  # Phase 1: GGUF parsing
  python3 tests/axera_gguf_integration_test.py --phases 1

  # Phase 2: NPU initialization
  python3 tests/axera_gguf_integration_test.py --phases 2
  ```

### Test Data Files

- **Minimal Synthetic GGUF**: `models/test_model.gguf` (396 bytes)
- **Dummy Metadata GGUF**: `pkg/gguf/testdata/dummy.gguf` (14 KB)
- **Vocabulary Files**: `third_party/llama.cpp/models/ggml-vocab-*.gguf`

## 3. Workflow Example: Full Download and Test

This workflow demonstrates how to download a model and run a full inference test.

1. **Download Model**:

   ```bash
   mkdir -p ~/models
   wget -O ~/models/tinyllama.gguf \
     'https://huggingface.co/TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF/resolve/main/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf'
   ```

2. **Parse and Verify Model**:

   ```python
   import sys
   sys.path.insert(0, '/home/codeai/fluxibri_core/pkg')
   from worker.backends.gguf_bridge import GGUFModelBridge

   bridge = GGUFModelBridge('/home/codeai/models/tinyllama.gguf')
   print(bridge.summary())
   ```

3. **Run Inference**:

   ```bash
   python3 /home/codeai/fluxibri_core/cmd/axera_gguf_inference.py \
     --model ~/models/tinyllama.gguf \
     --prompt "What is machine learning?" \
     --max_tokens 100
   ```

4. **Run Full Test Suite**:

   ```bash
   cd /home/codeai/fluxibri_core
   python3 tests/axera_gguf_integration_test.py --all
   ```
