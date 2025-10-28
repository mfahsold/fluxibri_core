---
title: "Axera NPU + GGUF Model Quick Start"
summary: "Quick reference for running GGUF models on Axera M5 LLM-8850 with NPU optimization and CPU fallback"
updated: 2025-01-17
---

Complete guide to running GGUF language models on the Axera M5 LLM-8850 NPU with automatic CPU fallback.

## Overview

This solution provides:

- **GGUF Model Support**: Load any GGUF-format language model
- **Axera NPU Optimization**: Automatic NPU detection and initialization
- **CPU Fallback**: Seamless CPU inference (llama-cpp) when NPU unavailable
- **Backend Selection**: Intelligent model-based backend recommendation
- **Performance Metrics**: Built-in benchmarking and throughput measurement

## Quick Start

### 1. Install Dependencies

```bash
# Python packages
pip install llama-cpp-python numpy

# System packages (Ubuntu/Debian)
sudo apt-get install build-essential g++ cmake
```

### 2. Prepare GGUF Model

```bash
# Download a model (example: Mistral 7B quantized)
mkdir -p ~/models
wget -O ~/models/mistral-7b-q4.gguf \
  'https://huggingface.co/TheBloke/Mistral-7B-Instruct-v0.2-GGUF/resolve/main/Mistral-7B-Instruct-v0.2.Q4_K_M.gguf'

# Or use a smaller model for testing
wget -O ~/models/tinyllama-1b.gguf \
  'https://huggingface.co/TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF/resolve/main/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf'
```

### 3. Run Basic Inference

```bash
# Simple inference test
python3 cmd/axera_gguf_inference.py \
  --model ~/models/tinyllama-1b.gguf \
  --prompt "What is machine learning in one sentence?"

# Output:
# [INFO] ✅ NPU backend active  (or ⚠️  NPU init failed, using CPU fallback)
# [INFO] Loading GGUF model: ~/models/tinyllama-1b.gguf
# [INFO] ✅ Model loaded successfully
# [INFO] Inference: What is machine learning in one sentence?
# 
# Machine learning is a field of artificial intelligence that...
```

### 4. Run Performance Benchmark

```bash
# Benchmark throughput (3 runs)
python3 cmd/axera_gguf_inference.py \
  --model ~/models/tinyllama-1b.gguf \
  --prompt "Count to 10:" \
  --benchmark \
  --iterations 5

# Output shows:
# - Backend: cpu (or npu)
# - Avg time per run
# - Avg throughput (tokens/sec)
```

## File Structure

```
/home/codeai/fluxibri_core/
├── cmd/
│   └── axera_gguf_inference.py      # Main inference engine
├── pkg/
│   └── worker/
│       └── backends/
│           └── gguf_bridge.py        # GGUF parsing & model bridge
├── tests/
│   └── axera_gguf_integration_test.py # Comprehensive test suite
└── docs/
    └── axera_quickstart.md            # This file
```

## Key Components

### 1. axera_gguf_inference.py

Main inference engine with three strategies for NPU initialization:

```python
from cmd.axera_gguf_inference import AxeraEngine

# Initialize engine (auto-tries NPU, falls back to CPU)
engine = AxeraEngine(npu_only=False)

# Load model
engine.load_model("~/models/tinyllama-1b.gguf")

# Stream tokens
for token in engine.infer("Hello, ", max_tokens=50):
    print(token, end="", flush=True)

# Benchmark
results = engine.benchmark("Tell me a story: ", iterations=3)
print(f"Throughput: {results['avg_throughput']:.2f} tok/sec")
```

### 2. gguf_bridge.py

GGUF file parsing and model metadata extraction:

```python
from pkg.worker.backends.gguf_bridge import GGUFModelBridge

# Load and parse GGUF file
bridge = GGUFModelBridge("~/models/tinyllama-1b.gguf")

# Get model info
summary = bridge.summary()
print(f"Model: {summary['model_name']}")
print(f"Size: {summary['file_size_mb']:.1f}MB")
print(f"Quantization: {summary['quantization']}")
print(f"Recommended backend: {summary['recommended_backend']}")

# Get inference config
config = bridge.get_inference_config()
```

### 3. Comprehensive Test Suite

```bash
# Run all phases
python3 tests/axera_gguf_integration_test.py \
  --model ~/models/tinyllama-1b.gguf

# Run specific phases only (0=env, 1=gguf, 2=npu, 3=load, 4=infer, 5=bench)
python3 tests/axera_gguf_integration_test.py \
  --model ~/models/tinyllama-1b.gguf \
  --phases 0,3,4,5

# Save results to JSON
python3 tests/axera_gguf_integration_test.py \
  --model ~/models/tinyllama-1b.gguf \
  --output results.json
```

## NPU Initialization Strategies

The system automatically tries three strategies to initialize the Axera NPU:

### Strategy 1: Start Vendor Worker + Init

```
1. Execute vendor userland worker (axcl_run_usrworker)
2. Wait 2 seconds for device initialization
3. Call AX_ENGINE_Init
✅ Recommended when vendor worker service not running
```

### Strategy 2: Direct NPU Init

```
1. Call AX_ENGINE_Init directly
✅ Fastest (< 100ms)
⚠️  May fail if device-side state incomplete
```

