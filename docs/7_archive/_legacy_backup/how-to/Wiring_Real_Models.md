# # From Mock to Real: Three Paths

Your current setup uses a mock server. Here's how to wire real models:

# ## Path 1: Download a GGUF Model (5 minutes) ⚡ FASTEST

GGUF files are pre-quantized models optimized for local inference.

``` bash
# 1. Create models directory
mkdir -p ~/fluxibri_models

# 2. Download a small GGUF model (500MB - 2GB)
# Option A: Qwen2.5-1.5B (recommended)
cd ~/fluxibri_models
wget https://huggingface.co/Qwen/Qwen2.5-1.5B-Instruct-GGUF/resolve/main/qwen2.5-1.5b-instruct-q4_k_m.gguf

# Option B: Smaller - MiniCPM-1.2B
# wget https://huggingface.co/openbmb/MiniCPM-1.2B-GGUF/resolve/main/model-int4.gguf

# Option C: Smaller - SmolLM2-360M
# wget https://huggingface.co/HuggingFaceTB/SmolLM2-360M-Instruct-GGUF/resolve/main/SmolLM2-360M-Instruct-Q4_K_M.gguf

# 3. Verify download (should be 500MB-2GB)
ls -lh ~/fluxibri_models/*.gguf
```

# ## Path 2: Install llama-cpp-python (Load GGUF in Python)

``` bash
# Install llama-cpp-python (compiles with CMake, takes ~10 minutes on ARM64)
pip3 install llama-cpp-python

# Test it
python3 -c "from llama_cpp import Llama; print('✓ Ready!')"
```

# ## Path 3: Start Real Inference Server

Replace the mock server with a real one:

``` bash
cd /home/codeai/fluxibri_core

# Option A: Run with GGUF model
python3 cmd/real_inference_server/server.py \
  --port 8888 \
  --type llamacpp \
  --model ~/fluxibri_models/qwen2.5-1.5b-instruct-q4_k_m.gguf

# Option B: Run with HuggingFace Transformers
# (requires: pip3 install torch transformers)
python3 cmd/real_inference_server/server.py \
  --port 8888 \
  --type transformers \
  --model Qwen/Qwen2.5-1.5B-Instruct

# Option C: Run in mock mode (for testing without dependencies)
python3 cmd/real_inference_server/server.py --port 8888 --type mock
```

# ## Step 4: Test with ./ask.sh

``` bash
cd /home/codeai/fluxibri_core

# Make sure the server is running in another terminal
# Then prompt it:
./ask.sh "What is machine learning?"
./ask.sh "Explain Python" --max-tokens 100
./ask.sh --health
```

------------------------------------------------------------------------

# # Quick Setup (Copy-Paste)

``` bash
# Terminal 1: Start real inference server
cd /home/codeai/fluxibri_core
mkdir -p ~/fluxibri_models

# Download model (takes 5-20 minutes depending on speed)
cd ~/fluxibri_models
wget https://huggingface.co/Qwen/Qwen2.5-1.5B-Instruct-GGUF/resolve/main/qwen2.5-1.5b-instruct-q4_k_m.gguf

# Start server (first run will compile llama-cpp, takes ~10 min)
cd /home/codeai/fluxibri_core
pip3 install llama-cpp-python  # One-time install
python3 cmd/real_inference_server/server.py \
  --port 8888 \
  --type llamacpp \
  --model ~/fluxibri_models/qwen2.5-1.5b-instruct-q4_k_m.gguf

# Terminal 2: Test
cd /home/codeai/fluxibri_core
./ask.sh "Hello, real model!"
./ask.sh --health
```

------------------------------------------------------------------------

# # Recommended Models (by size)

  --------------------------------------------------------------------------------------------------------------------------------------------
  Model                   Size         Speed          Tokens           Link
  ----------------------- ------------ -------------- ---------------- -----------------------------------------------------------------------
  SmolLM2-360M-Instruct   150MB        8-12 tok/s     Fast             [HF
                                                                       Hub](https://huggingface.co/HuggingFaceTB/SmolLM2-360M-Instruct-GGUF)

  MiniCPM-1.2B            400MB        5-8 tok/s      Good             [HF Hub](https://huggingface.co/openbmb/MiniCPM-1.2B-GGUF)

  Qwen2.5-1.5B-GGUF ⭐    600MB        3-6 tok/s      Best             [HF Hub](https://huggingface.co/Qwen/Qwen2.5-1.5B-Instruct-GGUF)

  Mistral-7B-Q4           4GB          1-3 tok/s      Most capable     [HF Hub](https://huggingface.co/TheBloke/Mistral-7B-Instruct-v0.1-GGUF)
  --------------------------------------------------------------------------------------------------------------------------------------------

Speed estimates on ARM64 (Raspberry Pi 5, 4 threads)

------------------------------------------------------------------------

# # Why These Models?

-   **Quantized (Q4)**: 75% smaller, fast enough for Raspberry Pi
-   **Small (1.5B)**: Fit in RAM without swapping
-   **Instruction-tuned**: Can follow commands naturally
-   **GGUF Format**: Optimized for local CPU/GPU inference

------------------------------------------------------------------------

# # Architecture After Wiring

    User Query via ./ask.sh
        ↓
    cmd/npu_prompt/main.py (sends HTTP request)
        ↓
    cmd/real_inference_server/server.py (listening on 8888)
        ├─ Scenario A: With GGUF model
        │  └─ llama-cpp-python (actual inference!)
        │     └─ Real response from Qwen2.5-1.5B
        │
        ├─ Scenario B: With HF Transformers
        │  └─ torch + transformers (slow but works)
        │     └─ Real response from MiniCPM
        │
        └─ Scenario C: Mock mode
           └─ Simulated response (no dependencies)

------------------------------------------------------------------------

# # Troubleshooting

# ## Model download stalled

``` bash
# Use huggingface-cli for better control
pip3 install huggingface-hub
huggingface-cli download Qwen/Qwen2.5-1.5B-Instruct-GGUF \
  qwen2.5-1.5b-instruct-q4_k_m.gguf \
  --local-dir ~/fluxibri_models
```

# ## llama-cpp-python compilation failed

``` bash
# Install build dependencies
sudo apt-get install -y cmake build-essential

# Try again
pip3 install llama-cpp-python --no-cache-dir
```

# ## Server won't start

``` bash
# Check port 8888 is free
netstat -tln | grep 8888

# Or use a different port
python3 cmd/real_inference_server/server.py --port 9000
```

# ## Slow inference (1-2 tok/s)

-   Normal on ARM64 without GPU
-   Quicker models available (SmolLM2-360M)
-   Next: Enable AX8850 NPU acceleration (2-5x speedup)

------------------------------------------------------------------------

# # Next: NPU Acceleration

Once you have a real model working, the next step is to offload to the
AX8850 NPU:

1.  Convert model to ONNX format
2.  Install ONNX Runtime with AXera backend
3.  Load ONNX model instead of GGUF
4.  Get 2-5x speedup on NPU

See: `/docs/technical/NPU_Acceleration_Setup.md` (coming soon)

------------------------------------------------------------------------

# # Files Reference

-   `cmd/real_inference_server/server.py` - HTTP inference server
-   `cmd/npu_prompt/main.py` - Client that sends requests
-   `ask.sh` - User-friendly wrapper
-   `.env.local` - Configuration (AXERA_API_ADDR points to server)
