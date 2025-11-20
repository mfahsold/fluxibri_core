#!/usr/bin/env python3
"""
Test HTTP inference endpoint (llama-server)
Simple client to verify inference is working
"""

import requests
import json
import time
import sys

def test_inference(prompt, model_url="http://localhost:8126"):
    """Test inference via HTTP endpoint"""
    
    print(f"\n{'='*70}")
    print(f"📝 PROMPT")
    print(f"{'='*70}")
    print(f"\n  {prompt}\n")
    
    # Prepare request
    payload = {
        "prompt": prompt,
        "n_predict": 100,
        "temperature": 0.7,
        "top_k": 40,
        "top_p": 0.9,
        "repeat_penalty": 1.1,
    }
    
    print(f"{'='*70}")
    print(f"🚀 llama-server INFERENCE")
    print(f"{'='*70}")
    print(f"\nConnecting to: {model_url}/completion")
    print(f"Payload: {json.dumps(payload, indent=2)}\n")
    
    try:
        # Send request
        print("⏳ Waiting for response...")
        start_time = time.time()
        
        response = requests.post(
            f"{model_url}/completion",
            json=payload,
            timeout=60
        )
        
        response.raise_for_status()
        result = response.json()
        
        total_time = time.time() - start_time
        
        # Parse response
        content = result.get("content", "").strip()
        timings = result.get("timings", {})
        
        print(f"\n{'='*70}")
        print(f"📊 RESPONSE")
        print(f"{'='*70}\n")
        print(f"  {content}\n")
        
        # Statistics
        print(f"{'='*70}")
        print(f"⏱️  TIMING")
        print(f"{'='*70}\n")
        print(f"  Total Time: {total_time:.2f}s ({int(total_time*1000)}ms)")
        
        if "predicted_ms" in timings:
            pred_ms = timings["predicted_ms"]
            print(f"  Predicted Time: {pred_ms}ms")
            
            # Estimate tokens
            word_count = len(content.split())
            print(f"  Words Generated: {word_count}")
            print(f"  Avg Time/Word: {pred_ms/max(word_count,1):.0f}ms")
        
        if "prompt_n_token" in timings:
            print(f"  Prompt Tokens: {timings['prompt_n_token']}")
        
        print(f"\n{'='*70}")
        print(f"✅ Inference successful!")
        print(f"{'='*70}\n")
        
        return True
        
    except requests.exceptions.ConnectionError:
        print(f"\n❌ ERROR: Could not connect to {model_url}")
        print(f"\nMake sure llama-server is running:")
        print(f"  ./third_party/llama.cpp/build/bin/llama-server \\")
        print(f"    --model models/llama/your-model.gguf \\")
        print(f"    --port 8126")
        return False
        
    except requests.exceptions.Timeout:
        print(f"\n❌ ERROR: Request timeout (60s)")
        print(f"\nModel may be too large for this hardware, try:")
        print(f"  - Smaller quantization (Q2_K or Q3_K)")
        print(f"  - Fewer context tokens (--ctx-size 1024)")
        print(f"  - Enable GPU (if available): -ngl 10")
        return False
        
    except Exception as e:
        print(f"\n❌ ERROR: {e}")
        return False


def main():
    print("\n")
    print("╔" + "="*68 + "╗")
    print("║" + " "*15 + "LLAMA-SERVER HTTP INFERENCE TEST" + " "*21 + "║")
    print("║" + " "*18 + "Test CPU fallback backend" + " "*26 + "║")
    print("╚" + "="*68 + "╝")
    
    # Test prompts
    prompts = [
        "What is machine learning?",
        "Explain quantum computing in simple terms.",
        "How do neural networks work?",
    ]
    
    success_count = 0
    
    for i, prompt in enumerate(prompts, 1):
        print(f"\n\n{'='*70}")
        print(f"TEST #{i}/{len(prompts)}")
        print(f"{'='*70}")
        
        if test_inference(prompt):
            success_count += 1
        
        if i < len(prompts):
            print("\nPress Enter to continue to next test...")
            input()
    
    # Summary
    print(f"\n\n{'='*70}")
    print(f"TEST SUMMARY")
    print(f"{'='*70}")
    print(f"  Successful: {success_count}/{len(prompts)}")
    print(f"  Status: {'✅ All tests passed!' if success_count == len(prompts) else '❌ Some tests failed'}")
    print(f"{'='*70}\n")
    
    return 0 if success_count == len(prompts) else 1


if __name__ == "__main__":
    # Check for requests library
    try:
        import requests
    except ImportError:
        print("ERROR: requests library not found")
        print("Install: pip install requests")
        sys.exit(1)
    
    sys.exit(main())
