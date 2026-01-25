import time
import requests
import json
import statistics

ENDPOINTS = {
    "Eco (0.5B)": "http://llama-box-api-eco.llama-box-system.svc.cluster.local:8080",
    "Performance (7B-VL)": "http://llama-box-api-performance.llama-box-system.svc.cluster.local:8080",
    "Distributed (32B)": "http://llama-box-api-distributed.llama-box-system.svc.cluster.local:8080"
}

PROMPTS = {
    "Easy": "What is 2+2?",
    "Medium": "Write a python script to calculate Fibonacci using recursion.",
    "Hard": "Explain the concept of quantum entanglement and its implications for faster-than-light communication."
}

def test_inference(name, url, prompt):
    print(f"\n[Testing {name}] Prompt: '{prompt[:30]}...'")
    payload = {
        "model": "ignored",
        "messages": [{"role": "user", "content": prompt}],
        "stream": False,
        "max_tokens": 100
    }
    
    start_time = time.time()
    try:
        response = requests.post(f"{url}/v1/chat/completions", json=payload, timeout=60)
        elapsed = time.time() - start_time
        
        if response.status_code == 200:
            data = response.json()
            content = data['choices'][0]['message']['content']
            usage = data.get('usage', {})
            prompt_tokens = usage.get('prompt_tokens', 0)
            completion_tokens = usage.get('completion_tokens', 0)
            tps = completion_tokens / elapsed if elapsed > 0 else 0
            
            print(f"  Result: Success")
            print(f"  Time: {elapsed:.2f}s")
            print(f"  Tokens: {completion_tokens} ({tps:.2f} tok/s)")
            return {
                "status": "success",
                "time": elapsed,
                "tps": tps,
                "content": content[:200] + "..."
            }
        else:
            print(f"  Result: Failed (HTTP {response.status_code})")
            return {"status": "error", "error": f"HTTP {response.status_code}"}
    except Exception as e:
        print(f"  Result: Error ({str(e)})")
        return {"status": "error", "error": str(e)}

def run_benchmarks():
    results = {}
    for tier_name, url in ENDPOINTS.items():
        results[tier_name] = {}
        for task_name, prompt in PROMPTS.items():
            res = test_inference(tier_name, url, prompt)
            results[tier_name][task_name] = res
            
    # Benchmark "Switch time" (Concurrent throughput)
    print("\n--- Benchmark: Switch Latency (Concurrent) ---")
    # Time between a response from Tier A and getting response from Tier B
    # Since they are always running, this is basically inter-service latency.
    
    return results

if __name__ == "__main__":
    run_benchmarks()
