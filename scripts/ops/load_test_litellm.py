#!/usr/bin/env python3
"""
Concurrent load test for LiteLLM local endpoint.
Usage:
  python scripts/ops/load_test_litellm.py --concurrency 10 --requests 50
"""

from __future__ import annotations

import argparse
import statistics
import time
from concurrent.futures import ThreadPoolExecutor, as_completed

import requests


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--base-url", default="http://localhost:4000")
    parser.add_argument("--api-key", default="sk-no-key-required")
    parser.add_argument("--model", default="eco")
    parser.add_argument("--concurrency", type=int, default=8)
    parser.add_argument("--requests", type=int, default=40)
    parser.add_argument("--timeout", type=int, default=45)
    return parser.parse_args()


def one_request(base_url: str, api_key: str, model: str, timeout: int, idx: int) -> tuple[bool, float, str]:
    payload = {
        "model": model,
        "messages": [
            {"role": "system", "content": "Answer in one short sentence."},
            {"role": "user", "content": f"Request #{idx}: summarize cluster readiness."},
        ],
        "temperature": 0.1,
    }

    start = time.perf_counter()
    try:
        response = requests.post(
            f"{base_url}/v1/chat/completions",
            headers={"Authorization": f"Bearer {api_key}"},
            json=payload,
            timeout=timeout,
        )
        latency = time.perf_counter() - start
        if response.status_code != 200:
            return False, latency, f"HTTP {response.status_code}"
        data = response.json()
        content = data.get("choices", [{}])[0].get("message", {}).get("content", "")
        if not content.strip():
            return False, latency, "empty-response"
        return True, latency, "ok"
    except Exception as exc:
        latency = time.perf_counter() - start
        return False, latency, str(exc)


def pct(values: list[float], p: float) -> float:
    if not values:
        return 0.0
    ordered = sorted(values)
    rank = max(0, min(len(ordered) - 1, int(round((p / 100.0) * (len(ordered) - 1)))))
    return ordered[rank]


def main() -> int:
    args = parse_args()

    print("\n⚡ LiteLLM Concurrent Load Test\n")
    print(f"Target: {args.base_url}/v1/chat/completions")
    print(f"Model: {args.model}")
    print(f"Concurrency: {args.concurrency} | Requests: {args.requests}\n")

    started = time.perf_counter()
    results: list[tuple[bool, float, str]] = []

    with ThreadPoolExecutor(max_workers=args.concurrency) as executor:
        futures = [
            executor.submit(
                one_request,
                args.base_url,
                args.api_key,
                args.model,
                args.timeout,
                i,
            )
            for i in range(args.requests)
        ]
        for future in as_completed(futures):
            results.append(future.result())

    elapsed = time.perf_counter() - started
    ok_lat = [lat for ok, lat, _ in results if ok]
    failed = [(lat, err) for ok, lat, err in results if not ok]

    success = len(ok_lat)
    failure = len(failed)
    rps = len(results) / elapsed if elapsed > 0 else 0.0

    print("Results:")
    print(f"- Total: {len(results)}")
    print(f"- Success: {success}")
    print(f"- Failure: {failure}")
    print(f"- Runtime: {elapsed:.2f}s")
    print(f"- Throughput: {rps:.2f} req/s")

    if ok_lat:
        print(f"- Avg latency: {statistics.mean(ok_lat):.3f}s")
        print(f"- P50 latency: {pct(ok_lat, 50):.3f}s")
        print(f"- P95 latency: {pct(ok_lat, 95):.3f}s")
        print(f"- Max latency: {max(ok_lat):.3f}s")

    if failed:
        grouped: dict[str, int] = {}
        for _, err in failed:
            grouped[err] = grouped.get(err, 0) + 1
        print("\nFailure reasons:")
        for reason, count in sorted(grouped.items(), key=lambda item: item[1], reverse=True):
            print(f"- {reason}: {count}")

    print("\n✅ Load test completed" if failure == 0 else "\n⚠️ Load test completed with failures")
    return 0 if failure == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
