#!/usr/bin/env python3
"""
Simple example: Load a GGUF model and run inference.

This demonstrates the minimal code needed to use the Axera GGUF inference system.

Usage:
    python3 example_simple_inference.py --model ~/models/tinyllama-1b.gguf
"""

import sys
import argparse
from pathlib import Path

# Add paths
sys.path.insert(0, '/home/codeai/fluxibri_core')
sys.path.insert(0, '/home/codeai/fluxibri_core/cmd')

from axera_gguf_inference import AxeraEngine


def main():
    parser = argparse.ArgumentParser(description="Simple Axera GGUF Inference")
    parser.add_argument("--model", type=str, required=True, help="Path to GGUF model")
    parser.add_argument("--prompt", type=str, default="What is machine learning?")
    parser.add_argument("--tokens", type=int, default=50)
    args = parser.parse_args()
    
    if not Path(args.model).exists():
        print(f"Error: Model not found: {args.model}")
        sys.exit(1)
    
    print(f"\n{'='*70}")
    print(f"AXERA GGUF INFERENCE EXAMPLE")
    print(f"{'='*70}\n")
    
    # 1. Initialize engine (auto-tries NPU, falls back to CPU)
    print("[1] Initializing Axera engine...")
    engine = AxeraEngine(npu_only=False)
    print(f"    Backend: {engine.backend}\n")
    
    # 2. Load GGUF model
    print(f"[2] Loading GGUF model: {args.model}")
    if not engine.load_model(args.model):
        print("Error: Failed to load model")
        sys.exit(1)
    print("    ✓ Model loaded\n")
    
    # 3. Run inference
    print(f"[3] Running inference")
    print(f"    Prompt: {args.prompt}")
    print(f"    Max tokens: {args.tokens}\n")
    print("-" * 70)
    print("Response:")
    print("-" * 70)
    
    for token in engine.infer(args.prompt, max_tokens=args.tokens):
        print(token, end="", flush=True)
    
    print("\n" + "-" * 70)
    print("\n✓ Inference complete\n")


if __name__ == "__main__":
    main()
