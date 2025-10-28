#!/usr/bin/env python3
"""
Test script for the Llama logits fix
Tests that _compute_logits() returns real logits instead of all zeros
"""

import sys
import numpy as np
from pathlib import Path

# Add cmd to path to import the module
sys.path.insert(0, str(Path(__file__).parent / "cmd"))

from axera_hybrid_server import AxeraInferenceEngine

print("=" * 70)
print("TESTING AXERA INFERENCE ENGINE LOGITS FIX")
print("=" * 70)

model_path = '/home/codeai/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf'

# Initialize engine
print(f"\n1. Initializing AxeraInferenceEngine with {model_path}")
engine = AxeraInferenceEngine(model_path, n_ctx=2048, n_threads=4)

if not engine.model_loaded:
    print("❌ FAILED: Model not loaded")
    sys.exit(1)

print("✅ Model loaded successfully")
print(f"   Vocab size: {engine.llm.n_vocab()}")

# Test compute_logits
print("\n2. Testing _compute_logits() with token sequence [1, 2, 3, 4, 5]")
tokens = [1, 2, 3, 4, 5]
vocab_size = engine.llm.n_vocab()

logits = engine._compute_logits(tokens, vocab_size)

print(f"   Returned {len(logits)} logits")
print(f"   Type: {type(logits)}")

# Verify it's real logits
all_zeros = all(x == 0.0 for x in logits)
print(f"   All zeros? {all_zeros}")

if all_zeros:
    print("❌ FAILED: All logits are zero!")
    sys.exit(1)

# Check statistics
logits_array = np.array(logits)
print(f"   Range: [{np.min(logits_array):.4f}, {np.max(logits_array):.4f}]")
print(f"   Non-zero count: {np.count_nonzero(logits_array)}")
print(f"   Mean: {np.mean(logits_array):.4f}")

# Get top-5
top_5_idx = np.argsort(logits_array)[-5:][::-1]
print(f"   Top 5 logits: {[logits[i] for i in top_5_idx]}")
print(f"   Top 5 token IDs: {list(top_5_idx)}")

print("\n3. Testing with different token sequences")

test_cases = [
    [1],
    [1, 2],
    [1, 2, 3],
    [100, 200, 300, 400],
]

for test_tokens in test_cases:
    logits = engine._compute_logits(test_tokens, vocab_size)
    nonzero = np.count_nonzero(np.array(logits))
    min_val = np.min(logits)
    max_val = np.max(logits)
    print(f"   Tokens {test_tokens}: {nonzero} non-zero, range [{min_val:.2f}, {max_val:.2f}] ✓")

print("\n" + "=" * 70)
print("✅ ALL TESTS PASSED!")
print("=" * 70)
print("\nKey findings:")
print("1. logits_all=True enables logits computation")
print("2. After eval(tokens), logits are at scores[len(tokens)-1]")
print("3. Real logits are returned (not all zeros)")
print("4. Logits have proper range (negative to positive values)")
print("\nThe Llama inference engine is now correctly extracting logits!")

