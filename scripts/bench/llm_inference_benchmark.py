#!/usr/bin/env python3
"""
LLM Inference Benchmark
========================
Consolidated benchmark tool for Fluxibri LLM inference tiers.

Supports:
- Tier selection: eco (0.5B), perf (2B-VL), heavy (32B distributed)
- Metrics: TTFT, TPS, Latency, Token Count
- Streaming and non-streaming modes
- Prometheus integration

Usage:
    python3 scripts/bench/llm_inference_benchmark.py --tier eco
    python3 scripts/bench/llm_inference_benchmark.py --tier perf --prompt "Explain quantum computing"
    python3 scripts/bench/llm_inference_benchmark.py --tier heavy --iterations 5
"""

import argparse
import json
import sys
import time
import requests
import os
from typing import Dict, List, Optional

LITELLM_URL = os.environ.get("LITELLM_URL", "http://localhost:4000")
PROMETHEUS_URL = os.environ.get("PROMETHEUS_URL", "http://localhost:9090")

DEFAULT_PROMPTS = {
    "eco": "Explain the concept of monads in functional programming.",
    "perf": "Analyze the optimization techniques used in llama.cpp, focusing on KV cache quantization.",
    "heavy": "Design a technical specification for a multi-regional AI inference mesh using RPC for layer-level distribution."
}

MODEL_MAP = {
    "eco": "eco",
    "perf": "perf",
    "heavy": "perf"
}

SERVICE_MAP = {
    "eco": "http://llama-box-api-eco.llama-box-system.svc.cluster.local:8080",
    "perf": "http://llama-box-api-performance.llama-box-system.svc.cluster.local:8080",
    "heavy": "http://llama-box-api-performance.llama-box-system.svc.cluster.local:8080"
}

USE_CLUSTER_ACCESS = os.environ.get("KUBECTL_ACTIVE", "false").lower() == "true"

if USE_CLUSTER_ACCESS:
    SERVICE_MAP = {
        "eco": "http://llama-box-api-eco.llama-box-system.svc.cluster.local:8080",
        "perf": "http://llama-box-api-performance.llama-box-system.svc.cluster.local:8080",
        "heavy": "http://llama-box-api-performance.llama-box-system.svc.cluster.local:8080"
    }
else:
    NODE_IP = os.environ.get("NODE_IP", "192.168.1.219")
    SERVICE_MAP = {
        "eco": os.environ.get("LLAMA_BOX_ECO_URL", f"http://{NODE_IP}:30080"),
        "perf": os.environ.get("LLAMA_BOX_PERF_URL", f"http://{NODE_IP}:30080"),
        "heavy": os.environ.get("LLAMA_BOX_HEAVY_URL", f"http://{NODE_IP}:30080")
    }


def get_service_url(tier: str) -> str:
    """Get the URL for the specified tier."""
    return f"{SERVICE_MAP.get(tier, SERVICE_MAP['eco'])}/v1/chat/completions"


def query_prometheus(query: str) -> Optional[float]:
    """Query Prometheus for a metric."""
    try:
        encoded_query = requests.utils.quote(query)
        response = requests.get(
            f"{PROMETHEUS_URL}/api/v1/query",
            params={"query": query},
            timeout=10
        )
        if response.status_code == 200:
            data = response.json()
            if data.get("status") == "success" and data.get("data", {}).get("results"):
                return float(data["data"]["results"][0]["value"][1])
    except Exception as e:
        print(f"[!] Prometheus query failed: {e}")
    return None


