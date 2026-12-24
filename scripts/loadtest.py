#!/usr/bin/env python3
"""A small HTTP load probe: latency percentiles, throughput, error kinds.

Realistic means bounded. The household fleet serves one or two requests at a
time, so the defaults are 8 requests with 2 in flight - enough to see
queueing, not enough to starve a live service.

    python3 scripts/loadtest.py --url http://127.0.0.1:8091/power --count 20 --concurrency 4

    python3 scripts/loadtest.py --url http://127.0.0.1:8091/v1/chat/completions \
        --header Content-Type:application/json \
        --body '{"model":"qwen3.5-4b","messages":[{"role":"user","content":"Sag kurz Hallo"}],"max_tokens":16}' \
        --count 6 --concurrency 2

Exit code 0 only when every request answered 2xx. Standard library only.
"""

from __future__ import annotations

import argparse
import json
import math
import sys
import threading
import time
import urllib.error
import urllib.request


def percentile(values, q):
    """Nearest-rank percentile; None on an empty sample."""
    if not values:
        return None
    ordered = sorted(values)
    index = min(len(ordered) - 1, max(0, math.ceil(q * len(ordered)) - 1))
    return ordered[index]


def run(url, body=None, headers=None, count=8, concurrency=2, timeout=120.0):
    """Fire ``count`` requests with ``concurrency`` in flight; return a report."""
    data = body.encode("utf-8") if isinstance(body, str) else body
    latencies, statuses, errors = [], [], []
    lock = threading.Lock()
    issued = [0]
    started_all = time.perf_counter()

    def worker():
        while True:
            with lock:
                if issued[0] >= count:
                    return
                issued[0] += 1
            started = time.perf_counter()
            status = 0
            try:
                request = urllib.request.Request(
                    url, data=data, method="POST" if data is not None else "GET")
                for key, value in (headers or {}).items():
                    request.add_header(key, value)
                with urllib.request.urlopen(request, timeout=timeout) as response:
                    response.read()
                    status = response.status
            except urllib.error.HTTPError as error:
                status = error.code
                try:
                    error.read()
                except OSError:
                    pass
            except Exception as error:  # noqa: BLE001 - a load probe reports, never crashes
                status = 0
                with lock:
                    errors.append(repr(error)[:100])
            elapsed = (time.perf_counter() - started) * 1000.0
            with lock:
                latencies.append(elapsed)
                statuses.append(status)

    wall = time.perf_counter()
    threads = [threading.Thread(target=worker, daemon=True)
               for _ in range(max(1, min(concurrency, count)))]
    for thread in threads:
        thread.start()
    for thread in threads:
        thread.join()
    wall = time.perf_counter() - wall
    ok = sum(1 for status in statuses if 200 <= status < 300)
    kinds = {}
    for status in statuses:
        kinds[str(status)] = kinds.get(str(status), 0) + 1
    return {
        "url": url, "count": len(statuses), "ok": ok, "wall_s": wall,
        "rps": len(statuses) / wall if wall > 0 else 0.0,
        "statuses": kinds, "errors": errors,
        "min_ms": min(latencies) if latencies else None,
        "p50_ms": percentile(latencies, 0.50),
        "p95_ms": percentile(latencies, 0.95),
        "max_ms": max(latencies) if latencies else None,
    }


def render(report):
    return ("  %-56s %2d req  %5.1f rps  p50 %6.0f  p95 %6.0f  max %6.0f ms  %s"
            % (report["url"], report["count"], report["rps"],
               report["p50_ms"] or 0, report["p95_ms"] or 0,
               report["max_ms"] or 0,
               "ok" if report["ok"] == report["count"]
               else "statuses " + json.dumps(report["statuses"])
               + (" errors " + "; ".join(report["errors"][:2]) if report["errors"] else "")))


def parse_header(value):
    key, _, item = value.partition(":")
    return key.strip(), item.strip()


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", required=True)
    parser.add_argument("--body", default=None,
                        help="request body; a JSON string or @file")
    parser.add_argument("--header", action="append", default=[],
                        metavar="K:V", help="repeatable")
    parser.add_argument("--count", type=int, default=8)
    parser.add_argument("--concurrency", type=int, default=2)
    parser.add_argument("--timeout", type=float, default=120.0)
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)
    body = args.body
    if body and body.startswith("@"):
        # Bytes, not text: an ASR probe sends a WAV and a vision probe a PNG.
        with open(body[1:], "rb") as handle:
            body = handle.read()
    headers = dict(parse_header(item) for item in args.header)
    report = run(args.url, body=body, headers=headers, count=args.count,
                 concurrency=args.concurrency, timeout=args.timeout)
    print(json.dumps(report, ensure_ascii=False, indent=2) if args.json
          else render(report))
    return 0 if report["ok"] == report["count"] else 1


if __name__ == "__main__":
    sys.exit(main())
