import time
import requests
import json
import statistics
import sys

# Configuration
URL = "http://localhost:8085/v1/chat/completions"
MODEL = "distributed"
PROMPT = "Write a very long and detailed fibonacci sequence generator in Python and explain it step by step with mathematical proofs."

def stress_test():
    print(f"Starting STRESS TEST on {URL}...")
    print("Press Ctrl+C to stop.")
    
    count = 0
    times = []
    
    while True:
        count += 1
        print(f"\n[Iteration {count}] Sending request...")
        start = time.time()
        try:
            payload = {
                "model": MODEL,
                "messages": [{"role": "user", "content": PROMPT}],
                "max_tokens": 1024,
                "temperature": 0.7
            }
            res = requests.post(URL, json=payload, timeout=600)
            if res.status_code == 200:
                duration = time.time() - start
                tokens = res.json()['usage']['completion_tokens']
                speed = tokens / duration
                times.append(speed)
                print(f"  Completed in {duration:.2f}s | Speed: {speed:.2f} T/s | Avg: {statistics.mean(times):.2f} T/s")
            else:
                print(f"  Error: {res.status_code} - {res.text}")
                time.sleep(1)
        except Exception as e:
            print(f"  Exception: {e}")
            time.sleep(1)

if __name__ == "__main__":
    stress_test()
