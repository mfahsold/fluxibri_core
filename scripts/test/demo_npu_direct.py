#!/usr/bin/env python3
"""
Direct NPU Inference Demo using ax-llm API
- Manual terminal testing of Go backend + ax-llm
"""

import json
import time
import requests
from pathlib import Path

def prompt_npu(prompt: str, max_tokens: int = 50):
    """Send a prompt to ax-llm NPU API directly"""
    
    print(f"\n{'='*70}")
    print(f"NPU Inference Request")
    print(f"{'='*70}")
    print(f"Prompt: {prompt}")
    print(f"Max Tokens: {max_tokens}\n")
    
    try:
        # Connect to ax-llm API on port 8000
        url = "http://localhost:8000/completion"
        payload = {
            "prompt": prompt,
            "max_tokens": max_tokens,
            "temperature": 0.7,
            "top_k": 40,
            "top_p": 0.9,
            "repeat_penalty": 1.1
        }
        
        print("Sending request to ax-llm API (http://localhost:8000)...")
        start = time.time()
        
        resp = requests.post(url, json=payload, timeout=30)
        elapsed = time.time() - start
        
        if resp.status_code == 200:
            result = resp.json()
            
            print(f"✅ Success! (${elapsed:.2f}s total)")
            print(f"\nResponse:")
            print(f"  Content: {result.get('content', 'N/A')}")
            print(f"  TTFT: {result.get('ttft_ms', 'N/A')}ms (time to first token)")
            print(f"  Speed: {result.get('speed', 'N/A')} tok/s")
            print(f"  Status: {result.get('status', 'N/A')}")
            
            return result
        else:
            print(f"❌ Error: HTTP {resp.status_code}")
            print(f"Response: {resp.text}")
            return None
            
    except Exception as e:
        print(f"❌ Connection Error: {e}")
        print(f"\nMake sure ax-llm API server is running:")
        print(f"  bash scripts/deploy/start_ax_llm_server.sh <model_path> 8000 2048")
        return None

def main():
    print(f"\n{' '*20}ax-llm NPU Inference Demo")
    print(f"{' '*20}Direct Terminal Testing")
    
    # Test prompts
    prompts = [
        "What is Python?",
        "Explain machine learning in one sentence",
        "How many sides does a cube have?",
    ]
    
    print("\nTesting NPU inference with multiple prompts...\n")
    
    for i, prompt in enumerate(prompts, 1):
        print(f"\n[Test {i}/{len(prompts)}]")
        result = prompt_npu(prompt)
        
        if result is None:
            print("⚠️ API not responding. Start ax-llm server first!")
            break
        
        time.sleep(1)  # Wait between requests
    
    print(f"\n{'='*70}")
    print("Demo complete!")
    print(f"{'='*70}\n")

if __name__ == "__main__":
    main()
