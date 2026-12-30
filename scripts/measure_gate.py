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
import time
from urllib.parse import urlsplit


def parse_target(url: str) -> tuple[str, str, int, str]:
    parsed = urlsplit(str(url or "").strip())
    scheme = (parsed.scheme or "http").lower()
    if scheme not in ("http", "https") or not parsed.hostname:
        raise ValueError(f"invalid gate URL: {url!r}")
    port = parsed.port or (443 if scheme == "https" else 80)
    prefix = parsed.path.rstrip("/")
    return scheme, parsed.hostname, port, prefix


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


def measure_endpoint(host: str, port: int, endpoint: str, n: int,
                     *, scheme: str = "http", prefix: str = "") -> tuple[float, float]:
    times: list[float] = []
    path = prefix + (endpoint if endpoint.startswith("/") else "/" + endpoint)
    conn_cls = http.client.HTTPSConnection if scheme == "https" else http.client.HTTPConnection
    for _ in range(max(1, n)):
        conn = conn_cls(host, port, timeout=5)
        t0 = time.perf_counter()
        try:
            conn.request("GET", path)
            resp = conn.getresponse()
            resp.read(2 * 1024 * 1024)
        finally:
            t1 = time.perf_counter()
            conn.close()
        times.append((t1 - t0) * 1000.0)
    times.sort()
    avg = sum(times) / len(times)
    p95 = times[max(0, int(len(times) * 0.95) - 1)]
    return avg, p95


def format_summary(pid: int | None, rss: float | None, url: str) -> str:
    rss_text = f"{rss:.1f}MB" if rss is not None else "n/a"
    return f"pid={pid} rss={rss_text} url={url}"


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--url", required=True, help="gate base URL, e.g. http://127.0.0.1:8091")
    ap.add_argument("--endpoint", default="/healthz,/power,/channels",
                    help="comma-separated endpoints")
    ap.add_argument("--requests", type=int, default=100)
    ap.add_argument("--pid", type=int, default=None, help="explicit process ID for RSS sampling")
    args = ap.parse_args(argv)

    scheme, host, port, prefix = parse_target(args.url)
    endpoints = [e.strip() for e in args.endpoint.split(",") if e.strip()]
    pid = args.pid if args.pid is not None else (find_pid(port) if host in ("127.0.0.1", "localhost", "::1") else None)
    rss = rss_mb(pid)

    print(format_summary(pid, rss, args.url))
    for ep in endpoints:
        avg, p95 = measure_endpoint(host, port, ep, args.requests, scheme=scheme, prefix=prefix)
        print(f"{ep}: avg={avg:.2f}ms p95={p95:.2f}ms")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
