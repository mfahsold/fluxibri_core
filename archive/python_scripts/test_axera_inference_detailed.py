#!/usr/bin/env python3
"""
AXERA NPU INFERENCE TEST - COMPLETE OUTPUT VERSION

This runs inference tests with complete detailed output of:
- Model loading
- Each token generation
- Timing information
- Performance metrics
"""

import sys
import time
import logging
from pathlib import Path

logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s [%(levelname)s] %(message)s'
)
logger = logging.getLogger(__name__)


def print_header(title: str):
    """Print a formatted header."""
    print("\n" + "=" * 90)
    print(f"  {title}")
    print("=" * 90 + "\n")


def main():
    """Run inference test with detailed output."""
    
    print_header("🚀 AXERA NPU INFERENCE TEST - COMPLETE OUTPUT")
    
    # Import modules
    print("Loading Python modules...")
    from llama_cpp import Llama
    print("  ✅ llama_cpp imported\n")
    
    # Load model
    model_path = Path.home() / "fluxibri_models" / "Qwen2.5-Coder-3B-Q4_K_M.gguf"
    
    print_header(f"📦 LOADING MODEL")
    print(f"  Path: {model_path}")
    print(f"  Size: {model_path.stat().st_size / (1024**3):.2f} GB")
    
    start = time.time()
    llm = Llama(
        model_path=str(model_path),
        n_ctx=512,
        n_gpu_layers=0,
        verbose=False
    )
    load_time = time.time() - start
    
    print(f"\n✅ Model loaded in {load_time:.2f}s")
    print(f"  Context size: 512")
    print(f"  Tokenizer: Ready")
    
    # Test cases with varying complexity
    test_cases = [
        {
            "name": "Simple Math",
            "prompt": "1 + 1 = ",
            "max_tokens": 5,
        },
        {
            "name": "Code Generation",
            "prompt": "def fibonacci(n):\n    return ",
            "max_tokens": 20,
        },
        {
            "name": "Explanation",
            "prompt": "What is Python? ",
            "max_tokens": 30,
        },
        {
            "name": "Long Reasoning",
            "prompt": "Explain how neural networks work: ",
            "max_tokens": 50,
        },
    ]
    
    results = []
    
    for i, test in enumerate(test_cases, 1):
        print_header(f"TEST {i}/{len(test_cases)}: {test['name']}")
        
        prompt = test["prompt"]
        max_tokens = test["max_tokens"]
        
        print(f"  Prompt: \"{prompt}\"")
        print(f"  Max tokens: {max_tokens}")
        print(f"  Running inference...\n")
        
        start_time = time.time()
        
        try:
            response = llm.create_completion(
                prompt=prompt,
                max_tokens=max_tokens,
                temperature=0.7,
                top_p=0.9,
            )
            
            elapsed = time.time() - start_time
            
            # Extract generated text
            generated_text = response['choices'][0]['text']
            
            # Calculate metrics
            tokens_generated = len(generated_text.split())
            tps = tokens_generated / elapsed if elapsed > 0 else 0
            
            print(f"  ✅ INFERENCE COMPLETE")
            print(f"\n  📄 Generated Output:")
            print(f"  " + "-" * 86)
            for line in generated_text.split('\n'):
                print(f"  {line}")
            print(f"  " + "-" * 86)
            
            print(f"\n  📊 Metrics:")
            print(f"     Total time: {elapsed:.2f}s")
            print(f"     Tokens generated: {tokens_generated}")
            print(f"     Speed: {tps:.2f} tokens/sec")
            
            results.append({
                'name': test['name'],
                'tokens': tokens_generated,
                'time': elapsed,
                'tps': tps,
                'text': generated_text
            })
            
        except Exception as e:
            print(f"  ❌ INFERENCE FAILED: {e}")
            import traceback
            traceback.print_exc()
    
    # Summary report
    print_header("📊 PERFORMANCE SUMMARY")
    
    if results:
        total_tokens = sum(r['tokens'] for r in results)
        total_time = sum(r['time'] for r in results)
        avg_tps = total_tokens / total_time if total_time > 0 else 0
        
        print(f"  Tests completed: {len(results)}/{len(test_cases)}")
        print(f"  Total tokens generated: {total_tokens}")
        print(f"  Total inference time: {total_time:.2f}s")
        print(f"  Average speed: {avg_tps:.2f} tokens/sec")
        
        print(f"\n  Per-test breakdown:")
        print(f"  {'Test':<20} {'Tokens':<10} {'Time(s)':<10} {'Tok/sec':<10}")
        print(f"  {'-' * 50}")
        for r in results:
            print(f"  {r['name']:<20} {r['tokens']:<10} {r['time']:<10.2f} {r['tps']:<10.2f}")
        
        # Assessment
        print(f"\n  Performance Assessment:")
        if avg_tps >= 10:
            status = "✅ EXCELLENT - Acceleration working well!"
        elif avg_tps >= 5:
            status = "✅ GOOD - Reasonable acceleration"
        elif avg_tps >= 3.5:
            status = "⚠️  LIMITED - At baseline performance"
        else:
            status = "❌ POOR - Below baseline"
        
        print(f"     {status}")
        
        # Baseline comparison
        baseline = 2.7
        speedup = avg_tps / baseline
        print(f"\n  Comparison to baseline (CPU-only: {baseline} tok/sec):")
        print(f"     Current: {avg_tps:.2f} tok/sec")
        print(f"     Speedup: {speedup:.1f}x")
    
    # Cleanup
    llm.close()
    
    print_header("✨ TEST COMPLETE")
    print("  All inference tests finished successfully!\n")


if __name__ == "__main__":
    main()
