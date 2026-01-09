---
title: "Axera NPU Worker Integration Log"
updated: 2026-01-09
---


# Axera NPU Worker Integration Log

This document consolidates the experiments, notes, and temporary files related to the integration of the Axera AX8850 NPU into the Fluxibri project.

## Phase 1: Initial Exploration & Standalone Execution (Completed)

- **Objective**: Get the Axera NPU running in a standalone capacity.
- **Key Activities**:
  - Cloned the `AXERA-TECH/Qwen3-0.6B` and `Qwen3-1.7B` model repositories from Hugging Face.
  - Installed `axclhost` drivers and DKMS modules via the M5Stack APT repository.
  - Verified NPU presence with `lspci` and driver status with `axcl-smi`.
  - Successfully ran the `run_qwen3_0.6b_int8_ctx_axcl_aarch64.sh` script, confirming the NPU, tokenizer, and inference binary are functional.
  - Identified that the inference binary (`main_axcl_aarch64`) is an interactive shell, requiring programmatic `stdin`/`stdout` for integration.
- **Outcome**: Confirmed a viable path for NPU inference. The hardware and low-level software stack are working correctly.

## Phase 2: Integration as a Fluxibri Worker (In Progress)

- **Objective**: Architect and implement a dedicated `axera-worker` to integrate the NPU into the Fluxibri `llm-d` stack.
- **Architectural Plan**:
  1. **Create `cmd/axera-worker`**: A new Go application to encapsulate all Axera-related logic.
  2. **Implement gRPC Server**: The worker will expose the standard `worker.Worker` gRPC interface.
  3. **Build a Process Manager**: A Go component to manage the lifecycle of the Python tokenizer and the `main_axcl_aarch64` inference binary. It will handle process spawning, `stdin`/`stdout` piping, and error handling.
  4. **Develop a Dockerfile**: A dedicated `Dockerfile` will package the Go binary, Axera drivers, model files, and all dependencies into a container image. It will also handle mounting the `/dev/ax-npu` device.
  5. **Update Docker Compose**: The `axera-worker` will be added as a new service in `deploy/compose/docker-compose.yml`.
  6. **Extend Configuration**: New settings will be added to `.env` to configure the worker, including a new `WORKER_NPU_BACKEND` tier.
  7. **Update Orchestrator**: The orchestrator's routing logic will be modified to dispatch jobs to the new `axera` tier.
  8. **Update Build System**: The `Makefile` and `scripts/` will be updated to include build targets for the new worker.

## File Consolidation

The following files were generated during the initial exploration phase and are now superseded by this document. They will be removed to clean up the workspace.

- `AXERA_COMPILER_ACTION_PLAN.sh`
- `AXERA_COMPILER_RESEARCH.md`
- `AXERA_DIY_SOFTWARE_STACK.md`
- `AXERA_DRIEST_PATH.sh`
- `AXERA_GGUF_CHECKLIST.md`
- `AXERA_GGUF_COMPLETE_SUMMARY.sh`
- `AXERA_GGUF_DELIVERABLES.md`
- `AXERA_GGUF_IMPLEMENTATION.md`
- `AXERA_GGUF_INDEX.md`
- `AXERA_GGUF_QUICK_REFERENCE.sh`
- `AXERA_GGUF_README.md`
- `AXERA_HARDWARE_INVESTIGATION_COMPLETE.md`
- `AXERA_IMPLEMENTATION_SUMMARY.py`
- `AXERA_KISS_PATH.md`
- `AXERA_LOAD_TEST_QUICKSTART.py`
- `AXERA_NEXT_STEPS.txt`
- `AXERA_NPU_ACTIVATION_SESSION.md`
- `AXERA_NPU_ENABLEMENT_GUIDE.md`
- `AXERA_QUICK_ACTION_PLAN.md`
- `AXERA_REALITY_CHECK.md`
- `axera.test`
- `build_axera_source.sh`
- `build_llama_axera.py`
- `check_npu_quick.sh`
- `create_minimal_gguf.py`
- `final_axera_build.sh`
- `monitor_axera_hardware.py`
- `NPU_*.md`
- `NPU_*.txt`
- `NPU_*.sh`
- `QWEN_*.md`
- `qwen_quickstart.sh`
- `REAL_INFERENCE_INTEGRATION.md`
