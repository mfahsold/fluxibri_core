import time
import requests
import json
import sys

API_URL = "http://localhost:4000/v1/chat/completions"

def benchmark(model, prompt):
    print(f"\n{'='*50}")
    print(f"BENCMARKING MODEL: {model}")
    print(f"PROMPT: {prompt[:100]}...")
    print(f"{'='*50}")

    payload = {
        "model": model,
        "messages": [{"role": "user", "content": prompt}],
        "stream": True,
        "max_tokens": 1024
    }

    start_time = time.time()
    ttft = None
    total_tokens = 0
    
    try:
        response = requests.post(API_URL, json=payload, stream=True, timeout=300)
        response.raise_for_status()

        for line in response.iter_lines():
            if line:
                if ttft is None:
                    ttft = time.time() - start_time
                    print(f"TTFT: {ttft:.2f}s")
                
                line_str = line.decode('utf-8')
                if line_str.startswith("data: "):
                    if line_str == "data: [DONE]":
                        break
                    try:
                        chunk = json.loads(line_str[6:])
                        content = chunk['choices'][0].get('delta', {}).get('content', '')
                        if content:
                            total_tokens += 1
                            print(content, end="", flush=True)
                    except:
                        continue
        
        end_time = time.time()
        total_time = end_time - start_time
        tps = total_tokens / (total_time - ttft) if (total_time - ttft) > 0 else 0
        
        print(f"\n\nResults for {model}:")
        print(f"  TTFT: {ttft:.2f}s")
        print(f"  TPS:  {tps:.2f} tokens/s")
        print(f"  Total Tokens: {total_tokens}")
        print(f"  Total Time:   {total_time:.2f}s")
        
    except Exception as e:
        print(f"\nError benchmarking {model}: {e}")

if __name__ == "__main__":
    MODELS = {
        "eco": "Explain the concept of monads in functional programming including their relationship to category theory and why they are useful for managing state in pure functions.",
        "perf": "Analyze the optimization techniques used in llama.cpp, specifically focusing on how KV cache quantization and flash attention contribute to performance on limited hardware like the NVIDIA Jetson Orin Nano.",
        "heavy": "Design a technical specification for a multi-regional AI inference mesh that uses RPC for layer-level distribution. Include details on load balancing strategies, failure recovery, and how to minimize cross-node latency when scaling to hundreds of workers."
    }

    for model, prompt in MODELS.items():
        benchmark(model, prompt)
