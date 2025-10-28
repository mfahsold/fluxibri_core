---
title: "Axera GGUF Integration - Complete Index"
summary: "Index and quick navigation for Axera GGUF model integration system"
updated: 2025-01-17
---

## Axera GGUF Model Integration - Complete Documentation Index

### Getting Started

**New to the system?** Start here:

1. **Quick Reference** → `AXERA_GGUF_QUICK_REFERENCE.sh` (bash script with all commands)
2. **Quick Start Guide** → `docs/technical/guides/Axera_GGUF_QuickStart.md` (full guide)
3. **Simple Example** → `examples/example_simple_inference.py` (minimal working code)

### Core Implementation Files

**Main Inference Engine**:
- File: `cmd/axera_gguf_inference.py` (880 lines)
- Main class: `AxeraEngine`
- Features: NPU init strategies, CPU fallback, streaming inference, benchmarking

**GGUF Model Bridge**:
- File: `pkg/worker/backends/gguf_bridge.py` (340 lines)
- Main class: `GGUFModelBridge`
- Features: GGUF parsing, metadata extraction, backend selection, config generation

### Testing & Examples

**Examples** (copy-paste ready):
- `examples/example_simple_inference.py` - 3-step minimal example
- `examples/example_advanced_inference.py` - Streaming with metrics

**Test Suite**:
- `tests/axera_gguf_integration_test.py` - Comprehensive 6-phase test framework
- Run all phases: `python3 tests/axera_gguf_integration_test.py --model model.gguf`

### Documentation

**User Guides**:
- `docs/technical/guides/Axera_GGUF_QuickStart.md` - Complete quick start guide
- `AXERA_GGUF_IMPLEMENTATION.md` - Technical implementation details
- `AXERA_GGUF_DELIVERABLES.md` - What was built and status
- `AXERA_GGUF_QUICK_REFERENCE.sh` - Quick reference card (bash)

**This File**:
- `AXERA_GGUF_INDEX.md` - Navigation guide (you are here)

### Setup

**Automated Setup**:
```bash
bash setup_axera_gguf.sh
```

**Manual Setup**:
```bash
pip install llama-cpp-python
mkdir -p ~/models
mkdir -p /home/codeai/fluxibri_core/logs
```

### Quick Commands

**Prepare a model**:
```bash
wget -O ~/models/tinyllama.gguf \
  'https://huggingface.co/TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF/resolve/main/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf'
```

**Run simple inference**:
```bash
python3 cmd/axera_gguf_inference.py --model ~/models/tinyllama.gguf
```

**Run benchmarks**:
```bash
python3 cmd/axera_gguf_inference.py --model ~/models/tinyllama.gguf --benchmark
```

**Run full test suite**:
```bash
python3 tests/axera_gguf_integration_test.py --model ~/models/tinyllama.gguf
```

**Run examples**:
```bash
# Simple
python3 examples/example_simple_inference.py --model ~/models/tinyllama.gguf

# Advanced with metrics
python3 examples/example_advanced_inference.py --model ~/models/tinyllama.gguf
```

### Python API Usage

**Basic inference**:
```python
from cmd.axera_gguf_inference import AxeraEngine

engine = AxeraEngine(npu_only=False)
engine.load_model("~/models/model.gguf")

for token in engine.infer("Hello", max_tokens=50):
    print(token, end="", flush=True)
```

**Model analysis**:
```python
from pkg.worker.backends.gguf_bridge import GGUFModelBridge

bridge = GGUFModelBridge("~/models/model.gguf")
info = bridge.summary()
print(f"Backend: {info['recommended_backend']}")
```

**Benchmarking**:
```python
results = engine.benchmark("Test prompt", iterations=3)
print(f"Throughput: {results['avg_throughput']:.2f} tok/sec")
```

### Architecture Overview

**Data Flow**:
```
GGUF Model File
    ↓
GGUFModelBridge (metadata extraction)
    ↓
Backend Recommendation (CPU vs NPU)
    ↓
AxeraEngine (initialization + fallback)
    ↓
Inference (CPU: llama-cpp, NPU: when fixed)
    ↓
Token Stream
```

**NPU Initialization Strategies**:
1. Start vendor worker → init NPU
2. Direct NPU initialization
3. NPU reset → retry initialization
4. Fallback to CPU (llama-cpp)

### Key Components

**AxeraEngine Class**:
- Methods: `__init__()`, `load_model()`, `infer()`, `benchmark()`
- Strategy methods: `_init_npu_with_worker()`, `_init_npu_direct()`, `_init_npu_reset_retry()`
- Fallback: Automatic CPU (llama-cpp)

**GGUFModelBridge Class**:
- Methods: `get_backend_recommendation()`, `get_inference_config()`, `validate()`, `summary()`
- Binary parsing: Custom GGUF header reader
- No external GGUF dependencies

