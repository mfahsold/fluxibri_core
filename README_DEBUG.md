# Debugging Report: Axera Workload Crash

## Summary
The `main_ax650` workload was crashing due to two distinct issues:
1. **Context Binding Error**: The application failed to bind a context to the thread, causing `AX_ENGINE_CreateHandle` to fail with "thread ... hasn't binded any context yet".
2. **Model Version Mismatch**: After fixing the context error, the application failed to load the model with `init axmodel failed`.

## Issue 1: Context Binding
- **Symptom**: `[E][context]... thread ... hasn't binded any context yet`.
- **Root Cause**: The application defaults to Device 0, which is in a bad state or invalid (`axclrtSetDevice(0)` returns error `-2144337532`). Device 1 is valid and functional.
- **Fix**: A custom shim (`libaxcl_shim_active_v5.so`) was created to:
    - Intercept `axclInit` and `axclrtSetDevice`.
    - Force the application to use **Device 1**.
    - Explicitly create and set a context (`axclrtCreateContext` + `axclrtSetCurrentContext`) if one is missing.
    - Mock `axclrtGetDeviceCount` to return 2 (to satisfy any internal validation checks).

## Issue 2: Model Version Mismatch
- **Symptom**: `[E][Init][ 171]: init axmodel(/model/axmodel/qwen3_p128_l0_together.axmodel) failed`.
- **Investigation**:
    - The runtime library (`libaxcl_rt.so`) version is **V3.6.4** (20250822).
    - The model file (`qwen3_p128_l0_together.axmodel`) header shows **Pulsar2 Version: 4.2**.
- **Conclusion**: The model was compiled with a newer toolchain (Pulsar2 V4.2) than the runtime supports (V3.6.4). This incompatibility prevents the model from loading.

## Resolution Strategy: Pulsar 2 Recompilation
We are proceeding with the **Pulsar 2 Recompilation Strategy** to recompile the model using the Pulsar 2 toolchain. This aims to produce a model compatible with the target environment (or update the environment if possible).

### Steps:
1.  **Setup**: Created `scripts/pulsar2/` with build config and calibration script.
2.  **Script**: Created `scripts/pulsar2_compile.sh` to automate the compilation process using `axera/pulsar2:latest`.
3.  **Execution**: The user should run `scripts/pulsar2_compile.sh` on a machine with Docker and access to the Pulsar 2 image.
4.  **Deployment**: After compilation, the new `.axmodel` files should be uploaded to the cluster.

### Shim Status
The active shim (`axcl_shim_active_v5.c`) is still required to fix the **Context Binding** issue (Device 0 vs Device 1) until the driver/runtime is fully updated or fixed.

## Shim Source Code
The shim source code is available in `axcl_shim_active_v5.c`.
