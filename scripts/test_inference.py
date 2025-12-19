import requests
import time
import json
import threading

API_URL = "http://10.43.137.17:80/v1/chat/completions"
MODEL = "Qwen/Qwen2.5-0.5B-Instruct"

prompts = [
    "Explain quantum computing in simple terms."
]

def send_request(prompt, run_id):
    payload = {
        "model": MODEL,
        "messages": [{"role": "user", "content": prompt}],
        "temperature": 0.7
    }
    
    start_time = time.time()
    try:
        print(f"[{run_id}] Sending request: '{prompt[:30]}...'")
        response = requests.post(API_URL, json=payload, timeout=120)
        duration = time.time() - start_time
        
        if response.status_code == 200:
            data = response.json()
            content = data['choices'][0]['message']['content']
            print(f"[{run_id}] Success ({duration:.2f}s): {content[:50]}...")
        else:
            print(f"[{run_id}] Error {response.status_code} ({duration:.2f}s): {response.text}")
            
    except Exception as e:
        print(f"[{run_id}] Exception ({time.time() - start_time:.2f}s): {str(e)}")

def run_tests():
    print(f"Starting single inference test on {MODEL}...")
    # Run sequentially
    for i, prompt in enumerate(prompts):
        send_request(prompt, i+1)
        time.sleep(5)

    print("Test complete.")

if __name__ == "__main__":
    run_tests()
