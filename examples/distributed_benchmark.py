import time
import requests
import json
import statistics

# Configuration
URL = "http://localhost:8085/v1/chat/completions"
MODEL = "distributed"
PROMPTS = [
    "What is the capital of France?",
    "Explain the theory of relativity in 2 sentences.",
    "Write a fibonacci sequence generator in Python.",
    "Summarize the benefits of kubernetes for microservices."
]

def wait_for_service():
    print(f"Waiting for service at {URL}...")
    while True:
        try:
            # We use a simple health check or model list, but the endpoint is chat completions.
            # So standard GET to /health if available, or just check port via socket/requests.
            # But the script uses requests.
            # Llama.cpp usually exposes /health
            health_url = URL.replace("/v1/chat/completions", "/health")
            try:
                res = requests.get(health_url, timeout=2)
                if res.status_code in [200, 503]: # 503 is loading, 200 is ready
                   pass
            except:
                pass
            
            # Or just try triggering the model
            # Just wait until not Connection Refused
            res = requests.get(health_url, timeout=5)
            if res.status_code == 200:
                print("Service Ready!")
                break
            elif res.status_code == 503:
                print("Service Loading (503)...")
                time.sleep(5)
            else:
                print(f"Service status: {res.status_code}")
                time.sleep(5)
        except requests.exceptions.ConnectionError:
            print("Connection refused, retrying...")
            time.sleep(5)
        except Exception as e:
            print(f"Error: {e}")
            time.sleep(5)

def run_benchmark():
    wait_for_service()
    print(f"Benchmarking Distributed Tier: {URL}")
    print(f"Model: {MODEL}")
    print("-" * 50)
    
    delays = []
    tokens_per_sec = []

    for i, prompt in enumerate(PROMPTS):
        print(f"\n[Prompt {i+1}/{len(PROMPTS)}]: {prompt}")
        payload = {
            "model": MODEL,
            "messages": [{"role": "user", "content": prompt}],
            "max_tokens": 150,
            "stream": True # Streaming to measure TTFT effectively if needed, but simple POST is easier for throughput
        }
        
        # Non-streaming for easier throughput calculation
        payload["stream"] = False

        start = time.time()
        try:
            res = requests.post(URL, json=payload, timeout=600)
            end = time.time()
            dur = end - start
            
            if res.status_code == 200:
                data = res.json()
                usage = data.get('usage', {})
                completion_tokens = usage.get('completion_tokens', 0)
                prompt_tokens = usage.get('prompt_tokens', 0)
                total_tokens = usage.get('total_tokens', 0)
                
                tps = completion_tokens / dur
                tokens_per_sec.append(tps)
                
                print(f"  Duration: {dur:.2f}s")
                print(f"  Tokens: {completion_tokens}")
                print(f"  Speed: {tps:.2f} T/s")
            else:
                print(f"  Failed: {res.status_code} - {res.text}")
        except Exception as e:
            print(f"  Error: {e}")

    print("-" * 50)
    if tokens_per_sec:
        avg_tps = statistics.mean(tokens_per_sec)
        max_tps = max(tokens_per_sec)
        print(f"Average Speed: {avg_tps:.2f} T/s")
        print(f"Max Speed:     {max_tps:.2f} T/s")
    else:
        print("No successful benchmarks.")

if __name__ == "__main__":
    run_benchmark()
