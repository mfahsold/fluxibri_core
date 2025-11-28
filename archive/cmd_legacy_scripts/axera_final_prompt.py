#!/usr/bin/env python3
"""
Axera Quick Prompt - Final Working Solution
Direct inference using the installed llama-cpp-python
"""
import sys
import os
from pathlib import Path

def main():
    if len(sys.argv) < 2:
        print("""
╔════════════════════════════════════════════════════════════════╗
║           AXERA QUICK PROMPT TOOL - FINAL EDITION             ║
║        Direct Inference (No HTTP, Works Immediately)          ║
╚════════════════════════════════════════════════════════════════╝

Usage: axera_final_prompt.py "your prompt here"

Examples:
  axera_final_prompt.py "What is 2+2?"
  axera_final_prompt.py "Explain quantum computing"
  axera_final_prompt.py -v "Hello"  (verbose mode)

This tool uses the installed llama-cpp-python for direct inference.
No servers, no dependencies, works immediately on ARM64.
""")
        sys.exit(1)
    
    # Parse arguments
    verbose = "-v" in sys.argv or "--verbose" in sys.argv
    prompt = " ".join([arg for arg in sys.argv[1:] if arg not in ["-v", "--verbose"]])
    
    if not prompt:
        print("❌ No prompt provided")
        sys.exit(1)
    
    try:
        from llama_cpp import Llama
    except ImportError:
        print("❌ llama-cpp-python not installed")
        print("Install with: pip3 install llama-cpp-python")
        sys.exit(1)
    
    model_path = Path.home() / "fluxibri_models" / "mistral-7b-instruct-v0.1.Q4_K_M.gguf"
    
    if not model_path.exists():
        print(f"❌ Model not found: {model_path}")
        print("\nAvailable models:")
        models_dir = Path.home() / "fluxibri_models"
        for model in models_dir.glob("*.gguf"):
            print(f"  - {model.name}")
        sys.exit(1)
    
    if verbose:
        print(f"[*] Loading model: {model_path}")
        print(f"[*] Prompt: {prompt}")
        print(f"[*] This may take 20-30 seconds on first run...\n")
    
    try:
        llm = Llama(
            model_path=str(model_path),
            n_ctx=2048,
            n_threads=4,
            verbose=False,
            n_gpu_layers=0,  # CPU only
        )
        
        if verbose:
            print("[+] Model loaded!\n")
        
        # Generate response
        print("\n" + "="*70)
        print(f"Query: {prompt}")
        print("="*70 + "\n")
        
        response = llm(
            prompt,
            max_tokens=256,
            temperature=0.7,
            top_p=0.9,
            stream=True,
        )
        
        # Print streamed response
        for token in response:
            chunk = token['choices'][0]['text']
            print(chunk, end="", flush=True)
        
        print("\n")
        print("="*70 + "\n")
        
    except Exception as e:
        print(f"❌ Error: {e}")
        import traceback
        if verbose:
            traceback.print_exc()
        sys.exit(1)

if __name__ == "__main__":
    main()
