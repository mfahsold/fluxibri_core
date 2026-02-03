import urllib.request
import json
import time
import sys

def benchmark(service_url, model_name):
    data = json.dumps({
        "model": model_name,
        "messages": [{"role": "user", "content": "Explain recursion in 3 bullet points."}],
        "max_tokens": 128
    }).encode("utf-8")
    
    start = time.time()
    try:
        req = urllib.request.Request(service_url, data=data, headers={"Content-Type": "application/json"})
        with urllib.request.urlopen(req, timeout=120) as response:
            resp = json.loads(response.read().decode())
            end = time.time()
            tps = resp["usage"]["completion_tokens"] / (end - start)
            print(f"{model_name} ({service_url}) TPS: {tps:.2f}")
    except Exception as e:
        print(f"Error benchmarking {service_url}: {e}")

if __name__ == "__main__":
    if len(sys.argv) < 3:
        print("Usage: python3 bench_pod.py <url> <model>")
    else:
        benchmark(sys.argv[1], sys.argv[2])
