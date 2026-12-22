"""On-demand model server — starts backend on first request, stops after idle.

Model-agnostic: wraps any OpenAI-compatible backend (mlx_vlm, vllm, etc.).
Reduces memory/power footprint when the model is not in use.

Usage:
    python3 ondemand.py --model mlx-community/gemma-4-4B-it-4bit \\
        --port 8090 --backend-port 8095 --idle-timeout 300 \\
        --backend mlx_vlm
"""

from __future__ import annotations

import argparse
import http.client
import os
import signal
import subprocess
import sys
import threading
import time
from http.server import HTTPServer, BaseHTTPRequestHandler


class OnDemandProxy(BaseHTTPRequestHandler):
    """HTTP proxy that starts the backend on first request and stops after idle."""

    # Class-level state (shared across handler instances)
    backend_cmd: list = []
    backend_port: int = 8095
    idle_timeout: int = 300
    backend_proc: subprocess.Popen | None = None
    last_request: float = 0.0
    lock: threading.Lock = threading.Lock()
    monitor_started: bool = False

    def _ensure_backend(self):
        with self.lock:
            if self.backend_proc is None or self.backend_proc.poll() is not None:
                self.backend_proc = subprocess.Popen(
                    self.backend_cmd,
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                )
                # Wait for backend to be ready (max 30s)
                for _ in range(30):
                    try:
                        conn = http.client.HTTPConnection("127.0.0.1", self.backend_port, timeout=1)
                        conn.request("GET", "/health")
                        resp = conn.getresponse()
                        if resp.status < 500:
                            break
                        conn.close()
                    except Exception:
                        time.sleep(1)
                else:
                    raise RuntimeError("Backend failed to start")
            self.last_request = time.monotonic()

            if not self.monitor_started:
                t = threading.Thread(target=self._idle_monitor, daemon=True)
                t.start()
                self.monitor_started = True

    def _idle_monitor(self):
        while True:
            time.sleep(10)
            with self.lock:
                if self.backend_proc is not None and self.backend_proc.poll() is None:
                    if time.monotonic() - self.last_request > self.idle_timeout:
                        self.backend_proc.terminate()
                        try:
                            self.backend_proc.wait(timeout=10)
                        except subprocess.TimeoutExpired:
                            self.backend_proc.kill()
                        self.backend_proc = None

    def _proxy(self, method: str):
        self._ensure_backend()
        content_length = int(self.headers.get("Content-Length", 0))
        body = self.rfile.read(content_length) if content_length > 0 else None

        conn = http.client.HTTPConnection("127.0.0.1", self.backend_port, timeout=120)
        try:
            conn.request(method, self.path, body=body, headers=dict(self.headers))
            resp = conn.getresponse()
            self.send_response(resp.status)
            for header, value in resp.getheaders():
                if header.lower() not in ("transfer-encoding", "connection"):
                    self.send_header(header, value)
            self.end_headers()
            self.wfile.write(resp.read())
        finally:
            conn.close()

    def do_GET(self):
        self._proxy("GET")

    def do_POST(self):
        self._proxy("POST")

    def log_message(self, format, *args):
        pass  # Quiet


def main():
    parser = argparse.ArgumentParser(description="On-demand model server")
    parser.add_argument("--model", required=True)
    parser.add_argument("--port", type=int, default=8090, help="Proxy listen port")
    parser.add_argument("--backend-port", type=int, default=8095, help="Backend port")
    parser.add_argument("--idle-timeout", type=int, default=300, help="Idle timeout in seconds")
    parser.add_argument("--backend", default="mlx_vlm", choices=["mlx_vlm", "vllm"])
    parser.add_argument("--max-num-seqs", type=int, default=1)
    parser.add_argument("--max-kv-size", type=int, default=4096)
    args = parser.parse_args()

    if args.backend == "mlx_vlm":
        backend_cmd = [
            sys.executable, "-m", "mlx_vlm", "server",
            "--model", args.model,
            "--port", str(args.backend_port),
            "--host", "127.0.0.1",
            "--max-num-seqs", str(args.max_num_seqs),
            "--max-kv-size", str(args.max_kv_size),
        ]
    else:
        backend_cmd = [
            sys.executable, "-m", "vllm", "serve", args.model,
            "--port", str(args.backend_port),
            "--host", "127.0.0.1",
        ]

    OnDemandProxy.backend_cmd = backend_cmd
    OnDemandProxy.backend_port = args.backend_port
    OnDemandProxy.idle_timeout = args.idle_timeout

    server = HTTPServer(("127.0.0.1", args.port), OnDemandProxy)
    print(f"On-demand proxy: :{args.port} -> backend :{args.backend_port} (idle={args.idle_timeout}s)")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        if OnDemandProxy.backend_proc is not None:
            OnDemandProxy.backend_proc.terminate()
        server.shutdown()


if __name__ == "__main__":
    main()
