#!/usr/bin/env python3
"""
Test ax-llm integration with Fluxibri hybrid worker
"""

import os
import sys
import json
import time
import requests
from pathlib import Path

# Add workspace to path
WORKSPACE = Path(__file__).parent.parent.parent
sys.path.insert(0, str(WORKSPACE))

def test_axera_api_health():
    """Test ax-llm API server health"""
    print("\n[TEST] Checking ax-llm API health...")
    
    try:
        resp = requests.post(
            "http://localhost:8000/health",
            json={"prompt": "test", "max_tokens": 1},
            timeout=5
        )
        if resp.status_code == 200:
            print("  ✓ API health check passed")
            return True
        else:
            print(f"  ✗ API returned status {resp.status_code}")
            return False
    except Exception as e:
        print(f"  ✗ Cannot reach API: {e}")
        print("    Start ax-llm with: bash scripts/deploy/start_ax_llm_server.sh models/ax_llm/qwen2.5-1.5b.onnx")
        return False

def test_axera_inference():
    """Test ax-llm inference"""
    print("\n[TEST] Running ax-llm inference test...")
    
    try:
        payload = {
            "prompt": "What is Python?",
            "max_tokens": 50,
            "temperature": 0.7,
            "top_k": 40,
            "top_p": 0.9,
            "repeat_penalty": 1.1
        }
        
        start = time.time()
        resp = requests.post(
            "http://localhost:8000/completion",
            json=payload,
            timeout=30
        )
        elapsed = time.time() - start
        
        if resp.status_code == 200:
            result = resp.json()
            print(f"  ✓ Inference completed in {elapsed:.2f}s")
            print(f"    Content: {result.get('content', 'N/A')[:100]}...")
            print(f"    TTFT: {result.get('ttft_ms', 'N/A')}ms")
            print(f"    Speed: {result.get('speed', 'N/A')} tok/s")
            return True
        else:
            print(f"  ✗ Inference failed: {resp.status_code}")
            print(f"    {resp.text}")
            return False
    except Exception as e:
        print(f"  ✗ Inference error: {e}")
        return False

def test_backend_integration():
    """Test Go backend integration"""
    print("\n[TEST] Checking Go backend integration...")
    
    backend_file = WORKSPACE / "pkg" / "worker" / "backends" / "axera_llm_wrapper.go"
    if backend_file.exists():
        print(f"  ✓ Backend wrapper found: {backend_file}")
        size = backend_file.stat().st_size
        print(f"    Size: {size} bytes")
        return True
    else:
        print(f"  ✗ Backend wrapper not found at {backend_file}")
        return False

def main():
    print("=" * 70)
    print("ax-llm Integration Test Suite")
    print("=" * 70)
    
    tests = [
        ("Backend integration", test_backend_integration),
        ("API health check", test_axera_api_health),
        ("Inference test", test_axera_inference),
    ]
    
    results = {}
    for name, test_fn in tests:
        try:
            results[name] = test_fn()
        except Exception as e:
            print(f"  ✗ Test error: {e}")
            results[name] = False
    
    print("\n" + "=" * 70)
    print("Test Summary")
    print("=" * 70)
    
    passed = sum(1 for v in results.values() if v)
    total = len(results)
    
    for name, result in results.items():
        status = "✓ PASS" if result else "✗ FAIL"
        print(f"  [{status}] {name}")
    
    print(f"\nTotal: {passed}/{total} tests passed")
    
    if passed == total:
        print("\n✓ All tests passed! ax-llm integration is ready.")
        return 0
    else:
        print(f"\n✗ {total - passed} test(s) failed. See details above.")
        return 1

if __name__ == "__main__":
    sys.exit(main())
