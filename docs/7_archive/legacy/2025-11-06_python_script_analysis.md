# Archive of Root-Level Python Scripts

- **Date Archived**: 2025-11-06
- **Reason for Archival**: To clean up the root directory and preserve historical test scripts as per the documentation refactoring plan. These scripts were primarily used for the initial integration, debugging, and validation of the Axera NPU.

## Summary of Scripts

This collection of Python scripts represents the iterative process of integrating the Axera NPU with the `llama.cpp` backend. They cover hardware diagnostics, library binding, performance testing, and fixing specific issues like context initialization and logit computation.

### 1. Core NPU Diagnostics and Activation

These scripts were used to establish a connection with the NPU hardware and diagnose low-level issues.

- `test_axera_npu.py`: The main performance benchmark script. Measures tokens/second to verify if NPU acceleration is active.
- `test_axera_hardware_direct.py`: Checks for device files (`/dev/axcl_host`), kernel modules (`ax_pcie_dev_host`), and PCIe status without relying on the `axcl-smi` tool.
- `test_axera_diagnostics_enhanced.py`: A deep diagnostic tool that uses `ctypes` to call library functions and decodes specific Axera error codes to pinpoint failures.
- `test_axera_activation_strategies.py`: An experimental script that tried various methods to initialize the NPU when direct activation was failing.
- `test_axera_device_activation_corrected.py`: Implements the correct, discovered sequence for NPU initialization (Old API `AXCL_ENGINE_Init` -> `AXCL_ENGINE_CreateContext` -> New API `axclrt...`).
- `test_axera_load_with_monitoring.py`: A comprehensive load testing script that runs inference while monitoring NPU/CPU utilization, memory, and power via `axcl-smi`.

### 2. GGUF Bridge and Offline Testing

These scripts focus on the software layer that bridges the GGUF model format with the Axera backend.

- `test_axera_gguf_bridge.py`: Tests the full pipeline from loading a GGUF model to running inference through the Axera bridge, comparing performance against a CPU baseline.
- `test_offline.py`: A suite for testing GGUF parsing and backend selection logic without requiring network access or a full model download.

### 3. Bug Fixes and Validation

These scripts target specific bugs encountered during development.

- `test_axera_context_fix.py` & `test_axera_context_simple.py`: Two scripts that explore and validate solutions for a critical context binding issue that initially prevented the NPU from being used.
- `test_logits_fix.py`: A validation script to ensure that the `_compute_logits` function was correctly extracting logit values from the `llama.cpp` backend instead of returning zeros.

### 4. Unified Inference and Application-Level Tests

These scripts represent higher-level, application-focused testing.

- `unified_axera_inference.py`: A key outcome of the integration effort. This script defines a `UnifiedAxeraInferenceEngine` class that can intelligently choose between the NPU and CPU backends, providing a single, reliable interface for inference.
- `test_axera_inference_detailed.py`: Runs inference with verbose, token-by-token output for granular debugging.
- `test_comprehensive_coding.py` & `test_quick_coding.py`: Scripts that run the model through complex and simple coding challenges to test its practical code generation capabilities under load.

### 5. Test Runner

- `test_axera_comprehensive.py`: A master test suite that runs a sequence of validation phases, from component checks to performance benchmarks.

## Conclusion

These scripts are archived as they are not part of the final, clean application code. However, they are valuable for understanding the history of the NPU integration and can be referenced for future low-level diagnostic work. The core logic from `unified_axera_inference.py` and the findings from the diagnostic scripts have been integrated into the main application's Go-based worker.