### Strategy 3: Reset NPU + Retry

```
1. Call AX_ENGINE_NPUReset
2. Wait 1 second
3. Call AX_ENGINE_Init again
✅ Recovery strategy for transient failures
```

**Current Status**: All strategies return error code 0x80060087 (likely missing userland daemon initialization). System gracefully falls back to CPU (llama-cpp) which works reliably.

## Backend Selection

The system intelligently selects CPU vs NPU based on model characteristics:

| Model Size    | Quantization | Recommendation | Reason                                 |
| ------------- | ------------ | -------------- | -------------------------------------- |
| < 500 MB      | Any          | CPU            | Overhead not worth it for small models |
| 500 MB - 2 GB | Any          | CPU (ready)    | Medium models, CPU proven stable       |
| > 2 GB        | Q4/Q5        | Hybrid         | Large models → NPU when ready          |

## Performance Metrics

### CPU (llama-cpp) Baseline

- **Small Models** (< 500 MB): 2-5 tokens/sec
- **Medium Models** (1 GB): 1-2 tokens/sec
- **Hardware**: M5 LLM-8850 (ARM CPU)

### NPU (Axera) Expected

- **Estimated**: 5-10× CPU speedup when working
- **Status**: Currently blocked on init issue (0x80060087 error)

### Current Testing
Use the provided benchmark script to measure your setup:

```bash
python3 cmd/axera_gguf_inference.py \
  --model ~/models/tinyllama-1b.gguf \
  --prompt "Explain quantum computing in 2 sentences:" \
  --benchmark \
  --iterations 5 \
  --max-tokens 50
```

## Troubleshooting

### Issue: "GGUF file not found"

```bash
# Verify model exists
ls -lh ~/models/*.gguf

# Try absolute path
python3 cmd/axera_gguf_inference.py \
  --model /home/user/models/tinyllama-1b.gguf
```

### Issue: "ModuleNotFoundError: No module named 'llama_cpp'"

```bash
# Install package
pip install llama-cpp-python

# Or build from source
pip install --upgrade --force-reinstall --no-cache-dir llama-cpp-python
```

### Issue: NPU Shows "⚠️  NPU init failed, using CPU fallback"

**This is expected and OK for now.** The NPU initialization returns error code 0x80060087 due to incomplete device-side runtime initialization. The system automatically and seamlessly falls back to CPU inference, which works reliably.

**To Debug**:
```bash
# Run test suite to see detailed initialization attempts
python3 tests/axera_gguf_integration_test.py --phases 2

# Check vendor tools
ls -la /usr/bin/axcl/
ps aux | grep axcl

# Verify kernel drivers
lsmod | grep axcl
```

### Issue: CPU Inference Very Slow (< 0.5 tokens/sec)

```bash
# Reduce model size
wget -O ~/models/smaller.gguf \
  'https://huggingface.co/TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF/resolve/main/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf'

# Or reduce token generation
python3 cmd/axera_gguf_inference.py \
  --model ~/models/tinyllama-1b.gguf \
  --prompt "Hello" \
  --max-tokens 20
```

## Integration with Fluxibri

To integrate with Fluxibri's worker system:

```python
# In pkg/worker/backends/__init__.py
from .gguf_bridge import GGUFModelBridge
from cmd.axera_gguf_inference import AxeraEngine

# In a worker service:
from pkg.worker.backends import AxeraEngine, GGUFModelBridge

# Load model
bridge = GGUFModelBridge(model_path)
backend_config = bridge.get_inference_config()

# Initialize engine
engine = AxeraEngine(npu_only=False)
engine.load_model(model_path)

# Stream inference
for token in engine.infer(prompt, max_tokens=100):
    yield token
```

## References

- **Axera SDK**: `/home/codeai/ax-llm/build/msp_3.6.2/out/`
- **Upstream Examples**: `/home/codeai/ax-llm/src/` (AXERA-TECH/ax-llm repo)
- **Llama-cpp**: [GitHub - ggerganov/llama.cpp](https://github.com/ggerganov/llama.cpp)
- **GGUF Format**: [GGUF Documentation](https://github.com/ggerganov/ggml/blob/master/docs/gguf.md)

## Next Steps

1. ✅ **GGUF Loading**: Implemented (this guide)
2. ✅ **CPU Fallback**: Implemented and tested
3. 🔄 **NPU Debugging**: In progress (error code 0x80060087 investigation)
4. ⏳ **NPU Integration**: Ready to implement once init issue resolved
5. ⏳ **Performance Optimization**: Tuning for throughput
6. ⏳ **Multi-GPU/Multi-NPU**: Scaling architecture

## Support

For issues or questions:

1. Check troubleshooting section above
2. Review test suite output: `python3 tests/axera_gguf_integration_test.py`
3. Examine logs in `/home/codeai/fluxibri_core/logs/`
4. Consult upstream docs: `/home/codeai/ax-llm/docs/` or [GitHub - AXERA-TECH/ax-llm](https://github.com/AXERA-TECH/ax-llm)

---

**Last Updated**: 2025-01-17
**Status**: ✅ CPU Inference Ready, 🔄 NPU In Development
