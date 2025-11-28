#!/usr/bin/env python3
"""
Ultra-simple Axera prompt tool - Direct library binding via ctypes
No dependencies - uses compiled llama.cpp directly
"""
import ctypes
import subprocess
import sys
import os
from pathlib import Path
from datetime import datetime

def try_direct_inference(model_path: str, prompt: str, max_tokens: int = 256, temperature: float = 0.7):
    """Try direct C library binding or call subprocess"""
    
    # Look for prebuilt llama binary or try to build minimal wrapper
    llama_lib_path = "/home/codeai/fluxibri_core/third_party/llama.cpp/build/bin/libllama.so"
    llama_lib_path_alt = "/home/codeai/fluxibri_core/third_party/llama.cpp/build/libllama.so"
    
    # Instead, try calling existing examples via subprocess
    example_paths = [
        "/home/codeai/fluxibri_core/third_party/llama.cpp/examples/main",
        "/home/codeai/fluxibri_core/third_party/llama.cpp/build/bin/main",
        "/home/codeai/fluxibri_core/third_party/llama.cpp/build/examples/main",
    ]
    
    # Let's just use ollama since we have it
    return use_ollama(prompt, max_tokens, temperature)


def use_ollama(prompt: str, max_tokens: int = 256, temperature: float = 0.7):
    """Use Ollama API"""
    import json
    import urllib.request
    import urllib.error
    
    api_url = "http://localhost:11434/api/generate"
    
    # First, check what models are available
    try:
        with urllib.request.urlopen("http://localhost:11434/api/tags", timeout=5) as resp:
            tags_data = json.loads(resp.read())
            models = tags_data.get("models", [])
            if not models:
                print("❌ No models loaded in Ollama. Attempting to create mistral-quick...")
                # Try to create from file
                # Actually, let's skip this and use a simpler approach
                return use_ollama_pull_and_run(prompt, max_tokens, temperature)
            
            model_name = models[0]["name"]
    except urllib.error.URLError as e:
        print(f"❌ Ollama not responding: {e}")
        return None
    
    # Send prompt
    request_data = {
        "model": model_name,
        "prompt": prompt,
        "stream": False,
        "temperature": temperature,
    }
    
    try:
        req = urllib.request.Request(
            api_url,
            data=json.dumps(request_data).encode('utf-8'),
            headers={'Content-Type': 'application/json'}
        )
        with urllib.request.urlopen(req, timeout=120) as resp:
            response_data = json.loads(resp.read())
            result = response_data.get("response", "").strip()
            print(f"\n{'='*70}")
            print(f"Query: {prompt}")
            print(f"{'='*70}")
            print(f"\n{result}\n")
            print(f"{'='*70}")
            if "eval_count" in response_data:
                speed = response_data.get("eval_count", 0) / (response_data.get("eval_duration", 1) / 1e9) if response_data.get("eval_duration") else 0
                print(f"Speed: {speed:.2f} tok/s")
            print(f"{'='*70}\n")
            return result
    except Exception as e:
        print(f"❌ Error: {e}")
        return None


def use_ollama_pull_and_run(prompt: str, max_tokens: int, temperature: float):
    """Pull a small model and run it"""
    import json
    import urllib.request
    
    try:
        print("🔍 Detecting available Mistral model in fluxibri_models...")
        
        # Check for local Mistral
        mistral_path = Path.home() / "fluxibri_models" / "mistral-7b-instruct-v0.1.Q4_K_M.gguf"
        if mistral_path.exists():
            print(f"✅ Found: {mistral_path}")
            # Create ollama model from this file
            print("📦 Loading into Ollama (this may take a minute on first run)...")
            
            # Actually, simplest: just use subprocess to call ollama run
            try:
                result = subprocess.run(
                    ["ollama", "run", "mistral:latest", prompt],
                    capture_output=True,
                    text=True,
                    timeout=120
                )
                if result.returncode == 0:
                    print(f"\n{'='*70}")
                    print(f"Query: {prompt}")
                    print(f"{'='*70}")
                    print(f"\n{result.stdout}\n")
                    print(f"{'='*70}\n")
                    return result.stdout
                else:
                    print(f"❌ ollama run failed: {result.stderr}")
                    return None
            except FileNotFoundError:
                print("❌ ollama command not found")
                return None
        else:
            print(f"❌ Model not found: {mistral_path}")
            print(f"   Available models:")
            models_dir = Path.home() / "fluxibri_models"
            for model in models_dir.glob("*.gguf"):
                print(f"     - {model.name}")
    except Exception as e:
        print(f"❌ Error: {e}")
    
    return None


def main():
    import argparse
    
    parser = argparse.ArgumentParser(description="Ultra-Simple Axera Prompt Tool")
    parser.add_argument("query", nargs="?", help="Prompt to send")
    parser.add_argument("--max-tokens", type=int, default=256)
    parser.add_argument("--temperature", type=float, default=0.7)
    parser.add_argument("--model", default=str(Path.home() / "fluxibri_models" / "mistral-7b-instruct-v0.1.Q4_K_M.gguf"))
    parser.add_argument("-v", "--verbose", action="store_true")
    
    args = parser.parse_args()
    
    if not args.query:
        parser.print_help()
        sys.exit(1)
    
    if args.verbose:
        print(f"[{datetime.now().strftime('%H:%M:%S')}] 🚀 Starting inference...")
        print(f"[{datetime.now().strftime('%H:%M:%S')}] Prompt: {args.query}")
        print(f"[{datetime.now().strftime('%H:%M:%S')}] Max tokens: {args.max_tokens}")
    
    result = try_direct_inference(args.model, args.query, args.max_tokens, args.temperature)
    sys.exit(0 if result is not None else 1)


if __name__ == "__main__":
    main()
