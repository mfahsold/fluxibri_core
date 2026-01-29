
import requests
import time
import json

# Setup payload
prompt = "benchmark " * 2000 # Approx 2-3k tokens depending on tokenizer
url = "http://localhost:8084/v1/chat/completions"

payload = {
    "model": "qwen",
    "messages": [
        {"role": "system", "content": "You are a benchmark assistant."},
        {"role": "user", "content": f"process this: {prompt}"}
    ],
    "max_tokens": 1
}

print(f"Sending request with approx {len(prompt.split())} words...")
start_time = time.time()

try:
    response = requests.post(url, json=payload, timeout=300)
    end_time = time.time()
    
    if response.status_code == 200:
        print(f"Success! Total time: {end_time - start_time:.2f}s")
        print(json.dumps(response.json(), indent=2))
    else:
        print(f"Error {response.status_code}: {response.text}")

except Exception as e:
    print(f"Exception: {e}")
