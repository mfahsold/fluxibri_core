#!/usr/bin/env python3
"""
GPU-Accelerated Inference with Mistral
Uses Vulkan for GPU acceleration on ARM64 systems
"""

import sys
from pathlib import Path
from llama_cpp import Llama
import argparse

def main():
    parser = argparse.ArgumentParser(description="GPU-accelerated inference with Mistral")
    parser.add_argument("--gpu-layers", type=int, default=33, help="Number of layers to offload to GPU (default: 33=all)")
    parser.add_argument("--cpu-only", action="store_true", help="Force CPU-only inference")
    parser.add_argument("--benchmark", action="store_true", help="Run CPU vs GPU benchmark")
    args = parser.parse_args()
    
    model_path = Path.home() / "fluxibri_models" / "mistral-7b-instruct-v0.1.Q4_K_M.gguf"
    
    if not model_path.exists():
        print(f"❌ Model not found: {model_path}")
        sys.exit(1)
    
    print("=" * 70)
    print("🚀 GPU-ACCELERATED MISTRAL INFERENCE")
    print("=" * 70)
    print()
    
    if args.cpu_only:
        print("📊 Configuration: CPU-ONLY")
        gpu_layers = 0
    else:
        print(f"📊 Configuration: GPU-ACCELERATED ({args.gpu_layers} layers offloaded)")
        gpu_layers = args.gpu_layers
    
    print(f"📦 Model: {model_path.name}")
    print(f"🎮 GPU Device: Broadcom V3D (Vulkan)")
    print()
    
    # Load model with GPU support
    print("⏳ Loading model...")
    try:
        llm = Llama(
            model_path=str(model_path),
            n_ctx=2048,
            n_threads=4,
            n_gpu_layers=gpu_layers,
            verbose=False,
        )
        print("✅ Model loaded successfully!")
        print()
    except Exception as e:
        print(f"❌ Error loading model: {e}")
        sys.exit(1)
    
    if args.benchmark:
        # Run benchmark
        print("=" * 70)
        print("BENCHMARK: Testing response speed")
        print("=" * 70)
        print()
        
        test_prompt = "Explain quantum computing in 50 words."
        print(f"Prompt: {test_prompt}")
        print()
        
        import time
        start = time.time()
        response = llm(test_prompt, max_tokens=100, temperature=0.7)
        elapsed = time.time() - start
        
        tokens = response['usage']['completion_tokens']
        speed = tokens / elapsed
        
        print(f"Response: {response['choices'][0]['text'].strip()}")
        print()
        print(f"Time: {elapsed:.2f}s")
        print(f"Tokens: {tokens}")
        print(f"Speed: {speed:.2f} tok/s")
        print()
    else:
        # Interactive mode
        print("=" * 70)
        print("🤖 INTERACTIVE INFERENCE (Type 'quit' to exit)")
        print("=" * 70)
        print()
        
        while True:
            try:
                prompt = input("You: ").strip()
                if not prompt:
                    continue
                if prompt.lower() in ['quit', 'exit', 'q']:
                    print("Goodbye!")
                    break
                
                print()
                print("Mistral:", end=" ", flush=True)
                
                response = llm(
                    prompt,
                    max_tokens=200,
                    temperature=0.7,
                    top_p=0.9,
                    stream=True,
                )
                
                for token in response:
                    chunk = token['choices'][0]['text']
                    print(chunk, end="", flush=True)
                
                print()
                print()
                
            except KeyboardInterrupt:
                print("\n\nGoodbye!")
                break
            except Exception as e:
                print(f"❌ Error: {e}")
                break

if __name__ == "__main__":
    main()
