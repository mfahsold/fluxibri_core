---
title: "# AX8850 NPU Quick Start Guide"
updated: 2026-01-09
---

# # AX8850 NPU Quick Start Guide

**Status:** ✅ AX8850 NPU **DETECTED** on Raspberry Pi 5 - Device ID:
`0001:01:00.0 Multimedia video controller: Axera Semiconductor Co., Ltd Device 0650` -
Detection method: lspci ✅

------------------------------------------------------------------------

# # What You Need

# ## Hardware (✅ Already Have)

-   Raspberry Pi 5 (8GB RAM)
-   M5Stack LLM-8850 (AX8850 NPU) - **INSTALLED & DETECTED** ✅

# ## Software (⚠️ Still Need)

1.  **AXCL SDK** - Official Axera library
    - Download from: https://www.axera.tech/downloads (requires
        registration)
    - Size: \~500 MB
    - Time: \~30 minutes to install & setup
2.  **ax-llm** - Axera's inference engine
    - Repository: https://github.com/AXERA-TECH/ax-llm
    - Size: \~300 MB
    - Time: \~20 minutes to build
3.  **ONNX Models** - Quantized models for AX8850
    - Qwen2.5-1.5B-Instruct (RECOMMENDED)
    - MiniCPM-1.2B (ALTERNATIVE)
    - Source: https://huggingface.co/AXERA-TECH

------------------------------------------------------------------------

# # Setup Steps (Estimated: 1-2 hours total)

# ## Step 1: Install AXCL SDK (30 min)

``` bash
# 1. Download AXCL SDK from Axera
# https://www.axera.tech/downloads
# (Requires account registration)

# 2. Extract and install
tar -xzf axcl-*.tar.gz
sudo mv axcl /opt/

# 3. Set environment variables
export AXCL_ROOT=/opt/axcl
echo 'export AXCL_ROOT=/opt/axcl' >> ~/.bashrc

# 4. Verify installation
ls $AXCL_ROOT/lib/      # Should show: libaxcl.so, libaxsyslog.so, etc.
$AXCL_ROOT/bin/axinfo  # Should show: NPU info, firmware version, etc.
```

# ## Step 2: Build ax-llm (20 min)

``` bash
# 1. Clone ax-llm repository
git clone https://github.com/AXERA-TECH/ax-llm.git
cd ax-llm

# 2. Build from source
mkdir build
cd build
cmake .. \
  -DAXCL_ROOT=/opt/axcl \
  -DCMAKE_BUILD_TYPE=Release \
  -DBUILD_EXAMPLES=ON
make -j4

# 3. Verify build
./bin/ax_llm --version  # Should show version info
```

# ## Step 3: Download ONNX Models (10 min)

``` bash
# Create model directories
mkdir -p ~/fluxibri_core/models/axera

# Option A: Download from AXERA-TECH HuggingFace (RECOMMENDED)
huggingface-cli download AXERA-TECH/Qwen2.5-1.5B-Instruct-ONNX \
  --local-dir ~/fluxibri_core/models/axera/Qwen2.5-1.5B-Instruct

# Option B: Or download manually
# https://huggingface.co/AXERA-TECH/Qwen2.5-1.5B-Instruct-ONNX

# Verify download
ls -lh ~/fluxibri_core/models/axera/
```

------------------------------------------------------------------------

# # Testing: Simple Inference

# ## Test 1: Quick Smoke Test (All Prompts)

``` bash
# Run included test script
python3 scripts/test/test_npu_simple.py

# Output: Tests 2 models (Qwen2.5-1.5B, MiniCPM-1.2B) with 6 different prompts
# Expected: ✅ ALL TESTS PASSED
```

# ## Test 2: Direct CLI Test with Qwen2.5-1.5B