def run_benchmark(
    tier: str,
    prompt: str,
    model: Optional[str] = None,
    iterations: int = 1,
    streaming: bool = True,
    max_tokens: int = 1024,
    temperature: float = 0.7
) -> List[Dict]:
    """Run benchmark for the specified tier."""
    
    url = get_service_url(tier)
    model_id = model or MODEL_MAP.get(tier, tier)
    
    payload = {
        "model": model_id,
        "messages": [{"role": "user", "content": prompt}],
        "max_tokens": max_tokens,
        "temperature": temperature,
    }
    
    if streaming:
        payload["stream"] = True
    
    headers = {
        "Authorization": "Bearer sk-no-key-required",
        "Content-Type": "application/json"
    }
    
    results = []
    
    print(f"\n{'='*60}")
    print(f"TIER: {tier.upper()}")
    print(f"MODEL: {model_id}")
    print(f"PROMPT: {prompt[:80]}...")
    print(f"{'='*60}")
    
    for i in range(iterations):
        print(f"\n--- Iteration {i+1}/{iterations} ---")
        
        start_time = time.time()
        ttft = None
        total_tokens = 0
        full_response = ""
        
        try:
            response = requests.post(
                url,
                json=payload,
                headers=headers,
                stream=streaming,
                timeout=300
            )
            response.raise_for_status()
            
            if streaming:
                for line in response.iter_lines():
                    if line:
                        if ttft is None:
                            ttft = time.time() - start_time
                            print(f"[TTFT: {ttft:.2f}s]")
                        
                        line_str = line.decode('utf-8')
                        if line_str.startswith("data: "):
                            if line_str == "data: [DONE]":
                                break
                            try:
                                chunk = json.loads(line_str[6:])
                                content = chunk.get('choices', [{}])[0].get('delta', {}).get('content', '')
                                if content:
                                    total_tokens += 1
                                    full_response += content
                                    print(content, end="", flush=True)
                            except json.JSONDecodeError:
                                continue
            else:
                data = response.json()
                full_response = data.get('choices', [{}])[0].get('message', {}).get('content', '')
                total_tokens = len(full_response.split())
                ttft = time.time() - start_time
            
            end_time = time.time()
            total_time = end_time - start_time
            inference_time = total_time - (ttft or 0)
            tps = total_tokens / inference_time if inference_time > 0 else 0
            
            result = {
                "tier": tier,
                "model": model_id,
                "iteration": i + 1,
                "ttft_s": round(ttft, 3) if ttft else None,
                "total_time_s": round(total_time, 3),
                "inference_time_s": round(inference_time, 3),
                "tokens": total_tokens,
                "tps": round(tps, 2),
                "success": True
            }
            
            print(f"\n\nResults:")
            print(f"  TTFT: {result['ttft_s']}s")
            print(f"  TPS:  {result['tps']} tokens/s")
            print(f"  Total: {result['total_time_s']}s")
            
        except requests.RequestException as e:
            print(f"[!] Request failed: {e}")
            result = {
                "tier": tier,
                "model": model_id,
                "iteration": i + 1,
                "success": False,
                "error": str(e)
            }
        
        results.append(result)
        time.sleep(1)
    
    return results


def get_prometheus_metrics(tier: str) -> Dict:
    """Get Prometheus metrics for the tier."""
    metrics = {}
    
    queries = {
        "request_duration": f'llama_box_request_duration_seconds{{tier="{tier}"}}',
        "active_requests": f'llama_box_active_requests{{tier="{tier}"}}',
        "kv_cache_hit": f'llama_box_kv_cache_hit_ratio{{tier="{tier}"}}',
        "gpu_utilization": f'gpu_utilization{{tier="{tier}"}}' if tier != "eco" else None
    }
    
    for key, query in queries.items():
        if query:
            metrics[key] = query_prometheus(query)
    
    return metrics


def print_summary(results: List[Dict]) -> None:
    """Print summary of benchmark results."""
    successful = [r for r in results if r.get("success")]
    
    if not successful:
        print("\n[!] No successful runs")
        return
    
    avg_ttft = sum(r["ttft_s"] for r in successful if r.get("ttft_s")) / len(successful)
    avg_tps = sum(r["tps"] for r in successful if r.get("tps")) / len(successful)
    avg_total = sum(r["total_time_s"] for r in successful) / len(successful)
    total_tokens = sum(r["tokens"] for r in successful)
    
    print(f"\n{'='*60}")
    print("SUMMARY")
    print(f"{'='*60}")
    print(f"Successful runs: {len(successful)}/{len(results)}")
    print(f"Average TTFT: {avg_ttft:.3f}s")
    print(f"Average TPS:  {avg_tps:.2f} tokens/s")
    print(f"Average Total: {avg_total:.3f}s")
    print(f"Total Tokens: {total_tokens}")


def main():
    parser = argparse.ArgumentParser(description="LLM Inference Benchmark")
    parser.add_argument("--tier", choices=["eco", "perf", "heavy"], default="eco",
                        help="Inference tier to benchmark")
    parser.add_argument("--model", help="Override model ID")
    parser.add_argument("--prompt", help="Custom prompt")
    parser.add_argument("--iterations", type=int, default=1, help="Number of iterations")
    parser.add_argument("--no-stream", action="store_true", help="Disable streaming")
    parser.add_argument("--max-tokens", type=int, default=1024, help="Max tokens to generate")
    parser.add_argument("--temperature", type=float, default=0.7, help="Temperature")
    parser.add_argument("--output", help="Output JSON file for results")
    parser.add_argument("--prometheus", action="store_true", help="Query Prometheus metrics")
    
    args = parser.parse_args()
    
    prompt = args.prompt or DEFAULT_PROMPTS.get(args.tier)
    
    results = run_benchmark(
        tier=args.tier,
        prompt=prompt,
        model=args.model,
        iterations=args.iterations,
        streaming=not args.no_stream,
        max_tokens=args.max_tokens,
        temperature=args.temperature
    )
    
    print_summary(results)
    
    if args.prometheus:
        metrics = get_prometheus_metrics(args.tier)
        print(f"\nPrometheus Metrics: {metrics}")
    
    if args.output:
        with open(args.output, "w") as f:
            json.dump(results, f, indent=2)
        print(f"\nResults saved to: {args.output}")


if __name__ == "__main__":
    main()
