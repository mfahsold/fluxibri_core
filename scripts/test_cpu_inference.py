#!/usr/bin/env python3
"""
Manual CPU inference test for Mistral-7B
Used as fallback when Axera NPU API is not available
"""

from pathlib import Path
from llama_cpp import Llama
import sys
import time

def main():
    model_path = Path.home() / "fluxibri_models" / "mistral-7b-instruct-v0.1.Q4_K_M.gguf"
    
    if not model_path.exists():
        print(f"❌ Model not found: {model_path}")
        sys.exit(1)
    
    print(f"📦 Loading Mistral-7B model...")
    print(f"   Path: {model_path}")
    print(f"   Size: {model_path.stat().st_size / (1024**3):.1f} GB")
    print()
    
    try:
        llm = Llama(
            model_path=str(model_path),
            n_ctx=2048,
            n_threads=4,
            verbose=False,
            n_gpu_layers=0,  # CPU only
        )
    except Exception as e:
        print(f"❌ Failed to load model: {e}")
        sys.exit(1)
    
    print("✅ Model loaded successfully!")
    print()
    print("=" * 70)
    print("MISTRAL-7B CPU INFERENCE TEST")
    print("=" * 70)
    print()
    
    prompt = "What is machine learning? Answer in 2-3 sentences."
    print(f"Prompt: {prompt}")
    print()
    print("Generating response...", flush=True)
    print()
    
    start = time.time()
    try:
        response = llm(
            prompt,
            max_tokens=100,
            temperature=0.7,
            top_p=0.8,
            top_k=10,
            echo=False
        )
    except Exception as e:
        print(f"❌ Generation failed: {e}")
        sys.exit(1)
    
    elapsed = time.time() - start
    
    text = response['choices'][0]['text'].strip()
    tokens = response['usage']['completion_tokens']
    
    print("Response:")
    print(text)
    print()
    print("=" * 70)
    print(f"⏱ Time: {elapsed:.2f}s")
    print(f"📊 Tokens: {tokens}")
    if elapsed > 0:
        print(f"⚡ Speed: {tokens/elapsed:.2f} tok/s")
    print("=" * 70)

if __name__ == "__main__":
    main()