``` bash
# Simple inference with Qwen2.5-1.5B
~/ax-llm/build/bin/ax_llm \
  --model ~/fluxibri_core/models/axera/Qwen2.5-1.5B-Instruct/model.onnx \
  --prompt "What is machine learning?" \
  --max-tokens 100 \
  --temperature 0.7

# Expected Output:
# Machine learning is a subset of artificial intelligence
# where systems learn from data patterns...
```

# ## Test 3: Various Prompts

Try these prompts to test different scenarios:

``` bash
# Quick factual question
~/ax-llm/build/bin/ax_llm \
  --model ~/fluxibri_core/models/axera/Qwen2.5-1.5B-Instruct/model.onnx \
  --prompt "What is the capital of France?" \
  --max-tokens 20

# Explanation/reasoning
~/ax-llm/build/bin/ax_llm \
  --model ~/fluxibri_core/models/axera/Qwen2.5-1.5B-Instruct/model.onnx \
  --prompt "Explain how photosynthesis works in simple terms." \
  --max-tokens 150

# Code generation
~/ax-llm/build/bin/ax_llm \
  --model ~/fluxibri_core/models/axera/Qwen2.5-1.5B-Instruct/model.onnx \
  --prompt "Write a Python function to calculate factorial." \
  --max-tokens 100
```

------------------------------------------------------------------------

# # Performance Expectations

# ## With Qwen2.5-1.5B on AX8850 NPU

  Metric                           Expected
  -------------------------------- ----------------------------
  **TTFT** (Time To First Token)   200-350ms
  **Token Rate**                   8-15 tokens/second
  **Power Consumption**            2-4W
  **Memory (NPU)**                 \~1.5 GB
  **Accuracy**                     Similar to CPU (quantized)

# ## Comparison: CPU vs NPU

  Metric       llama.cpp CPU   AX8850 NPU    Speedup
  ------------ --------------- ------------- -----------------------
  TTFT         1500-2000ms     250-350ms     **5-8x faster**
  Token Rate   2-3 tok/s       10-15 tok/s   **4-6x faster**
  Power        \~5-8W          \~2-4W        **2x more efficient**

------------------------------------------------------------------------

# # Troubleshooting

# ## "AX8850 not detected"

``` bash
# Check physically: Is the M5Stack card in the PCIe slot?
# Verify detection:
lspci | grep -i axera
# Should show: Axera Semiconductor Co., Ltd Device 0650

# If not found:
1. Power cycle Raspberry Pi
2. Reseat the M5Stack card in PCIe slot
3. Check firmware: dmesg | grep -i axera
```

# ## "AXCL SDK not found"

``` bash
# Verify installation
ls /opt/axcl/lib/
# Should show: libaxcl.so, libaxsyslog.so, etc.

# If not installed:
1. Download from https://www.axera.tech/downloads
2. Extract: tar -xzf axcl-*.tar.gz
3. Install: sudo mv axcl /opt/
4. Set env: export AXCL_ROOT=/opt/axcl
```

# ## "ax_llm binary not found"

``` bash
# Rebuild from source
cd ~/ax-llm/build
cmake ..
make -j4

# Binary location: ~/ax-llm/build/bin/ax_llm
```

# ## "ONNX model not found"

``` bash
# Download model from HuggingFace
huggingface-cli download AXERA-TECH/Qwen2.5-1.5B-Instruct-ONNX \
  --local-dir ~/fluxibri_core/models/axera/

# Verify download
ls ~/fluxibri_core/models/axera/
```

# ## "Inference timeout (slow)"

-   First run may be slow due to model loading: **5-10 seconds normal**
-   Subsequent runs should be **250-350ms TTFT**
-   If consistently slow: Check CPU load (`top`) or NPU memory
    (`$AXCL_ROOT/bin/axinfo`)

------------------------------------------------------------------------

# # Files & Configuration

# ## Setup Scripts

-   `scripts/deploy/setup_hybrid_worker.sh` - Auto-configure .env.local
-   `scripts/test/test_npu_simple.py` - Simple smoke test (2 models, 6
    prompts)

