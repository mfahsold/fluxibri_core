#!/usr/bin/env python3
"""
Direct Inference with Mistral using llama-cpp-python
No HTTP server needed - just direct Python inference
"""

import sys
from pathlib import Path
from llama_cpp import Llama

def main():
    # Model path
    model_path = Path.home() / "fluxibri_models" / "mistral-7b-instruct-v0.1.Q4_K_M.gguf"
    
    if not model_path.exists():
        print(f"❌ Model not found: {model_path}")
        sys.exit(1)
    
    print(f"📦 Loading model from: {model_path}")
    print("⏳ This may take 20-30 seconds on first run...")
    print()
    
    # Initialize llama
    llm = Llama(
        model_path=str(model_path),
        n_ctx=2048,           # Context window
        n_threads=4,          # Use 4 CPU threads
        verbose=False,
        n_gpu_layers=0,       # CPU only (no GPU acceleration)
    )
    
    print("✅ Model loaded successfully!")
    print()
    print("=" * 70)
    print("🤖 MISTRAL-7B INFERENCE")
    print("=" * 70)
    print()
    
    # Interactive loop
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
            
            # Generate response
            response = llm(
                prompt,
                max_tokens=200,
                temperature=0.7,
                top_p=0.9,
                stream=True,  # Stream tokens for real-time output
            )
            
            # Print streamed response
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
