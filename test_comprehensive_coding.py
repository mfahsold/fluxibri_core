#!/usr/bin/env python3
"""
Comprehensive Coding Challenge Tests
Tests the model on long, complex coding tasks to validate:
- Extended generation capability
- Code quality and correctness
- Logits computation under heavy load
- Token prediction accuracy
- Real-world usage patterns
"""

import sys
import time
import logging
import numpy as np
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent / 'cmd'))

from axera_hybrid_server import AxeraInferenceEngine

logging.basicConfig(
    level=logging.INFO,
    format='[%(asctime)s] %(levelname)s: %(message)s'
)
logger = logging.getLogger(__name__)

# Comprehensive test prompts
CODING_CHALLENGES = [
    {
        "name": "Simple Function",
        "prompt": "Write a Python function that calculates the Fibonacci number at position n",
        "max_tokens": 150,
        "complexity": "easy"
    },
    {
        "name": "Algorithm Implementation",
        "prompt": """Write a Python function that implements binary search on a sorted list.
The function should:
1. Take a sorted list and a target value
2. Return the index if found, -1 if not found
3. Handle edge cases (empty list, single element)
4. Be efficient with O(log n) complexity""",
        "max_tokens": 200,
        "complexity": "medium"
    },
    {
        "name": "Data Structure Design",
        "prompt": """Design a Python class that implements a stack with the following features:
1. Push and pop operations
2. Peek at top element without removing
3. Check if stack is empty
4. Get the size of the stack
5. Bonus: Implement a getMin() that returns minimum element in O(1) time
Include comprehensive docstrings and error handling.""",
        "max_tokens": 250,
        "complexity": "medium"
    },
    {
        "name": "Complex Algorithm",
        "prompt": """Write a Python function that solves the "Longest Common Subsequence" problem:
Given two strings, find the longest subsequence that appears in both in the same order.
Include:
1. Dynamic programming solution with O(m*n) complexity
2. Helper function to reconstruct the actual subsequence
3. Test cases showing the function works correctly
4. Comments explaining the algorithm
Example: LCS("ABCDGH", "AEDFHR") should return "ADH" """,
        "max_tokens": 300,
        "complexity": "hard"
    },
    {
        "name": "Web API Design",
        "prompt": """Design a Python Flask REST API that manages a TODO application. The API should:
1. Create, read, update, delete (CRUD) tasks
2. Filter tasks by status (completed/pending)
3. Support pagination for task lists
4. Include error handling and validation
5. Use proper HTTP status codes
Write the complete implementation with all endpoints and documentation.""",
        "max_tokens": 350,
        "complexity": "hard"
    },
    {
        "name": "Machine Learning Pipeline",
        "prompt": """Write a complete Python scikit-learn machine learning pipeline that:
1. Loads a dataset (use iris or synthetic data)
2. Splits into train/test sets
3. Applies feature scaling
4. Trains a classification model
5. Evaluates with multiple metrics (accuracy, precision, recall, F1)
6. Implements cross-validation
Include error handling, type hints, and docstrings. Show how to use it.""",
        "max_tokens": 350,
        "complexity": "hard"
    },
    {
        "name": "Advanced Data Processing",
        "prompt": """Write a Python function that processes a large dataset and performs:
1. Data cleaning (handle missing values, outliers)
2. Feature engineering (create new features from existing ones)
3. Statistical analysis (mean, std, correlation)
4. Grouping and aggregation
5. Efficient memory usage for large datasets
Use pandas and numpy. Include performance considerations and optimization tips.""",
        "max_tokens": 300,
        "complexity": "hard"
    },
    {
        "name": "Concurrent Programming",
        "prompt": """Write a Python program demonstrating concurrent file processing:
1. Read multiple files in parallel using threading
2. Process each file (e.g., count lines, find patterns)
3. Aggregate results from all files
4. Handle errors gracefully
5. Ensure thread safety
6. Include a benchmark showing speedup vs sequential processing
Explain when to use threading vs multiprocessing vs asyncio.""",
        "max_tokens": 300,
        "complexity": "hard"
    }
]


