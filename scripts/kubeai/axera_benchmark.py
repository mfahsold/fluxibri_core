#!/usr/bin/env python3
"""Simple OpenAI-compatible benchmark harness for Axera models via KubeAI."""
from __future__ import annotations

import argparse
import json
import os
import math
import statistics
import sys
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import List, Sequence

import requests

DEFAULT_ENDPOINT = os.getenv("KUBEAI_ENDPOINT", "http://localhost:8100/v1")
DEFAULT_MODEL = os.getenv("AXERA_MODEL", "qwen3-axera-1-7b")
DEFAULT_PROMPTS = (
    "Introduce yourself in one sentence.",
    "Explain why Fluxibri integrates Axera NPUs in under 60 words.",
    "List three embedded edge workloads that benefit from Qwen3-1.7B.",
)


def parse_args(argv: Sequence[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--endpoint",
        default=DEFAULT_ENDPOINT,
        help="Base URL for the OpenAI-compatible endpoint (default: %(default)s)",
    )
    parser.add_argument(
        "--model",
        default=DEFAULT_MODEL,
        help="Model name to test (default: %(default)s)",
    )
    parser.add_argument(
        "--prompt",
        action="append",
        help="Custom prompt to run (can be passed multiple times). Overrides defaults when set.",
    )
    parser.add_argument(
        "--prompt-file",
        type=Path,
        help="Path to a text file with one prompt per line (blank lines ignored).",
    )
    parser.add_argument(
        "--iterations",
        type=int,
        default=3,
        help="Number of benchmark iterations (default: %(default)s)",
    )
    parser.add_argument(
        "--max-tokens",
        type=int,
        default=256,
        help="max_tokens passed to chat completions (default: %(default)s)",
    )
    parser.add_argument(
        "--temperature",
        type=float,
        default=0.2,
        help="temperature passed to chat completions (default: %(default)s)",
    )
    parser.add_argument(
        "--timeout",
        type=int,
        default=180,
        help="HTTP timeout per request in seconds (default: %(default)s)",
    )
    parser.add_argument(
        "--api-key",
        help="Bearer token for secured gateways (optional)",
    )
    parser.add_argument(
        "--system-prompt",
        default="You are Qwen running on an Axera NPU inside Fluxibri.",
        help="System prompt injected into the chat payload.",
    )
    parser.add_argument(
        "--raw",
        action="store_true",
        help="Print raw JSON responses for debugging",
    )
    parser.add_argument(
        "--output-log",
        type=Path,
        help="Append a JSON summary line to the specified log file",
    )
    return parser.parse_args(argv)


def load_prompts(args: argparse.Namespace) -> List[str]:
    prompts: List[str]
    if args.prompt:
        prompts = [p.strip() for p in args.prompt if p.strip()]
    elif args.prompt_file:
        text = args.prompt_file.read_text(encoding="utf-8")
        prompts = [line.strip() for line in text.splitlines() if line.strip()]
    else:
        prompts = list(DEFAULT_PROMPTS)
    if not prompts:
        raise ValueError("No prompts provided")
    return prompts


def build_headers(args: argparse.Namespace) -> dict:
    headers = {"Content-Type": "application/json"}
    api_key = args.api_key or os.getenv("OPENAI_API_KEY") or os.getenv("KUBEAI_API_KEY")
    if api_key:
        headers["Authorization"] = f"Bearer {api_key}"
    return headers


def run_iteration(session: requests.Session, endpoint: str, payload: dict, timeout: int) -> tuple[float, int, dict]:
    start = time.perf_counter()
    response = session.post(endpoint, json=payload, timeout=timeout)
    response.raise_for_status()
    elapsed = time.perf_counter() - start
    data = response.json()
    usage = data.get("usage", {})
    tokens = int(usage.get("total_tokens") or usage.get("completion_tokens") or 0)
    if tokens == 0:
        message = data.get("choices", [{}])[0].get("message", {}).get("content", "")
        tokens = max(1, len(message.split()))
    return elapsed, tokens, data


def main(argv: Sequence[str] | None = None) -> int:
    args = parse_args(argv or sys.argv[1:])
    prompts = load_prompts(args)
    headers = build_headers(args)
    session = requests.Session()
    session.headers.update(headers)
    completions_url = args.endpoint.rstrip("/") + "/chat/completions"

    print(f"▶ Benchmarking Axera model '{args.model}' via {completions_url}")
    print(f"▶ Prompts available: {len(prompts)} (iterations={args.iterations})")

    durations: List[float] = []
    token_counts: List[int] = []

    for idx in range(args.iterations):
        prompt = prompts[idx % len(prompts)]
        payload = {
            "model": args.model,
            "temperature": args.temperature,
            "max_tokens": args.max_tokens,
            "messages": [
                {"role": "system", "content": args.system_prompt},
                {"role": "user", "content": prompt},
            ],
        }
        try:
            elapsed, tokens, data = run_iteration(session, completions_url, payload, args.timeout)
        except requests.HTTPError as exc:  # pragma: no cover - simple CLI
            print(f"✗ Iteration {idx+1}: HTTP {exc.response.status_code} - {exc.response.text}", file=sys.stderr)
            return 2
        except Exception as exc:  # pragma: no cover - simple CLI
            print(f"✗ Iteration {idx+1}: {exc}", file=sys.stderr)
            return 2

        durations.append(elapsed)
        token_counts.append(tokens)
        speed = tokens / elapsed if elapsed else 0
        print(f"✓ Iteration {idx+1}/{args.iterations}: {elapsed:.2f}s, {tokens} tokens ({speed:.2f} tok/s)")
        if args.raw:
            print(json.dumps(data, indent=2))

    avg_duration = statistics.mean(durations)
    if len(durations) > 1:
        ordered = sorted(durations)
        index = min(len(ordered) - 1, max(0, math.ceil(0.95 * len(ordered)) - 1))
        p95_duration = ordered[index]
    else:
        p95_duration = durations[0]
    avg_speed = statistics.mean(t / d if d else 0 for t, d in zip(token_counts, durations))

    print("\n╭─ Axera Benchmark Summary ─────────────────────────────╮")
    print(f"│ Model:        {args.model}")
    print(f"│ Endpoint:     {args.endpoint}")
    print(f"│ Iterations:   {len(durations)}")
    print(f"│ Avg latency:  {avg_duration:.2f}s")
    print(f"│ P95 latency:  {p95_duration:.2f}s")
    print(f"│ Avg speed:    {avg_speed:.2f} tok/s")
    print("╰────────────────────────────────────────────────────────╯")

    if args.output_log:
        log_path = args.output_log
        log_path.parent.mkdir(parents=True, exist_ok=True)
        entry = {
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "model": args.model,
            "endpoint": args.endpoint,
            "iterations": len(durations),
            "avg_latency_sec": avg_duration,
            "p95_latency_sec": p95_duration,
            "avg_speed_tok_s": avg_speed,
            "prompt_count": len(prompts),
        }
        with log_path.open("a", encoding="utf-8") as fh:
            fh.write(json.dumps(entry, ensure_ascii=False) + "\n")
        print(f"↳ Summary appended to {log_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
