#!/usr/bin/env bash
# Quick Reference Card for Axera GGUF Integration
# Save this for easy reference

cat << 'EOF'

╔══════════════════════════════════════════════════════════════════════════╗
║           AXERA GGUF MODEL INTEGRATION - QUICK REFERENCE                ║
╚══════════════════════════════════════════════════════════════════════════╝

SETUP
─────────────────────────────────────────────────────────────────────────
  bash /home/codeai/fluxibri_core/setup_axera_gguf.sh
  pip install llama-cpp-python

GET A MODEL
─────────────────────────────────────────────────────────────────────────
  # Small model for testing (recommended)
  wget -O ~/models/tinyllama.gguf \
    'https://huggingface.co/TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF/resolve/main/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf'

  # Or Mistral 7B (higher quality, slower)
  wget -O ~/models/mistral-7b.gguf \
    'https://huggingface.co/TheBloke/Mistral-7B-Instruct-v0.2-GGUF/resolve/main/Mistral-7B-Instruct-v0.2.Q4_K_M.gguf'

SIMPLE INFERENCE
─────────────────────────────────────────────────────────────────────────
  python3 /home/codeai/fluxibri_core/cmd/axera_gguf_inference.py \
    --model ~/models/tinyllama.gguf \
    --prompt "What is 2+2?"

ADVANCED EXAMPLE
─────────────────────────────────────────────────────────────────────────
  python3 /home/codeai/fluxibri_core/examples/example_advanced_inference.py \
    --model ~/models/tinyllama.gguf

BENCHMARKING
─────────────────────────────────────────────────────────────────────────
  python3 /home/codeai/fluxibri_core/cmd/axera_gguf_inference.py \
    --model ~/models/tinyllama.gguf \
    --benchmark \
    --iterations 5 \
    --prompt "Count to 10:"

COMPREHENSIVE TESTING
─────────────────────────────────────────────────────────────────────────
  python3 /home/codeai/fluxibri_core/tests/axera_gguf_integration_test.py \
    --model ~/models/tinyllama.gguf \
    --output results.json

PYTHON API USAGE
─────────────────────────────────────────────────────────────────────────
  from cmd.axera_gguf_inference import AxeraEngine

  # Initialize (auto NPU → CPU fallback)
  engine = AxeraEngine(npu_only=False)
  engine.load_model("~/models/tinyllama.gguf")

  # Streaming inference
  for token in engine.infer("Hello", max_tokens=50):
    print(token, end="", flush=True)

  # Benchmarking
  results = engine.benchmark("Test:", iterations=3)
  print(f"Throughput: {results['avg_throughput']:.2f} tok/sec")

ANALYZE MODEL
─────────────────────────────────────────────────────────────────────────
  from pkg.worker.backends.gguf_bridge import GGUFModelBridge

  bridge = GGUFModelBridge("~/models/tinyllama.gguf")
  summary = bridge.summary()

  print(f"Model: {summary['model_name']}")
  print(f"Size: {summary['file_size_mb']:.1f}MB")
  print(f"Quantization: {summary['quantization']}")
  print(f"Backend: {summary['recommended_backend']}")

TROUBLESHOOTING
─────────────────────────────────────────────────────────────────────────
  # Module not found
  pip install llama-cpp-python --upgrade

  # Model not found
  ls -lh ~/models/*.gguf
  # Or use absolute path: /home/user/models/model.gguf

  # NPU failing (normal for now)
  ✓ System falls back to CPU automatically
  ✓ CPU inference works reliably
  ✓ NPU optimization awaiting init fix

  # CPU very slow
  ✓ Use smaller model (TinyLlama < Mistral)
  ✓ Reduce token generation (--max-tokens 20)
  ✓ Check model quantization (Q4_K_M recommended)

FILE LOCATIONS
─────────────────────────────────────────────────────────────────────────
  Main engine:       cmd/axera_gguf_inference.py
  GGUF bridge:       pkg/worker/backends/gguf_bridge.py
  Test suite:        tests/axera_gguf_integration_test.py
  Simple example:    examples/example_simple_inference.py
  Advanced example:  examples/example_advanced_inference.py
  Quick start doc:   docs/technical/guides/Axera_GGUF_QuickStart.md
  Implementation:    AXERA_GGUF_IMPLEMENTATION.md
  Setup script:      setup_axera_gguf.sh

PERFORMANCE BASELINE
─────────────────────────────────────────────────────────────────────────
  CPU (llama-cpp):
    Small models (< 500 MB):  2-5 tokens/sec
    Medium models (1 GB):     1-2 tokens/sec
    Large models (> 2 GB):    < 0.5 tokens/sec

  NPU (Axera):
    Status: Blocked on initialization (0x80060087 error)
    Expected: 5-10× CPU speedup when fixed

INTEGRATION WITH FLUXIBRI
─────────────────────────────────────────────────────────────────────────
  from pkg.worker.backends import AxeraEngine, GGUFModelBridge

  # In your worker service:
  engine = AxeraEngine(npu_only=False)
  engine.load_model(model_path)
  for token in engine.infer(prompt, max_tokens=100):
    yield token

KEY FEATURES
─────────────────────────────────────────────────────────────────────────
  ✓ GGUF model loading (any quantization)
  ✓ Automatic backend selection (CPU/NPU)
  ✓ Streaming token generation (low latency)
  ✓ Performance benchmarking
  ✓ Comprehensive error handling
  ✓ Multi-strategy NPU initialization
  ✓ Graceful CPU fallback
  ✓ Memory-efficient operation
  ✓ Real-time metrics collection

REFERENCES
─────────────────────────────────────────────────────────────────────────
  Quick Start:  docs/technical/guides/Axera_GGUF_QuickStart.md
  Examples:     examples/
  Tests:        tests/axera_gguf_integration_test.py
  Source:       cmd/axera_gguf_inference.py
  Bridge:       pkg/worker/backends/gguf_bridge.py
  Upstream:     /home/codeai/ax-llm/ (AXERA-TECH/ax-llm)

STATUS
─────────────────────────────────────────────────────────────────────────
  ✅ CPU Inference:        Production Ready
  ✅ GGUF Parsing:         Production Ready
  ✅ Test Suite:           Ready
  🔄 NPU Debugging:        In Progress (error 0x80060087)
  ⏳ NPU Integration:       Ready to Enable
  ⏳ Performance Tuning:    Next Phase
  ⏳ Multi-Model Support:   Future

═══════════════════════════════════════════════════════════════════════════

EOF
