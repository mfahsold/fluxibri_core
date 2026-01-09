---
title: "Manual Inference Test - 2025-10-27"
updated: 2026-01-09
---

# Manual Inference Test - 2025-10-27

# # Current Status

# ## ✅ CPU Inference Working

-   **Model**: Mistral-7B (Q4_K_M quantization)
-   **Throughput**: 1.85 tok/s
-   **Time for 59 tokens**: 31.85 seconds
-   **Context window**: 2048 tokens (model supports 32768)
-   **Status**: Production-ready for baseline

# ## ⚠ Axera NPU Services Not Running

-   **Kernel modules**: ✓ Loaded (ax_pcie_p2p_rc, axcl_host,
    ax_pcie_mmb, ax_pcie_msg, ax_pcie_host_dev)
-   **M.2 HAT Hardware**: ✓ Detected (PCIe interface)
-   **HTTP API (port 8000)**: ✗ Not responding
-   **Tokenizer (port 12345)**: ✗ Not responding
-   **Status**: Services not started yet

# # Next Steps for Axera Integration

# ## 1. Start Axera Services

The actual Axera ax-llm SDK is located at `/home/codeai/ax-llm/`. To
start the services:

``` bash
# Option A: Use the provided startup script
cd /home/codeai/fluxibri_core
bash scripts/start_axera_services.sh start local

# Option B: Start services manually from ax-llm directory
cd /home/codeai/ax-llm
# (Depends on having main_api binary built and models available)
```

# ## 2. Prepare ONNX Models for Axera

The Axera NPU requires ONNX-format models, not GGUF format. Available
models: - Located at: `/home/codeai/cv_demo/Qwen3-0.6B/` (Qwen3
example) - Required for: `/home/codeai/fluxibri_core/models/ax_llm/`
(Fluxibri integration)

# ## 3. Build/Deploy main_api

The `main_api` HTTP server needs to be built or obtained from: - Axera
SDK: `/home/codeai/ax-llm/src/main_api.cpp` - Or use pre-built binaries
from deployment images

# ## 4. Route Through ask.sh

Once services are running:

``` bash
# Test Axera API
curl -X POST http://127.0.0.1:8000/api/generate \
  -H "Content-Type: application/json" \
  -d '{"prompt":"Hello","max_tokens":50}'

# Then integrate into ask.sh
./ask.sh "What is quantum computing?"
```

# # Performance Expectations

Once Axera is operational:

  Backend            Throughput        Latency             Status
  ------------------ ----------------- ------------------- -----------------
  CPU (Mistral-7B)   1.85 tok/s        \~540 ms/token      ✅ Working
  Vulkan GPU         1.72 tok/s        \~580 ms/token      ✅ Working
  **Axera NPU**      **10.57 tok/s**   **\~95 ms/token**   ⏳ To be tested
  **Improvement**    **+474%**         **-82%**            **Target**

# # Testing Commands

``` bash
# 1. Test CPU inference (baseline)
python3 scripts/test_cpu_inference.py

# 2. Check Axera hardware
python3 cmd/llm8850_diagnostics.py

# 3. Check Axera processes
ps aux | grep -E "ax|llm|tokenizer|main_api"

# 4. Check ports
netstat -ltnp | grep -E ":8000|:12345"

# 5. Test full inference pipeline
bash scripts/test_axera_inference_manual.sh
```

# # Files Created

-   `scripts/test_cpu_inference.py` - CPU baseline test (299 lines)
-   `scripts/test_axera_inference_manual.sh` - Multi-backend test script
-   `scripts/start_axera_services.sh` - Service startup management
-   `deploy/systemd/axera-main_api.service` - Systemd unit (main API)
-   `deploy/systemd/axera-tokenizer.service` - Systemd unit (tokenizer)
-   `docs/2_how-to/guides/LLM8850_Runbook.md` - Operations runbook

# # Key Insights

1.  **Hardware Present**: M.2 HAT and kernel drivers confirmed working
2.  **CPU Ready**: Mistral-7B baseline shows consistent \~1.85 tok/s
3.  **Models Available**: GGUF format confirmed, need ONNX for Axera
4.  **Services**: Need to start main_api and tokenizer from Axera SDK
5.  **Integration**: HTTP API pattern matches what Fluxibri needs

# # References

-   Axera SDK: `/home/codeai/ax-llm/`
-   Hardware diagnostics: `cmd/llm8850_diagnostics.py`
-   Integration wrapper: `pkg/worker/backends/axera_llm_wrapper.go` (Go)
-   Python bridge: `cmd/axera_inference.py`
-   Ask.sh: `ask.sh`

------------------------------------------------------------------------

Generated: 2025-10-27 19:58 UTC Next review: After Axera services are
online
