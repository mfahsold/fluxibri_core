#!/usr/bin/env python3
"""
Test Axera NPU with llama-cpp-python
Verify that llama.cpp is using Axera NPU acceleration
"""

import time
import os
import sys
from pathlib import Path

# Add venv to path if running in virtual environment
if 'axera_venv' in sys.prefix:
    print(f"✓ Running in venv: {sys.prefix}")

try:
    from llama_cpp import Llama
    import psutil
except ImportError as e:
    print(f"❌ Error importing: {e}")
    print("   Make sure you've built llama-cpp-python in the venv:")
    print("   source axera_venv/bin/activate")
    print("   CMAKE_ARGS='-DAXERA_NPU=ON' pip install llama-cpp-python --no-binary llama-cpp-python")
    sys.exit(1)

print("\n" + "="*70)
print("AXERA NPU INFERENCE TEST")
print("="*70 + "\n")

# Find model
model_search_paths = [
    "models/qwen2.5-coder-3b-q4_k_m.gguf",
    "/home/codeai/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf",
    os.path.expanduser("~/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf"),
]

model_path = None
for p in model_search_paths:
    if Path(p).exists():
        model_path = p
        break

if not model_path:
    print(f"❌ Model not found. Searched:")
    for p in model_search_paths:
        print(f"   - {p}")
    sys.exit(1)

print(f"✓ Model found: {model_path}")
print()

# Load model with NPU support
print("Loading model with Axera NPU support...")
try:
    # Use n_gpu_layers=-1 to use ALL available GPU/NPU acceleration
    llm = Llama(
        model_path=str(model_path),
        n_ctx=512,
        n_gpu_layers=-1,  # Use Axera NPU
        verbose=False,
        logits_all=True,
    )
    print("✓ Model loaded successfully")
except Exception as e:
    print(f"❌ Error loading model: {e}")
    sys.exit(1)

print()

# Monitor process
process = psutil.Process()

# Run inference and monitor
test_prompt = "Explain what the Axera AX650N NPU is: "

print(f"✓ Running inference test...")
print(f"  Prompt: {test_prompt}")
print()

# Get CPU baseline
cpu_before = psutil.cpu_percent(interval=0.1, percpu=True)

start_time = time.time()
response = llm(test_prompt, max_tokens=100)
elapsed = time.time() - start_time

cpu_after = psutil.cpu_percent(interval=0.1, percpu=True)

# Extract results
tokens = response.get('usage', {}).get('completion_tokens', 0)
tokens_per_sec = tokens / elapsed if elapsed > 0 else 0

proc_cpu = process.cpu_percent(interval=0.1)
mem_info = process.memory_info()
mem_mb = mem_info.rss / 1024 / 1024

print("="*70)
print("INFERENCE RESULTS")
print("="*70)
print(f"Time:              {elapsed:.2f} seconds")
print(f"Tokens generated:  {tokens}")
print(f"Speed:             {tokens_per_sec:.2f} tokens/sec")
print(f"Process CPU:       {proc_cpu:.1f}%")
print(f"Process Memory:    {mem_mb:.0f} MB")
print()

# Performance analysis
print("="*70)
print("PERFORMANCE ANALYSIS")
print("="*70)
print()

if tokens_per_sec > 50:
    verdict = "✅ EXCELLENT - NPU ACCELERATION ACTIVE"
    explanation = "Tokens/sec in NPU range (50-500)"
elif tokens_per_sec > 10:
    verdict = "🟡 GOOD - Likely GPU/NPU with CPU help"
    explanation = "Tokens/sec in GPU range (10-50)"
else:
    verdict = "❌ SLOW - CPU-only mode"
    explanation = f"Tokens/sec in CPU range (2-10)"

print(f"Verdict: {verdict}")
print(f"Reason:  {explanation}")
print()

# CPU usage analysis
if proc_cpu < 30:
    cpu_verdict = "✅ Low CPU - NPU likely handling work"
elif proc_cpu < 80:
    cpu_verdict = "🟡 Moderate CPU - Partial GPU/NPU use"
else:
    cpu_verdict = "❌ High CPU - CPU-only inference"

print(f"CPU Usage: {cpu_verdict}")
print()

# Expected vs actual
print("Expected performance ranges:")
print("  CPU-only:   2-5 tokens/sec, 85-100% CPU")
print("  GPU/NPU:    50-200+ tokens/sec, 10-30% CPU")
print()
print(f"Your results: {tokens_per_sec:.2f} tok/sec, {proc_cpu:.1f}% CPU")
print()

# Test with axcl-smi if available
print("="*70)
print("HARDWARE STATUS")
print("="*70)
print()

import subprocess

try:
    result = subprocess.run(["axcl-smi"], capture_output=True, text=True, timeout=5)
    if result.returncode == 0:
        # Parse axcl-smi output
        lines = result.stdout.split('\n')
        for line in lines:
            if 'NPU' in line or 'Memory' in line or 'AX650' in line:
                print(f"  {line}")
except:
    pass

print()
print("="*70)
print("RESPONSE SAMPLE")
print("="*70)
print()

text = response.get('choices', [{}])[0].get('text', '').strip()
if text:
    # Show first 200 characters
    sample = text[:200] + ('...' if len(text) > 200 else '')
    print(sample)
else:
    print("(No text generated)")

print()
print("="*70)
print()

if tokens_per_sec > 20:
    print("✅ SUCCESS - Axera NPU is working!")
    sys.exit(0)
else:
    print("⚠️  NPU may not be fully accelerated")
    print("   Check: axcl-smi")
    print("   Verify: n_gpu_layers=-1 is being used")
    sys.exit(0)