# ## Configuration

-   `.env.local` - Auto-generated with:
    - `AXERA_ENABLE=1`
    - `AXCL_ROOT=/opt/axcl`
    - `AX_LLM_MODEL_DIR=/path/to/models/axera`
    - `AX_LLM_DEFAULT_MODEL=Qwen2.5-1.5B-Instruct`

# ## Models Directory

    models/axera/
    ├── Qwen2.5-1.5B-Instruct/
    │   ├── config.json
    │   ├── model.onnx
    │   └── tokenizer.json
    └── MiniCPM-1.2B/
        ├── config.json
        ├── model.onnx
        └── tokenizer.json

------------------------------------------------------------------------

# # Next Steps

# ## ✅ Completed

-   Hardware detected (AX8850 NPU recognized via lspci)
-   Hybrid backend architecture designed (Go code ready)
-   Python test framework created

# ## 🟡 In Progress

-   AXCL SDK installation (waiting for download)
-   ax-llm build from source
-   ONNX model download

# ## 🔄 Next

1.  Install AXCL SDK (30 min)
2.  Build ax-llm (20 min)
3.  Download Qwen2.5-1.5B model (10 min)
4.  Run smoke test (`python3 scripts/test/test_npu_simple.py`)
5.  Test with different prompts
6.  Verify performance benchmarks

# ## 🎯 Later (Phase 2)

-   Integrate with Go backend via cgo
-   Connect to Fluxibri orchestrator
-   Add to llm-d worker pool

------------------------------------------------------------------------

# # Quick Reference

# ## Enable Environment

``` bash
export AXCL_ROOT=/opt/axcl
export PATH=$PATH:~/ax-llm/build/bin
```

# ## Quick Test

``` bash
# Single prompt test
ax_llm --model ~/fluxibri_core/models/axera/Qwen2.5-1.5B-Instruct/model.onnx \
       --prompt "What is AI?" \
       --max-tokens 50

# All tests
python3 scripts/test/test_npu_simple.py
```

# ## Check Status

``` bash
# NPU device
lspci | grep -i axera

# AXCL SDK
ls $AXCL_ROOT/lib/

# Models
ls ~/fluxibri_core/models/axera/
```

------------------------------------------------------------------------

# # Resources

-   **AXERA Official:** https://www.axera.tech/
-   **ax-llm GitHub:** https://github.com/AXERA-TECH/ax-llm
-   **Models (HuggingFace):** https://huggingface.co/AXERA-TECH
-   **M5Stack LLM-8850:** https://docs.m5stack.com/
-   **Raspberry Pi 5:**
    https://www.raspberrypi.com/products/raspberry-pi-5/

------------------------------------------------------------------------

# # Support

Having issues? Check:

1.  **Hardware Setup:** Is the M5Stack card physically installed and
    detected?

    ``` bash
    lspci | grep -i axera  # Should show Device 0650
    ```

2.  **AXCL SDK:** Is it installed and environment set?

    ``` bash
    ls $AXCL_ROOT/lib/  # Should show libraries
    ```

3.  **ax-llm Build:** Did it compile successfully?

    ``` bash
    ~/ax-llm/build/bin/ax_llm --version
    ```

4.  **Models:** Are ONNX files present?

    ``` bash
    ls ~/fluxibri_core/models/axera/*/model.onnx
    ```

5.  **Run Test:** Execute smoke test for diagnostics

    ``` bash
    python3 scripts/test/test_npu_simple.py
    ```

------------------------------------------------------------------------

**Status as of 2025-10-27:** - ✅ AX8850 NPU detected on Raspberry Pi
5 - ✅ Architecture & backend abstraction ready (Go) - ✅ Python test
framework created - 🟡 Awaiting AXCL SDK download & installation - 🟡
Awaiting ax-llm build - 🟡 Awaiting ONNX model download

**ETA to first real inference:** 1-2 hours (after SDK/model downloads)
