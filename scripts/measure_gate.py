#!/usr/bin/env python3
"""Measure gate endpoint latency (avg/p95) and process RSS.

Usage: python3 scripts/measure_gate.py --url http://127.0.0.1:8091 \
    [--endpoint /healthz,/power,/channels] [--requests 100] [--pid PID]

Sequential GETs per endpoint, single client. Reports avg and p95 in ms.
"""

from __future__ import annotations

import argparse
import http.client
import subprocess
import sys
import time


def find_pid(port: int) -> int | None:
    try:
        out = subprocess.check_output(
            ["lsof", "-ti", f"TCP:{port}"], stderr=subprocess.DEVNULL, text=True)
        pids = [p for p in out.split() if p]
        if pids:
            return int(pids[0])
    except Exception:
        pass
    return None


def rss_mb(pid: int | None) -> float | None:
    if pid is None:
        return None
    try:
        out = subprocess.check_output(["ps", "-o", "rss=", "-p", str(pid)]).decode()
        return int(out.strip()) / 1024.0
    except Exception:
        return None


def measure_endpoint(port: int, endpoint: str, n: int) -> tuple[float, float]:
    times: list[float] = []
    for _ in range(n):
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
        t0 = time.perf_counter()
        try:
            conn.request("GET", endpoint)
            resp = conn.getresponse()
            resp.read()
        finally:
            t1 = time.perf_counter()
            conn.close()
        times.append((t1 - t0) * 1000.0)
    times.sort()
    avg = sum(times) / len(times)
    p95 = times[max(0, int(len(times) * 0.95) - 1)]
    return avg, p95


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--url", required=True, help="gate base URL, e.g. http://127.0.0.1:8091")
    ap.add_argument("--endpoint", default="/healthz,/power,/channels",
                    help="comma-separated endpoints")
    ap.add_argument("--requests", type=int, default=100)
    args = ap.parse_args()

    port = int(args.url.rsplit(":", 1)[1])
    endpoints = [e for e in args.endpoint.split(",") if e]
    pid = find_pid(port)
    rss = rss_mb(pid)

    print(f"pid={pid} rss={rss:.1f}MB url={args.url}")
    for ep in endpoints:
        avg, p95 = measure_endpoint(port, ep, args.requests)
        print(f"{ep}: avg={avg:.2f}ms p95={p95:.2f}ms")


if __name__ == "__main__":
    main()
