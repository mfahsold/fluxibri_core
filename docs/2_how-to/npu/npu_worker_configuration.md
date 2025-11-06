---
title: "NPU Worker Configuration Guide"
summary: "A detailed guide for setting up a verified, high-performance Axera NPU worker configuration."
updated: 2025-11-06
---

This document provides the specific, verified configuration required to achieve high-performance inference (7 tokens/second) with the Axera NPU worker.

## 1. Core Architecture

The NPU worker relies on a Python-based process bridge to communicate with the hardware, bypassing a bug in the Go SDK. The key components are:

- **Go Worker**: The main gRPC service.
- **`npu_process.py`**: A Python script that acts as a bridge between the Go process and the NPU.
- **`main_axcl_aarch64`**: The binary that executes the model on the NPU.
- **`qwen3_tokenizer_uid.py`**: A mandatory, standalone tokenizer service.

For a visual diagram, see the [NPU Activation and Troubleshooting Guide](./npu_activation_and_troubleshooting.md).

## 2. Verified Configuration

This setup has been tested and confirmed to deliver ~7 tokens/second on the Qwen3-1.7B model.

### 2.1. Tokenizer Service

The tokenizer **must** be running as a separate, persistent service.

- **Command**:

  ```bash
  nohup /home/codeai/fluxibri_core/axera_venv/bin/python3 ./Qwen3-1.7B/qwen3_tokenizer_uid.py > /tmp/tokenizer.log 2>&1 &
  ```

- **Port**: It listens on port `12345`.
- **Verification**:

  ```bash
  curl http://127.0.0.1:12345/
  ```

  You should receive a confirmation message from the service.

### 2.2. NPU Model Configuration (`post_config.json`)

This file controls the behavior of the NPU inference process.

- **Location**: `/home/codeai/fluxibri_core/Qwen3-1.7B/post_config.json`
- **CRITICAL Setting**:

  ```json
  {
    "enable_temperature": false,
    "top_k": 1
  }
  ```

  - `"enable_temperature"` **must be `false`**. Setting it to `true` will cause the model to hang indefinitely.
  - `"top_k": 1` is used for sampling instead.

### 2.3. Model and Executable Paths

Ensure all required files are in their correct locations:

- **NPU Models**: The 28 `.axmodel` files must be located in `/home/codeai/fluxibri_core/Qwen3-1.7B/qwen3-1.7b-ax650/`.
- **NPU Executable**: `main_axcl_aarch64` should be in the system's `PATH` or called via its absolute path.
- **Python Bridge**: `npu_process.py` is located within the `cmd/axera-worker/` directory.

## 3. Manual Invocation Test

Use this command to perform a direct test of the Python bridge and NPU stack.

1. **Ensure the tokenizer service is running.**
2. Execute the following command:

   ```bash
   echo '{"model": "qwen3-1.7b", "prompt": "What is the capital of France? Be concise."}' | \
     python3 ./cmd/axera-worker/npu_process.py
   ```

### Expected Output

The command will return a JSON object. The actual model output will be a hex-encoded string within that JSON.

```json
{
  "response": "50617269732e"
}
```

- The hex string `50617269732e` decodes to `Paris.`.
- **Note**: The `npu_process.py` script is responsible for parsing the raw output from `main_axcl_aarch64`, which includes initialization logs. The script should isolate and return only the final JSON response.
