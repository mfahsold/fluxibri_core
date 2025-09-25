---
title: Initial Testing Plan
summary: Snapshot of devcontainer test results, lint, and next actions.
updated: 2025-09-26
---

# Initial Testing Plan

This document summarizes the current status of the build and test pipeline on the development container. All steps follow the guidelines in [AGENTS.md](../../AGENTS.md).

## Environment Preparation
- `scripts/setup_llama_cpp.sh --arch $(go env GOARCH)` built the `llama.cpp` static libraries successfully and generated `local_env/llama_env.sh`.
- The environment variables from that file were sourced before running the tests.

## Pre-commit Hooks
Running `pre-commit` after installing `staticcheck` still reports a failing `staticcheck` step due to deprecated API usage warnings.

## Test Results
Executing `CGO_ENABLED=1 go test -tags llama ./...` took about 2 minutes and ended with two failing packages:
- `pkg/builder`: `TestBuildRunsSubmoduleUpdate` fails because the test expects the submodule update step to succeed.
- `pkg/llm_service`: `TestNewFromEnv_Default` fails when loading a stub model file, reporting `invalid magic characters: 'stub', expected 'GGUF'`.

All other packages pass.

## Next Steps
1. Investigate why `pkg/builder` reports the submodule as missing even though it was checked out. The test may assume an empty directory.
2. Provide a minimal GGUF test model or adjust the `llm_service` tests so that a stub can be loaded without failing.
3. Configure `staticcheck` to ignore the deprecation warnings or update the code to use the new `grpc` client API.
4. After addressing the failing tests and linting step, rerun `pre-commit` and the full test suite.

*Takeaway: the build process succeeds, but the test suite requires attention before starting CLI experiments.*