def test_generation_with_logits(engine, challenge, test_num):
    """Test generation and compute logits for prediction evaluation."""
    
    print(f"\n{'=' * 80}")
    print(f"TEST {test_num}: {challenge['name']} ({challenge['complexity'].upper()})")
    print(f"{'=' * 80}")
    
    prompt = challenge['prompt']
    max_tokens = challenge['max_tokens']
    
    print(f"\nPrompt ({len(prompt)} chars):")
    print("-" * 80)
    print(prompt[:200] + ("..." if len(prompt) > 200 else ""))
    print("-" * 80)
    
    try:
        # Phase 1: Tokenize and analyze
        print(f"\nPhase 1: Analysis")
        tokens = engine.llm.tokenize(prompt.encode())
        print(f"  Prompt tokens: {len(tokens)}")
        print(f"  Estimated tokens to generate: {max_tokens}")
        print(f"  Total tokens in sequence: ~{len(tokens) + max_tokens}")
        
        # Phase 2: Compute logits for the prompt
        print(f"\nPhase 2: Logits Analysis")
        start_logits = time.time()
        logits = engine._compute_logits(tokens, 151936)
        logits_time = time.time() - start_logits
        
        logits_array = np.array(logits)
        print(f"  Logits computed in {logits_time:.3f}s")
        print(f"  Non-zero logits: {np.sum(logits_array != 0)}/151936")
        print(f"  Logits range: [{np.min(logits_array):.4f}, {np.max(logits_array):.4f}]")
        print(f"  Mean logit: {np.mean(logits_array):.4f}")
        
        # Get top 5 next tokens
        top_5_indices = np.argsort(logits)[-5:][::-1]
        print(f"\n  Top 5 predicted next tokens:")
        for rank, token_id in enumerate(top_5_indices, 1):
            decoded = engine.llm.detokenize([token_id]).decode('utf-8', errors='ignore')
            print(f"    {rank}. Token {token_id:6d}: logit={logits[token_id]:7.4f} → '{decoded[:40]}'")
        
        # Phase 3: Generate response
        print(f"\nPhase 3: Text Generation")
        start_gen = time.time()
        
        response = engine.generate(
            prompt=prompt,
            max_tokens=max_tokens,
            temperature=0.7,
            top_p=0.9,
            top_k=40
        )
        
        gen_time = time.time() - start_gen
        
        if 'error' in response:
            print(f"  ✗ Generation failed: {response['error']}")
            return False
        
        generated_text = response['message']
        tokens_generated = response['tokens']
        tok_per_sec = response['tok_per_sec']
        
        print(f"  Generated {tokens_generated} tokens in {gen_time:.2f}s")
        print(f"  Throughput: {tok_per_sec:.2f} tok/sec")
        print(f"  Time per token: {1000/tok_per_sec:.2f} ms")
        
        # Phase 4: Analyze generated code
        print(f"\nPhase 4: Output Analysis")
        print(f"  Output length: {len(generated_text)} chars")
        print(f"  Output preview:")
        print("-" * 80)
        print(generated_text[:400] + ("..." if len(generated_text) > 400 else ""))
        print("-" * 80)
        
        # Phase 5: Logits analysis of generated text
        print(f"\nPhase 5: Generation Path Analysis")
        all_tokens = tokens + engine.llm.tokenize(generated_text.encode())
        
        # Compute logits at various points
        sample_points = [
            len(tokens),  # Right after prompt
            len(tokens) + len(tokens) // 2,  # Middle of generation
            min(len(all_tokens) - 1, len(tokens) + max_tokens - 10)  # Near end
        ]
        
        for point in sample_points:
            if point < len(all_tokens):
                engine.llm.reset()
                engine.llm.eval(all_tokens[:point])
                position_logits = engine.llm.scores[point - 1]
                top_token_idx = np.argmax(position_logits)
                top_logit = position_logits[top_token_idx]
                print(f"  Position {point:4d}: top_logit={top_logit:7.4f} (token {top_token_idx})")
        
        # Quality metrics
        print(f"\nPhase 6: Quality Metrics")
        code_indicators = {
            'def ': 'Function definitions',
            'class ': 'Class definitions',
            'import': 'Imports',
            'for ': 'Loops',
            'if ': 'Conditionals',
            '#': 'Comments'
        }
        
        for indicator, description in code_indicators.items():
            count = generated_text.lower().count(indicator)
            print(f"  {description}: {count}")
        
        # Estimate code validity
        has_def = 'def ' in generated_text
        has_indent = '    ' in generated_text or '\t' in generated_text
        has_comment = '#' in generated_text
        
        validity_score = sum([has_def, has_indent, has_comment]) / 3 * 100
        print(f"  Basic validity score: {validity_score:.0f}%")
        
        print(f"\n✓ Test {test_num} PASSED")
        return True
        
    except Exception as e:
        logger.error(f"Test {test_num} failed: {e}")
        import traceback
        traceback.print_exc()
        print(f"\n✗ Test {test_num} FAILED")
        return False


def run_comprehensive_tests():
    """Run all comprehensive coding challenge tests."""
    
    print("=" * 80)
    print("COMPREHENSIVE CODING CHALLENGE TESTS")
    print("=" * 80)
    print(f"\nInitializing model...")
    
    model_path = "/home/codeai/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf"
    engine = AxeraInferenceEngine(
        model_path=model_path,
        n_ctx=2048,
        n_threads=4
    )
    
    if not engine.model_loaded:
        print("ERROR: Failed to load model")
        return False
    
    print(f"✓ Model loaded successfully\n")
    
    # Run all tests
    results = []
    total_start = time.time()
    
    for i, challenge in enumerate(CODING_CHALLENGES, 1):
        success = test_generation_with_logits(engine, challenge, i)
        results.append({
            'name': challenge['name'],
            'complexity': challenge['complexity'],
            'success': success
        })
    
    total_time = time.time() - total_start
    
    # Summary
    print(f"\n{'=' * 80}")
    print("COMPREHENSIVE TEST SUMMARY")
    print(f"{'=' * 80}\n")
    
    passed = sum(1 for r in results if r['success'])
    total = len(results)
    
    for result in results:
        status = "✓ PASS" if result['success'] else "✗ FAIL"
        print(f"{status:8s} | {result['name']:30s} | {result['complexity']:6s}")
    
    print(f"\n{'=' * 80}")
    print(f"Results: {passed}/{total} tests passed ({100*passed/total:.0f}%)")
    print(f"Total time: {total_time:.1f}s")
    print(f"Average per test: {total_time/total:.1f}s")
    print(f"{'=' * 80}\n")
    
    return passed == total


if __name__ == '__main__':
    success = run_comprehensive_tests()
    sys.exit(0 if success else 1)
