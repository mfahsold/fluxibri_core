import time
import requests
import json
import sys

# Using localhost since we have a port-forward running
API_URL = "http://localhost:4000/v1/chat/completions"

def benchmark(model, prompt_name, prompt):
    print(f"\n{'='*60}")
    print(f"MODEL: {model} | TASK: {prompt_name}")
    print(f"PROMPT: {prompt[:120]}...")
    print(f"{'='*60}")

    payload = {
        "model": model,
        "messages": [{"role": "user", "content": prompt}],
        "stream": True,
        "max_tokens": 2048
    }

    headers = {
        "Authorization": "Bearer sk-ant-api-v1-fluxibri-ccr-token"
    }

    start_time = time.time()
    ttft = None
    total_tokens = 0
    full_response = ""
    
    try:
        response = requests.post(API_URL, json=payload, headers=headers, stream=True, timeout=600)
        response.raise_for_status()

        for line in response.iter_lines():
            if line:
                if ttft is None:
                    ttft = time.time() - start_time
                    print(f"\n[TTFT: {ttft:.2f}s]", end=" ", flush=True)
                
                line_str = line.decode('utf-8')
                if line_str.startswith("data: "):
                    if line_str == "data: [DONE]":
                        break
                    try:
                        chunk = json.loads(line_str[6:])
                        content = chunk['choices'][0].get('delta', {}).get('content', '')
                        if content:
                            total_tokens += 1
                            full_response += content
                            print(content, end="", flush=True)
                    except:
                        continue
        
        end_time = time.time()
        total_time = end_time - start_time
        inference_time = total_time - ttft
        tps = total_tokens / inference_time if inference_time > 0 else 0
        
        print(f"\n\n{'='*20} RESULTS {'='*20}")
        print(f"  Model:        {model}")
        print(f"  TTFT:         {ttft:.2f} s")
        print(f"  TPS average:  {tps:.2f} tokens/s")
        print(f"  Total Tokens: {total_tokens}")
        print(f"  Total Time:   {total_time:.2f} s")
        print(f"{'='*50}\n")
        
    except Exception as e:
        print(f"\nError benchmarking {model}: {e}")

if __name__ == "__main__":
    MODELS_TASK = [
        ("eco", "Engineering (Go)", "Write a high-performance concurrent Go implementation of a Bloom filter that supports concurrent additions and membership checks. Include a detailed mathematical analysis of the false-positive probability and how it scales with the number of hash functions and bit-array size."),
        ("perf", "Security (Rust)", "Identify and explain the security vulnerabilities in a hypothetical Rust code that uses `unsafe` blocks for low-level memory manipulation in a multi-threaded context. Then, provide a refactored version using only safe Rust and atomic primitives, ensuring no data races or memory leaks. Explain the performance trade-offs."),
        ("heavy", "Scientific Research (AI)", "Synthesize a comprehensive research proposal for a new AI architecture that combines sparse MoE (Mixture of Experts) with decentralized peer-to-peer training. Address the challenges of gradient staleness in high-latency networks, verifiable compute using ZK-proofs, and adaptive routing based on node energy efficiency metrics (using Kepler data). Include a simulated API specification for cross-node layer synchronization.")
    ]

    print("Starting Comprehensive Inference Benchmark (SOTA 2026 Strategy)")
    print(f"Targeting: LiteLLM Gateway at {API_URL}")
    
    for model, name, prompt in MODELS_TASK:
        benchmark(model, name, prompt)