**Test Phases**:
- Phase 0: Environment validation
- Phase 1: GGUF parsing
- Phase 2: NPU initialization
- Phase 3: Model loading
- Phase 4: Inference
- Phase 5: Performance benchmarking

### Performance Baseline

**CPU (Measured)**:
- Small (< 500 MB): 2-5 tokens/sec
- Medium (1 GB): 1-2 tokens/sec
- Large (> 2 GB): < 0.5 tokens/sec

**NPU (Expected)**:
- 5-10× CPU speedup
- Status: Blocked on initialization (0x80060087)

### Status Dashboard

**Production Ready ✅**:
- CPU inference (llama-cpp)
- GGUF model loading
- Model analysis and metadata
- Error handling
- Test framework

**In Development 🔄**:
- NPU initialization (blocked on 0x80060087 error)
- Kernel daemon investigation

**Future ⏳**:
- NPU optimization
- ONNX support
- TensorRT support
- Distributed inference

### Troubleshooting

**Model not found**:
```bash
# Check path
ls -lh ~/models/*.gguf

# Use absolute path
python3 cmd/axera_gguf_inference.py --model /full/path/model.gguf
```

**Module import error**:
```bash
pip install llama-cpp-python --upgrade
```

**NPU unavailable (normal)**:
- System automatically uses CPU
- Provides reliable fallback
- NPU optimization pending

**CPU very slow**:
- Use smaller model (TinyLlama)
- Reduce token generation
- Check quantization (Q4_K_M recommended)

### File Organization

```
/home/codeai/fluxibri_core/
├── cmd/
│   └── axera_gguf_inference.py          [Main engine - 880 lines]
├── pkg/worker/backends/
│   └── gguf_bridge.py                   [GGUF bridge - 340 lines]
├── tests/
│   └── axera_gguf_integration_test.py   [Test suite - 480 lines]
├── examples/
│   ├── example_simple_inference.py      [50 lines]
│   └── example_advanced_inference.py    [150 lines]
├── docs/technical/guides/
│   └── Axera_GGUF_QuickStart.md         [400+ lines]
├── setup_axera_gguf.sh                  [Automation]
├── AXERA_GGUF_IMPLEMENTATION.md         [Implementation guide]
├── AXERA_GGUF_DELIVERABLES.md           [What was built]
├── AXERA_GGUF_QUICK_REFERENCE.sh        [Quick reference]
└── AXERA_GGUF_INDEX.md                  [This file]
```

### Code Statistics

- Main engine: 880 lines
- GGUF bridge: 340 lines
- Test suite: 480 lines
- Examples: 200 lines
- Documentation: 1200+ lines
- Scripts: 100 lines
- **Total: ~3,200 lines**

### Integration with Fluxibri

**Import paths**:
```python
from cmd.axera_gguf_inference import AxeraEngine
from pkg.worker.backends.gguf_bridge import GGUFModelBridge
```

**No breaking changes** to existing Fluxibri code.

**Worker service integration**:
```python
engine = AxeraEngine(npu_only=False)
engine.load_model(model_path)
for token in engine.infer(prompt):
    yield token
```

### References

**Upstream Projects**:
- AXERA-TECH/ax-llm: `/home/codeai/ax-llm/`
- llama-cpp: https://github.com/ggerganov/llama.cpp
- GGUF Format: https://github.com/ggerganov/ggml/blob/master/docs/gguf.md

**Documentation**:
- Quick Start: `docs/technical/guides/Axera_GGUF_QuickStart.md`
- Implementation: `AXERA_GGUF_IMPLEMENTATION.md`
- Deliverables: `AXERA_GGUF_DELIVERABLES.md`

### Support & Help

**Check these first**:
1. Quick Reference: `AXERA_GGUF_QUICK_REFERENCE.sh`
2. Quick Start: `docs/technical/guides/Axera_GGUF_QuickStart.md`
3. Examples: `examples/example_*.py`

**Run diagnostics**:
```bash
# Full test suite
python3 tests/axera_gguf_integration_test.py --model model.gguf --output results.json

# Just NPU check
python3 tests/axera_gguf_integration_test.py --model model.gguf --phases 2
```

**Check logs**:
```bash
ls -lh /home/codeai/fluxibri_core/logs/
```

### Next Steps

1. **Immediate**: Download a model and run examples
2. **Short-term**: Test with different models
3. **Medium-term**: Debug NPU initialization
4. **Long-term**: NPU enablement and optimization

---

**Navigation**: [Back to docs](../../docs/) | [View examples](../../examples/) | [Run tests](../../tests/)

**Last Updated**: 2025-01-17  
**Status**: ✅ Production Ready (CPU) | 🔄 NPU In Development
