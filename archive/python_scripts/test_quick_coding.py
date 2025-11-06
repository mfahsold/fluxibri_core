#!/usr/bin/env python3
"""
Quick Coding Challenge Tests
Shorter version for faster feedback on model capabilities
"""

import sys
import time
import numpy as np
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent / 'cmd'))

from axera_hybrid_server import AxeraInferenceEngine

QUICK_TESTS = [
    {
        "name": "Fibonacci Function",
        "prompt": "def fibonacci(n):",
        "max_tokens": 100,
    },
    {
        "name": "Sorting Algorithm",
        "prompt": "def quicksort(arr):\n    if len(arr) <= 1:\n        return arr",
        "max_tokens": 120,
    },
    {
        "name": "Binary Search",
        "prompt": "def binary_search(arr, target):\n    \"\"\"Search for target in sorted array",
        "max_tokens": 150,
    },
    {
        "name": "Hash Table Implementation",
        "prompt": """class HashMap:
    def __init__(self, capacity=16):
        self.capacity = capacity
        self.table = [None] * capacity
    
    def hash(self, key):""",
        "max_tokens": 200,
    },
    {
        "name": "Tree Traversal",
        "prompt": """class TreeNode:
    def __init__(self, val=0):
        self.val = val
        self.left = None
        self.right = None

def inorder_traversal(root):
    \"\"\"Perform in-order traversal of binary tree\"""",
        "max_tokens": 180,
    },
    {
        "name": "Dynamic Programming - Coin Change",
        "prompt": """def coin_change(coins, amount):
    \"\"\"Find minimum number of coins needed to make amount
    Args:
        coins: list of coin denominations
        amount: target amount
    Returns:
        minimum number of coins needed, or -1 if impossible
    \"\"\"
    dp = [float('inf')] * (amount + 1)
    dp[0] = 0""",
        "max_tokens": 200,
    }
]


def run_quick_tests():
    """Run quick coding tests."""
    
    print("=" * 90)
    print("QUICK CODING CHALLENGE TESTS - Model Under Load")
    print("=" * 90)
    
    model_path = "/home/codeai/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf"
    engine = AxeraInferenceEngine(model_path=model_path, n_ctx=2048, n_threads=4)
    
    if not engine.model_loaded:
        print("ERROR: Failed to load model")
        return False
    
    print(f"✓ Model loaded\n")
    
    all_success = True
    total_tokens_generated = 0
    total_time = 0
    
    for i, test in enumerate(QUICK_TESTS, 1):
        print(f"\n{'─' * 90}")
        print(f"TEST {i}: {test['name']}")
        print(f"{'─' * 90}")
        
        prompt = test['prompt']
        max_tokens = test['max_tokens']
        
        print(f"Prompt ({len(prompt)} chars, ~{len(engine.llm.tokenize(prompt.encode()))} tokens):")
        print(f"  {prompt[:80]}{'...' if len(prompt) > 80 else ''}")
        
        try:
            # Compute logits for prompt
            tokens = engine.llm.tokenize(prompt.encode())
            logits = engine._compute_logits(tokens, 151936)
            top_token_idx = np.argmax(logits)
            top_logit = logits[top_token_idx]
            top_decoded = engine.llm.detokenize([top_token_idx]).decode('utf-8', errors='ignore')
            
            print(f"  Top predicted next token: '{top_decoded}' (logit={top_logit:.4f})")
            
            # Generate
            start = time.time()
            response = engine.generate(
                prompt=prompt,
                max_tokens=max_tokens,
                temperature=0.7,
                top_p=0.9,
                top_k=40
            )
            elapsed = time.time() - start
            
            if 'error' in response:
                print(f"  ✗ ERROR: {response['error']}")
                all_success = False
                continue
            
            generated = response['message']
            tokens_gen = response['tokens']
            tok_per_sec = response['tok_per_sec']
            
            total_tokens_generated += tokens_gen
            total_time += elapsed
            
            print(f"Generated: {tokens_gen} tokens in {elapsed:.2f}s ({tok_per_sec:.2f} tok/sec)")
            print(f"Output preview:")
            print(f"  {generated[:200]}{'...' if len(generated) > 200 else ''}")
            
            # Analyze logits throughout generation
            full_text = prompt + generated
            full_tokens = engine.llm.tokenize(full_text.encode())
            
            # Sample analysis points
            analysis_points = [
                len(tokens),
                min(len(tokens) + 30, len(full_tokens)),
                min(len(tokens) + 60, len(full_tokens)),
            ]
            
            print(f"Logits progression during generation:")
            for point in analysis_points:
                if point < len(full_tokens):
                    engine.llm.reset()
                    engine.llm.eval(full_tokens[:point])
                    pos_logits = engine.llm.scores[point - 1]
                    top_idx = np.argmax(pos_logits)
                    top_val = pos_logits[top_idx]
                    avg_val = np.mean(pos_logits)
                    print(f"  Position {point:4d}: max_logit={top_val:7.4f}, mean={avg_val:7.4f}")
            
            print(f"✓ PASS")
            
        except Exception as e:
            print(f"✗ FAIL: {e}")
            all_success = False
    
    # Summary
    print(f"\n{'=' * 90}")
    print("QUICK TEST SUMMARY")
    print(f"{'=' * 90}")
    print(f"Total tokens generated: {total_tokens_generated}")
    print(f"Total time: {total_time:.2f}s")
    print(f"Average throughput: {total_tokens_generated/total_time:.2f} tok/sec")
    print(f"Status: {'✓ ALL PASS' if all_success else '✗ SOME FAILED'}")
    print(f"{'=' * 90}\n")
    
    return all_success


if __name__ == '__main__':
    success = run_quick_tests()
    sys.exit(0 if success else 1)
