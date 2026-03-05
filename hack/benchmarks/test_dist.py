import time
import requests
import json

url = "http://localhost:8083/v1/chat/completions"
print(f"Benchmarking Distributed Tier: {url}")

payload = {
    "model": "distributed",
    "messages": [{"role": "user", "content": "Explain quantum entanglement in simple terms."}],
    "max_tokens": 150
}

start = time.time()
try:
    res = requests.post(url, json=payload, timeout=600)
    dur = time.time() - start
    if res.status_code == 200:
        data = res.json()
        toks = data['usage']['completion_tokens']
        print(f"Success: {toks} tokens in {dur:.2f}s ({toks/dur:.2f} T/s)")
    else:
        print(f"Failed: {res.status_code}")
except Exception as e:
    print(f"Error: {e}")
