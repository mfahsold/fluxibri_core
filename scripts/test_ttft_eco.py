import time
import requests
import json

# URL for the Eco model service
url = "http://localhost:9999/v1/chat/completions"

# Create a long context (approx 10k tokens)
long_context = "This is a test sentence. " * 1000 

payload = {
    "model": "qwen2.5-1.5b-instruct-q4_k_m.gguf",
    "messages": [
        {"role": "system", "content": "You are a helpful assistant."},
        {"role": "user", "content": long_context + "\n\nSummarize the above."}
    ],
    "stream": True
}

print(f"Sending request with approx {len(long_context.split())} words...")
start_time = time.time()
first_token_time = None

try:
    with requests.post(url, json=payload, stream=True) as r:
        r.raise_for_status()
        for line in r.iter_lines():
            if line:
                decoded_line = line.decode('utf-8')
                if decoded_line.startswith('data: '):
                    if decoded_line == 'data: [DONE]':
                        break
                    
                    if first_token_time is None:
                        first_token_time = time.time()
                        ttft = first_token_time - start_time
                        print(f"TTFT: {ttft:.4f} seconds")
                        # We only care about TTFT, so we can stop here
                        break
except Exception as e:
    print(f"Error: {e}")

if first_token_time:
    print("Test Complete")
else:
    print("Test Failed (no token received)")
