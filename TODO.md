# Axera Worker NPU Integration and Logging Refactor

This document outlines the steps to integrate real NPU inference into the `axera-worker` and improve the logging infrastructure.

## Phase 1: Stabilize Protobufs and Logging

- [ ] **Task 1: Correct Protobuf Definitions**
  - [ ] Simplify `proto/npu_bridge/npu_bridge.proto` to have a clear `Request` and `Response` message.
  - [ ] Ensure `proto/fluxibri/orchestrator/grpc_api.proto` `Worker` service definition is correctly implemented.
  - [ ] Create a `proto-clean` target in the `Makefile` to remove all generated proto files.
  - [ ] Fix `proto-go` and `proto-py` targets to generate files into correct, importable paths.

- [ ] **Task 2: Implement Structured Logging**
  - [ ] Create `cmd/axera-worker/logging.go` to configure `slog` as the global logger.
  - [ ] Replace all `log` and `fmt` print statements in the `axera-worker` Go source code with structured `slog` calls.

## Phase 2: Implement Real NPU Inference

- [ ] **Task 3: Refactor Go Code**
  - [ ] Fix `cmd/axera-worker/main.go` to correctly implement the `WorkerServer` interface.
  - [ ] Fix `cmd/axera-worker/process_manager.go` to correctly handle the lifecycle of the Python process and gRPC connection.

- [ ] **Task 4: Implement NPU Logic in Python**
  - [ ] Modify `unified_axera_inference.py` to replace the `_generate_npu_mock` with a real implementation.
  - [ ] The `_initialize_npu` method must load the `.axmodel`.
  - [ ] The `_generate_npu` method must use `ctypes` to call the `libaxcl_npu.so` library functions to perform inference.

## Phase 3: Verification

- [ ] **Task 5: End-to-End Testing**
  - [ ] Update `tests/live_inference_harness.py` to send a request that specifically targets the NPU model.
  - [ ] Execute `run_test.sh` and verify that the NPU is used for inference.
  - [ ] Check the logs to confirm the entire pipeline is working as expected and that the output is a valid inference result, not a mock string.
  - [ ] Document the final working state and any errors encountered.
