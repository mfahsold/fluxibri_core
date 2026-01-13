#!/usr/bin/env python3
"""
Comprehensive benchmarking suite for exo distributed inference backend.
Tests throughput, latency, concurrency, and distributed performance.
"""

import requests
import time
import json
import threading
import statistics
import sys
from concurrent.futures import ThreadPoolExecutor, as_completed
from dataclasses import dataclass
from typing import List, Dict, Optional
import argparse

@dataclass
class BenchmarkResult:
    """Results from a single inference request"""
    prompt: str
    success: bool
    duration: float
    tokens: int = 0
    error: Optional[str] = None
    time_to_first_token: Optional[float] = None
    tokens_per_second: Optional[float] = None


class ExoBenchmark:
    def __init__(self, api_url: str, model: str, timeout: int = 300):
        self.api_url = api_url
        self.model = model
        self.timeout = timeout
        self.results: List[BenchmarkResult] = []

    def send_request(self, prompt: str, temperature: float = 0.7, stream: bool = False) -> BenchmarkResult:
        """Send a single inference request and measure performance"""
        payload = {
            "model": self.model,
            "messages": [{"role": "user", "content": prompt}],
            "temperature": temperature,
            "stream": stream
        }

        start_time = time.time()
        time_to_first_token = None
        tokens = 0

        try:
            response = requests.post(self.api_url, json=payload, timeout=self.timeout, stream=stream)

            if stream:
                # Handle streaming response
                first_token = True
                for line in response.iter_lines():
                    if line:
                        if first_token:
                            time_to_first_token = time.time() - start_time
                            first_token = False
                        tokens += 1
                duration = time.time() - start_time
            else:
                duration = time.time() - start_time

            if response.status_code == 200:
                if not stream:
                    data = response.json()
                    content = data['choices'][0]['message']['content']
                    tokens = len(content.split())  # Rough token estimate

                tokens_per_second = tokens / duration if duration > 0 else 0

                return BenchmarkResult(
                    prompt=prompt[:50] + "...",
                    success=True,
                    duration=duration,
                    tokens=tokens,
                    time_to_first_token=time_to_first_token,
                    tokens_per_second=tokens_per_second
                )
            else:
                return BenchmarkResult(
                    prompt=prompt[:50] + "...",
                    success=False,
                    duration=duration,
                    error=f"HTTP {response.status_code}: {response.text[:100]}"
                )

        except Exception as e:
            duration = time.time() - start_time
            return BenchmarkResult(
                prompt=prompt[:50] + "...",
                success=False,
                duration=duration,
                error=str(e)[:100]
            )

    def run_sequential_benchmark(self, prompts: List[str], name: str = "Sequential"):
        """Run prompts sequentially to measure single-request performance"""
        print(f"\n{'='*60}")
        print(f"Running {name} Benchmark")
        print(f"{'='*60}")

        results = []
        for i, prompt in enumerate(prompts):
            print(f"Request {i+1}/{len(prompts)}: {prompt[:40]}...")
            result = self.send_request(prompt)
            results.append(result)

            if result.success:
                print(f"  ✓ Success: {result.duration:.2f}s, {result.tokens} tokens, {result.tokens_per_second:.2f} tok/s")
            else:
                print(f"  ✗ Failed: {result.error}")

            time.sleep(1)  # Small delay between requests

        self.results.extend(results)
        self._print_summary(results, name)
        return results

    def run_concurrent_benchmark(self, prompts: List[str], max_workers: int = 5, name: str = "Concurrent"):
        """Run prompts concurrently to test distributed load handling"""
        print(f"\n{'='*60}")
        print(f"Running {name} Benchmark (max_workers={max_workers})")
        print(f"{'='*60}")

        results = []
        start_time = time.time()

        with ThreadPoolExecutor(max_workers=max_workers) as executor:
            future_to_prompt = {executor.submit(self.send_request, prompt): prompt for prompt in prompts}

            for i, future in enumerate(as_completed(future_to_prompt)):
                prompt = future_to_prompt[future]
                try:
                    result = future.result()
                    results.append(result)

                    if result.success:
                        print(f"  [{i+1}/{len(prompts)}] ✓ {result.duration:.2f}s, {result.tokens_per_second:.2f} tok/s")
                    else:
                        print(f"  [{i+1}/{len(prompts)}] ✗ {result.error}")
                except Exception as e:
                    print(f"  [{i+1}/{len(prompts)}] ✗ Exception: {str(e)[:60]}")

        total_duration = time.time() - start_time
        print(f"\nTotal wall time: {total_duration:.2f}s")
        print(f"Throughput: {len(prompts)/total_duration:.2f} requests/s")

        self.results.extend(results)
        self._print_summary(results, name)
        return results

    def run_stress_test(self, prompt: str, duration_seconds: int = 30, concurrent_requests: int = 5):
        """Stress test the system with sustained load"""
        print(f"\n{'='*60}")
        print(f"Running Stress Test ({duration_seconds}s, {concurrent_requests} concurrent)")
        print(f"{'='*60}")

        results = []
        end_time = time.time() + duration_seconds
        request_count = 0

        def worker():
            nonlocal request_count
            while time.time() < end_time:
                result = self.send_request(prompt)
                results.append(result)
                request_count += 1
                if result.success:
                    print(f"  [{request_count}] ✓ {result.duration:.2f}s")
                else:
                    print(f"  [{request_count}] ✗ {result.error[:40]}")

        threads = [threading.Thread(target=worker) for _ in range(concurrent_requests)]
        start_time = time.time()

        for t in threads:
            t.start()

        for t in threads:
            t.join()

        actual_duration = time.time() - start_time
        print(f"\nCompleted {request_count} requests in {actual_duration:.2f}s")
        print(f"Throughput: {request_count/actual_duration:.2f} requests/s")

        self.results.extend(results)
        self._print_summary(results, "Stress Test")
        return results

    def _print_summary(self, results: List[BenchmarkResult], name: str):
        """Print summary statistics for a set of results"""
        if not results:
            print("\nNo results to summarize")
            return

        successful = [r for r in results if r.success]
        failed = [r for r in results if not r.success]

        print(f"\n{'='*60}")
        print(f"{name} Summary")
        print(f"{'='*60}")
        print(f"Total requests:     {len(results)}")
        print(f"Successful:         {len(successful)} ({len(successful)/len(results)*100:.1f}%)")
        print(f"Failed:             {len(failed)} ({len(failed)/len(results)*100:.1f}%)")

        if successful:
            durations = [r.duration for r in successful]
            tokens_per_sec = [r.tokens_per_second for r in successful if r.tokens_per_second]

            print(f"\nLatency (seconds):")
            print(f"  Min:              {min(durations):.2f}s")
            print(f"  Max:              {max(durations):.2f}s")
            print(f"  Mean:             {statistics.mean(durations):.2f}s")
            print(f"  Median:           {statistics.median(durations):.2f}s")
            if len(durations) > 1:
                print(f"  Std Dev:          {statistics.stdev(durations):.2f}s")

            if tokens_per_sec:
                print(f"\nThroughput (tokens/sec):")
                print(f"  Min:              {min(tokens_per_sec):.2f}")
                print(f"  Max:              {max(tokens_per_sec):.2f}")
                print(f"  Mean:             {statistics.mean(tokens_per_sec):.2f}")
                print(f"  Median:           {statistics.median(tokens_per_sec):.2f}")

        if failed:
            print(f"\nFailure reasons:")
            error_counts = {}
            for r in failed:
                error_key = r.error[:50] if r.error else "Unknown"
                error_counts[error_key] = error_counts.get(error_key, 0) + 1

            for error, count in sorted(error_counts.items(), key=lambda x: x[1], reverse=True):
                print(f"  {count}x: {error}")

    def save_results(self, filename: str):
        """Save all results to a JSON file"""
        data = {
            "api_url": self.api_url,
            "model": self.model,
            "timestamp": time.time(),
            "results": [
                {
                    "prompt": r.prompt,
                    "success": r.success,
                    "duration": r.duration,
                    "tokens": r.tokens,
                    "tokens_per_second": r.tokens_per_second,
                    "error": r.error
                }
                for r in self.results
            ]
        }

        with open(filename, 'w') as f:
            json.dump(data, f, indent=2)

        print(f"\nResults saved to {filename}")


