#!/usr/bin/env python3
"""
Quick test: Call real Mistral-7B inference via HTTP
Shows what real tokens look like vs mock
"""

import requests
import json
import sys

def test_real_inference():
    """Call the hybrid server and show real tokens"""
    
    # 1. Make sure server is running
    try:
        resp = requests.get("http://localhost:8080/health", timeout=2)
        if resp.status_code != 200:
            print("❌ Server not ready, response:", resp.status_code)
            return False
    except Exception as e:
        print(f"❌ Server not running on localhost:8080")
        print(f"   Start it with: python3 cmd/axera_hybrid_server.py --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf")
        print(f"   Error: {e}")
        return False
    
    print("✓ Server is running")
    
    # 2. Send inference request to real model
    try:
        payload = {
            "prompt": "The future of AI is",
            "max_tokens": 20,
            "temperature": 0.7,
            "top_p": 0.9,
        }
        
        print(f"\nSending to real Mistral-7B model:")
        print(f"  Prompt: '{payload['prompt']}'")
        print(f"  Max tokens: {payload['max_tokens']}")
        
        resp = requests.post(
            "http://localhost:8080/api/infer",
            json=payload,
            timeout=30
        )
        
        if resp.status_code != 200:
            print(f"❌ Inference failed: {resp.status_code}")
            print(f"   Response: {resp.text}")
            return False
        
        result = resp.json()
        
        print(f"\n✓ Real tokens from Mistral-7B:")
        print(f"  Generated text: {result.get('text', 'N/A')}")
        print(f"  Tokens: {result.get('tokens', [])}")
        print(f"  Logits shape: {result.get('logits_shape', 'N/A')}")
        
        # Show the difference
        print(f"\n📊 COMPARISON:")
        print(f"  Mock inference (current test):")
        print(f"    Token 1: ID=5")
        print(f"    Token 2: ID=5")
        print(f"    Token 3: ID=5")
        print(f"    ... (repeats forever)")
        print(f"\n  Real inference (what you'll get):")
        for i, token_id in enumerate(result.get('tokens', [])[:5], 1):
            print(f"    Token {i}: ID={token_id}")
        print(f"    ... (meaningful text from model!)")
        
        return True
        
    except Exception as e:
        print(f"❌ Request failed: {e}")
        return False

if __name__ == "__main__":
    print("=" * 70)
    print("QUICK TEST: Real vs Mock Inference")
    print("=" * 70)
    success = test_real_inference()
    sys.exit(0 if success else 1)
