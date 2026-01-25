#!/usr/bin/env python3
"""
Advanced example: Streaming inference with performance monitoring.

This demonstrates:
  - Streaming token-by-token inference
  - Real-time performance metrics
  - Error handling
  - Multiple prompts

Usage:
    python3 example_advanced_inference.py --model ~/models/tinyllama-1b.gguf
"""

import sys
import time
import argparse
from pathlib import Path

# Add paths
sys.path.insert(0, '/home/<user>/fluxibri_core')
sys.path.insert(0, '/home/<user>/fluxibri_core/cmd')
sys.path.insert(0, '/home/<user>/fluxibri_core/pkg')

from axera_gguf_inference import AxeraEngine
from worker.backends.gguf_bridge import GGUFModelBridge


def stream_with_metrics(engine, prompt, max_tokens=100):
    """Stream inference output with real-time metrics."""
    print(f"\nPrompt: {prompt}")
    print("-" * 70)
    
    start_time = time.time()
    tokens = []
    times = []
    last_time = start_time
    
    for token in engine.infer(prompt, max_tokens=max_tokens):
        tokens.append(token)
        print(token, end="", flush=True)
        
        # Measure token generation time
        now = time.time()
        token_time = now - last_time
        times.append(token_time)
        last_time = now
    
    print()  # Newline
    
    total_time = time.time() - start_time
    
    # Metrics
    metrics = {
        "tokens": len(tokens),
        "total_time": total_time,
        "throughput": len(tokens) / total_time if total_time > 0 else 0,
        "avg_token_time": sum(times) / len(times) if times else 0,
        "min_token_time": min(times) if times else 0,
        "max_token_time": max(times) if times else 0,
    }
    
    return metrics


def main():
    parser = argparse.ArgumentParser(
        description="Advanced Axera GGUF Inference with Metrics"
    )
    parser.add_argument("--model", type=str, required=True, help="Path to GGUF model")
    args = parser.parse_args()
    
    if not Path(args.model).exists():
        print(f"Error: Model not found: {args.model}")
        sys.exit(1)
    
    print(f"\n{'='*70}")
    print(f"ADVANCED AXERA GGUF INFERENCE EXAMPLE")
    print(f"{'='*70}\n")
    
    # 1. Parse and display model info
    print("[1] Analyzing GGUF model...")
    try:
        bridge = GGUFModelBridge(args.model)
        summary = bridge.summary()
        
        print(f"    Name: {summary.get('model_name', 'Unknown')}")
        print(f"    Type: {summary.get('model_type', 'Unknown')}")
        print(f"    Size: {summary.get('file_size_mb', 0):.1f} MB")
        print(f"    Quantization: {summary.get('quantization', 'Unknown')}")
        print(f"    Context: {summary.get('context_length', 0)} tokens")
        print(f"    Tensors: {summary.get('tensor_count', 0)}")
        print(f"    Recommended backend: {summary.get('recommended_backend', 'cpu')}\n")
    except Exception as e:
        print(f"    Error parsing model: {e}\n")
    
    # 2. Initialize engine
    print("[2] Initializing Axera engine...")
    try:
        engine = AxeraEngine(npu_only=False)
        print(f"    Backend: {engine.backend}")
        print(f"    NPU available: {'Yes' if engine.npu_available else 'No'}\n")
    except Exception as e:
        print(f"    Error: {e}")
        sys.exit(1)
    
    # 3. Load model
    print("[3] Loading GGUF model...")
    try:
        if not engine.load_model(args.model):
            print("    Error: Failed to load model")
            sys.exit(1)
        print("    ✓ Model loaded\n")
    except Exception as e:
        print(f"    Error: {e}")
        sys.exit(1)
    
    # 4. Run inference with streaming metrics
    print("[4] Running inference streams...\n")
    
    prompts = [
        "What is 2+2?",
        "Explain machine learning in one sentence:",
        "Write a short poem about technology:",
    ]
    
    all_metrics = []
    
    for i, prompt in enumerate(prompts, 1):
        print(f"\n--- Prompt {i}/{len(prompts)} ---")
        try:
            metrics = stream_with_metrics(engine, prompt, max_tokens=40)
            all_metrics.append(metrics)
            
            print(f"\nMetrics:")
            print(f"  Tokens: {metrics['tokens']}")
            print(f"  Total time: {metrics['total_time']:.2f}s")
            print(f"  Throughput: {metrics['throughput']:.2f} tok/sec")
            print(f"  Avg token time: {metrics['avg_token_time']:.3f}s")
            print(f"  Min token time: {metrics['min_token_time']:.3f}s")
            print(f"  Max token time: {metrics['max_token_time']:.3f}s")
        except Exception as e:
            print(f"Error during inference: {e}")
    
    # 5. Summary
    if all_metrics:
        print(f"\n{'='*70}")
        print("OVERALL METRICS")
        print(f"{'='*70}\n")
        
        total_tokens = sum(m['tokens'] for m in all_metrics)
        total_time = sum(m['total_time'] for m in all_metrics)
        avg_throughput = sum(m['throughput'] for m in all_metrics) / len(all_metrics)
        
        print(f"Total prompts: {len(all_metrics)}")
        print(f"Total tokens: {total_tokens}")
        print(f"Total time: {total_time:.2f}s")
        print(f"Average throughput: {avg_throughput:.2f} tok/sec")
        print(f"Backend: {engine.backend}")
        print()


if __name__ == "__main__":
    main()