# Test prompts of varying complexity
SHORT_PROMPTS = [
    "What is 2+2?",
    "Define AI.",
    "Name a color.",
    "Hello, how are you?",
    "What is Python?"
]

MEDIUM_PROMPTS = [
    "Explain quantum computing in simple terms.",
    "What are the main differences between Python and JavaScript?",
    "Describe the water cycle.",
    "How does a neural network work?",
    "What causes climate change?"
]

LONG_PROMPTS = [
    "Write a detailed explanation of how blockchain technology works, including consensus mechanisms and use cases.",
    "Explain the theory of relativity and its implications for modern physics.",
    "Describe the complete software development lifecycle from requirements gathering to deployment.",
    "What are the key principles of machine learning and how do different algorithms approach classification tasks?",
    "Provide a comprehensive overview of containerization technologies like Docker and Kubernetes."
]


def main():
    parser = argparse.ArgumentParser(description='Benchmark exo distributed inference')
    parser.add_argument('--url', default='http://192.168.1.16:52415/v1/chat/completions',
                        help='API endpoint URL')
    parser.add_argument('--model', default='llama-3.1-8b',
                        help='Model to test')
    parser.add_argument('--timeout', type=int, default=300,
                        help='Request timeout in seconds')
    parser.add_argument('--output', default='benchmark_results.json',
                        help='Output file for results')
    parser.add_argument('--quick', action='store_true',
                        help='Run quick benchmark (fewer tests)')
    parser.add_argument('--stress-duration', type=int, default=30,
                        help='Duration of stress test in seconds')

    args = parser.parse_args()

    print("="*60)
    print("EXO Distributed Inference Benchmark Suite")
    print("="*60)
    print(f"API URL: {args.url}")
    print(f"Model: {args.model}")
    print(f"Timeout: {args.timeout}s")
    print("="*60)

    benchmark = ExoBenchmark(args.url, args.model, args.timeout)

    try:
        # Test 1: Sequential short prompts
        benchmark.run_sequential_benchmark(SHORT_PROMPTS[:3] if args.quick else SHORT_PROMPTS,
                                          "Sequential - Short Prompts")

        # Test 2: Sequential medium prompts
        benchmark.run_sequential_benchmark(MEDIUM_PROMPTS[:2] if args.quick else MEDIUM_PROMPTS[:3],
                                          "Sequential - Medium Prompts")

        # Test 3: Concurrent medium prompts
        concurrent_prompts = MEDIUM_PROMPTS[:3] if args.quick else MEDIUM_PROMPTS * 2
        benchmark.run_concurrent_benchmark(concurrent_prompts, max_workers=3,
                                          name="Concurrent - Medium Load")

        if not args.quick:
            # Test 4: High concurrency
            benchmark.run_concurrent_benchmark(MEDIUM_PROMPTS * 3, max_workers=5,
                                              name="Concurrent - High Load")

            # Test 5: Stress test
            benchmark.run_stress_test("Explain quantum entanglement briefly.",
                                     duration_seconds=args.stress_duration,
                                     concurrent_requests=3)

        # Save results
        benchmark.save_results(args.output)

        # Final summary
        print("\n" + "="*60)
        print("OVERALL BENCHMARK SUMMARY")
        print("="*60)
        benchmark._print_summary(benchmark.results, "All Tests")

    except KeyboardInterrupt:
        print("\n\nBenchmark interrupted by user")
        benchmark.save_results(args.output)
        sys.exit(1)


if __name__ == "__main__":
    main()
