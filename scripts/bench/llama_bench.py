import time
import requests
import json
import statistics

def benchmark(model_name, prompt="Explain quantum entanglement in 2 sentences.", max_tokens=100):
    url = "http://llama-box-api.llama-box-system.svc.cluster.local:8080/v1/chat/completions"
    headers = {"Content-Type": "application/json"}
    payload = {
        "model": model_name,
        "messages": [{"role": "user", "content": prompt}],
        "max_tokens": max_tokens,
        "stream": False
    }

    start_time = time.time()
    try:
        response = requests.post(url, headers=headers, json=payload, timeout=300)
        response.raise_for_status()
        end_time = time.time()
        
        data = response.json()
        total_tokens = data['usage']['completion_tokens']
        duration = end_time - start_time
        tokens_per_sec = total_tokens / duration
        
        return {
            "model": model_name,
            "status": "success",
            "tokens": total_tokens,
            "duration": round(duration, 2),
            "tokens_per_sec": round(tokens_per_sec, 2),
            "response": data['choices'][0]['message']['content'][:100] + "..."
        }
    except Exception as e:
        return {
            "model": model_name,
            "status": "error",
            "error": str(e)
        }

if __name__ == "__main__":
    models = ["qwen2.5-32b-instruct", "qwen2.5-0.5b-instruct", "qwen2.5-1.5b-instruct", "qwen2.5-vl-7b-instruct"]
    results = []
    
    for model in models:
        print(f"Benchmarking {model}...")
        res = benchmark(model)
        results.append(res)
        print(json.dumps(res, indent=2))
        time.sleep(5)
    
    with open("benchmark_results.json", "w") as f:
        json.dump(results, f, indent=2)
